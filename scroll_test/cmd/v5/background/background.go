// Package background implements an infinite-scrolling, animated, parallax
// galaxy background built from a slice of independent Tapes.
//
// Callers use the builder (builder.go) to obtain a *Background:
//
//	bg, err := background.New(background.ModeAnimatedParallaxFrontBack)
//
// Then drive it from the Ebitengine game loop:
//
//	func (g *Game) Update() error { g.bg.Update(); return nil }
//	func (g *Game) Draw(s *ebiten.Image) { g.bg.Draw(s) }
package background

import (
	"log"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// ---------------------------------------------------------------------------
// Package-level constants (shared by background.go, builder.go, transitions)
// ---------------------------------------------------------------------------

const (
	// ScreenWidth / ScreenHeight are the logical render dimensions.
	ScreenWidth  = 640
	ScreenHeight = 360

	// screenWidth / screenHeight are unexported aliases used inside helpers.
	screenWidth  = ScreenWidth
	screenHeight = ScreenHeight

	// scrollBaseSpeed is the per-tick scroll increment for layer 1.
	// Layer i scrolls at i * scrollBaseSpeed px/tick; layer 0 is static.
	// History: 1.5 → 0.75 (−50%) → 0.638 (−15%).
	scrollBaseSpeed = 0.638

	// ticksPerFrame controls how often the animation frame advances.
	// At 60 TPS, 11 ticks ≈ 183 ms/frame.
	ticksPerFrame = 11

	// lapsBeforeTransition is the default lap count passed to transitions.
	lapsBeforeTransition = 3

	// defaultFadeSpeed is the alpha decrement per tick for FrontBackTransition.
	// At 60 TPS, 0.005 ≈ 200 ticks (~3.3 seconds) to fade fully out.
	defaultFadeSpeed = 0.005

	// numLayers is the number of compositing layers RenderFrames returns:
	//   [0] background  [1] small sprites  [2] medium  [3] large  [4] special
	numLayers = 5
)

// ---------------------------------------------------------------------------
// Tape
// ---------------------------------------------------------------------------

// Tape is one scrolling layer of the background. It owns its animation frames,
// scroll speed, and an optional Transition.
//
// Build tapes via the named constructors in builder.go; do not construct them
// directly outside this package.
type Tape struct {
	Frames     []*ebiten.Image // current (front) images, one per anim frame
	nextFrames []*ebiten.Image // incoming (back) images; nil until ready
	Speed      float64         // px/tick; 0 = static
	Transition Transition      // nil = scroll forever, no transition

	scrollX  float64
	lapCount int
	stripW   int
	stripH   int
}

func (t *Tape) update() {
	if t.Speed > 0 {
		t.scrollX += t.Speed
		if t.scrollX >= float64(t.stripW) {
			t.scrollX -= float64(t.stripW)
			t.lapCount++
		}
	}
	if t.Transition != nil && !t.Transition.IsDone() {
		t.Transition.Update(t)
	}
}

func (t *Tape) draw(screen *ebiten.Image, frameIdx int) {
	if t.Transition != nil && !t.Transition.IsDone() {
		t.Transition.Draw(screen, t, frameIdx)
		return
	}
	fi := frameIdx % len(t.Frames)
	drawLoopingLayer(screen, t.Frames[fi], t.scrollX, t.stripW)
}

// ---------------------------------------------------------------------------
// Background
// ---------------------------------------------------------------------------

// nextGalaxyFunc is a function that generates the next set of images for
// every tape that has a Transition. It is stored on Background so each mode
// can supply the correct generator (single frame, animated, layered, etc.)
// without startNextGeneration needing to know about mode details.
//
// The function receives the current seedCounter value and returns a slice of
// frame slices — one []*ebiten.Image per tape (indexed by tape position).
type nextGalaxyFunc func(seed int64) ([][]*ebiten.Image, error)

// Background manages the full set of Tapes, the shared animation frame
// counter, and the async galaxy generator that keeps nextFrames populated.
type Background struct {
	mu    sync.Mutex
	tapes []*Tape

	// Shared animation state — all tapes advance in sync.
	numAnimFrames int
	frameIdx      int
	frameTick     int

	// Async generation.
	genBusy     atomic.Bool
	seedCounter int64
	genNext     nextGalaxyFunc // mode-specific generator; set by builder

	stripW int
	stripH int
}

// StripH returns the logical render height for window sizing.
func (b *Background) StripH() int { return b.stripH }

// ---------------------------------------------------------------------------
// Async generation
// ---------------------------------------------------------------------------

// randomSeed returns a new random seed. Used by builder constructors.
func randomSeed() int64 {
	return rand.New(rand.NewSource(time.Now().UnixNano())).Int63()
}

// startNextGeneration launches async generation using the mode-specific
// genNext function and, when complete, populates nextFrames on every tape
// that has a Transition and is not yet done.
func (b *Background) startNextGeneration() {
	if b.genNext == nil {
		return // mode has no transitions; nothing to pre-generate
	}
	if !b.genBusy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		seed := atomic.AddInt64(&b.seedCounter, 1)
		log.Printf("[Background] Generating next galaxy (seed %d)...", seed)

		tapeFrames, err := b.genNext(seed)
		if err != nil {
			log.Printf("[Background] Generation failed: %v", err)
			b.genBusy.Store(false)
			return
		}

		b.mu.Lock()
		for ti, tape := range b.tapes {
			if tape.Transition != nil && !tape.Transition.IsDone() {
				if ti < len(tapeFrames) {
					tape.nextFrames = tapeFrames[ti]
				}
			}
		}
		b.mu.Unlock()

		b.genBusy.Store(false)
		log.Printf("[Background] Next galaxy ready (seed %d).", seed)
	}()
}

// ---------------------------------------------------------------------------
// Update / Draw
// ---------------------------------------------------------------------------

// Update advances every tape and the shared animation counter by one tick.
func (b *Background) Update() {
	// Advance shared animation frame.
	b.frameTick++
	if b.frameTick >= ticksPerFrame {
		b.frameTick = 0
		b.frameIdx = (b.frameIdx + 1) % b.numAnimFrames
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	for _, tape := range b.tapes {
		tape.update()
	}

	// When every tape with a Transition has completed it, reset them all
	// and generate the next replacement galaxy.
	if b.allTransitionsDone() {
		for _, tape := range b.tapes {
			if tape.Transition != nil {
				tape.lapCount = 0
				tape.Transition.Reset()
			}
		}
		b.startNextGeneration()
	}
}

// allTransitionsDone returns true only when at least one tape carries a
// Transition AND every such tape has finished it. Returns false when no tape
// has a Transition (nothing to cycle) or when any transition is still running.
func (b *Background) allTransitionsDone() bool {
	anyTransition := false
	for _, tape := range b.tapes {
		if tape.Transition != nil {
			anyTransition = true
			if !tape.Transition.IsDone() {
				return false
			}
		}
	}
	return anyTransition
}

// Draw renders every tape onto screen in layer order (back to front).
func (b *Background) Draw(screen *ebiten.Image) {
	b.mu.Lock()
	defer b.mu.Unlock()

	fi := b.frameIdx
	for _, tape := range b.tapes {
		tape.draw(screen, fi)
	}
}
