package spaceshipt

import (
	"bytes"
	"image"
	_ "image/png"
	"log"

	"scroll_playground/assets"

	"github.com/hajimehoshi/ebiten/v2"
)

const moveSpeed = 4

type State int

const (
	StateStatic State = iota
	StateMovingUp
	StateMovingDown
	StateMovingLeft
	StateMovingRight
)

type spriteSet struct {
	static *ebiten.Image
	up     *ebiten.Image
	down   *ebiten.Image
	left   *ebiten.Image
	right  *ebiten.Image
}

func (s spriteSet) imageForState(state State) *ebiten.Image {
	switch state {
	case StateMovingUp:
		return s.up
	case StateMovingDown:
		return s.down
	case StateMovingLeft:
		return s.left
	case StateMovingRight:
		return s.right
	default:
		return s.static
	}
}

type Spaceship struct {
	sprites spriteSet
	x, y    float64
	state   State
	screenW int
	screenH int
}

func decodeSpritePNG(data []byte) *ebiten.Image {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		log.Fatal(err)
	}
	return ebiten.NewImageFromImage(img)
}

func New(screenW, screenH int) *Spaceship {
	sprites := spriteSet{
		static: decodeSpritePNG(assets.SpaceshipPNG),
		up:     decodeSpritePNG(assets.ArrowUpPNG),
		down:   decodeSpritePNG(assets.ArrowDownPNG),
		left:   decodeSpritePNG(assets.ArrowLeftPNG),
		right:  decodeSpritePNG(assets.ArrowRightPNG),
	}

	b := sprites.static.Bounds()
	x := float64(screenW-b.Dx()) / 2
	y := float64(screenH-b.Dy()) / 2

	return &Spaceship{
		sprites: sprites,
		x:       x,
		y:       y,
		state:   StateStatic,
		screenW: screenW,
		screenH: screenH,
	}
}

func (s *Spaceship) Update() {
	s.state = StateStatic
	dx, dy := 0.0, 0.0

	switch {
	case ebiten.IsKeyPressed(ebiten.KeyArrowUp):
		s.state = StateMovingUp
		dy = -moveSpeed
	case ebiten.IsKeyPressed(ebiten.KeyArrowDown):
		s.state = StateMovingDown
		dy = moveSpeed
	case ebiten.IsKeyPressed(ebiten.KeyArrowLeft):
		s.state = StateMovingLeft
		dx = -moveSpeed
	case ebiten.IsKeyPressed(ebiten.KeyArrowRight):
		s.state = StateMovingRight
		dx = moveSpeed
	}

	s.x += dx
	s.y += dy
	s.clampToScreen()
}

func (s *Spaceship) clampToScreen() {
	img := s.sprites.imageForState(s.state)
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()

	maxX := float64(s.screenW - w)
	maxY := float64(s.screenH - h)
	if s.x < 0 {
		s.x = 0
	}
	if s.x > maxX {
		s.x = maxX
	}
	if s.y < 0 {
		s.y = 0
	}
	if s.y > maxY {
		s.y = maxY
	}
}

func (s *Spaceship) Draw(screen *ebiten.Image) {
	img := s.sprites.imageForState(s.state)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(s.x, s.y)
	op.Filter = ebiten.FilterNearest
	screen.DrawImage(img, op)
}
