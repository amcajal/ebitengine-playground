// Package background implements an infinite-scrolling, animated, parallax
// galaxy background with front-back transitions between procedurally generated
// galaxies. It is designed to be driven by a Game struct in the parent package:
// call Update() once per tick and Draw(screen) once per frame.
package background

import (
	"image"
	"log"
	"math"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"github.com/amcajal/8_bit_hubble_golang/v2/galaxy"
	"github.com/hajimehoshi/ebiten/v2"
)

// ---------------------------------------------------------------------------
// Constants
// ---------------------------------------------------------------------------

const (
	// ScreenWidth is the logical render width shared with the parent package.
	ScreenWidth = 640
	// ScreenHeight is the logical render height.
	ScreenHeight = 360

	// ScrollBaseSpeed is the per-tick scroll increment for layer 1.
	// Layer i scrolls at i * ScrollBaseSpeed px/tick; layer 0 is static.
	ScrollBaseSpeed = 0.75 // was 1.5 — reduced 50%

	// TicksPerFrame controls how many game ticks elapse before the animation
	// advances to the next frame. At 60 TPS, 11 t≈183 ms/frame (~25% slower).
	TicksPerFrame = 11 // was 8 — reduced ~25%

	// LapsBeforeTransition is the number of full scroll loops a galaxy stays
	// on screen before an automatic front-back transition is triggered.
	LapsBeforeTransition = 3
)

// numLayers is the number of compositing layers RenderFrames returns:
//
//	[0] background   [1] small sprites   [2] medium sprites
//	[3] large sprites  [4] special sprites
const numLayers = 5

// ---------------------------------------------------------------------------
// Data types
// ---------------------------------------------------------------------------

// galaxyFrames holds all animation frames for one procedural galaxy.
// Indexing: frames[frameIdx][layerIdx] → *ebiten.Image
type galaxyFrames []*[numLayers]*ebiten.Image

// state describes the current transition phase.
type state int

const (
	stateNormalFront state = iota
	stateTransition
	stateNormalBack
)

// pending bundles the next galaxy's frames, ready to swap in.
type pending struct {
	frames galaxyFrames
}

// Background owns all visual state for the scrolling animated parallax galaxy.
// The parent Game should call Update() and Draw() every tick/frame.
type Background struct {
	mu sync.Mutex

	front   galaxyFrames
	back    galaxyFrames
	next    *pending // nil until async generation is complete
	curState state

	// scrollX[i] is the scroll offset for layer i (layer 0 is always 0).
	scrollX [numLayers]float64

	// Animation frame cycling.
	numAnimFrames int
	frameIdx      int
	frameTick     int

	// Transition tape: a single scrollX that advances across both galaxies.
	tapeX float64

	stripW int
	stripH int
	lapCount    int
	genBusy     atomic.Bool
	seedCounter int64
}

// ---------------------------------------------------------------------------
// Constructor
// ---------------------------------------------------------------------------

// New generates the initial pair of galaxies and returns a ready Background.
// Generation happens synchronously here so the caller can handle the error
// and size the window before the game loop starts.
func New() (*Background, error) {
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	seed := rng.Int63()

	log.Printf("[Background] Generating initial front galaxy (seed %d)...", seed)
	front, numFrames, err := generateGalaxy(seed, ScreenWidth, ScreenHeight)
	if err != nil {
		return nil, err
	}
	seed++

	log.Printf("[Background] Generating initial back galaxy (seed %d)...", seed)
	back, _, err := generateGalaxy(seed, ScreenWidth, ScreenHeight)
	if err != nil {
		return nil, err
	}

	log.Printf("[Background] Ready: %d animation frames × %d layers.", numFrames, numLayers)
	return &Background{
		front:         front,
		back:          back,
		curState:      stateNormalFront,
		numAnimFrames: numFrames,
		stripW:        ScreenWidth,
		stripH:        ScreenHeight,
		seedCounter:   seed,
	}, nil
}

