package main

import (
	"log"

	"scroll_playground/cmd/v5/background"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
)

const windowScale = 2

// activeMode selects the Background configuration. Change this one constant
// to switch between all supported modes without touching any other code.
const activeMode = background.ModeAnimatedParallaxCrossFade

// Game is the top-level Ebitengine game object.
// It owns the Background and will own entities in future versions.
type Game struct {
	bg      *background.Background
	screenW int
	screenH int
}

func newGame() (*Game, error) {
	bg, err := background.New(activeMode)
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
	ebitenutil.DebugPrint(screen, "v5 — tape system")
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
	ebiten.SetWindowTitle("v5 — tape system")
	if err := ebiten.RunGame(game); err != nil {
		log.Fatal(err)
	}
}
