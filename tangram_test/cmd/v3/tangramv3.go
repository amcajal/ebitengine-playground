package main

import (
	"fmt"
	"image"
	"image/color"
	_ "image/png"
	"log"
	"math"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	boardSize   = 300
	pieceWidth  = 100
	pieceHeight = 50
)

// TangramPiece represents a movable piece on the board.
type TangramPiece struct {
	Images      [4]*ebiten.Image // pre-rotated variants: 0=0°, 1=90°, 2=180°, 3=270°
	PixelCaches [4][]byte        // pre-cached RGBA pixel data for each rotation variant (CPU memory)
	X           float64
	Y           float64
	Width       float64 // effective bounding-box width for the current rotation
	Height      float64 // effective bounding-box height for the current rotation
	Rotation    int     // 0, 90, 180 or 270
}

// Game holds the game state.
type Game struct {
	board            *ebiten.Image
	pieceA           TangramPiece  // bottom piece
	pieceB           TangramPiece  // top piece: drawn last, gets drag priority, R rotates this one
	dragTarget       *TangramPiece // which piece is currently being dragged (nil if none)
	dragOffsetX      float64
	dragOffsetY      float64
	collisionPixels  int
	collisionChecked bool // whether a C-check has been performed yet (controls debug text visibility)
	initialized      bool // pixel caches cannot be built before the game loop starts
}

// isInsideBoard checks that a rectangle (px,py,pw,ph) is fully inside the board.
func isInsideBoard(px, py, pw, ph float64) bool {
	return px >= 0 &&
		py >= 0 &&
		px+pw <= boardSize &&
		py+ph <= boardSize
}

// effectiveDims returns the bounding-box dimensions for a given rotation angle.
func effectiveDims(rotation int) (w, h float64) {
	if rotation == 90 || rotation == 270 {
		return pieceHeight, pieceWidth // 50 x 100
	}
	return pieceWidth, pieceHeight // 100 x 50
}

// buildRotatedImage draws src (100x50) onto a new canvas of size (w x h),
// rotated by angle radians clockwise around the source image's centre.
func buildRotatedImage(src *ebiten.Image, w, h int, angle float64) *ebiten.Image {
	dst := ebiten.NewImage(w, h)
	op := &ebiten.DrawImageOptions{}
	// 1. Translate so the source centre sits at the origin.
	op.GeoM.Translate(-pieceWidth/2, -pieceHeight/2)
	// 2. Rotate clockwise (Y-down screen space → Rotate() is CW on screen).
	op.GeoM.Rotate(angle)
	// 3. Translate origin to the centre of the destination canvas.
	op.GeoM.Translate(float64(w)/2, float64(h)/2)
	dst.DrawImage(src, op)
	return dst
}

// buildPixelCaches reads all four rotated images into plain CPU byte slices (RGBA, row-major).
// This avoids GPU→CPU readbacks at collision-check time — see tangram_collision_context.md.
func buildPixelCaches(images [4]*ebiten.Image) [4][]byte {
	var caches [4][]byte
	for i, img := range images {
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		buf := make([]byte, w*h*4)
		img.ReadPixels(buf)
		caches[i] = buf
	}
	return caches
}

// newPiece constructs a TangramPiece from pre-built rotated images, placed at (x, y).
// PixelCaches are intentionally left empty here — they are filled on the first Update() tick,
// because ReadPixels cannot be called before the Ebitengine game loop has started.
func newPiece(images [4]*ebiten.Image, x, y float64) TangramPiece {
	return TangramPiece{
		Images: images,
		X:      x,
		Y:      y,
		Width:  pieceWidth,
		Height: pieceHeight,
	}
}

// rotatePiece attempts a 90° clockwise rotation of p around its centre.
// Silently does nothing if the rotated bounding box would leave the board.
func rotatePiece(p *TangramPiece) {
	newRot := (p.Rotation + 90) % 360
	newW, newH := effectiveDims(newRot)
	// Keep the centre of the bounding box fixed.
	centreX := p.X + p.Width/2
	centreY := p.Y + p.Height/2
	newX := centreX - newW/2
	newY := centreY - newH/2
	if isInsideBoard(newX, newY, newW, newH) {
		p.Rotation = newRot
		p.X = newX
		p.Y = newY
		p.Width = newW
		p.Height = newH
	}
}

