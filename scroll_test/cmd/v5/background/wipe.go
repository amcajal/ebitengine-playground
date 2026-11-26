package background

// wipe.go — WipeTransition
//
// A wipe is a SPATIAL transition: three images are laid end-to-end on a
// virtual tape and the viewport scrolls through them in one continuous pass:
//
//	[ i1: outgoing image ] [ i2: pre-composited blend ] [ i3: incoming image ]
//
// i2 is built at construction time by compose.FadeOverlay + a gradient
// luminance mask (assets.GradientFadeOutMaskPNG). The left edge of i2 matches
// i1 exactly; the right edge matches i3 exactly; the centre is a spatial
// gradient blend zone.
//
// Visual effect: as the viewport scrolls right, the left side of the screen
// starts showing the new galaxy while the right side still shows the old one,
// with a smooth dissolve band between them moving in sync with the scroll.
// The transition is entirely driven by scroll position, not by time.
//
// Based on cmd/fadeout.

import (
	"github.com/hajimehoshi/ebiten/v2"
)

// WipeTransition implements the Transition interface as a spatial 3-segment
// tape wipe. See the file header for a full description.
//
// compositeFrames must be pre-built by the builder (builder.go) using
// compose.FadeOverlay + the gradient mask asset. Do not construct this type
// directly — always go through background.New().
type WipeTransition struct {
	LapsBeforeStart int // scroll laps to wait before starting

	// compositeFrames holds the pre-composited i2 blend images, one per
	// animation frame. Populated by the builder; unexported intentionally.
	compositeFrames []*ebiten.Image

	// internal runtime state
	tapeX float64
	phase transitionPhase
}

func (tr *WipeTransition) LapsNeeded() int { return tr.LapsBeforeStart }
func (tr *WipeTransition) IsDone() bool    { return tr.phase == phaseDone }

func (tr *WipeTransition) Reset() {
	tr.tapeX = 0
	tr.phase = phaseIdle
}

func (tr *WipeTransition) Update(t *Tape) {
	switch tr.phase {
	case phaseIdle:
		if t.lapCount >= tr.LapsBeforeStart && t.nextFrames != nil {
			tr.phase = phaseRunning
			tr.tapeX = 0
		}

	case phaseRunning:
		tr.tapeX += t.Speed
		// Virtual tape: i1 at [0,w), i2 at [w,2w), i3 at [2w,3w).
		// Transition ends when the viewport has scrolled fully past i3.
		if tr.tapeX >= 2*float64(t.stripW) {
			// Swap: back becomes the new front.
			t.Frames = t.nextFrames
			t.nextFrames = nil
			t.lapCount = 0
			tr.phase = phaseDone
		}
	}
}

func (tr *WipeTransition) Draw(screen *ebiten.Image, t *Tape, frameIdx int) {
	fi := frameIdx % len(t.Frames)

	if tr.phase != phaseRunning {
		// Idle: draw current frames normally.
		drawLoopingLayer(screen, t.Frames[fi], t.scrollX, t.stripW)
		return
	}

	// Running: render the 3-segment tape through the viewport window
	// [tapeX, tapeX+screenWidth).
	front := t.Frames[fi]
	comp := tr.compositeFrames[fi%len(tr.compositeFrames)]
	back := t.nextFrames[frameIdx%len(t.nextFrames)]
	w := float64(t.stripW)
	sw := float64(screenWidth)

	tapeStart := tr.tapeX
	tapeEnd := tr.tapeX + sw

	drawTapeRange(screen, front, 0, w, t.stripH, tapeStart, tapeEnd)
	drawTapeRange(screen, comp, w, 2*w, t.stripH, tapeStart, tapeEnd)
	drawTapeRange(screen, back, 2*w, 3*w, t.stripH, tapeStart, tapeEnd)
}