// StripH returns the logical height, used by the parent to size the window.
func (b *Background) StripH() int { return b.stripH }

// ---------------------------------------------------------------------------
// Galaxy generation
// ---------------------------------------------------------------------------

// generateGalaxy calls 8-Bit Hubble with Animated+RetainLayers and converts
// the result into a galaxyFrames slice ready for Ebitengine.
func generateGalaxy(seed int64, w, h int) (galaxyFrames, int, error) {
	cfg := galaxy.RenderConfig{
		Seed:         seed,
		Width:        w,
		Height:       h,
		Animated:     true,
		RetainLayers: true,
	}
	if err := galaxy.ApplyConfig(cfg); err != nil {
		return nil, 0, err
	}
	data := galaxy.RenderFrames(cfg)

	nf := len(data.Frames)
	frames := make(galaxyFrames, nf)
	for fi := 0; fi < nf; fi++ {
		var layerSet [numLayers]*ebiten.Image
		for li := 0; li < numLayers; li++ {
			layerSet[li] = ebiten.NewImageFromImage(data.Layers[fi][li])
		}
		frames[fi] = &layerSet
	}
	return frames, nf, nil
}

// startNextGeneration launches async generation of the galaxy that will
// become the new back after the next transition completes.
func (b *Background) startNextGeneration() {
	if !b.genBusy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		seed := atomic.AddInt64(&b.seedCounter, 1)
		log.Printf("[Background] Generating next galaxy (seed %d)...", seed)
		frames, _, err := generateGalaxy(seed, b.stripW, b.stripH)
		if err != nil {
			log.Printf("[Background] Generation failed: %v", err)
			b.genBusy.Store(false)
			return
		}
		b.mu.Lock()
		b.next = &pending{frames: frames}
		b.mu.Unlock()
		b.genBusy.Store(false)
		log.Printf("[Background] Next galaxy ready (seed %d).", seed)
	}()
}

// ---------------------------------------------------------------------------
// Transition helpers
// ---------------------------------------------------------------------------

func (b *Background) beginTransitionFromFront() {
	b.curState = stateTransition
	b.tapeX = 0
	b.lapCount = 0
	b.startNextGeneration()
}

func (b *Background) beginTransitionFromBack() {
	b.front = b.back
	b.back = b.next.frames
	b.next = nil
	b.curState = stateTransition
	b.tapeX = 0
	b.lapCount = 0
	b.startNextGeneration()
}

func (b *Background) tryAutoTransition() {
	if b.lapCount < LapsBeforeTransition {
		return
	}
	switch b.curState {
	case stateNormalFront:
		b.beginTransitionFromFront()
	case stateNormalBack:
		b.mu.Lock()
		hasNext := b.next != nil
		b.mu.Unlock()
		if hasNext {
			b.beginTransitionFromBack()
		}
	}
}

// ---------------------------------------------------------------------------
// Update
// ---------------------------------------------------------------------------

// Update advances scroll offsets, the animation frame counter, and the
// transition state machine. Call once per game tick.
func (b *Background) Update() {
	b.advanceAnimation()
	b.advanceScroll()
}

func (b *Background) advanceAnimation() {
	b.frameTick++
	if b.frameTick >= TicksPerFrame {
		b.frameTick = 0
		b.frameIdx = (b.frameIdx + 1) % b.numAnimFrames
	}
}

