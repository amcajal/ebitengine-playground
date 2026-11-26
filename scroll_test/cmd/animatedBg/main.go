package main

import (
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
	scrollSpeed  = 2.0

	// ticksPerFrame controls how many game ticks elapse before advancing to
	// the next animation frame. At 60 TPS, 8 ticks ≈ 133 ms/frame, which
	// closely matches the 175 ms/frame cadence of the WebP animation.
	ticksPerFrame = 8
)

// Game holds the animation frames and the two independent counters:
// one for horizontal scrolling, one for frame cycling.
type Game struct {
	frames    []*ebiten.Image
	numFrames int
	stripW    int
	stripH    int

	scrollX   float64 // horizontal scroll offset, wraps at stripW
	frameIdx  int     // current animation frame index
	frameTick int     // tick counter within the current frame
}

func newGame() (*Game, error) {
	seed := rand.New(rand.NewSource(time.Now().UnixNano())).Int63()
	log.Printf("Generating animated galaxy frames (seed %d)...", seed)

	cfg := galaxy.RenderConfig{
		Seed:     seed,
		Width:    screenWidth,
		Height:   screenHeight,
		Animated: true, // generates the full opacity-cycle frame sequence
	}

	if err := galaxy.ApplyConfig(cfg); err != nil {
		return nil, err
	}

	data := galaxy.RenderFrames(cfg)

	if len(data.Frames) == 0 {
		log.Fatal("RenderFrames returned no frames")
	}

	frames := make([]*ebiten.Image, len(data.Frames))
	for i, f := range data.Frames {
		frames[i] = ebiten.NewImageFromImage(f)
	}

	log.Printf("Ready: %d animation frames, %dx%d px", len(frames), screenWidth, screenHeight)
	return &Game{
		frames:    frames,
		numFrames: len(frames),
		stripW:    screenWidth,
		stripH:    screenHeight,
	}, nil
}

func (g *Game) Update() error {
	// Advance horizontal scroll, wrap when a full strip width has passed.
	g.scrollX += scrollSpeed
	if g.scrollX >= float64(g.stripW) {
		g.scrollX -= float64(g.stripW)
	}

	// Advance animation frame every ticksPerFrame ticks.
	g.frameTick++
	if g.frameTick >= ticksPerFrame {
		g.frameTick = 0
		g.frameIdx = (g.frameIdx + 1) % g.numFrames
	}

	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	img := g.frames[g.frameIdx]
	offsetX := -g.scrollX
	w := float64(g.stripW)

	// Draw the current frame twice side-by-side for seamless looping.
	for _, dx := range []float64{offsetX, offsetX + w} {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(dx, 0)
		op.Filter = ebiten.FilterNearest
		screen.DrawImage(img, op)
	}

	ebitenutil.DebugPrint(screen, "Animated Bg — scrolling + blinking stars")
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return g.stripW, g.stripH
}

func main() {
	game, err := newGame()
	if err != nil {
		log.Fatal(err)
	}

	ebiten.SetWindowSize(game.stripW*windowScale, game.stripH*windowScale)
	ebiten.SetWindowTitle("Animated Background — 8-Bit Hubble")

	if err := ebiten.RunGame(game); err != nil {
		log.Fatal(err)
	}
}
