package main

import (
	"image"
	"log"
	"math/rand"
	"time"

	"github.com/amcajal/8_bit_hubble_golang/v2/galaxy"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
)

const (
	screenWidth  = 640
	screenHeight = 360
	windowScale  = 2

	// baseSpeed is the scroll speed increment per layer.
	// Layer 0 is static, layer i scrolls at i * baseSpeed px/tick.
	baseSpeed = 1.5
)

// numLayers is the number of compositing layers returned by 8-Bit Hubble:
//   [0] background
//   [1] small sprites
//   [2] medium sprites
//   [3] large sprites
//   [4] special sprites
const numLayers = 5

// Game holds the per-layer ebiten images and their individual scroll offsets.
type Game struct {
	layers  [numLayers]*ebiten.Image
	scrollX [numLayers]float64
	stripW  int
	stripH  int
}

func newGame() (*Game, error) {
	seed := rand.New(rand.NewSource(time.Now().UnixNano())).Int63()
	log.Printf("Generating galaxy layers (seed %d)...", seed)

	cfg := galaxy.RenderConfig{
		Seed:         seed,
		Width:        screenWidth,
		Height:       screenHeight,
		RetainLayers: true,
	}

	if err := galaxy.ApplyConfig(cfg); err != nil {
		return nil, err
	}

	data := galaxy.RenderFrames(cfg)

	if len(data.Layers) == 0 || len(data.Layers[0]) < numLayers {
		log.Fatalf("expected %d layers, got %d", numLayers, len(data.Layers[0]))
	}

	g := &Game{
		stripW: screenWidth,
		stripH: screenHeight,
	}

	for i := 0; i < numLayers; i++ {
		g.layers[i] = ebiten.NewImageFromImage(data.Layers[0][i])
	}

	log.Printf("Galaxy layers ready. Layer 0 is static; layers 1-%d scroll at increasing speeds.", numLayers-1)
	return g, nil
}

func (g *Game) Update() error {
	w := float64(g.stripW)
	for i := 1; i < numLayers; i++ { // layer 0 never scrolls
		g.scrollX[i] += float64(i) * baseSpeed
		if g.scrollX[i] >= w {
			g.scrollX[i] -= w
		}
	}
	return nil
}

// drawLoopingLayer tiles the layer horizontally so the scroll wraps seamlessly.
func drawLoopingLayer(screen, layer *ebiten.Image, scrollX float64, stripW int) {
	offsetX := -scrollX
	w := float64(stripW)
	for _, dx := range []float64{offsetX, offsetX + w} {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(dx, 0)
		op.Filter = ebiten.FilterNearest
		screen.DrawImage(layer, op)
	}
}

func (g *Game) Draw(screen *ebiten.Image) {
	for i := 0; i < numLayers; i++ {
		drawLoopingLayer(screen, g.layers[i], g.scrollX[i], g.stripW)
	}

	ebitenutil.DebugPrint(screen, buildDebugText(g))
}

func buildDebugText(g *Game) string {
	msg := "Scroll Parallax\n"
	msg += "Layer 0: static (background)\n"
	for i := 1; i < numLayers; i++ {
		msg += "Layer " + itoa(i) + ": speed " + ftoa(float64(i)*baseSpeed) + " px/tick\n"
	}
	return msg
}

// itoa / ftoa are tiny helpers to avoid importing fmt just for debug text.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	buf := [10]byte{}
	pos := len(buf)
	for n > 0 {
		pos--
		buf[pos] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[pos:])
}

func ftoa(f float64) string {
	// Render one decimal place (good enough for a debug label).
	whole := int(f)
	frac := int((f-float64(whole))*10 + 0.5)
	if frac == 10 {
		whole++
		frac = 0
	}
	return itoa(whole) + "." + itoa(frac)
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return g.stripW, g.stripH
}

func main() {
	// Make sure the background image bounds match what we request.
	_ = image.Point{} // keep "image" import used by ebiten internals

	game, err := newGame()
	if err != nil {
		log.Fatal(err)
	}

	ebiten.SetWindowSize(game.stripW*windowScale, game.stripH*windowScale)
	ebiten.SetWindowTitle("Scroll Parallax — 8-Bit Hubble layers")

	if err := ebiten.RunGame(game); err != nil {
		log.Fatal(err)
	}
}