func (b *Background) advanceScroll() {
	w := float64(b.stripW)

	switch b.curState {
	case stateNormalFront, stateNormalBack:
		// Each layer scrolls at i * ScrollBaseSpeed; layer 0 stays still.
		for i := 1; i < numLayers; i++ {
			b.scrollX[i] += float64(i) * ScrollBaseSpeed
			if b.scrollX[i] >= w {
				b.scrollX[i] -= w
				if i == numLayers-1 { // count a "lap" on the fastest layer
					b.lapCount++
					b.tryAutoTransition()
				}
			}
		}

	case stateTransition:
		// The tape advances at the speed of the fastest layer.
		b.tapeX += float64(numLayers-1) * ScrollBaseSpeed
		if b.tapeX >= w {
			b.tapeX -= w
			b.mu.Lock()
			b.curState = stateNormalBack
			b.mu.Unlock()
			// Reset per-layer offsets to match where the tape landed.
			for i := 1; i < numLayers; i++ {
				b.scrollX[i] = b.tapeX * float64(i) / float64(numLayers-1)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Draw
// ---------------------------------------------------------------------------

// Draw renders all background layers onto screen for the current tick.
// Call after Update(), before drawing any entities.
func (b *Background) Draw(screen *ebiten.Image) {
	b.mu.Lock()
	curState := b.curState
	front := b.front
	back := b.back
	b.mu.Unlock()

	fi := b.frameIdx

	switch curState {
	case stateNormalFront:
		b.drawAllLayers(screen, front, fi, b.scrollX)
	case stateNormalBack:
		b.drawAllLayers(screen, back, fi, b.scrollX)
	case stateTransition:
		b.drawTransition(screen, front, back, fi)
	}
}

// drawAllLayers draws every layer of a galaxy using their individual parallax
// scroll offsets.
func (b *Background) drawAllLayers(screen *ebiten.Image, gf galaxyFrames, fi int, scrollX [numLayers]float64) {
	for li := 0; li < numLayers; li++ {
		drawLoopingLayer(screen, gf[fi][li], scrollX[li], b.stripW)
	}
}

// drawTransition implements the front-back tape transition per layer.
// Each layer uses its own parallax-scaled tape position, so deeper layers
// transition visually slower than foreground layers.
func (b *Background) drawTransition(screen *ebiten.Image, front, back galaxyFrames, fi int) {
	w := float64(b.stripW)
	sw := float64(ScreenWidth)

	for li := 0; li < numLayers; li++ {
		// Scale the tape position by this layer's parallax speed ratio.
		// Layer 0 never moves (static background), tape = 0 for it.
		var layerTape float64
		if li > 0 {
			layerTape = b.tapeX * float64(li) / float64(numLayers-1)
		}

		frontImg := front[fi][li]
		backImg := back[fi][li]

		// The virtual tape has front at [0, w), composite at [w, 2w), back at [2w, 3w).
		// tapeStart = layerTape, tapeEnd = layerTape + ScreenWidth.
		tapeStart := layerTape
		tapeEnd := layerTape + sw

		drawTapeRange(screen, frontImg, 0, w, float64(b.stripH), tapeStart, tapeEnd)
		drawTapeRange(screen, backImg, w, 2*w, float64(b.stripH), tapeStart, tapeEnd)
	}
}

// ---------------------------------------------------------------------------
// Low-level draw helpers
// ---------------------------------------------------------------------------

// drawLoopingLayer tiles img horizontally for seamless infinite scroll.
func drawLoopingLayer(screen, img *ebiten.Image, scrollX float64, stripW int) {
	offsetX := -scrollX
	w := float64(stripW)
	for _, dx := range []float64{offsetX, offsetX + w} {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(dx, 0)
		op.Filter = ebiten.FilterNearest
		screen.DrawImage(img, op)
	}
}

// drawTapeRange draws the portion of img whose virtual tape position falls
// within [tapeStart, tapeEnd). stripLo/stripHi are the img's position on the
// tape in virtual coordinates.
func drawTapeRange(screen, img *ebiten.Image, stripLo, stripHi, height float64, tapeStart, tapeEnd float64) {
	segLo := math.Max(tapeStart, stripLo)
	segHi := math.Min(tapeEnd, stripHi)
	if segLo >= segHi {
		return
	}
	screenX := int(segLo - tapeStart)
	srcX := int(segLo - stripLo)
	width := int(segHi - segLo)
	if width <= 0 {
		return
	}
	sub := img.SubImage(image.Rect(srcX, 0, srcX+width, int(height))).(*ebiten.Image)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(screenX), 0)
	op.Filter = ebiten.FilterNearest
	screen.DrawImage(sub, op)
}
