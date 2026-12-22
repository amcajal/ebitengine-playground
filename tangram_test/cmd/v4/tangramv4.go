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
	Image    *ebiten.Image
	X        float64
	Y        float64
	Width    float64 // effective bounding-box width for the current rotation
	Height   float64 // effective bounding-box height for the current rotation
	Rotation int     // 0, 90, 180 or 270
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
	collisionChecked bool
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

// drawPiece draws p onto screen, rotating the original image around its own centre
// so that it fills its current bounding box correctly.
func drawPiece(screen *ebiten.Image, p *TangramPiece) {
	imgW := float64(p.Image.Bounds().Dx())
	imgH := float64(p.Image.Bounds().Dy())

	// Centre of the piece's bounding box on screen.
	centerX := p.X + p.Width/2
	centerY := p.Y + p.Height/2

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(-imgW/2, -imgH/2)                          // 1. move image centre to origin
	op.GeoM.Rotate(float64(p.Rotation) * math.Pi / 180)          // 2. rotate clockwise
	op.GeoM.Translate(centerX, centerY)                           // 3. place on screen
	screen.DrawImage(p.Image, op)
}

// buildRotatedImageOnDemand creates a temporary *ebiten.Image of the source rotated to
// match the given rotation. Used only during collision checks — not stored.
func buildRotatedImageOnDemand(src *ebiten.Image, rotation int) *ebiten.Image {
	w, h := effectiveDims(rotation)
	dst := ebiten.NewImage(int(w), int(h))
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(-pieceWidth/2, -pieceHeight/2)
	op.GeoM.Rotate(float64(rotation) * math.Pi / 180)
	op.GeoM.Translate(w/2, h/2)
	dst.DrawImage(src, op)
	return dst
}

// rotatePiece attempts a 90° clockwise rotation of p around its centre.
// Silently does nothing if the rotated bounding box would leave the board.
func rotatePiece(p *TangramPiece) {
	newRot := (p.Rotation + 90) % 360
	newW, newH := effectiveDims(newRot)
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

// OverlapRect is the axis-aligned rectangle that bounds the intersection of two pieces.
// --- FUTURE SWAP POINT ---
// When free rotation is added, replace this type with a polygon ([]Vec2 or similar)
// and replace computeOverlapRegion with Sutherland-Hodgman. The pixel-scan loop in
// countCollisionPixels will also need a point-in-polygon guard, but nothing else changes.
type OverlapRect struct {
	MinX, MinY, MaxX, MaxY float64
}

// computeOverlapRegion returns the AABB intersection of the two pieces' bounding boxes.
// --- FUTURE SWAP POINT ---
// Replace this function with Sutherland-Hodgman when free rotation is introduced.
func computeOverlapRegion(a, b *TangramPiece) (OverlapRect, bool) {
	r := OverlapRect{
		MinX: math.Max(a.X, b.X),
		MinY: math.Max(a.Y, b.Y),
		MaxX: math.Min(a.X+a.Width, b.X+b.Width),
		MaxY: math.Min(a.Y+a.Height, b.Y+b.Height),
	}
	return r, r.MaxX > r.MinX && r.MaxY > r.MinY
}

// countCollisionPixels returns the number of pixels where both pieces have
// an opaque pixel (alpha > 0) at the same screen coordinate.
// Rotated images are built on demand and not stored after the check.
// See tangram_collision_context.md for the full rationale.
func countCollisionPixels(a, b *TangramPiece) int {
	// Step 1: Compute the overlap region (currently AABB; Sutherland-Hodgman when free rotation lands).
	overlap, ok := computeOverlapRegion(a, b)
	if !ok {
		return 0
	}

	// Step 2: Build rotated images for the current rotation of each piece and read their pixels.
	imgA := buildRotatedImageOnDemand(a.Image, a.Rotation)
	wA := imgA.Bounds().Dx()
	pixA := make([]byte, wA*imgA.Bounds().Dy()*4)
	imgA.ReadPixels(pixA)

	imgB := buildRotatedImageOnDemand(b.Image, b.Rotation)
	wB := imgB.Bounds().Dx()
	pixB := make([]byte, wB*imgB.Bounds().Dy()*4)
	imgB.ReadPixels(pixB)

	// Step 3: Scan only the overlap region, checking alpha on both images.
	count := 0
	for y := int(overlap.MinY); y < int(overlap.MaxY); y++ {
		for x := int(overlap.MinX); x < int(overlap.MaxX); x++ {
			localAx := x - int(a.X)
			localAy := y - int(a.Y)
			localBx := x - int(b.X)
			localBy := y - int(b.Y)

			// Alpha is the 4th byte (index +3) of each RGBA pixel.
			idxA := (localAy*wA+localAx)*4 + 3
			idxB := (localBy*wB+localBx)*4 + 3

			if pixA[idxA] > 0 && pixB[idxB] > 0 {
				count++
			}
		}
	}
	return count
}

func newPiece(img *ebiten.Image, x, y float64) TangramPiece {
	return TangramPiece{
		Image:  img,
		X:      x,
		Y:      y,
		Width:  pieceWidth,
		Height: pieceHeight,
	}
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

	board := ebiten.NewImage(boardSize, boardSize)
	board.Fill(color.RGBA{R: 28, G: 148, B: 15, A: 255})

	return &Game{
		board:  board,
		pieceA: newPiece(original, 50, 75),
		pieceB: newPiece(original, float64(boardSize-pieceWidth)/2, float64(boardSize-pieceHeight)/2),
	}
}

func (g *Game) Update() error {
	// --- R: rotate the top piece (pieceB) ---
	if inpututil.IsKeyJustPressed(ebiten.KeyR) {
		rotatePiece(&g.pieceB)
	}

	// --- C: pixel collision check (on demand) ---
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
	drawPiece(screen, &g.pieceA)
	drawPiece(screen, &g.pieceB)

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
	ebiten.SetWindowTitle("Tangram v4")
	if err := ebiten.RunGame(NewGame()); err != nil {
		log.Fatal(err)
	}
}
