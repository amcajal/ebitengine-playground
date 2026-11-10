package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"log"
	"math"

	"ebitengine_playground/internal"

	"github.com/ebitengine/debugui"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	bspWidth        = 320
	bspHeight       = 240
	debugPanelWidth = 130
	screenWidth     = bspWidth + debugPanelWidth
	screenHeight    = bspHeight
	defaultBSPLeaves = 4
)

const (
	initialState = iota
	clicked
)

//go:embed assets/blue-tick.png
var blueTickPNG []byte

var (
	blueTickImage *ebiten.Image
	g             = Game{
		bspLeaves: defaultBSPLeaves,
		fairSplit: true,
	}
)

type Game struct {
	debugui   debugui.DebugUI
	divisions []internal.Division
	bspLeaves int
	fairSplit bool
}

func init() {
	img, _, err := image.Decode(bytes.NewReader(blueTickPNG))
	if err != nil {
		log.Fatal(err)
	}
	blueTickImage = ebiten.NewImageFromImage(img)

	if err := g.regenerateBSP(); err != nil {
		log.Fatal(err)
	}
}

func (g *Game) regenerateBSP() error {
	n := g.bspLeaves
	if n < 1 {
		n = defaultBSPLeaves
	}
	if n > internal.MaxBSPSubdivisions {
		n = internal.MaxBSPSubdivisions
	}
	g.bspLeaves = n

	divs, err := internal.BSP(
		internal.Grid{Width: bspWidth, Height: bspHeight},
		n,
		internal.BSPOptions{FairSplit: g.fairSplit},
	)
	if err != nil {
		return err
	}
	g.divisions = divs
	return nil
}

func clickDivision(d *internal.Division) {
	if d.State != initialState {
		return
	}
	d.State = clicked
}

func drawDivision(screen *ebiten.Image, d internal.Division) {
	x, y := float32(d.X), float32(d.Y)
	w, h := float32(d.Width), float32(d.Height)
	if d.State == clicked {
		vector.DrawFilledRect(screen, x, y, w, h, color.White, false)
		drawTickInRect(screen, x, y, w, h)
		return
	}
	vector.DrawFilledRect(screen, x, y, w, h, d.Color, false)
}

func drawTickInRect(screen *ebiten.Image, x, y, w, h float32) {
	if blueTickImage == nil {
		return
	}
	b := blueTickImage.Bounds()
	iw, ih := float64(b.Dx()), float64(b.Dy())
	if iw <= 0 || ih <= 0 {
		return
	}
	scale := math.Min(float64(w)/iw, float64(h)/ih) * 0.85
	sw, sh := iw*scale, ih*scale

	var op ebiten.DrawImageOptions
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(float64(x)+(float64(w)-sw)/2, float64(y)+(float64(h)-sh)/2)
	screen.DrawImage(blueTickImage, &op)
}

func (g *Game) Update() error {
	if _, err := g.debugui.Update(func(ctx *debugui.Context) error {
		ctx.Window("Debug", image.Rect(bspWidth+2, 2, screenWidth-2, 118), func(layout debugui.ContainerLayout) {
			ctx.SetGridLayout([]int{-1}, nil)
			ctx.Text("Leaves")
			ctx.NumberField(&g.bspLeaves, 1)
			ctx.Checkbox(&g.fairSplit, "Fair split")
			ctx.Button("regenerate").On(func() {
				if err := g.regenerateBSP(); err != nil {
					log.Println(err)
				}
			})
		})
		return nil
	}); err != nil {
		return err
	}

	if !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return nil
	}
	x, y := ebiten.CursorPosition()
	if x >= bspWidth {
		return nil
	}
	for i := range g.divisions {
		d := &g.divisions[i]
		if x >= d.X && x < d.X+d.Width && y >= d.Y && y < d.Y+d.Height {
			clickDivision(d)
			break
		}
	}
	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	for _, d := range g.divisions {
		drawDivision(screen, d)
	}
	g.debugui.Draw(screen)
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return screenWidth, screenHeight
}

func main() {
	ebiten.SetWindowSize(screenWidth*2, screenHeight*2)
	ebiten.SetWindowTitle("BSP subdivisions")
	if err := ebiten.RunGame(&g); err != nil {
		log.Fatal(err)
	}
}
