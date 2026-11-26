package background

// builder.go — named constructors for every supported Background mode.
//
// Add a new mode by:
//  1. Adding a constant to BackgroundMode.
//  2. Adding a case to New().
//  3. Writing a newXxx() helper function below.

import (
	"bytes"
	"fmt"
	"image"
	_ "image/png"
	"log"

	"scroll_playground/assets"
	"scroll_playground/compose"

	"github.com/amcajal/8_bit_hubble_golang/v2/galaxy"
	"github.com/hajimehoshi/ebiten/v2"
)

// ---------------------------------------------------------------------------
// BackgroundMode — the single entry point for callers
// ---------------------------------------------------------------------------

// BackgroundMode selects which tape configuration Background.New builds.
type BackgroundMode int

const (
	// ModeStaticImage — 1 tape, 1 frame, speed 0. Nothing moves.
	ModeStaticImage BackgroundMode = iota

	// ModeInfiniteScroll — 1 tape, 1 frame, constant scroll, no transition.
	ModeInfiniteScroll

	// ModeScrollFrontBack — 1 tape, 1 frame, scroll + front-back transition.
	ModeScrollFrontBack

	// ModeScrollWipe — 1 tape, 1 frame, scroll + 3-segment spatial wipe
	// transition (uses compose.FadeOverlay + gradient mask asset).
	ModeScrollWipe

	// ModeAnimated — 1 tape, 8 animation frames, scroll, no transition.
	ModeAnimated

	// ModeParallax — 5 tapes, 1 frame each, increasing scroll speeds,
	// no transition.
	ModeParallax

	// ModeAnimatedParallax — 5 tapes, 8 frames each, increasing scroll
	// speeds, no transition.
	ModeAnimatedParallax

	// ModeAnimatedParallaxCrossFade — 5 tapes, 8 frames each, increasing
	// scroll speeds, independent crossfade transition on every tape.
	// All transitions share the same lap threshold and are reset together
	// once all have completed, then a new galaxy is generated.
	ModeAnimatedParallaxCrossFade
)

// New builds a Background for the requested mode. It is the only public
// constructor; callers should not call the internal newXxx helpers directly.
func New(mode BackgroundMode) (*Background, error) {
	switch mode {
	case ModeStaticImage:
		return newStaticImage()
	case ModeInfiniteScroll:
		return newInfiniteScroll()
	case ModeScrollFrontBack:
		return newScrollFrontBack()
	case ModeScrollWipe:
		return newScrollWipe()
	case ModeAnimated:
		return newAnimated()
	case ModeParallax:
		return newParallax()
	case ModeAnimatedParallax:
		return newAnimatedParallax()
	case ModeAnimatedParallaxCrossFade:
		return newAnimatedParallaxCrossFade()
	default:
		return nil, fmt.Errorf("background: unknown mode %d", mode)
	}
}

// ---------------------------------------------------------------------------
// Generation helpers
// ---------------------------------------------------------------------------

// singleFrame generates one static galaxy image (no animation, no layers).
func singleFrame(seed int64) ([]*ebiten.Image, error) {
	cfg := galaxy.RenderConfig{
		Seed:   seed,
		Width:  ScreenWidth,
		Height: ScreenHeight,
	}
	if err := galaxy.ApplyConfig(cfg); err != nil {
		return nil, err
	}
	data := galaxy.RenderFrames(cfg)
	return []*ebiten.Image{ebiten.NewImageFromImage(data.Frames[0])}, nil
}

// animFrames generates 8 animation frames (no layers).
func animFrames(seed int64) ([]*ebiten.Image, error) {
	cfg := galaxy.RenderConfig{
		Seed:     seed,
		Width:    ScreenWidth,
		Height:   ScreenHeight,
		Animated: true,
	}
	if err := galaxy.ApplyConfig(cfg); err != nil {
		return nil, err
	}
	data := galaxy.RenderFrames(cfg)
	imgs := make([]*ebiten.Image, len(data.Frames))
	for i, f := range data.Frames {
		imgs[i] = ebiten.NewImageFromImage(f)
	}
	return imgs, nil
}

// layerFrames generates 1 frame with layers, returns [layer][frame=0].
func layerFrames(seed int64) ([][]*ebiten.Image, error) {
	cfg := galaxy.RenderConfig{
		Seed:         seed,
		Width:        ScreenWidth,
		Height:       ScreenHeight,
		RetainLayers: true,
	}
	if err := galaxy.ApplyConfig(cfg); err != nil {
		return nil, err
	}
	data := galaxy.RenderFrames(cfg)
	result := make([][]*ebiten.Image, numLayers)
	for li := 0; li < numLayers; li++ {
		result[li] = []*ebiten.Image{ebiten.NewImageFromImage(data.Layers[0][li])}
	}
	return result, nil
}

// generateGalaxy is used internally when both Animated and RetainLayers are
// needed (e.g. ModeAnimatedParallaxCrossFade). Returns [layer][frameIdx].
func generateGalaxy(seed int64, w, h int) ([][]*ebiten.Image, int, error) {
	return animLayerFrames(seed)
}

