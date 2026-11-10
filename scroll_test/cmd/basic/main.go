package main

import (
	"bytes"
	"fmt"
	"image"
	_ "image/png"
	"log"

	"scroll_playground/assets"
	"scroll_playground/compose"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
)

const (
	screenWidth = 640
	scrollSpeed = 2
	windowScale = 2
)

var (
	stripImage   *ebiten.Image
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

	composite := compose.FadeOverlay(parma, sicilia, mask)
	stripImage = ebiten.NewImageFromImage(composite)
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
}

func (g *Game) Update() error {
	g.scrollX += scrollSpeed
	if g.scrollX >= float64(stripWidth) {
		g.scrollX -= float64(stripWidth)
	}
	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	offsetX := -g.scrollX
	w := float64(stripWidth)

	drawAt := func(x float64) {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(x, 0)
		op.Filter = ebiten.FilterNearest
		screen.DrawImage(stripImage, op)
	}
	drawAt(offsetX)
	drawAt(offsetX + w)

	ebitenutil.DebugPrint(screen, fmt.Sprintf("Composite scroll — TPS: %0.2f", ebiten.ActualTPS()))
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return screenWidth, screenHeight
}

func main() {
	ebiten.SetWindowSize(screenWidth*windowScale, screenHeight*windowScale)
	ebiten.SetWindowTitle("Basic infinite scroll (sicilia→parma composite)")
	if err := ebiten.RunGame(&Game{}); err != nil {
		log.Fatal(err)
	}
}
