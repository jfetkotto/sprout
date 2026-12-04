package tui

import (
	"math"
	"slices"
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

func TestRenderScene(t *testing.T) {
	m := New(design.Options{}, config.Default())
	for _, w := range []int{treeW, sceneMaxW} {
		rows := strings.Split(m.renderScene(99, w), "\n")
		if len(rows) != treeRows {
			t.Fatalf("%d rows, want %d", len(rows), treeRows)
		}
		for i, r := range rows {
			if got := ansi.StringWidth(r); got != w {
				t.Errorf("width %d: row %d is %d wide", w, i, got)
			}
		}
	}
}

func TestSceneWidth(t *testing.T) {
	for term, want := range map[int]int{200: sceneMaxW, 62: sceneMaxW, 50: 48, 38: treeW, 20: treeW} {
		if got := sceneWidth(term); got != want {
			t.Errorf("sceneWidth(%d) = %d, want %d", term, got, want)
		}
	}
}

// count returns how many pixels of a scene w wide show p at frame t.
func count(p pixel, t, w int) int {
	n := 0
	for y := range treeH {
		for x := range w {
			if sceneAt(x, y, t, w) == p {
				n++
			}
		}
	}
	return n
}

func TestTreeInFrontOfSky(t *testing.T) {
	ox := (sceneMaxW - treeW) / 2
	inFront, behind := false, false
	for f := range 400 {
		for y := range treeH {
			for x := range treeW {
				p := tree.at(x, y, f)
				if p == pxEmpty {
					continue
				}
				got := sceneAt(x+ox, y, f, sceneMaxW)
				switch {
				case birdAt(x+ox, y, f, sceneMaxW, true):
					// A near bird flies across the tree.
					if got != pxBird {
						t.Fatalf("frame %d: a near bird is behind the tree at (%d, %d)", f, x, y)
					}
					inFront = true
				case got != p:
					t.Fatalf("frame %d: the sky covers the tree at (%d, %d)", f, x, y)
				case birdAt(x+ox, y, f, sceneMaxW, false):
					behind = true // a far bird, hidden by the tree
				}
			}
		}
	}
	if !inFront || !behind {
		t.Errorf("want birds both in front of the tree (%v) and behind it (%v)", inFront, behind)
	}
}

func TestSun(t *testing.T) {
	if count(pxSun, 0, sceneMaxW) == 0 || count(pxRay, 0, sceneMaxW) == 0 {
		t.Error("no sun in a wide scene")
	}
	if count(pxSun, 0, treeW+sunRoom-1) != 0 {
		t.Error("the sun is drawn in a scene too narrow for it")
	}
	// It rises while the tree grows, then stays put.
	top := func(f int) int {
		for y := range treeH {
			for x := range sceneMaxW {
				if sceneAt(x, y, f, sceneMaxW) == pxSun {
					return y
				}
			}
		}
		return -1
	}
	if top(growFrames()) >= top(0) {
		t.Errorf("sun top at %d grown, %d at the start: it should rise", top(growFrames()), top(0))
	}
	if top(growFrames()) != top(growFrames()+40) {
		t.Error("the sun moves after the tree has grown")
	}
	// The rays twinkle.
	if raysAt := func(f int) string {
		var b strings.Builder
		for y := range treeH {
			for x := range sceneMaxW {
				if sceneAt(x, y, f, sceneMaxW) == pxRay {
					b.WriteString("x")
				} else {
					b.WriteString(".")
				}
			}
		}
		return b.String()
	}; raysAt(growFrames()) == raysAt(growFrames()+4) {
		t.Error("the rays do not change")
	}
}

func TestCloudsDrift(t *testing.T) {
	if len(clouds) < 2 {
		t.Fatal("want more than one cloud")
	}
	// Every cloud is whole and in view at the start of a wide scene, and
	// they do not overlap. (Birds may hide some of them on screen.)
	want := 0
	sizes := map[int]bool{}
	heights := map[int]bool{}
	for _, c := range clouds {
		for _, row := range c.shape {
			want += strings.Count(row, "#")
		}
		sizes[len(c.shape[0])*len(c.shape)] = true
		heights[c.y] = true
	}
	got := 0
	for y := range treeH {
		for x := range sceneMaxW {
			if cloudsAt(x, y, 0, sceneMaxW) {
				got++
			}
		}
	}
	if got != want {
		t.Errorf("%d cloud pixels in the first frame, want %d", got, want)
	}
	if len(sizes) != len(clouds) || len(heights) != len(clouds) {
		t.Error("clouds should differ in size and height")
	}
	if count(pxCloud, 0, treeW) == 0 {
		t.Error("no cloud in a narrow scene")
	}
	// Each moves, slowly: one pixel takes several frames.
	for i := range clouds {
		left := func(f int) int {
			for x := range sceneMaxW {
				for y := range treeH {
					if cloudAt(i, x, y, f, sceneMaxW) {
						return x
					}
				}
			}
			return -1
		}
		if left(0) == left(60) {
			t.Errorf("cloud %d does not move", i)
		}
		if left(0) != left(1) {
			t.Errorf("cloud %d drifts a pixel a frame or faster", i)
		}
	}
	// Somewhere along their way they pass over the sun.
	over := false
	for f := range 600 {
		for x := range sceneMaxW {
			for y := range treeH {
				if sunAt(x, y, f, sceneMaxW) == pxSun && cloudsAt(x, y, f, sceneMaxW) {
					over = over || sceneAt(x, y, f, sceneMaxW) == pxCloud
				}
			}
		}
	}
	if !over {
		t.Error("no cloud passes in front of the sun")
	}
}

func TestBirdsFly(t *testing.T) {
	for _, w := range []int{treeW, sceneMaxW} {
		// Somewhere in the first frames every bird is out in the open.
		seen := 0
		for f := range 40 {
			seen = max(seen, count(pxBird, f, w))
		}
		if seen < 3*3 {
			t.Errorf("width %d: at most %d bird pixels in view, want three whole birds", w, seen)
		}
	}
	// They move.
	if birdsAt := func(f int) []int {
		var at []int
		for y := range treeH {
			for x := range sceneMaxW {
				if birdAt(x, y, f, sceneMaxW, true) || birdAt(x, y, f, sceneMaxW, false) {
					at = append(at, y*sceneMaxW+x)
				}
			}
		}
		return at
	}; slices.Equal(birdsAt(10), birdsAt(14)) {
		t.Error("the birds do not move")
	}
}
