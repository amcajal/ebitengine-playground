package main

import (
	"log"

	"scroll_playground/cmd/v6/background"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
)

const windowScale = 1 // 640×720 logical — fits a 1080p monitor without clipping

// Game is the top-level Ebitengine game object.
// It owns the Background and will own entities in future versions.
type Game struct {
	bg      *background.Background
	screenW int
	screenH int
}

func newGame() (*Game, error) {
	bg, err := background.New()
	if err != nil {
		return nil, err
	}
	return &Game{
		bg:      bg,
		screenW: background.ScreenWidth,
		screenH: bg.StripH(),
	}, nil
}

func (g *Game) Update() error {
	g.bg.Update()
	// Future: update entities here.
	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	g.bg.Draw(screen)
	// Future: draw entities here.
	ebitenutil.DebugPrint(screen, "v6 — seamless roll: 5-tape system, single-frame layers")
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return g.screenW, g.screenH
}

func main() {
	game, err := newGame()
	if err != nil {
		log.Fatal(err)
	}
	ebiten.SetWindowSize(game.screenW*windowScale, game.screenH*windowScale)
	ebiten.SetWindowTitle("v6 — seamless roll")
	if err := ebiten.RunGame(game); err != nil {
		log.Fatal(err)
	}
}
