package background

// seamlessroll.go — SeamlessRollTransition
//
// A seamless roll is a POSITIONAL transition: the incoming image immediately
// follows the outgoing image on the virtual scroll tape with no blend, no
// fade, and no composite segment between them.
//
// Virtual tape layout (two segments, each StripWidth pixels wide):
//
//	[ current image: 0 .. StripWidth ) [ next image: StripWidth .. 2·StripWidth )
//
// The viewport (ScreenWidth pixels) moves right as scrollX increases:
//
//	scrollX = 0            → current fully visible, next off-screen right
//	scrollX = StripWidth-ScreenWidth → last ScreenWidth columns of current visible
//	scrollX = StripWidth-1 → last column of current on screen, first of next peeking in
//	scrollX = 0 (after wrap) → next fully visible, became new current
//
// Visual effect: indistinguishable from scrolling a single infinitely long
// image. The user cannot see any boundary between successive galaxies — the
// goal is to validate that the tape system is transparent.
//
// The swap (current ← next) and async generation of the following image are
// handled centrally by Background.Update(), not by this struct. This keeps
// the transition's responsibility to Draw only.

import "github.com/hajimehoshi/ebiten/v2"

// SeamlessRollTransition implements Transition as a perpetual two-segment roll.
// See the file header for a full description.
//
// Constructed by the builder; do not build directly.
type SeamlessRollTransition struct{}

// IsDone always returns false — the seamless roll never ends; it is the
// normal operating mode of every tape in v6.
func (tr *SeamlessRollTransition) IsDone() bool { return false }

// Draw renders the two-segment tape onto screen:
//   - current image at x = -scrollX
//   - next    image at x = -scrollX + StripWidth
//
// If nextFrames is nil (brief window right after a swap while a new galaxy is
// being generated), the current image is used as a stand-in for the second
// blit. This is effectively a short loop of the same image and is barely
// perceptible at normal scroll speeds.
func (tr *SeamlessRollTransition) Draw(screen *ebiten.Image, t *Tape, frameIdx int) {
	fi := frameIdx % len(t.Frames)
	cur := t.Frames[fi]

	// Second blit: use the incoming image if ready, otherwise repeat current.
	nxt := cur
	if t.nextFrames != nil {
		nxt = t.nextFrames[fi%len(t.nextFrames)]
	}

	// Current image slides leftward as scrollX increases.
	opCur := &ebiten.DrawImageOptions{}
	opCur.GeoM.Translate(-t.scrollX, 0)
	opCur.Filter = ebiten.FilterNearest
	screen.DrawImage(cur, opCur)

	// Next image is always exactly one strip width to the right of current.
	opNxt := &ebiten.DrawImageOptions{}
	opNxt.GeoM.Translate(-t.scrollX+float64(t.stripW), 0)
	opNxt.Filter = ebiten.FilterNearest
	screen.DrawImage(nxt, opNxt)
}
