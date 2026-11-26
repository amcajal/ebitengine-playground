package main

import (
	"bytes"
	"fmt"
	"image"
	_ "image/png"
	"log"
	"math"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"scroll_playground/assets"
	"scroll_playground/compose"

	"github.com/amcajal/8_bit_hubble_golang/v2/galaxy"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	screenWidth = 640
	scrollSpeed = 2
	windowScale = 2
)

type playState int

const (
	stateNormalFront playState = iota
	stateTransition
	stateNormalBack
)

type pendingStrip struct {
	comp *ebiten.Image
	back *ebiten.Image
}

type Game struct {
	mu sync.Mutex

	front *ebiten.Image
	comp  *ebiten.Image
	back  *ebiten.Image

	mask    image.Image
	stripW  int
	stripH  int
	scrollX float64
	state   playState

	canTransition bool
	genBusy       atomic.Bool
	pending       *pendingStrip
	seedCounter   int64
}

var r *rand.Rand

func newGame() (*Game, error) {
	mask, err := decodePNG(assets.GradientFadeOutMaskPNG)
	if err != nil {
		return nil, err
	}
	b := mask.Bounds()
	w, h := b.Dx(), b.Dy()

	r = rand.New(rand.NewSource(time.Now().Unix()))
	log.Printf("Strip size %dx%d — generating initial galaxies...", w, h)

	aux_seed := r.Int63()
	imgA, err := generateGalaxyStrip(aux_seed, w, h)
	if err != nil {
		return nil, err
	}
	aux_seed++
	imgB, err := generateGalaxyStrip(aux_seed, w, h)
	if err != nil {
		return nil, err
	}
	compAB := compose.FadeOverlay(imgB, imgA, mask)

	return &Game{
		mask:          mask,
		stripW:        w,
		stripH:        h,
		front:         ebiten.NewImageFromImage(imgA),
		comp:          ebiten.NewImageFromImage(compAB),
		back:          ebiten.NewImageFromImage(imgB),
		state:         stateNormalFront,
		canTransition: true,
		seedCounter:   aux_seed,
	}, nil
}

func decodePNG(data []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

func generateGalaxyStrip(seed int64, w, h int) (image.Image, error) {
	cfg := galaxy.RenderConfig{
		Seed:   seed,
		Width:  w,
		Height: h,
	}
	if err := galaxy.ApplyConfig(cfg); err != nil {
		return nil, err
	}
	data := galaxy.RenderFrames(cfg)
	if len(data.Frames) == 0 {
		return nil, fmt.Errorf("RenderFrames returned no frames")
	}
	return data.Frames[0], nil
}

func (g *Game) startNextGeneration() {
	if !g.genBusy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		seed := atomic.AddInt64(&g.seedCounter, 1)
		log.Printf("Generating next galaxy (seed %d)...", seed)
		newBack, err := generateGalaxyStrip(seed, g.stripW, g.stripH)
		if err != nil {
			log.Printf("galaxy generation failed: %v", err)
			g.genBusy.Store(false)
			return
		}

		g.mu.Lock()
		fg := g.back
		g.mu.Unlock()

		comp := compose.FadeOverlay(newBack, fg, g.mask)

		g.mu.Lock()
		g.pending = &pendingStrip{
			comp: ebiten.NewImageFromImage(comp),
			back: ebiten.NewImageFromImage(newBack),
		}
		g.mu.Unlock()
		g.genBusy.Store(false)
		log.Printf("Next galaxy ready (seed %d)", seed)
	}()
}

func (g *Game) refreshCanTransition() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.state == stateTransition || g.genBusy.Load() {
		g.canTransition = false
		return
	}
	switch g.state {
	case stateNormalFront:
		g.canTransition = true
	case stateNormalBack:
		g.canTransition = g.pending != nil
	default:
		g.canTransition = false
	}
}

func (g *Game) beginTransitionFromFront() {
	g.state = stateTransition
	g.canTransition = false
	g.startNextGeneration()
}

func (g *Game) beginTransitionFromBack() {
	g.front = g.back
	g.comp = g.pending.comp
	g.back = g.pending.back
	g.pending = nil
	g.state = stateTransition
	g.canTransition = false
	g.startNextGeneration()
}

