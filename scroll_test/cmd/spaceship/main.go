package main

import (
	"bytes"
	"image"
	_ "image/png"
	"log"

	"scroll_playground/assets"

	"github.com/hajimehoshi/ebiten/v2"
)

const (
	screenWidth  = 640
	screenHeight = 480
	windowScale  = 2
	moveSpeed    = 4
)

const (
	stateStatic = iota
	stateMovingUp
	stateMovingDown
	stateMovingLeft
	stateMovingRight
)

type spriteSet struct {
	static *ebiten.Image
	up     *ebiten.Image
	down   *ebiten.Image
	left   *ebiten.Image
	right  *ebiten.Image
}

func (s spriteSet) imageForState(state int) *ebiten.Image {
	switch state {
	case stateMovingUp:
		return s.up
	case stateMovingDown:
		return s.down
	case stateMovingLeft:
		return s.left
	case stateMovingRight:
		return s.right
	default:
		return s.static
	}
}

type Game struct {
	sprites spriteSet
	x, y    float64
	state   int
}

func newGame() *Game {
	sprites := spriteSet{
		static: decodePNG(assets.SpaceshipPNG),
		up:     decodePNG(assets.ArrowUpPNG),
		down:   decodePNG(assets.ArrowDownPNG),
		left:   decodePNG(assets.ArrowLeftPNG),
		right:  decodePNG(assets.ArrowRightPNG),
	}

	b := sprites.static.Bounds()
	x := float64(screenWidth-b.Dx()) / 2
	y := float64(screenHeight-b.Dy()) / 2

	return &Game{
		sprites: sprites,
		x:       x,
		y:       y,
		state:   stateStatic,
	}
}

func decodePNG(data []byte) *ebiten.Image {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		log.Fatal(err)
	}
	return ebiten.NewImageFromImage(img)
}

func (g *Game) Update() error {
	g.state = stateStatic
	dx, dy := 0.0, 0.0

	switch {
	case ebiten.IsKeyPressed(ebiten.KeyArrowUp):
		g.state = stateMovingUp
		dy = -moveSpeed
	case ebiten.IsKeyPressed(ebiten.KeyArrowDown):
		g.state = stateMovingDown
		dy = moveSpeed
	case ebiten.IsKeyPressed(ebiten.KeyArrowLeft):
		g.state = stateMovingLeft
		dx = -moveSpeed
	case ebiten.IsKeyPressed(ebiten.KeyArrowRight):
		g.state = stateMovingRight
		dx = moveSpeed
	}

	g.x += dx
	g.y += dy
	g.clampToScreen()
	return nil
}

func (g *Game) clampToScreen() {
	img := g.sprites.imageForState(g.state)
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()

	maxX := float64(screenWidth - w)
	maxY := float64(screenHeight - h)
	if g.x < 0 {
		g.x = 0
	}
	if g.x > maxX {
		g.x = maxX
	}
	if g.y < 0 {
		g.y = 0
	}
	if g.y > maxY {
		g.y = maxY
	}
}

func (g *Game) Draw(screen *ebiten.Image) {
	img := g.sprites.imageForState(g.state)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(g.x, g.y)
	op.Filter = ebiten.FilterNearest
	screen.DrawImage(img, op)
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return screenWidth, screenHeight
}

func main() {
	ebiten.SetWindowSize(screenWidth*windowScale, screenHeight*windowScale)
	ebiten.SetWindowTitle("Spaceship")
	if err := ebiten.RunGame(newGame()); err != nil {
		log.Fatal(err)
	}
}
