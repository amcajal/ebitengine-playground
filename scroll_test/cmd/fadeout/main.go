package main

import (
	"bytes"
	"fmt"
	"image"
	_ "image/png"
	"log"
	"math"

	"scroll_playground/assets"
	"scroll_playground/compose"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	screenWidth = 640
	scrollSpeed = 2
	windowScale = 2
)

type playState int

const (
	stateNormalI1 playState = iota
	stateTransition
	stateNormalI3
)

var (
	i1Image      *ebiten.Image
	i2Image      *ebiten.Image
	i3Image      *ebiten.Image
	stripWidth   int
	screenHeight int
)

func init() {
	sicilia := decodeImage(assets.SiciliaPNG)
	parma := decodeImage(assets.ParmaPNG)
	mask := decodeImage(assets.GradientFadeOutMaskPNG)

	b := sicilia.Bounds()
	stripWidth = b.Dx()
	screenHeight = b.Dy()

	if parma.Bounds().Dx() != stripWidth || parma.Bounds().Dy() != screenHeight {
		log.Fatalf("parma size mismatch: got %v", parma.Bounds())
	}
	if mask.Bounds().Dx() != stripWidth || mask.Bounds().Dy() != screenHeight {
		log.Fatalf("mask size mismatch: got %v", mask.Bounds())
	}

	i1Image = ebiten.NewImageFromImage(sicilia)
	i3Image = ebiten.NewImageFromImage(parma)
	i2Image = ebiten.NewImageFromImage(compose.FadeOverlay(parma, sicilia, mask))
}

func decodeImage(data []byte) image.Image {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		log.Fatal(err)
	}
	return img
}

type Game struct {
	scrollX float64
	state   playState
}

func (g *Game) Update() error {
	if g.state == stateNormalI1 && inpututil.IsKeyJustPressed(ebiten.KeyT) {
		g.state = stateTransition
	}

	g.scrollX += scrollSpeed
	w := float64(stripWidth)

	switch g.state {
	case stateNormalI1:
		if g.scrollX >= w {
			g.scrollX -= w
		}
	case stateTransition:
		if g.scrollX >= 2*w {
			g.scrollX -= 2 * w
			g.state = stateNormalI3
		}
	case stateNormalI3:
		if g.scrollX >= w {
			g.scrollX -= w
		}
	}

	return nil
}

// blitColumns draws img columns [srcX, srcX+width) at screen x dstX.
func blitColumns(screen, img *ebiten.Image, srcX, dstX, width int) {
	if width <= 0 {
		return
	}
	sub := img.SubImage(image.Rect(srcX, 0, srcX+width, screenHeight)).(*ebiten.Image)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(dstX), 0)
	op.Filter = ebiten.FilterNearest
	screen.DrawImage(sub, op)
}

// drawTapeRange draws tape segment [tapeStart, tapeEnd) against strip [stripLo, stripHi).
func drawTapeRange(screen *ebiten.Image, img *ebiten.Image, stripLo, stripHi int, tapeStart, tapeEnd float64) {
	segLo := math.Max(tapeStart, float64(stripLo))
	segHi := math.Min(tapeEnd, float64(stripHi))
	if segLo >= segHi {
		return
	}
	screenX := int(segLo - tapeStart)
	srcX := int(segLo - float64(stripLo))
	width := int(segHi - segLo)
	blitColumns(screen, img, srcX, screenX, width)
}

func drawTransitionTape(screen *ebiten.Image, tapeScroll float64) {
	w := stripWidth
	tapeEnd := tapeScroll + float64(screenWidth)
	drawTapeRange(screen, i1Image, 0, w, tapeScroll, tapeEnd)
	drawTapeRange(screen, i2Image, w, 2*w, tapeScroll, tapeEnd)
	drawTapeRange(screen, i3Image, 2*w, 3*w, tapeScroll, tapeEnd)
}

func drawLoopingStrip(screen *ebiten.Image, img *ebiten.Image, scrollX float64) {
	offsetX := -scrollX
	w := float64(stripWidth)

	drawAt := func(x float64) {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(x, 0)
		op.Filter = ebiten.FilterNearest
		screen.DrawImage(img, op)
	}
	drawAt(offsetX)
	drawAt(offsetX + w)
}

func (g *Game) Draw(screen *ebiten.Image) {
	switch g.state {
	case stateNormalI1:
		drawLoopingStrip(screen, i1Image, g.scrollX)
	case stateTransition:
		drawTransitionTape(screen, g.scrollX)
	case stateNormalI3:
		drawLoopingStrip(screen, i3Image, g.scrollX)
	}

	switch g.state {
	case stateNormalI1:
		ebitenutil.DebugPrint(screen, "normalLoop I1 — Press T")
	case stateTransition:
		w := float64(stripWidth)
		ebitenutil.DebugPrint(screen, fmt.Sprintf("Transition tape %.0f / %.0f", g.scrollX, 2*w))
	case stateNormalI3:
		ebitenutil.DebugPrint(screen, fmt.Sprintf("normalLoop I3 — TPS: %0.2f", ebiten.ActualTPS()))
	}
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return screenWidth, screenHeight
}

func main() {
	ebiten.SetWindowSize(screenWidth*windowScale, screenHeight*windowScale)
	ebiten.SetWindowTitle("Fadeout tape scroll (I1 → I2 → I3)")
	if err := ebiten.RunGame(&Game{}); err != nil {
		log.Fatal(err)
	}
}