func (g *Game) Update() error {
	g.refreshCanTransition()

	g.mu.Lock()
	canT := g.canTransition
	g.mu.Unlock()

	if canT && inpututil.IsKeyJustPressed(ebiten.KeyT) {
		g.mu.Lock()
		switch g.state {
		case stateNormalFront:
			g.mu.Unlock()
			g.beginTransitionFromFront()
		case stateNormalBack:
			if g.pending == nil {
				g.mu.Unlock()
			} else {
				g.beginTransitionFromBack()
				g.mu.Unlock()
			}
		default:
			g.mu.Unlock()
		}
	}

	g.scrollX += scrollSpeed
	w := float64(g.stripW)

	switch g.state {
	case stateNormalFront:
		if g.scrollX >= w {
			g.scrollX -= w
		}
	case stateTransition:
		if g.scrollX >= 2*w {
			g.scrollX -= 2 * w
			g.mu.Lock()
			g.state = stateNormalBack
			g.mu.Unlock()
		}
	case stateNormalBack:
		if g.scrollX >= w {
			g.scrollX -= w
		}
	}

	g.refreshCanTransition()
	return nil
}

func blitColumns(screen, img *ebiten.Image, srcX, dstX, width, height int) {
	if width <= 0 {
		return
	}
	sub := img.SubImage(image.Rect(srcX, 0, srcX+width, height)).(*ebiten.Image)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(dstX), 0)
	op.Filter = ebiten.FilterNearest
	screen.DrawImage(sub, op)
}

func drawTapeRange(screen *ebiten.Image, img *ebiten.Image, stripLo, stripHi, height int, tapeStart, tapeEnd float64) {
	segLo := math.Max(tapeStart, float64(stripLo))
	segHi := math.Min(tapeEnd, float64(stripHi))
	if segLo >= segHi {
		return
	}
	screenX := int(segLo - tapeStart)
	srcX := int(segLo - float64(stripLo))
	width := int(segHi - segLo)
	blitColumns(screen, img, srcX, screenX, width, height)
}

func (g *Game) drawTransitionTape(screen *ebiten.Image) {
	g.mu.Lock()
	front, comp, back := g.front, g.comp, g.back
	w, h := g.stripW, g.stripH
	g.mu.Unlock()

	tapeEnd := g.scrollX + float64(screenWidth)
	drawTapeRange(screen, front, 0, w, h, g.scrollX, tapeEnd)
	drawTapeRange(screen, comp, w, 2*w, h, g.scrollX, tapeEnd)
	drawTapeRange(screen, back, 2*w, 3*w, h, g.scrollX, tapeEnd)
}

func (g *Game) drawLoopingStrip(screen *ebiten.Image, img *ebiten.Image) {
	offsetX := -g.scrollX
	w := float64(g.stripW)
	drawAt := func(x float64) {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(x, 0)
		op.Filter = ebiten.FilterNearest
		screen.DrawImage(img, op)
	}
	drawAt(offsetX)
	drawAt(offsetX + w)
}

func (g *Game) Draw(screen *ebiten.Image) {
	g.mu.Lock()
	state := g.state
	front, back := g.front, g.back
	canT := g.canTransition
	busy := g.genBusy.Load()
	g.mu.Unlock()

	switch state {
	case stateNormalFront:
		g.drawLoopingStrip(screen, front)
	case stateTransition:
		g.drawTransitionTape(screen)
	case stateNormalBack:
		g.drawLoopingStrip(screen, back)
	}

	switch state {
	case stateNormalFront:
		if canT {
			ebitenutil.DebugPrint(screen, "Loop front — Press T")
		} else if busy {
			ebitenutil.DebugPrint(screen, "Generating next strip...")
		}
	case stateTransition:
		ebitenutil.DebugPrint(screen, fmt.Sprintf("Transition %.0f / %.0f", g.scrollX, 2*float64(g.stripW)))
	case stateNormalBack:
		if canT {
			ebitenutil.DebugPrint(screen, fmt.Sprintf("Loop back — Press T  TPS:%.1f", ebiten.ActualTPS()))
		} else if busy {
			ebitenutil.DebugPrint(screen, "Generating next strip...")
		} else {
			ebitenutil.DebugPrint(screen, "Wait for next galaxy...")
		}
	}
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return screenWidth, g.stripH
}

func main() {
	game, err := newGame()
	if err != nil {
		log.Fatal(err)
	}
	ebiten.SetWindowSize(screenWidth*windowScale, game.stripH*windowScale)
	ebiten.SetWindowTitle("Neon Knights — procedural fade scroll")
	if err := ebiten.RunGame(game); err != nil {
		log.Fatal(err)
	}
}
