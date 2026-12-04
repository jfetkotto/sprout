package tui

import (
	"math"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/jfetkotto/sprout/internal/config"
	"github.com/jfetkotto/sprout/internal/design"
)

// growing reports whether a pixel is part of the tree rather than the
// ground or the sky.
func growing(p pixel) bool { return p != pxEmpty && p != pxGround }

func TestTreeReachable(t *testing.T) {
	for y := range treeH {
		for x := range treeW {
			if growing(tree.px[y][x]) && tree.dist[y][x] < 0 {
				t.Errorf("pixel (%d, %d) never grows", x, y)
			}
		}
	}
}

func TestTreeStartsAsSeed(t *testing.T) {
	n := 0
	for y := range treeH {
		for x := range treeW {
			if growing(tree.at(x, y, 0)) {
				n++
				if x != treeX || y != treeBase {
					t.Errorf("frame 0 shows (%d, %d), not the seed", x, y)
				}
			}
		}
	}
	if n != 1 {
		t.Errorf("frame 0 shows %d pixels, want the seed alone", n)
	}
}

func TestTreeGrows(t *testing.T) {
	full := int(math.Ceil(float64(tree.maxDist) / growPerFrame))
	prev := 0
	for f := 0; f <= full; f++ {
		n := 0
		for y := range treeH {
			for x := range treeW {
				shown := growing(tree.at(x, y, f))
				if shown {
					n++
				}
				// Once shown, a pixel stays.
				if f > 0 && growing(tree.at(x, y, f-1)) && !shown {
					t.Fatalf("pixel (%d, %d) disappears at frame %d", x, y, f)
				}
			}
		}
		if n < prev {
			t.Fatalf("frame %d shows fewer pixels than the one before", f)
		}
		prev = n
	}
	if !tree.grown(full) || tree.grown(full-2) {
		t.Errorf("grown at frame %d: %v, at %d: %v", full, tree.grown(full), full-2, tree.grown(full-2))
	}
	// Fully grown, every pixel shows, as wood or leaf as drawn; only leaves
	// change, turning between light and shade.
	for f := full; f < full+30; f++ {
		for y := range treeH {
			for x := range treeW {
				p, got := tree.px[y][x], tree.at(x, y, f)
				leaf := func(p pixel) bool { return p == pxLeaf || p == pxShade }
				if got != p && !(leaf(p) && leaf(got)) {
					t.Fatalf("frame %d: (%d, %d) is %d, drawn as %d", f, x, y, got, p)
				}
			}
		}
	}
}

func TestRenderTree(t *testing.T) {
	m := New(design.Options{}, config.Default())
	rows := strings.Split(m.renderTree(99), "\n")
	if len(rows) != treeRows {
		t.Fatalf("%d rows, want %d", len(rows), treeRows)
	}
	for i, r := range rows {
		if w := ansi.StringWidth(r); w != treeW {
			t.Errorf("row %d is %d wide, want %d", i, w, treeW)
		}
	}
}
