package background

import "github.com/hajimehoshi/ebiten/v2"

// transitionPhase tracks where a transition currently is in its lifecycle.
type transitionPhase int

const (
	phaseIdle    transitionPhase = iota // waiting for enough laps to elapse
	phaseRunning                        // actively playing
	phaseDone                           // completed; tape now shows back images
)

// Transition is implemented by any type that knows how to animate a tape
// switching from its current images to a new set. Each concrete type owns
// only the state variables it actually needs — no shared fields.
//
// The Tape calls Update every tick and Draw every frame while the transition
// is non-nil and not yet done. Once IsDone returns true, Tape reverts to
// its normal looping draw.
type Transition interface {
	// Update advances the transition's internal state by one game tick.
	// The *Tape pointer gives read access to scrollX, lapCount, Frames,
	// nextFrames, stripW and stripH.
	Update(t *Tape)

	// Draw renders the transition onto screen for the current tick.
	// frameIdx is the shared animation frame index from Background.
	Draw(screen *ebiten.Image, t *Tape, frameIdx int)

	// IsDone reports whether the transition has fully completed.
	IsDone() bool

	// LapsNeeded returns how many full scroll laps must elapse before this
	// transition starts running. Zero means it starts immediately.
	LapsNeeded() int

	// Reset returns the transition to its initial idle state so it can be
	// reused for the next galaxy cycle without allocating a new struct.
	Reset()
}
