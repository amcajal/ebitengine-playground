package entity

import (
	"bytes"
	"image"
	_ "image/png"
	"log"

	"scroll_playground/assets"

	"github.com/hajimehoshi/ebiten/v2"
)

const (
	moveSpeed       = 4
	projectileSpeed = 6
)

// State describes the player's movement direction (used for sprite selection).
type State int

const (
	StateStatic State = iota
	StateMovingUp
	StateMovingDown
	StateMovingLeft
	StateMovingRight
)

// EntityType distinguishes how an entity behaves each tick.
const (
	EntityTypeFriend     int = iota
	EntityTypeEnemy
	EntityTypeProjectile
)

// spriteSet holds the directional sprites for a player-controlled entity.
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

// Entity is the universal game object: player, enemy or projectile.
type Entity struct {
	entityType int
	sprites    spriteSet     // only used for EntityTypeFriend
	sprite     *ebiten.Image // used for EntityTypeProjectile (and future enemies)
	X, Y       float64
	state      State
	screenW    int
	screenH    int
	destroyed  bool
}

func decodeSpritePNG(data []byte) *ebiten.Image {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		log.Fatal(err)
	}
	return ebiten.NewImageFromImage(img)
}

// New creates the player entity (EntityTypeFriend, index 0 in friends slice).
func New(screenW, screenH int) *Entity {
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

	return &Entity{
		entityType: EntityTypeFriend,
		sprites:    sprites,
		X:          x,
		Y:          y,
		state:      StateStatic,
		screenW:    screenW,
		screenH:    screenH,
	}
}

// NewEnemy creates a static enemy entity at (x, y) drawn with spaceship.png.
func NewEnemy(x, y float64) *Entity {
	img := decodeSpritePNG(assets.SpaceshipPNG)
	return &Entity{
		entityType: EntityTypeEnemy,
		sprite:     img,
		X:          x,
		Y:          y,
	}
}

// NewProjectile creates a projectile starting at (x, y), moving right.
// screenW/screenH are stored so the projectile can self-destroy when off-screen.
func NewProjectile(x, y float64, screenW, screenH int) *Entity {
	img := decodeSpritePNG(assets.ShotPNG)
	return &Entity{
		entityType: EntityTypeProjectile,
		sprite:     img,
		X:          x,
		Y:          y,
		screenW:    screenW,
		screenH:    screenH,
	}
}

// Destroy marks the entity as destroyed; it will be swept from its slice.
func (e *Entity) Destroy() {
	e.destroyed = true
}

// IsDestroyed reports whether this entity has been marked for removal.
func (e *Entity) IsDestroyed() bool {
	return e.destroyed
}

// IsProjectile reports whether this entity is a projectile.
func (e *Entity) IsProjectile() bool {
	return e.entityType == EntityTypeProjectile
}

// UpdatePosition advances the entity by one tick according to its type.
// Projectiles self-destroy when they leave the screen.
func (e *Entity) UpdatePosition() {
	switch e.entityType {
	case EntityTypeFriend:
		e.updatePlayer()
	case EntityTypeProjectile:
		e.X += projectileSpeed
		// Self-destroy once the shot has fully left the right edge
		if e.sprite != nil && e.X > float64(e.screenW) {
			e.Destroy()
		}
	}
}

func (e *Entity) updatePlayer() {
	e.state = StateStatic
	dx, dy := 0.0, 0.0

	switch {
	case ebiten.IsKeyPressed(ebiten.KeyW):
		e.state = StateMovingUp
		dy = -moveSpeed
	case ebiten.IsKeyPressed(ebiten.KeyS):
		e.state = StateMovingDown
		dy = moveSpeed
	case ebiten.IsKeyPressed(ebiten.KeyA):
		e.state = StateMovingLeft
		dx = -moveSpeed
	case ebiten.IsKeyPressed(ebiten.KeyD):
		e.state = StateMovingRight
		dx = moveSpeed
	}

	e.X += dx
	e.Y += dy
	e.clampToScreen()
}

func (e *Entity) clampToScreen() {
	img := e.sprites.imageForState(e.state)
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()

	maxX := float64(e.screenW - w)
	maxY := float64(e.screenH - h)
	if e.X < 0 {
		e.X = 0
	}
	if e.X > maxX {
		e.X = maxX
	}
	if e.Y < 0 {
		e.Y = 0
	}
	if e.Y > maxY {
		e.Y = maxY
	}
}

// Bounds returns the AABB rectangle for collision detection.
func (e *Entity) Bounds() image.Rectangle {
	var w, h int
	switch e.entityType {
	case EntityTypeFriend:
		b := e.sprites.imageForState(e.state).Bounds()
		w, h = b.Dx(), b.Dy()
	default:
		if e.sprite != nil {
			b := e.sprite.Bounds()
			w, h = b.Dx(), b.Dy()
		}
	}
	x0 := int(e.X)
	y0 := int(e.Y)
	return image.Rect(x0, y0, x0+w, y0+h)
}

// Overlaps returns true if this entity's AABB overlaps with other's AABB.
func (e *Entity) Overlaps(other *Entity) bool {
	a := e.Bounds()
	b := other.Bounds()
	return a.Min.X < b.Max.X && a.Max.X > b.Min.X &&
		a.Min.Y < b.Max.Y && a.Max.Y > b.Min.Y
}

// Draw renders the entity onto screen.
func (e *Entity) Draw(screen *ebiten.Image) {
	var img *ebiten.Image
	switch e.entityType {
	case EntityTypeFriend:
		img = e.sprites.imageForState(e.state)
	default:
		img = e.sprite
	}
	if img == nil {
		return
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(e.X, e.Y)
	op.Filter = ebiten.FilterNearest
	screen.DrawImage(img, op)
}
