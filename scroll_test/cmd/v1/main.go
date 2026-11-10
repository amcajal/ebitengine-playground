package main

import (
	"log"

	"scroll_playground/cmd/v1/galaxyBg"
	"scroll_playground/cmd/v1/spaceshipt"

	"github.com/hajimehoshi/ebiten/v2"
)

const windowScale = 2

type Game struct {
	bg   *galaxyBg.GalaxyBg
	ship *spaceshipt.Spaceship
}

func newGame() (*Game, error) {
	bg, err := galaxyBg.New()
	if err != nil {
		return nil, err
	}
	ship := spaceshipt.New(galaxyBg.ScreenWidth, bg.StripH())
	return &Game{bg: bg, ship: ship}, nil
}

func (g *Game) Update() error {
	g.bg.UpdateScroll()
	g.ship.Update()
	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	g.bg.Draw(screen)
	g.ship.Draw(screen)
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return galaxyBg.ScreenWidth, g.bg.StripH()
}

func main() {
	game, err := newGame()
	if err != nil {
		log.Fatal(err)
	}
	w := galaxyBg.ScreenWidth * windowScale
	h := game.bg.StripH() * windowScale
	ebiten.SetWindowSize(w, h)
	ebiten.SetWindowTitle("v1 — galaxy scroll + spaceship")
	if err := ebiten.RunGame(game); err != nil {
		log.Fatal(err)
	}
}
