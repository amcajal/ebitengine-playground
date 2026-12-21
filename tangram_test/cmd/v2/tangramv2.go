package main

import (
	"image"
	"image/color"
	_ "image/png"
	"log"
	"math"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	boardSize   = 300
	pieceWidth  = 100
	pieceHeight = 50
)

// TangramPiece represents a movable piece on the board.
type TangramPiece struct {
	Images   [4]*ebiten.Image // pre-rotated variants: index 0=0°, 1=90°, 2=180°, 3=270°
	X        float64
	Y        float64
	Width    float64 // effective bounding-box width for the current rotation
	Height   float64 // effective bounding-box height for the current rotation
	Rotation int     // 0, 90, 180 or 270
}

// Game holds the game state.
type Game struct {
	board       *ebiten.Image
	piece       TangramPiece
	isDragging  bool
	dragOffsetX float64
	dragOffsetY float64
}

// isInsideBoard checks that a rectangle (px,py,pw,ph) is fully inside the board.
func isInsideBoard(px, py, pw, ph float64) bool {
	return px >= 0 &&
		py >= 0 &&
		px+pw <= boardSize &&
		py+ph <= boardSize
}

// effectiveDims returns the bounding-box size for a given rotation angle.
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

// NewGame initialises the board and piece.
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
	images[0] = original                                                                     // 0°   – 100x50
	images[1] = buildRotatedImage(original, pieceHeight, pieceWidth, math.Pi/2)             // 90°  – 50x100
	images[2] = buildRotatedImage(original, pieceWidth, pieceHeight, math.Pi)               // 180° – 100x50
	images[3] = buildRotatedImage(original, pieceHeight, pieceWidth, 3*math.Pi/2)           // 270° – 50x100

	board := ebiten.NewImage(boardSize, boardSize)
	board.Fill(color.RGBA{R: 28, G: 148, B: 15, A: 255})

	return &Game{
		board: board,
		piece: TangramPiece{
			Images:   images,
			X:        float64(boardSize-pieceWidth) / 2,  // 100
			Y:        float64(boardSize-pieceHeight) / 2, // 125
			Width:    pieceWidth,
			Height:   pieceHeight,
			Rotation: 0,
		},
	}
}

func (g *Game) Update() error {
	// --- Rotation (R key, single press) ---
	if inpututil.IsKeyJustPressed(ebiten.KeyR) {
		newRot := (g.piece.Rotation + 90) % 360
		newW, newH := effectiveDims(newRot)
		// Keep the piece centre fixed; recompute top-left for the new bounding box.
		centreX := g.piece.X + g.piece.Width/2
		centreY := g.piece.Y + g.piece.Height/2
		newX := centreX - newW/2
		newY := centreY - newH/2
		// Only apply if the rotated piece stays fully inside the board.
		if isInsideBoard(newX, newY, newW, newH) {
			g.piece.Rotation = newRot
			g.piece.X = newX
			g.piece.Y = newY
			g.piece.Width = newW
			g.piece.Height = newH
		}
		// If blocked: silently ignore — piece stays where it is.
	}

	// --- Drag & drop ---
	mx, my := ebiten.CursorPosition()
	mxf, myf := float64(mx), float64(my)

	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		if !g.isDragging {
			// Start drag only when cursor is inside the current bounding box.
			if mxf >= g.piece.X && mxf <= g.piece.X+g.piece.Width &&
				myf >= g.piece.Y && myf <= g.piece.Y+g.piece.Height {
				g.isDragging = true
				g.dragOffsetX = mxf - g.piece.X
				g.dragOffsetY = myf - g.piece.Y
			}
		} else {
			candidateX := mxf - g.dragOffsetX
			candidateY := myf - g.dragOffsetY
			if isInsideBoard(candidateX, candidateY, g.piece.Width, g.piece.Height) {
				g.piece.X = candidateX
				g.piece.Y = candidateY
			}
		}
	} else {
		g.isDragging = false
	}

	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	// Draw the board.
	screen.DrawImage(g.board, nil)

	// Draw the pre-rotated piece image; no rotation math needed here.
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(g.piece.X, g.piece.Y)
	screen.DrawImage(g.piece.Images[g.piece.Rotation/90], op)
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return boardSize, boardSize
}

func main() {
	ebiten.SetWindowSize(boardSize, boardSize)
	ebiten.SetWindowTitle("Tangram v2")
	if err := ebiten.RunGame(NewGame()); err != nil {
		log.Fatal(err)
	}
}