// genSingleFrame returns a nextGalaxyFunc that generates one static image
// and delivers it as a single-entry slice (tape 0 only).
func genSingleFrame() nextGalaxyFunc {
	return func(seed int64) ([][]*ebiten.Image, error) {
		frames, err := singleFrame(seed)
		if err != nil {
			return nil, err
		}
		return [][]*ebiten.Image{frames}, nil
	}
}

// genAnimFrames returns a nextGalaxyFunc that generates 8 animation frames
// and delivers them as a single-entry slice (tape 0 only).
func genAnimFrames() nextGalaxyFunc {
	return func(seed int64) ([][]*ebiten.Image, error) {
		frames, err := animFrames(seed)
		if err != nil {
			return nil, err
		}
		return [][]*ebiten.Image{frames}, nil
	}
}

// genAnimLayers returns a nextGalaxyFunc that generates 8 animation frames
// with layers and delivers them as [layer][frameIdx].
func genAnimLayers() nextGalaxyFunc {
	return func(seed int64) ([][]*ebiten.Image, error) {
		layers, _, err := animLayerFrames(seed)
		if err != nil {
			return nil, err
		}
		return layers, nil
	}
}

// animLayerFrames generates 8 animation frames with layers,
// returns [layer][frameIdx] — transposed from library's [frame][layer].
func animLayerFrames(seed int64) ([][]*ebiten.Image, int, error) {
	cfg := galaxy.RenderConfig{
		Seed:         seed,
		Width:        ScreenWidth,
		Height:       ScreenHeight,
		Animated:     true,
		RetainLayers: true,
	}
	if err := galaxy.ApplyConfig(cfg); err != nil {
		return nil, 0, err
	}
	data := galaxy.RenderFrames(cfg)
	nf := len(data.Frames)
	result := make([][]*ebiten.Image, numLayers)
	for li := 0; li < numLayers; li++ {
		result[li] = make([]*ebiten.Image, nf)
		for fi := 0; fi < nf; fi++ {
			result[li][fi] = ebiten.NewImageFromImage(data.Layers[fi][li])
		}
	}
	return result, nf, nil
}

// decodeMask loads the embedded gradient fade-out mask PNG.
func decodeMask() (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(assets.GradientFadeOutMaskPNG))
	return img, err
}

// buildCompositeFrames creates the i2 composite images for a FadeOutTransition
// by applying compose.FadeOverlay(back, front, mask) for each animation frame.
func buildCompositeFrames(frontImgs, backImgs []*ebiten.Image, mask image.Image) []*ebiten.Image {
	nf := len(frontImgs)
	result := make([]*ebiten.Image, nf)
	for i := 0; i < nf; i++ {
		fi := i % len(frontImgs)
		bi := i % len(backImgs)
		// Convert *ebiten.Image → image.Image via pixel read.
		fBounds := frontImgs[fi].Bounds()
		frontRaw := image.NewNRGBA(fBounds)
		for y := fBounds.Min.Y; y < fBounds.Max.Y; y++ {
			for x := fBounds.Min.X; x < fBounds.Max.X; x++ {
				frontRaw.Set(x, y, frontImgs[fi].At(x, y))
			}
		}
		bBounds := backImgs[bi].Bounds()
		backRaw := image.NewNRGBA(bBounds)
		for y := bBounds.Min.Y; y < bBounds.Max.Y; y++ {
			for x := bBounds.Min.X; x < bBounds.Max.X; x++ {
				backRaw.Set(x, y, backImgs[bi].At(x, y))
			}
		}
		comp := compose.FadeOverlay(backRaw, frontRaw, mask)
		result[i] = ebiten.NewImageFromImage(comp)
	}
	return result
}

// newBackground is the shared assembler: given a tape slice, frame count, seed,
// and an optional mode-specific generator function, it wires up the Background,
// kicks off async generation, and returns.
// Pass nil for gen when the mode has no transitions (no next-galaxy needed).
func newBackground(tapes []*Tape, numFrames int, seed int64, gen nextGalaxyFunc) *Background {
	bg := &Background{
		tapes:         tapes,
		numAnimFrames: numFrames,
		stripW:        ScreenWidth,
		stripH:        ScreenHeight,
		seedCounter:   seed,
		genNext:       gen,
	}
	bg.startNextGeneration()
	return bg
}

// ---------------------------------------------------------------------------
// Mode constructors
// ---------------------------------------------------------------------------

func newStaticImage() (*Background, error) {
	seed := randomSeed()
	log.Printf("[Background] ModeStaticImage (seed %d)", seed)
	frames, err := singleFrame(seed)
	if err != nil {
		return nil, err
	}
	tapes := []*Tape{
		{Frames: frames, Speed: 0, stripW: ScreenWidth, stripH: ScreenHeight},
	}
	return newBackground(tapes, 1, seed, nil), nil // no transition → no generator needed
}