// countCollisionPixels returns the number of pixels where both pieces have
// an opaque pixel (alpha > 0) at the same screen coordinate.
// See tangram_collision_context.md for the full rationale.
func countCollisionPixels(a, b *TangramPiece) int {
	// Step 1: AABB intersection — cheap early exit if bounding boxes don't overlap.
	overlapX := math.Max(a.X, b.X)
	overlapY := math.Max(a.Y, b.Y)
	overlapRight := math.Min(a.X+a.Width, b.X+b.Width)
	overlapBottom := math.Min(a.Y+a.Height, b.Y+b.Height)
	if overlapRight <= overlapX || overlapBottom <= overlapY {
		return 0
	}

	// Step 2: Image widths for the current rotation of each piece (needed for cache indexing).
	imgWidthA := int(a.Width)
	imgWidthB := int(b.Width)
	cacheA := a.PixelCaches[a.Rotation/90]
	cacheB := b.PixelCaches[b.Rotation/90]

	// Step 3: Scan only the overlap rectangle, checking alpha on both images.
	count := 0
	for y := int(overlapY); y < int(overlapBottom); y++ {
		for x := int(overlapX); x < int(overlapRight); x++ {
			localAx := x - int(a.X)
			localAy := y - int(a.Y)
			localBx := x - int(b.X)
			localBy := y - int(b.Y)

			// Alpha is the 4th byte (index +3) of each RGBA pixel.
			idxA := (localAy*imgWidthA+localAx)*4 + 3
			idxB := (localBy*imgWidthB+localBx)*4 + 3

			if cacheA[idxA] > 0 && cacheB[idxB] > 0 {
				count++
			}
		}
	}
	return count
}

// NewGame initialises the board and both pieces.
// Run from the tangram_test/ module root so "assets/..." resolves correctly.
func NewGame() *Game {
	f, err := os.Open("assets/rectangle_isosceles_triangle.png")
	if err != nil {
		log.Fatalf("could not open piece image: %v", err)
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		log.Fatalf("could not decode piece image: %v", err)
	}
	original := ebiten.NewImageFromImage(img)

	// Pre-build all four rotations once at startup.
	var images [4]*ebiten.Image
	images[0] = original                                                           // 0°   – 100x50
	images[1] = buildRotatedImage(original, pieceHeight, pieceWidth, math.Pi/2)   // 90°  – 50x100
	images[2] = buildRotatedImage(original, pieceWidth, pieceHeight, math.Pi)     // 180° – 100x50
	images[3] = buildRotatedImage(original, pieceHeight, pieceWidth, 3*math.Pi/2) // 270° – 50x100

	board := ebiten.NewImage(boardSize, boardSize)
	board.Fill(color.RGBA{R: 28, G: 148, B: 15, A: 255})

	return &Game{
		board:  board,
		pieceA: newPiece(images, 50, 75),                                                      // bottom piece
		pieceB: newPiece(images, float64(boardSize-pieceWidth)/2, float64(boardSize-pieceHeight)/2), // top piece, starts centred
	}
}

func (g *Game) Update() error {
	// --- One-time initialisation: build pixel caches now that the GPU is ready ---
	if !g.initialized {
		g.pieceA.PixelCaches = buildPixelCaches(g.pieceA.Images)
		g.pieceB.PixelCaches = buildPixelCaches(g.pieceB.Images)
		g.initialized = true
	}

	// --- R: rotate the top piece (pieceB) ---
	if inpututil.IsKeyJustPressed(ebiten.KeyR) {
		rotatePiece(&g.pieceB)
	}

	// --- C: pixel collision check ---
	if inpututil.IsKeyJustPressed(ebiten.KeyC) {
		g.collisionPixels = countCollisionPixels(&g.pieceA, &g.pieceB)
		g.collisionChecked = true
	}

	// --- Drag & drop ---
	mx, my := ebiten.CursorPosition()
	mxf, myf := float64(mx), float64(my)

	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		if g.dragTarget == nil {
			// pieceB is checked first — it has visual and interaction priority as the top piece.
			for _, p := range []*TangramPiece{&g.pieceB, &g.pieceA} {
				if mxf >= p.X && mxf <= p.X+p.Width &&
					myf >= p.Y && myf <= p.Y+p.Height {
					g.dragTarget = p
					g.dragOffsetX = mxf - p.X
					g.dragOffsetY = myf - p.Y
					break
				}
			}
		} else {
			candidateX := mxf - g.dragOffsetX
			candidateY := myf - g.dragOffsetY
			if isInsideBoard(candidateX, candidateY, g.dragTarget.Width, g.dragTarget.Height) {
				g.dragTarget.X = candidateX
				g.dragTarget.Y = candidateY
			}
		}
	} else {
		g.dragTarget = nil
	}

	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	// Draw the board.
	screen.DrawImage(g.board, nil)

	// Draw pieceA (bottom) then pieceB (top).
	for _, p := range []*TangramPiece{&g.pieceA, &g.pieceB} {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(p.X, p.Y)
		screen.DrawImage(p.Images[p.Rotation/90], op)
	}

	// Debug: show collision result after the first C press.
	if g.collisionChecked {
		ebitenutil.DebugPrint(screen, fmt.Sprintf("Collision: %d px  (press C to recheck)", g.collisionPixels))
	}
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return boardSize, boardSize
}

func main() {
	ebiten.SetWindowSize(boardSize, boardSize)
	ebiten.SetWindowTitle("Tangram v3")
	if err := ebiten.RunGame(NewGame()); err != nil {
		log.Fatal(err)
	}
}
