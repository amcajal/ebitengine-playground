package main

import (
	"image"
	"image/color"
	_ "image/png"
	"log"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
)

const (
	boardSize   = 300
	pieceWidth  = 100
	pieceHeight = 50
)

// TangramPiece represents a movable piece on the board.
type TangramPiece struct {
	Image  *ebiten.Image
	X      float64
	Y      float64
	Width  float64
	Height float64
}

// Game holds the game state.
type Game struct {
	board       *ebiten.Image
	piece       TangramPiece
	isDragging  bool
	dragOffsetX float64
	dragOffsetY float64
}

// isInsideBoard checks that the piece (at candidate position) is fully contained within the board.
func isInsideBoard(px, py, pw, ph float64) bool {
	return px >= 0 &&
		py >= 0 &&
		px+pw <= boardSize &&
		py+ph <= boardSize
}

// NewGame initialises the board and piece.
// Run the binary (or `go run ./cmd/v1/`) from the tangram_test/ module root so that
// the relative path "assets/rectangle_isosceles_triangle.png" resolves correctly.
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
	pieceImg := ebiten.NewImageFromImage(img)

	board := ebiten.NewImage(boardSize, boardSize)
	board.Fill(color.Black)

	return &Game{
		board: board,
		piece: TangramPiece{
			Image:  pieceImg,
			X:      float64(boardSize-pieceWidth) / 2,  // 100
			Y:      float64(boardSize-pieceHeight) / 2, // 125
			Width:  pieceWidth,
			Height: pieceHeight,
		},
	}
}

func (g *Game) Update() error {
	mx, my := ebiten.CursorPosition()
	mxf, myf := float64(mx), float64(my)

	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		if !g.isDragging {
			// Start drag only if the cursor is inside the piece.
			if mxf >= g.piece.X && mxf <= g.piece.X+g.piece.Width &&
				myf >= g.piece.Y && myf <= g.piece.Y+g.piece.Height {
				g.isDragging = true
				g.dragOffsetX = mxf - g.piece.X
				g.dragOffsetY = myf - g.piece.Y
			}
		} else {
			// Compute candidate position and validate with AABB before updating.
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
	// Draw the black board.
	screen.DrawImage(g.board, nil)

	// Draw the piece at its current position.
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(g.piece.X, g.piece.Y)
	screen.DrawImage(g.piece.Image, op)
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return boardSize, boardSize
}

func main() {
	ebiten.SetWindowSize(boardSize, boardSize)
	ebiten.SetWindowTitle("Tangram v1")
	if err := ebiten.RunGame(NewGame()); err != nil {
		log.Fatal(err)
	}
}
