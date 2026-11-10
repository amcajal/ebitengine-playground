package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	_ "image/png"
	"log"

	"scroll_playground/assets"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

//go:embed wipe.go
var wipeShaderSrc []byte

const (
	screenWidth = 640
	scrollSpeed = 2 // pixels per frame
	windowScale = 2

	frontAlphaMax = 255
)

var (
	frontImage   *ebiten.Image
	backImage    *ebiten.Image
	wipeShader   *ebiten.Shader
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

	var err error
	wipeShader, err = ebiten.NewShader(wipeShaderSrc)
	if err != nil {
		log.Fatal(err)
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
	scrollX             float64
	transitionProgress  int
	transitioning       bool
	transitionDone      bool
}

func (g *Game) transitionCompleteAt() int {
	// Progress moves the mask left across the viewport; FadeWidth is the soft edge width.
	return screenWidth + frontAlphaMax - 1
}

func (g *Game) Update() error {
	if !g.transitionDone && inpututil.IsKeyJustPressed(ebiten.KeyT) && !g.transitioning {
		g.transitioning = true
		g.transitionProgress = -1
	}

	g.scrollX += scrollSpeed
	if g.scrollX >= float64(bgWidth) {
		g.scrollX -= float64(bgWidth)
	}

	if g.transitioning {
		g.transitionProgress++
		if g.transitionProgress > g.transitionCompleteAt() {
			g.transitioning = false
			g.transitionDone = true
		}
	}

	return nil
}

func drawScrollingLayer(screen *ebiten.Image, img *ebiten.Image, scrollX float64) {
	offsetX := -scrollX
	w := float64(bgWidth)

	drawAt := func(x float64) {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(x, 0)
		screen.DrawImage(img, op)
	}
	drawAt(offsetX)
	drawAt(offsetX + w)
}

func (g *Game) drawScrollingFront(screen *ebiten.Image, scrollX float64) {
	offsetX := -scrollX
	w := float64(bgWidth)

	wipeActive := float32(0)
	if g.transitioning {
		wipeActive = 1
	}
	uniforms := map[string]any{
		"Progress":    float32(g.transitionProgress),
		"ScreenWidth": float32(screenWidth),
		"FadeWidth":   float32(frontAlphaMax),
		"WipeActive":  wipeActive,
	}

	drawAt := func(x float64) {
		op := &ebiten.DrawRectShaderOptions{}
		op.GeoM.Translate(x, 0)
		op.Uniforms = uniforms
		op.Images[0] = frontImage
		screen.DrawRectShader(bgWidth, screenHeight, wipeShader, op)
	}
	drawAt(offsetX)
	drawAt(offsetX + w)
}

func (g *Game) Draw(screen *ebiten.Image) {
	drawScrollingLayer(screen, backImage, g.scrollX)

	if !g.transitionDone {
		g.drawScrollingFront(screen, g.scrollX)
	}

	if !g.transitionDone {
		ebitenutil.DebugPrint(screen, "Press T to transition (right-edge wipe)")
	} else {
		ebitenutil.DebugPrint(screen, fmt.Sprintf("TPS: %0.2f", ebiten.ActualTPS()))
	}
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return screenWidth, screenHeight
}

func main() {
	ebiten.SetWindowSize(screenWidth*windowScale, screenHeight*windowScale)
	ebiten.SetWindowTitle("Horizontal Infinite Scroll (Left-Right Wipe)")
	if err := ebiten.RunGame(&Game{}); err != nil {
		log.Fatal(err)
	}
}
