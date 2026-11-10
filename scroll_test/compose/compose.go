package compose

import (
	"image"
	"image/color"
	"image/draw"
)

const (
	maskOpaqueThreshold = 254 // copy sicilia exactly (matches I1)
	maskClearThreshold  = 24  // copy parma exactly (matches I3); widens pure-parma tail
)

// ApplyLuminanceMask multiplies src alpha by the mask grayscale (white = opaque, black = transparent).
func ApplyLuminanceMask(src, maskImg image.Image) *image.NRGBA {
	b := src.Bounds()
	alphaMask := image.NewAlpha(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			gray := color.GrayModel.Convert(maskImg.At(x, y)).(color.Gray)
			alphaMask.SetAlpha(x, y, color.Alpha{A: gray.Y})
		}
	}

	dst := image.NewNRGBA(b)
	draw.DrawMask(dst, b, src, b.Min, alphaMask, b.Min, draw.Over)
	return dst
}

// ForegroundOverBackground draws foreground over background (both full bounds).
func ForegroundOverBackground(background image.Image, foreground *image.NRGBA) *image.NRGBA {
	b := background.Bounds()
	dst := image.NewNRGBA(b)
	draw.Draw(dst, b, background, b.Min, draw.Src)
	draw.Draw(dst, b, foreground, b.Min, draw.Over)
	return dst
}

// FadeOverlay builds parma + masked sicilia using the gradient mask (static composite).
func FadeOverlay(background, foreground, maskImg image.Image) *image.NRGBA {
	masked := ApplyLuminanceMask(foreground, maskImg)
	return ForegroundOverBackground(background, masked)
}

// FadeScrollStrip builds I2: exact sicilia on opaque mask, exact parma on clear mask, blend between.
func FadeScrollStrip(parma, sicilia, maskImg image.Image) *image.NRGBA {
	strip := FadeOverlay(parma, sicilia, maskImg)
	b := strip.Bounds()
	for x := b.Min.X; x < b.Max.X; x++ {
		minG, maxG := columnMaskRange(maskImg, x, b.Min.Y, b.Max.Y)
		if minG >= maskOpaqueThreshold {
			copyColumn(strip, sicilia, x, b.Min.Y, b.Max.Y)
		} else if maxG <= maskClearThreshold {
			copyColumn(strip, parma, x, b.Min.Y, b.Max.Y)
		}
	}
	return strip
}

// ParmaOnlyScrollStart is the smallest scrollX where the viewport shows only parma-matched columns.
func ParmaOnlyScrollStart(maskImg image.Image, viewportWidth int) int {
	b := maskImg.Bounds()
	width := b.Dx()
	if viewportWidth > width {
		viewportWidth = width
	}
	maxStart := width - viewportWidth
	if maxStart < 0 {
		return 0
	}
	for start := 0; start <= maxStart; start++ {
		if viewportIsParmaOnly(maskImg, start, start+viewportWidth, b.Min.Y, b.Max.Y) {
			return start
		}
	}
	return maxStart
}

func viewportIsParmaOnly(mask image.Image, x0, x1, y0, y1 int) bool {
	for x := x0; x < x1; x++ {
		minG, maxG := columnMaskRange(mask, x, y0, y1)
		if maxG > maskClearThreshold {
			return false
		}
		_ = minG
	}
	return true
}

func columnMaskRange(mask image.Image, x, y0, y1 int) (minG, maxG uint8) {
	minG = 255
	maxG = 0
	for y := y0; y < y1; y++ {
		g := color.GrayModel.Convert(mask.At(x, y)).(color.Gray).Y
		if g < minG {
			minG = g
		}
		if g > maxG {
			maxG = g
		}
	}
	return minG, maxG
}

func copyColumn(dst *image.NRGBA, src image.Image, x, y0, y1 int) {
	for y := y0; y < y1; y++ {
		dst.Set(x, y, src.At(x, y))
	}
}

// MatchScrollStart returns the smallest scrollX where i2 equals parma for every pixel in the viewport.
func MatchScrollStart(i2, parma image.Image, viewportWidth int) int {
	b := i2.Bounds()
	width := b.Dx()
	if viewportWidth > width {
		viewportWidth = width
	}
	maxStart := width - viewportWidth
	if maxStart < 0 {
		return 0
	}
	for start := 0; start <= maxStart; start++ {
		if viewportMatches(i2, parma, start, start+viewportWidth, b.Min.Y, b.Max.Y) {
			return start
		}
	}
	return maxStart
}

func viewportMatches(a, b image.Image, x0, x1, y0, y1 int) bool {
	for x := x0; x < x1; x++ {
		for y := y0; y < y1; y++ {
			if !colorsEqual(a.At(x, y), b.At(x, y)) {
				return false
			}
		}
	}
	return true
}

func colorsEqual(c1, c2 color.Color) bool {
	r1, g1, b1, a1 := c1.RGBA()
	r2, g2, b2, a2 := c2.RGBA()
	return r1 == r2 && g1 == g2 && b1 == b2 && a1 == a2
}
