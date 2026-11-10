package galaxyBg

import (
	"bytes"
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

	"github.com/amcajal/8_bit_hubble_golang/galaxy"
	"github.com/hajimehoshi/ebiten/v2"
)

const (
	ScreenWidth          = 640
	ScrollSpeed          = 2
	LapsBeforeTransition = 3
)

type State int

const (
	StateNormalFront State = iota
	StateTransition
	StateNormalBack
)

type pendingStrip struct {
	comp *ebiten.Image
	back *ebiten.Image
}

type GalaxyBg struct {
	mu sync.Mutex

	front *ebiten.Image
	comp  *ebiten.Image
	back  *ebiten.Image

	mask    image.Image
	stripW  int
	stripH  int
	scrollX float64
	state   State

	canTransition bool
	genBusy       atomic.Bool
	pending       *pendingStrip
	seedCounter   int64
	lapCount      int
}

var galaxyRand *rand.Rand

func decodeMaskPNG(data []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

func generateGalaxyStrip(seed int64, w, h int) (image.Image, error) {
	return galaxy.GenerateImage(galaxy.Config{
		Seed:           seed,
		Width:          w,
		Height:         h,
		OutputFileName: "v1_strip.png",
	})
}

func New() (*GalaxyBg, error) {
	mask, err := decodeMaskPNG(assets.GradientFadeOutMaskPNG)
	if err != nil {
		return nil, err
	}
	b := mask.Bounds()
	w, h := b.Dx(), b.Dy()

	galaxyRand = rand.New(rand.NewSource(time.Now().Unix()))
	log.Printf("Strip size %dx%d — generating initial galaxies...", w, h)

	seed := galaxyRand.Int63()
	imgA, err := generateGalaxyStrip(seed, w, h)
	if err != nil {
		return nil, err
	}
	seed++
	imgB, err := generateGalaxyStrip(seed, w, h)
	if err != nil {
		return nil, err
	}
	compAB := compose.FadeOverlay(imgB, imgA, mask)

	return &GalaxyBg{
		mask:          mask,
		stripW:        w,
		stripH:        h,
		front:         ebiten.NewImageFromImage(imgA),
		comp:          ebiten.NewImageFromImage(compAB),
		back:          ebiten.NewImageFromImage(imgB),
		state:         StateNormalFront,
		canTransition: true,
		seedCounter:   seed,
	}, nil
}

func (b *GalaxyBg) StripH() int {
	return b.stripH
}

func (b *GalaxyBg) startNextGeneration() {
	if !b.genBusy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		seed := atomic.AddInt64(&b.seedCounter, 1)
		log.Printf("Generating next galaxy (seed %d)...", seed)
		newBack, err := generateGalaxyStrip(seed, b.stripW, b.stripH)
		if err != nil {
			log.Printf("galaxy generation failed: %v", err)
			b.genBusy.Store(false)
			return
		}

		b.mu.Lock()
		fg := b.back
		b.mu.Unlock()

		comp := compose.FadeOverlay(newBack, fg, b.mask)

		b.mu.Lock()
		b.pending = &pendingStrip{
			comp: ebiten.NewImageFromImage(comp),
			back: ebiten.NewImageFromImage(newBack),
		}
		b.mu.Unlock()
		b.genBusy.Store(false)
		log.Printf("Next galaxy ready (seed %d)", seed)
	}()
}

func (b *GalaxyBg) refreshCanTransition() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.state == StateTransition || b.genBusy.Load() {
		b.canTransition = false
		return
	}
	switch b.state {
	case StateNormalFront:
		b.canTransition = true
	case StateNormalBack:
		b.canTransition = b.pending != nil
	default:
		b.canTransition = false
	}
}

func (b *GalaxyBg) beginTransitionFromFront() {
	b.state = StateTransition
	b.canTransition = false
	b.lapCount = 0
	b.startNextGeneration()
}

func (b *GalaxyBg) beginTransitionFromBack() {
	b.front = b.back
	b.comp = b.pending.comp
	b.back = b.pending.back
	b.pending = nil
	b.state = StateTransition
	b.canTransition = false
	b.lapCount = 0
	b.startNextGeneration()
}

func (b *GalaxyBg) tryAutoTransition() {
	b.mu.Lock()
	can := b.canTransition
	state := b.state
	laps := b.lapCount
	b.mu.Unlock()

	if laps < LapsBeforeTransition || !can {
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	switch state {
	case StateNormalFront:
		b.beginTransitionFromFront()
	case StateNormalBack:
		if b.pending != nil {
			b.beginTransitionFromBack()
		}
	}
}

func (b *GalaxyBg) onNormalLapComplete() {
	b.lapCount++
	b.tryAutoTransition()
}

func (b *GalaxyBg) UpdateScroll() {
	b.scrollX += ScrollSpeed
	w := float64(b.stripW)

	switch b.state {
	case StateNormalFront:
		if b.scrollX >= w {
			b.scrollX -= w
			b.onNormalLapComplete()
		}
	case StateTransition:
		if b.scrollX >= 2*w {
			b.scrollX -= 2 * w
			b.mu.Lock()
			b.state = StateNormalBack
			b.mu.Unlock()
		}
	case StateNormalBack:
		if b.scrollX >= w {
			b.scrollX -= w
			b.onNormalLapComplete()
		}
	}

	b.refreshCanTransition()

	if b.lapCount >= LapsBeforeTransition {
		b.tryAutoTransition()
	}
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

func (b *GalaxyBg) drawTransitionTape(screen *ebiten.Image) {
	b.mu.Lock()
	front, comp, back := b.front, b.comp, b.back
	w, h := b.stripW, b.stripH
	scrollX := b.scrollX
	b.mu.Unlock()

	tapeEnd := scrollX + float64(ScreenWidth)
	drawTapeRange(screen, front, 0, w, h, scrollX, tapeEnd)
	drawTapeRange(screen, comp, w, 2*w, h, scrollX, tapeEnd)
	drawTapeRange(screen, back, 2*w, 3*w, h, scrollX, tapeEnd)
}

func (b *GalaxyBg) drawLoopingStrip(screen *ebiten.Image, img *ebiten.Image) {
	b.mu.Lock()
	scrollX := b.scrollX
	w := float64(b.stripW)
	b.mu.Unlock()

	offsetX := -scrollX
	drawAt := func(x float64) {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(x, 0)
		op.Filter = ebiten.FilterNearest
		screen.DrawImage(img, op)
	}
	drawAt(offsetX)
	drawAt(offsetX + w)
}

func (b *GalaxyBg) Draw(screen *ebiten.Image) {
	b.mu.Lock()
	state := b.state
	front, back := b.front, b.back
	b.mu.Unlock()

	switch state {
	case StateNormalFront:
		b.drawLoopingStrip(screen, front)
	case StateTransition:
		b.drawTransitionTape(screen)
	case StateNormalBack:
		b.drawLoopingStrip(screen, back)
	}
}
