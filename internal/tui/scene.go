package tui

import (
	"image/color"
	"math"
	"strings"
)

// The loading screen's scene: the growing tree, with a sun rising behind it
// on the right, birds flapping across the sky and a cloud drifting by. Like
// the tree it is pixel art, two pixels to a terminal cell; the tree is in
// front, then the birds, then the cloud, which passes over the sun.

const (
	pxSun pixel = pxGround + 1 + iota
	pxRay
	pxBird
	pxCloud
)

const (
	sceneMaxW = 60 // pixels, and so columns
	// sunRoom is how much wider than the tree the scene must be for the
	// sun to fit beside the canopy.
	sunRoom = 16
	sunR    = 3
)

// sceneWidth is the width of the scene for a terminal w columns wide: as
// wide as fits, up to sceneMaxW, and never narrower than the tree.
func sceneWidth(w int) int {
	return max(min(w-2, sceneMaxW), treeW)
}

// sceneAt returns what pixel (x, y) of a scene w pixels wide shows at frame
// t.
func sceneAt(x, y, t, w int) pixel {
	if tx := x - (w-treeW)/2; tx >= 0 && tx < treeW {
		if p := tree.at(tx, y, t); p != pxEmpty {
			return p
		}
	}
	if birdAt(x, y, t, w) {
		return pxBird
	}
	if cloudAt(x, y, t, w) {
		return pxCloud
	}
	if w >= treeW+sunRoom {
		return sunAt(x, y, t, w)
	}
	return pxEmpty
}

// growFrames is how many frames the tree takes to grow.
func growFrames() int {
	return int(math.Ceil(float64(tree.maxDist) / growPerFrame))
}

// sunAt draws the sun: a disc in the upper right that rises from low in the
// sky to its height as the tree grows, with rays that twinkle between
// straight and diagonal every few frames.
func sunAt(x, y, t, w int) pixel {
	cx := w - 8
	low, high := 12, 5
	cy := low - (low-high)*min(t, growFrames())/growFrames()
	dx, dy := x-cx, y-cy
	if dx*dx+dy*dy <= sunR*sunR+1 {
		return pxSun
	}
	straight := (t/4)%2 == 0
	for _, d := range []int{sunR + 2, sunR + 3} {
		if straight && ((dx == 0 && abs(dy) == d) || (dy == 0 && abs(dx) == d)) {
			return pxRay
		}
		if !straight && abs(dx) == abs(dy) && abs(dx) == d-1 {
			return pxRay
		}
	}
	return pxEmpty
}

// birds fly left to right across the sky, each at its own height, speed
// and starting point, bobbing a little as they go.
var birds = []struct {
	y          int
	start, vel float64
}{
	{3, 0, 0.9},
	{7, 22, 0.6},
	{4, 41, 0.75},
}

// birdAt reports whether a bird is at (x, y). A bird is three pixels in a
// "v" with its wings up or a "^" with them down, flapping every two frames.
func birdAt(x, y, t, w int) bool {
	span := float64(w + 8) // birds fly off one side and back on the other
	for i, b := range birds {
		bx := int(math.Mod(b.start+float64(t)*b.vel, span)) - 4
		by := b.y + int(math.Round(math.Sin(float64(t+3*i)/5)))
		dx, dy := x-bx, y-by
		if dx < 0 || dx > 2 || dy < 0 || dy > 1 {
			continue
		}
		up := (t/2+i)%2 == 0
		if up && ((dy == 0 && dx != 1) || (dy == 1 && dx == 1)) {
			return true
		}
		if !up && ((dy == 0 && dx == 1) || (dy == 1 && dx != 1)) {
			return true
		}
	}
	return false
}

// cloud is the cloud's shape, a pixel to a character.
var cloud = []string{
	"   ####   ",
	" ######## ",
	"##########",
}

const (
	cloudY     = 2    // its top row
	cloudSpeed = 0.15 // pixels a frame: slower than any bird
)

// cloudAt reports whether the cloud covers (x, y) at frame t. It drifts left
// to right, off one side and back on the other, starting near the left so
// it is in view from the first frame.
func cloudAt(x, y, t, w int) bool {
	cw := len(cloud[0])
	span := float64(w + cw)
	cx := int(math.Mod(float64(w/5+cw)+float64(t)*cloudSpeed, span)) - cw
	dx, dy := x-cx, y-cloudY
	return dy >= 0 && dy < len(cloud) && dx >= 0 && dx < cw && cloud[dy][dx] == '#'
}

// renderScene draws frame t of the scene, w pixels (columns) wide.
func (m *Model) renderScene(t, w int) string {
	colours := map[pixel]color.Color{
		pxTrunk:  m.st.treeTrunk,
		pxLeaf:   m.st.treeLeaf,
		pxShade:  m.st.treeShade,
		pxGround: m.st.treeGround,
		pxSun:    m.st.skySun,
		pxRay:    m.st.skyRays,
		pxBird:   m.st.skyBird,
		pxCloud:  m.st.skyCloud,
	}
	var b strings.Builder
	for row := range treeRows {
		if row > 0 {
			b.WriteByte('\n')
		}
		for x := range w {
			top, bottom := sceneAt(x, 2*row, t, w), sceneAt(x, 2*row+1, t, w)
			b.WriteString(halfBlock(colours[top], colours[bottom]))
		}
	}
	return b.String()
}
