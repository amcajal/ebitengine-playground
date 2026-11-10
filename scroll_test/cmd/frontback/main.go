package main

import (
	"bytes"
	"fmt"
	"image"
	_ "image/png"
	"log"

	"scroll_playground/assets"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/colorm"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	screenWidth = 640
	scrollSpeed = 2 // pixels per frame
	windowScale = 2

	frontAlphaMax = 255
)

var (
	frontImage   *ebiten.Image
	backImage    *ebiten.Image
	bgWidth      int
	screenHeight int
)

func init() {
	frontImage = decodePNG(assets.FrontPNG)
	backImage = decodePNG(assets.BackPNG)

	b := frontImage.Bounds()
	bgWidth = b.Dx()
	screenHeight = b.Dy()

	backB := backImage.Bounds()
	if backB.Dx() != bgWidth || backB.Dy() != screenHeight {
		log.Fatalf("front and back size mismatch: front %dx%d, back %dx%d",
			bgWidth, screenHeight, backB.Dx(), backB.Dy())
	}
}

func decodePNG(data []byte) *ebiten.Image {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		log.Fatal(err)
	}
	return ebiten.NewImageFromImage(img)
}

type Game struct {
	scrollX        float64
	frontAlpha     int
	transitioning  bool
	transitionDone bool
}

func (g *Game) Update() error {
	if !g.transitionDone && inpututil.IsKeyJustPressed(ebiten.KeyT) && !g.transitioning {
		g.transitioning = true
	}

	g.scrollX += scrollSpeed
	if g.scrollX >= float64(bgWidth) {
		g.scrollX -= float64(bgWidth)
	}

	if g.transitioning {
		g.frontAlpha--
		if g.frontAlpha <= 0 {
			g.frontAlpha = 0
			g.transitioning = false
			g.transitionDone = true
		}
	}

	return nil
}

func drawScrollingLayer(screen *ebiten.Image, img *ebiten.Image, scrollX float64, fade *colorm.ColorM) {
	offsetX := -scrollX
	w := float64(bgWidth)

	drawAt := func(x float64) {
		if fade == nil {
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(x, 0)
			screen.DrawImage(img, op)
			return
		}
		op := &colorm.DrawImageOptions{}
		op.GeoM.Translate(x, 0)
		colorm.DrawImage(screen, img, *fade, op)
	}
	drawAt(offsetX)
	drawAt(offsetX + w)
}

func (g *Game) Draw(screen *ebiten.Image) {
	drawScrollingLayer(screen, backImage, g.scrollX, nil)

	if !g.transitionDone {
		var fade colorm.ColorM
		fade.Scale(1, 1, 1, float64(g.frontAlpha)/frontAlphaMax)
		drawScrollingLayer(screen, frontImage, g.scrollX, &fade)
	}

	if !g.transitionDone {
		ebitenutil.DebugPrint(screen, "Press T to transition")
	} else {
		ebitenutil.DebugPrint(screen, fmt.Sprintf("TPS: %0.2f", ebiten.ActualTPS()))
	}
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return screenWidth, screenHeight
}

func main() {
	ebiten.SetWindowSize(screenWidth*windowScale, screenHeight*windowScale)
	ebiten.SetWindowTitle("Horizontal Infinite Scroll")
	game := &Game{frontAlpha: frontAlphaMax}
	if err := ebiten.RunGame(game); err != nil {
		log.Fatal(err)
	}
}