func newInfiniteScroll() (*Background, error) {
	seed := randomSeed()
	log.Printf("[Background] ModeInfiniteScroll (seed %d)", seed)
	frames, err := singleFrame(seed)
	if err != nil {
		return nil, err
	}
	tapes := []*Tape{
		{Frames: frames, Speed: scrollBaseSpeed, stripW: ScreenWidth, stripH: ScreenHeight},
	}
	return newBackground(tapes, 1, seed, nil), nil // no transition → no generator needed
}

func newScrollFrontBack() (*Background, error) {
	seed := randomSeed()
	log.Printf("[Background] ModeScrollFrontBack (seed %d)", seed)
	frames, err := singleFrame(seed)
	if err != nil {
		return nil, err
	}
	tapes := []*Tape{
		{
			Frames:     frames,
			Speed:      scrollBaseSpeed,
			Transition: &CrossFadeTransition{LapsBeforeStart: lapsBeforeTransition, FadeSpeed: defaultFadeSpeed},
			stripW:     ScreenWidth,
			stripH:     ScreenHeight,
		},
	}
	return newBackground(tapes, 1, seed, genSingleFrame()), nil
}

func newScrollWipe() (*Background, error) {
	seed := randomSeed()
	log.Printf("[Background] ModeScrollWipe (seed %d)", seed)

	frontFrames, err := singleFrame(seed)
	if err != nil {
		return nil, err
	}
	seed++
	backFrames, err := singleFrame(seed)
	if err != nil {
		return nil, err
	}
	mask, err := decodeMask()
	if err != nil {
		return nil, err
	}
	compFrames := buildCompositeFrames(frontFrames, backFrames, mask)

	tape := &Tape{
		Frames:     frontFrames,
		nextFrames: backFrames,
		Speed:      scrollBaseSpeed,
		Transition: &WipeTransition{
			LapsBeforeStart: lapsBeforeTransition,
			compositeFrames: compFrames,
		},
		stripW: ScreenWidth,
		stripH: ScreenHeight,
	}
	bg := &Background{
		tapes:         []*Tape{tape},
		numAnimFrames: 1,
		stripW:        ScreenWidth,
		stripH:        ScreenHeight,
		seedCounter:   seed,
	}
	// No async generation needed — back is already loaded.
	return bg, nil
}

func newAnimated() (*Background, error) {
	seed := randomSeed()
	log.Printf("[Background] ModeAnimated (seed %d)", seed)
	frames, err := animFrames(seed)
	if err != nil {
		return nil, err
	}
	tapes := []*Tape{
		{Frames: frames, Speed: scrollBaseSpeed, stripW: ScreenWidth, stripH: ScreenHeight},
	}
	return newBackground(tapes, len(frames), seed, nil), nil // no transition → no generator needed
}

func newParallax() (*Background, error) {
	seed := randomSeed()
	log.Printf("[Background] ModeParallax (seed %d)", seed)
	layersData, err := layerFrames(seed)
	if err != nil {
		return nil, err
	}
	tapes := make([]*Tape, numLayers)
	for li := 0; li < numLayers; li++ {
		tapes[li] = &Tape{
			Frames: layersData[li],
			Speed:  float64(li) * scrollBaseSpeed,
			stripW: ScreenWidth,
			stripH: ScreenHeight,
		}
	}
	return newBackground(tapes, 1, seed, nil), nil // no transition → no generator needed
}

func newAnimatedParallax() (*Background, error) {
	seed := randomSeed()
	log.Printf("[Background] ModeAnimatedParallax (seed %d)", seed)
	layersData, nf, err := animLayerFrames(seed)
	if err != nil {
		return nil, err
	}
	tapes := make([]*Tape, numLayers)
	for li := 0; li < numLayers; li++ {
		tapes[li] = &Tape{
			Frames: layersData[li],
			Speed:  float64(li) * scrollBaseSpeed,
			stripW: ScreenWidth,
			stripH: ScreenHeight,
		}
	}
	return newBackground(tapes, nf, seed, nil), nil // no transition → no generator needed
}

func newAnimatedParallaxCrossFade() (*Background, error) {
	seed := randomSeed()
	log.Printf("[Background] ModeAnimatedParallaxCrossFade (seed %d)", seed)
	layersData, nf, err := animLayerFrames(seed)
	if err != nil {
		return nil, err
	}
	tapes := make([]*Tape, numLayers)
	for li := 0; li < numLayers; li++ {
		speed := float64(li) * scrollBaseSpeed
		var tr Transition
		if speed > 0 {
			tr = &CrossFadeTransition{LapsBeforeStart: lapsBeforeTransition, FadeSpeed: defaultFadeSpeed}
		}
		tapes[li] = &Tape{
			Frames:     layersData[li],
			Speed:      speed,
			Transition: tr,
			stripW:     ScreenWidth,
			stripH:     ScreenHeight,
		}
	}
	return newBackground(tapes, nf, seed, genAnimLayers()), nil
}
