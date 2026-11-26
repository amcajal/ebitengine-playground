package background

import "github.com/hajimehoshi/ebiten/v2"

// transition.go — Transition interface for v6.
//
// v6 uses a deliberately simpler interface than v5: there is no lifecycle
// (Idle → Running → Done), no lap threshold, and no Reset, because v6's only
// transition — SeamlessRollTransition — is perpetual: it never finishes and
// does not need to be restarted. The swap logic lives in Background.Update()
// rather than inside the transition itself, keeping the interface minimal.
//
// If a future version needs richer lifecycle management, the interface can be
// extended here without touching Background or Tape.

// Transition is implemented by any type that knows how to draw a tape during
// a switch from its current images to a new set.
//
// Draw is called every frame while the transition is set on a Tape.
// IsDone returning true causes Tape.draw() to fall back to the plain looping
// draw — returning false keeps the transition in control indefinitely.
type Transition interface {
	// Draw renders this tape's current state onto screen.
	// frameIdx is the shared animation frame counter from Background (always 0
	// in v6 since images are single-frame, but kept for forward compatibility).
	Draw(screen *ebiten.Image, t *Tape, frameIdx int)

	// IsDone reports whether the transition has completed.
	// SeamlessRollTransition always returns false (it is perpetual).
	IsDone() bool
}
