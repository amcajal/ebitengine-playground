package background

// blendbg.go — background layer blend seam composition.
//
// Problem: when the SeamlessRollTransition hard-cuts from one background layer
// to the next, the colour difference can be jarring (e.g. cosmic-latte → black).
// Layers 1-4 (sprite layers) are sparse enough that this is unnoticeable, but
// layer 0 (the dense starfield background) needs a smooth hand-off.
//
// Solution: before uploading layer 0 to the GPU, pre-composite a blend seam
// into the rightmost blendSeamWidth columns of the image:
//
//   columns 0 .. StripWidth-blendSeamWidth-1  : pure image A (unchanged)
//   column  StripWidth-blendSeamWidth          : image B at alpha ≈ 0  (barely visible)
//   column  StripWidth-1                       : image B at alpha 255  (fully image B)
//
// By the time the scroll viewport reaches that right edge the user is already
// seeing image B's colours, so the hard cut that follows is imperceptible.
//
// The gradient is linear (α = x/(width-1) × 255). If this ever looks too
// abrupt, replace buildLinearGradientMask with a smoothstep variant.

import (
	"image"
	"image/color"
	"image/draw"
)

// blendSeamWidth is the number of columns on the right edge of every
// background layer image that are blended with the next background image.
// 150 px = 10 % of StripWidth (1500 px).
const blendSeamWidth = 150

// blendBgSeam returns a new NRGBA image of the same dimensions as bgA where
// the rightmost blendSeamWidth columns linearly cross-fade from bgA to bgB.
//
//   bgA — the current (outgoing) background layer, full StripWidth wide.
//   bgB — the next    (incoming) background layer, full StripWidth wide.
//
// The returned image is bgA with the right edge composed over the matching
// right edge of bgB via a left-transparent → right-opaque alpha mask.
func blendBgSeam(bgA, bgB image.Image) *image.NRGBA {
	bounds := bgA.Bounds()

	// Start with a full copy of bgA.
	dst := image.NewNRGBA(bounds)
	draw.Draw(dst, bounds, bgA, bounds.Min, draw.Src)

	// Build the linear gradient mask (blendSeamWidth × height).
	mask := buildLinearGradientMask(blendSeamWidth, bounds.Dy())

	// Overlay the rightmost blendSeamWidth columns of bgB onto dst.
	//
	// draw.DrawMask arguments:
	//   dst  — destination (the full composed image)
	//   r    — the seam rectangle in dst (rightmost blendSeamWidth columns)
	//   src  — bgB (we read from its rightmost blendSeamWidth columns)
	//   sp   — source start point: the first column of bgB we want to read
	//   mask — gradient mask (0 → 255 left to right)
	//   mp   — mask start point: (0,0) so the whole mask is used
	//   op   — Over: dst = src×alpha + dst×(1−alpha)
	bgBBounds := bgB.Bounds()
	srcStartX := bgBBounds.Max.X - blendSeamWidth
	dstSeamRect := image.Rect(
		bounds.Max.X-blendSeamWidth, bounds.Min.Y,
		bounds.Max.X, bounds.Max.Y,
	)

	draw.DrawMask(
		dst,
		dstSeamRect,
		bgB, image.Point{srcStartX, bgBBounds.Min.Y},
		mask, image.Point{0, 0},
		draw.Over,
	)

	return dst
}

// buildLinearGradientMask returns an Alpha image of size width × height where
// each column x carries alpha = round(x × 255 / (width−1)).
//
//   column 0        → alpha   0  (fully transparent — bgA shows through)
//   column width−1  → alpha 255  (fully opaque    — bgB completely replaces bgA)
func buildLinearGradientMask(width, height int) *image.Alpha {
	mask := image.NewAlpha(image.Rect(0, 0, width, height))
	for x := 0; x < width; x++ {
		var a uint8
		if width > 1 {
			a = uint8(x * 255 / (width - 1))
		} else {
			a = 255
		}
		col := color.Alpha{A: a}
		for y := 0; y < height; y++ {
			mask.SetAlpha(x, y, col)
		}
	}
	return mask
}
