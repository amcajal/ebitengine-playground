package internal

import (
	"math/rand"
	"testing"
)

func TestBSP_n1CoversGrid(t *testing.T) {
	divs, err := BSP(Grid{100, 80}, 1, BSPOptions{RNG: rand.New(rand.NewSource(1))})
	if err != nil {
		t.Fatal(err)
	}
	if len(divs) != 1 {
		t.Fatalf("len=%d", len(divs))
	}
	d := divs[0]
	if d.X != 0 || d.Y != 0 || d.Width != 100 || d.Height != 80 || d.Value != 8000 {
		t.Fatalf("division %+v", d)
	}
}

func TestBSP_invalidN(t *testing.T) {
	_, err := BSP(Grid{10, 10}, 0, BSPOptions{})
	if err != ErrInvalidN {
		t.Fatalf("got %v", err)
	}
	_, err = BSP(Grid{10, 10}, MaxBSPSubdivisions+1, BSPOptions{})
	if err != ErrInvalidN {
		t.Fatalf("got %v", err)
	}
}

func TestBSP_partitionInvariants(t *testing.T) {
	grid := Grid{200, 150}
	n := 12
	rng := rand.New(rand.NewSource(42))
	divs, err := BSP(grid, n, BSPOptions{RNG: rng})
	if err != nil {
		t.Fatal(err)
	}
	if len(divs) != n {
		t.Fatalf("len=%d want %d", len(divs), n)
	}

	seenIndex := map[int]bool{}
	totalArea := 0
	for _, d := range divs {
		if d.Index < 0 || d.Index >= len(divs) || seenIndex[d.Index] {
			t.Fatalf("bad index %d", d.Index)
		}
		seenIndex[d.Index] = true
		if d.Value != d.Width*d.Height {
			t.Fatalf("value mismatch %+v", d)
		}
		if d.X < 0 || d.Y < 0 || d.X+d.Width > grid.Width || d.Y+d.Height > grid.Height {
			t.Fatalf("out of bounds %+v", d)
		}
		totalArea += d.Value
	}
	if totalArea != grid.Width*grid.Height {
		t.Fatalf("area %d want %d", totalArea, grid.Width*grid.Height)
	}

	for i := 0; i < len(divs); i++ {
		for j := i + 1; j < len(divs); j++ {
			if overlap(divs[i], divs[j]) {
				t.Fatalf("overlap %d %d", i, j)
			}
		}
	}
}

func TestBSP_earlyStopSmallGrid(t *testing.T) {
	divs, err := BSP(Grid{3, 3}, 50, BSPOptions{
		MinWidth:  2,
		MinHeight: 2,
		RNG:       rand.New(rand.NewSource(1)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(divs) >= 50 {
		t.Fatalf("expected early stop, len=%d", len(divs))
	}
}

func overlap(a, b Division) bool {
	ax2, ay2 := a.X+a.Width, a.Y+a.Height
	bx2, by2 := b.X+b.Width, b.Y+b.Height
	if a.X >= bx2 || b.X >= ax2 || a.Y >= by2 || b.Y >= ay2 {
		return false
	}
	// positive-area overlap (edge-only touch is ok)
	w := min(ax2, bx2) - max(a.X, b.X)
	h := min(ay2, by2) - max(a.Y, b.Y)
	return w > 0 && h > 0
}

func TestBSP_deterministicWithSeed(t *testing.T) {
	opts := BSPOptions{RNG: rand.New(rand.NewSource(99))}
	a, _ := BSP(Grid{120, 90}, 8, opts)
	opts.RNG = rand.New(rand.NewSource(99))
	b, _ := BSP(Grid{120, 90}, 8, opts)
	for i := range a {
		if a[i].X != b[i].X || a[i].Y != b[i].Y || a[i].Width != b[i].Width || a[i].Height != b[i].Height {
			t.Fatalf("mismatch at %d: %+v vs %+v", i, a[i], b[i])
		}
	}
}
