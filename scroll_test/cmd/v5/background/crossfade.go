package background

// crossfade.go — CrossFadeTransition
//
// A crossfade is a TEMPORAL transition: both the outgoing and incoming images
// occupy the same screen position and scroll at the same speed throughout.
// The outgoing (front) image is drawn on top with its alpha decreasing from
// 1.0 to 0.0 each tick, while the incoming (back) image is always drawn fully
// opaque underneath. As the front becomes invisible the back is revealed and
// the transition completes.
//
// Visual effect: the galaxy "dissolves" smoothly into the next one in-place —
// no spatial movement, no seam. The switch happens purely over time.
//
// Based on cmd/frontback.

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/colorm"
)

// CrossFadeTransition implements the Transition interface as a temporal alpha
// fade. See the file header for a full description.
//
// Usage:
//
//	tape.Transition = &CrossFadeTransition{LapsBeforeStart: 3, FadeSpeed: 0.005}
type CrossFadeTransition struct {
	LapsBeforeStart int     // scroll laps to wait before starting
	FadeSpeed       float64 // alpha decrement per tick (0.005 ≈ 200 ticks ≈ 3.3 s at 60 TPS)

	// internal runtime state
	alpha float64
	phase transitionPhase
}

func (tr *CrossFadeTransition) LapsNeeded() int { return tr.LapsBeforeStart }
func (tr *CrossFadeTransition) IsDone() bool    { return tr.phase == phaseDone }

func (tr *CrossFadeTransition) Reset() {
	tr.alpha = 0
	tr.phase = phaseIdle
}

func (tr *CrossFadeTransition) Update(t *Tape) {
	switch tr.phase {
	case phaseIdle:
		if t.lapCount >= tr.LapsBeforeStart && t.nextFrames != nil {
			tr.phase = phaseRunning
			tr.alpha = 1.0
		}

	case phaseRunning:
		tr.alpha -= tr.FadeSpeed
		if tr.alpha <= 0 {
			tr.alpha = 0
			// Swap: back becomes the new front.
			t.Frames = t.nextFrames
			t.nextFrames = nil
			t.lapCount = 0
			tr.phase = phaseDone
		}
	}
}

func (tr *CrossFadeTransition) Draw(screen *ebiten.Image, t *Tape, frameIdx int) {
	fi := frameIdx % len(t.Frames)

	// Always draw the back image fully opaque first.
	if t.nextFrames != nil {
		bfi := frameIdx % len(t.nextFrames)
		drawLoopingLayer(screen, t.nextFrames[bfi], t.scrollX, t.stripW)
	}

	if tr.phase != phaseRunning {
		// Idle: front is fully opaque on top.
		drawLoopingLayer(screen, t.Frames[fi], t.scrollX, t.stripW)
		return
	}

	// Running: front fades out on top of back.
	var cm colorm.ColorM
	cm.Scale(1, 1, 1, tr.alpha)
	offsetX := -t.scrollX
	w := float64(t.stripW)
	for _, dx := range []float64{offsetX, offsetX + w} {
		op := &colorm.DrawImageOptions{}
		op.GeoM.Translate(dx, 0)
		colorm.DrawImage(screen, t.Frames[fi], cm, op)
	}
}

// ---------------------------------------------------------------------------
// Shared low-level draw helpers (used by all transition types and Tape itself)
// ---------------------------------------------------------------------------

// drawLoopingLayer tiles img horizontally so the scroll wraps seamlessly.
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
// within [tapeStart, tapeEnd). stripLo/stripHi place img on the virtual tape.
func drawTapeRange(screen, img *ebiten.Image, stripLo, stripHi float64, stripH int, tapeStart, tapeEnd float64) {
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
	sub := img.SubImage(image.Rect(srcX, 0, srcX+width, stripH)).(*ebiten.Image)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(screenX), 0)
	op.Filter = ebiten.FilterNearest
	screen.DrawImage(sub, op)
}
