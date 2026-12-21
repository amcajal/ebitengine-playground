// Package background implements v6's tape system: 5 independent tapes each
// scrolling one layer of a procedurally generated galaxy image. All tapes
// share the same scroll speed, producing no visible parallax — the goal is to
// verify that the tape system is transparent to the user (the scene looks
// exactly like a single scrolling image).
//
// Generation strategy:
//   - Two galaxies are generated synchronously at startup (A and B) so the
//     first frame is never blank and the first transition is always smooth.
//   - After each swap (when scrollX reaches StripWidth), a new galaxy is
//     generated asynchronously in the background. It is ready long before
//     the next swap at normal scroll speeds.
//
// Tape 0 (background layer) receives special treatment: its current image
// has a pre-composited blend seam baked into the rightmost blendSeamWidth
// columns so the colour transition to the next galaxy is visually smooth.
// See blendbg.go for details. Tapes 1-4 use plain images; their sparse
// sprite content makes the hard cut imperceptible.
package background

import (
	"image"
	"log"
	"sync"
	"sync/atomic"

	"github.com/hajimehoshi/ebiten/v2"
)

// ---------------------------------------------------------------------------
// Constants
// ---------------------------------------------------------------------------

const (
	// ScreenWidth / ScreenHeight are the logical render dimensions.
	ScreenWidth  = 1000
	ScreenHeight = 720

	// StripWidth is the width of each generated galaxy image in pixels.
	// Wider than the screen so there is always content to scroll through.
	StripWidth = 1500

	// scrollSpeed is the per-tick scroll increment applied equally to all
	// tapes. At 60 TPS, 1500 px / 1.0 px·tick⁻¹ ≈ 25 s per galaxy strip.
	scrollSpeed = 1.0

	// numLayers is the number of compositing layers RenderFrames returns:
	//   [0] background  [1] small sprites  [2] medium  [3] large  [4] special
	numLayers = 5
)

// ---------------------------------------------------------------------------
// Tape
// ---------------------------------------------------------------------------

// Tape is one scrolling layer of the background. It owns its current images
// (Frames), the incoming images for the next swap (nextFrames), its scroll
// speed, and an optional Transition that controls drawing.
//
// All tapes in v6 share the same Speed and use SeamlessRollTransition.
// The swap (Frames ← nextFrames) is handled centrally by Background.Update().
type Tape struct {
	Frames     []*ebiten.Image // current images (one per animation frame)
	nextFrames []*ebiten.Image // incoming images; nil until async gen is done
	Speed      float64         // px/tick; set to scrollSpeed for all v6 tapes
	Transition Transition      // nil falls back to plain looping draw

	scrollX  float64
	lapCount int
	stripW   int // image width (StripWidth)
	stripH   int // image height (ScreenHeight)
}

func (t *Tape) update() {
	if t.Speed <= 0 {
		return
	}
	t.scrollX += t.Speed
	if t.scrollX >= float64(t.stripW) {
		t.scrollX -= float64(t.stripW)
		t.lapCount++
	}
}

func (t *Tape) draw(screen *ebiten.Image, frameIdx int) {
	if t.Transition != nil && !t.Transition.IsDone() {
		t.Transition.Draw(screen, t, frameIdx)
		return
	}
	// Plain looping draw (fallback for tapes without a transition).
	fi := frameIdx % len(t.Frames)
	offsetX := -t.scrollX
	w := float64(t.stripW)
	for _, dx := range []float64{offsetX, offsetX + w} {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(dx, 0)
		op.Filter = ebiten.FilterNearest
		screen.DrawImage(t.Frames[fi], op)
	}
}

// ---------------------------------------------------------------------------
// Background
// ---------------------------------------------------------------------------

// Background manages the five Tapes and the async galaxy generator.
// The parent Game should call Update() and Draw() every tick/frame.
type Background struct {
	mu    sync.Mutex
	tapes []*Tape

	// rawBg0 holds the raw image.Image of the background layer that will swap
	// into tape 0.Frames at the next swap. startNextGeneration reads it to
	// compose it with the newly generated background before uploading to GPU.
	//
	// Lifecycle:
	//   New()                 → rawBg0 = raw layer-0 of galaxy B
	//   After first swap      → tape 0.Frames = ebiten(raw B); rawBg0 = raw B
	//   startNextGeneration() → composes raw B + raw C → replaces tape 0.Frames
	//                           rawBg0 = raw C  (ready for the next cycle)
	rawBg0 image.Image

	genBusy     atomic.Bool
	seedCounter int64

	stripW int
	stripH int
}

