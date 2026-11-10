package internal

import (
	"errors"
	"image/color"
	"math/rand"
	"sort"
	"time"
)

// MaxBSPSubdivisions is the maximum allowed number of leaf subdivisions.
const MaxBSPSubdivisions = 50

// Grid describes the partition space in pixels/cells: usable area is [0, Width) × [0, Height).
type Grid struct {
	Width, Height int
}

// Division is one leaf rectangle after BSP, with top-left (X, Y), size (Width, Height),
// Y increasing downward and X increasing to the right.
type Division struct {
	X, Y          int
	Width, Height int
	Index         int
	Value         int
	Color         color.RGBA
	State         int
}

// BSPOptions configures BSP. Zero value is valid; defaults are applied inside BSP.
type BSPOptions struct {
	FairSplit           bool
	MinWidth, MinHeight int
	RNG                 *rand.Rand
}

// ErrInvalidN is returned when n is outside [1, MaxBSPSubdivisions].
var ErrInvalidN = errors.New("bsp: n must be between 1 and MaxBSPSubdivisions")

// ErrInvalidGrid is returned when the grid has non-positive width or height.
var ErrInvalidGrid = errors.New("bsp: grid width and height must be positive")

type rect struct {
	x, y, w, h int
}

func (r rect) area() int { return r.w * r.h }

func (r rect) canSplitVert(minW int) bool  { return r.w >= 2*minW }
func (r rect) canSplitHoriz(minH int) bool { return r.h >= 2*minH }

func (r rect) splittable(minW, minH int) bool {
	return r.canSplitVert(minW) || r.canSplitHoriz(minH)
}

// BSP partitions grid into up to n leaf rectangles using n-1 splits.
// If n is 1, the result is a single division covering the full grid.
// If fewer than n leaves are possible (minimum size limits), it returns len < n with no error.
// n outside [1, MaxBSPSubdivisions] returns ErrInvalidN.
func BSP(grid Grid, n int, opts BSPOptions) ([]Division, error) {
	if n < 1 || n > MaxBSPSubdivisions {
		return nil, ErrInvalidN
	}
	if grid.Width <= 0 || grid.Height <= 0 {
		return nil, ErrInvalidGrid
	}

	minW, minH := opts.MinWidth, opts.MinHeight
	if minW <= 0 {
		minW = 1
	}
	if minH <= 0 {
		minH = 1
	}

	rng := opts.RNG
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}

	leaves := []rect{{0, 0, grid.Width, grid.Height}}

	for len(leaves) < n {
		splittable := make([]int, 0, len(leaves))
		for i, leaf := range leaves {
			if leaf.splittable(minW, minH) {
				splittable = append(splittable, i)
			}
		}
		if len(splittable) == 0 {
			break
		}

		idx := pickLeafIndex(leaves, splittable, opts.FairSplit, rng)
		leaf := leaves[idx]

		left, right, ok := splitLeaf(leaf, minW, minH, rng)
		if !ok {
			break
		}

		leaves = append(leaves[:idx], leaves[idx+1:]...)
		leaves = append(leaves, left, right)
	}

	return divisionsFromLeaves(leaves), nil
}

func pickLeafIndex(leaves []rect, splittable []int, fair bool, rng *rand.Rand) int {
	if !fair {
		return splittable[rng.Intn(len(splittable))]
	}
	best := splittable[0]
	bestArea := leaves[best].area()
	for _, i := range splittable[1:] {
		if a := leaves[i].area(); a > bestArea {
			bestArea = a
			best = i
		}
	}
	return best
}

func splitLeaf(leaf rect, minW, minH int, rng *rand.Rand) (a, b rect, ok bool) {
	canV := leaf.canSplitVert(minW)
	canH := leaf.canSplitHoriz(minH)
	if !canV && !canH {
		return rect{}, rect{}, false
	}

	vertical := false
	switch {
	case canV && canH:
		vertical = rng.Intn(2) == 0
	case canV:
		vertical = true
	default:
		vertical = false
	}

	if vertical {
		lo, hi := minW, leaf.w-minW
		w1 := lo + rng.Intn(hi-lo+1)
		left := rect{leaf.x, leaf.y, w1, leaf.h}
		right := rect{leaf.x + w1, leaf.y, leaf.w - w1, leaf.h}
		return left, right, true
	}

	lo, hi := minH, leaf.h-minH
	h1 := lo + rng.Intn(hi-lo+1)
	top := rect{leaf.x, leaf.y, leaf.w, h1}
	bottom := rect{leaf.x, leaf.y + h1, leaf.w, leaf.h - h1}
	return top, bottom, true
}

func divisionsFromLeaves(leaves []rect) []Division {
	n := len(leaves)
	out := make([]Division, n)
	for i, leaf := range leaves {
		out[i] = Division{
			X:      leaf.x,
			Y:      leaf.y,
			Width:  leaf.w,
			Height: leaf.h,
			Index:  i,
			Value:  leaf.area(),
		}
	}
	assignAreaColors(out)
	return out
}

var (
	colorRed    = color.RGBA{0xe5, 0x39, 0x35, 0xff}
	colorOrange = color.RGBA{0xfb, 0x8c, 0x00, 0xff}
	colorYellow = color.RGBA{0xff, 0xeb, 0x3b, 0xff}
	colorGreen  = color.RGBA{0x43, 0xa0, 0x47, 0xff}
)

// assignAreaColors maps leaf area to four fixed colors: smallest quartile red, largest green.
func assignAreaColors(divs []Division) {
	n := len(divs)
	if n == 0 {
		return
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool {
		return divs[order[i]].Value < divs[order[j]].Value
	})
	for rank, idx := range order {
		divs[idx].Color = areaDifficultyColor(rank, n)
	}
}

func areaDifficultyColor(rank, n int) color.RGBA {
	if n <= 0 {
		return colorRed
	}
	bucket := rank * 4 / n
	if bucket > 3 {
		bucket = 3
	}
	switch bucket {
	case 0:
		return colorRed
	case 1:
		return colorOrange
	case 2:
		return colorYellow
	default:
		return colorGreen
	}
}
