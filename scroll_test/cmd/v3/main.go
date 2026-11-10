package main

import (
	"log"
	"slices"

	"scroll_playground/cmd/v3/entity"
	"scroll_playground/cmd/v3/galaxyBg"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const windowScale = 2

type Game struct {
	bg      *galaxyBg.GalaxyBg
	friends []*entity.Entity
	foes    []*entity.Entity
	screenW int
	screenH int
}

func newGame() (*Game, error) {
	bg, err := galaxyBg.New()
	if err != nil {
		return nil, err
	}

	screenW := galaxyBg.ScreenWidth
	screenH := bg.StripH()

	// friends[0] is always the player
	player := entity.New(screenW, screenH)

	return &Game{
		bg:      bg,
		friends: []*entity.Entity{player},
		foes: []*entity.Entity{
			entity.NewEnemy(500, 50),
			entity.NewEnemy(500, 250),
		},
		screenW: screenW,
		screenH: screenH,
	}, nil
}

func (g *Game) Update() error {
	g.bg.UpdateScroll()
	g.UpdateFriends()
	g.UpdateFoes()
	g.ResolveCollisions()

	// Sweep: remove all destroyed entities from both slices.
	g.friends = slices.DeleteFunc(g.friends, (*entity.Entity).IsDestroyed)
	g.foes = slices.DeleteFunc(g.foes, (*entity.Entity).IsDestroyed)

	return nil
}

func (g *Game) UpdateFriends() {
	// Update positions; projectiles self-destroy when off-screen.
	for _, friend := range g.friends {
		friend.UpdatePosition()
	}

	// Fire a new projectile when the player presses P (once per key press).
	if inpututil.IsKeyJustPressed(ebiten.KeyP) {
		player := g.friends[0]
		g.friends = append(g.friends, entity.NewProjectile(player.X, player.Y, g.screenW, g.screenH))
	}
}

func (g *Game) UpdateFoes() {
	// Update positions; foes self-destroy when off-screen (future behaviour).
	for _, foe := range g.foes {
		foe.UpdatePosition()
	}
}

func (g *Game) ResolveCollisions() {
	// AABB collision between every friend and every foe.
	// Rule: two projectiles never collide with each other.
	// On collision: mark the projectile (friend side) and the foe as destroyed.
	for _, friend := range g.friends {
		for _, foe := range g.foes {
			if friend.IsProjectile() && foe.IsProjectile() {
				continue // projectile vs projectile: skip
			}
			if friend.Overlaps(foe) {
				if friend.IsProjectile() {
					friend.Destroy()
				}
				foe.Destroy()
			}
		}
	}
}

func (g *Game) Draw(screen *ebiten.Image) {
	g.bg.Draw(screen)
	for _, friend := range g.friends {
		friend.Draw(screen)
	}
	for _, foe := range g.foes {
		foe.Draw(screen)
	}
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return g.screenW, g.screenH
}

func main() {
	game, err := newGame()
	if err != nil {
		log.Fatal(err)
	}
	w := game.screenW * windowScale
	h := game.screenH * windowScale
	ebiten.SetWindowSize(w, h)
	ebiten.SetWindowTitle("v3 — entities, projectiles & collisions")
	if err := ebiten.RunGame(game); err != nil {
		log.Fatal(err)
	}
}