// StripH returns the logical render height for window sizing.
func (b *Background) StripH() int { return b.stripH }

// ---------------------------------------------------------------------------
// Update / Draw
// ---------------------------------------------------------------------------

// Update advances every tape by one tick and, when all tapes complete a full
// scroll lap simultaneously, swaps current ← next and fires async generation
// of the following galaxy.
//
// Because all tapes share the same Speed they always wrap on the same tick,
// so monitoring tape[0].lapCount is sufficient.
func (b *Background) Update() {
	b.mu.Lock()

	if len(b.tapes) == 0 {
		b.mu.Unlock()
		return
	}

	prevLap := b.tapes[0].lapCount
	for _, tape := range b.tapes {
		tape.update()
	}

	if b.tapes[0].lapCount > prevLap {
		// All tapes just completed a full strip — perform the swap.
		for _, tape := range b.tapes {
			if tape.nextFrames != nil {
				tape.Frames = tape.nextFrames
				tape.nextFrames = nil
			}
		}
		b.mu.Unlock()
		// Generate the galaxy that will follow the one we just swapped in.
		b.startNextGeneration()
		return
	}

	b.mu.Unlock()
}

// Draw renders every tape onto screen in layer order (back to front).
// Call once per frame after Update.
func (b *Background) Draw(screen *ebiten.Image) {
	b.mu.Lock()
	defer b.mu.Unlock()

	for _, tape := range b.tapes {
		tape.draw(screen, 0) // frameIdx = 0: single-frame images in v6
	}
}

// ---------------------------------------------------------------------------
// Async generation
// ---------------------------------------------------------------------------

// startNextGeneration launches a goroutine that generates the next galaxy,
// composes tape 0's current image with the new background's right edge
// (smoothing the eventual hard cut), and populates nextFrames on all tapes.
//
// Safe to call concurrently; a second call while generation is in progress
// is silently ignored via the genBusy atomic flag.
func (b *Background) startNextGeneration() {
	if !b.genBusy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		seed := atomic.AddInt64(&b.seedCounter, 1)
		log.Printf("[Background] Generating next galaxy (seed %d)...", seed)

		layers, rawNewBg0, err := generateLayers(seed, b.stripW, b.stripH)
		if err != nil {
			log.Printf("[Background] Generation failed: %v", err)
			b.genBusy.Store(false)
			return
		}

		// Read the current raw background while holding the lock, then release
		// immediately so the CPU-intensive composition happens outside the lock.
		b.mu.Lock()
		rawCurrentBg := b.rawBg0
		b.mu.Unlock()

		// Compose the current background with the right edge of the new one.
		// This is a pure CPU image operation — no lock needed.
		composedCurrentBg := blendBgSeam(rawCurrentBg, rawNewBg0)

		b.mu.Lock()

		// Hot-replace tape 0's current image with the composed version and set
		// the new background as tape 0's next.
		// Timing: this happens within ~2 s of the swap, but the blend zone
		// (last 150 columns) won't be on-screen for another ~23 s, so the
		// user never sees the brief window where tape 0 lacked the blend seam.
		if len(b.tapes) > 0 {
			b.tapes[0].Frames = []*ebiten.Image{ebiten.NewImageFromImage(composedCurrentBg)}
			b.tapes[0].nextFrames = []*ebiten.Image{ebiten.NewImageFromImage(rawNewBg0)}
		}

		// Update tapes 1-4 with the new next frames as usual.
		for li := 1; li < numLayers && li < len(b.tapes); li++ {
			if li < len(layers) && layers[li] != nil {
				b.tapes[li].nextFrames = layers[li]
			}
		}

		// Store the new raw background so the cycle continues correctly:
		// rawNewBg0 will swap into tape 0.Frames at the next swap, and the
		// following startNextGeneration will compose it with the one after.
		b.rawBg0 = rawNewBg0

		b.mu.Unlock()

		b.genBusy.Store(false)
		log.Printf("[Background] Next galaxy ready (seed %d).", seed)
	}()
}
