package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

// The loading screen grows a tree from a seed while the design elaborates.
// The tree is pixel art drawn with half blocks, two pixels to a terminal
// cell. It is drawn once, finished; each pixel's growth time is its distance
// from the seed through the trunk and branches, so showing the pixels within
// a growing distance makes the trunk rise, the branches spread and the
// canopy fill in from them.

// pixel is what one pixel of the tree is.
type pixel uint8

const (
	pxEmpty pixel = iota
	pxTrunk
	pxLeaf
	pxShade // leaf in shadow
	pxGround
)

const (
	treeW, treeH = 36, 28 // pixels; the art is treeH/2 rows tall
	treeX        = treeW / 2
	treeBase     = 25  // the pixel row the trunk starts from
	growPerFrame = 1.0 // pixels a frame: about 2.5 seconds to grow
	// tipLength is how many pixels behind the growth front are drawn as a
	// green shoot.
	tipLength = 2
)

// sprite is the finished tree with each pixel's growth distance.
type sprite struct {
	px      [treeH][treeW]pixel
	dist    [treeH][treeW]int // -1 for pixels that do not grow (ground, empty)
	maxDist int
}

var tree = newTree()

func newTree() *sprite {
	s := &sprite{}
	set := func(x, y int, p pixel) {
		if x >= 0 && x < treeW && y >= 0 && y < treeH {
			s.px[y][x] = p
		}
	}
	// Ground: a mound of soil.
	for x := treeX - 12; x <= treeX+12; x++ {
		set(x, 26, pxGround)
	}
	for x := treeX - 9; x <= treeX+9; x++ {
		set(x, 27, pxGround)
	}
	// Canopy: overlapping round blobs, lit from the top left.
	blobs := []struct{ x, y, r int }{
		{treeX - 9, 10, 5}, {treeX + 9, 9, 5}, {treeX - 5, 6, 5},
		{treeX + 5, 5, 5}, {treeX, 4, 4}, {treeX, 9, 5},
	}
	for y := range treeH {
		for x := range treeW {
			best, shade := 2.0, false
			for _, b := range blobs {
				dx, dy := float64(x-b.x), float64(y-b.y)
				d := (dx*dx + dy*dy) / float64(b.r*b.r)
				// Strictly inside: a pixel on the circle itself is a lone
				// nub at the top, bottom and sides.
				if d < 1 && d < best {
					best, shade = d, dx+dy > float64(b.r)/2
				}
			}
			if best < 1 {
				if shade {
					set(x, y, pxShade)
				} else {
					set(x, y, pxLeaf)
				}
			}
		}
	}
	s.smoothCanopy()
	// Trunk and branches, drawn over the canopy.
	for y := 21; y <= treeBase; y++ {
		for x := treeX - 1; x <= treeX+1; x++ {
			set(x, y, pxTrunk)
		}
	}
	set(treeX-2, treeBase, pxTrunk) // roots
	set(treeX+2, treeBase, pxTrunk)
	for y := 12; y <= 20; y++ {
		set(treeX-1, y, pxTrunk)
		set(treeX, y, pxTrunk)
	}
	for _, br := range [][4]int{
		{treeX, 18, treeX - 9, 11}, {treeX, 17, treeX + 9, 10},
		{treeX - 1, 14, treeX - 5, 7}, {treeX, 13, treeX + 5, 6},
	} {
		line(br[0], br[1], br[2], br[3], func(x, y int) { set(x, y, pxTrunk) })
	}
	s.measure()
	return s
}

// smoothCanopy removes leaves with fewer than three leafy neighbours, which
// would otherwise stick out of the canopy's outline as single pixels.
func (s *sprite) smoothCanopy() {
	leafy := func(x, y int) bool {
		return x >= 0 && x < treeW && y >= 0 && y < treeH && (s.px[y][x] == pxLeaf || s.px[y][x] == pxShade)
	}
	var drop [][2]int
	for y := range treeH {
		for x := range treeW {
			if !leafy(x, y) {
				continue
			}
			n := 0
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if (dx != 0 || dy != 0) && leafy(x+dx, y+dy) {
						n++
					}
				}
			}
			if n < 3 {
				drop = append(drop, [2]int{x, y})
			}
		}
	}
	for _, p := range drop {
		s.px[p[1]][p[0]] = pxEmpty
	}
}

// line calls f for each pixel of the line from (x0, y0) to (x1, y1)
// (Bresenham).
func line(x0, y0, x1, y1 int, f func(x, y int)) {
	dx, dy := abs(x1-x0), -abs(y1-y0)
	sx, sy := sign(x1-x0), sign(y1-y0)
	err := dx + dy
	for {
		f(x0, y0)
		if x0 == x1 && y0 == y1 {
			return
		}
		if e2 := 2 * err; e2 >= dy {
			err += dy
			x0 += sx
		} else {
			err += dx
			y0 += sy
		}
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}

// measure finds each pixel's growth distance: a breadth-first walk from the
// seed at the foot of the trunk. Wood is walked before leaves where both are
// in reach, so branches lead and leaves follow them.
func (s *sprite) measure() {
	for y := range treeH {
		for x := range treeW {
			s.dist[y][x] = -1
		}
	}
	type pt struct{ x, y int }
	s.dist[treeBase][treeX] = 0
	queue := []pt{{treeX, treeBase}}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		d := s.dist[p.y][p.x]
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				x, y := p.x+dx, p.y+dy
				if x < 0 || x >= treeW || y < 0 || y >= treeH || s.dist[y][x] >= 0 {
					continue
				}
				switch s.px[y][x] {
				case pxEmpty, pxGround:
					continue
				}
				step := 1
				if s.px[y][x] != pxTrunk && s.px[p.y][p.x] == pxTrunk && p.y > 15 {
					step = 6 // no leaves on the lower trunk until it is up
				}
				s.dist[y][x] = d + step
				s.maxDist = max(s.maxDist, d+step)
				queue = append(queue, pt{x, y})
			}
		}
	}
}

// grown reports whether the tree is fully grown at frame t.
func (s *sprite) grown(t int) bool {
	return float64(t)*growPerFrame >= float64(s.maxDist)
}

// at returns what pixel (x, y) shows at frame t: ground always, the rest
// once the growth has reached it, the newest wood as a green shoot, and once
// the tree is grown a few leaves turning in the wind.
func (s *sprite) at(x, y, t int) pixel {
	p := s.px[y][x]
	if p == pxEmpty || p == pxGround {
		return p
	}
	reach := float64(t) * growPerFrame
	d := float64(s.dist[y][x])
	switch {
	case d > reach:
		return pxEmpty
	case p == pxTrunk && d > reach-tipLength && !s.grown(t):
		return pxLeaf
	case s.grown(t) && (p == pxLeaf || p == pxShade) && rustle(x, y, t):
		if p == pxLeaf {
			return pxShade
		}
		return pxLeaf
	}
	return p
}

// rustle picks a few leaves to turn, changing every few frames.
func rustle(x, y, t int) bool {
	h := uint32(x)*73856093 ^ uint32(y)*19349663 ^ uint32(t/3)*83492791
	return h%17 == 0
}

// treeRows is how many terminal rows the tree takes.
const treeRows = treeH / 2

// renderTree draws frame t of the growing tree.
func (m *Model) renderTree(t int) string {
	colours := map[pixel]color.Color{
		pxTrunk:  m.st.treeTrunk,
		pxLeaf:   m.st.treeLeaf,
		pxShade:  m.st.treeShade,
		pxGround: m.st.treeGround,
	}
	var b strings.Builder
	for row := range treeRows {
		if row > 0 {
			b.WriteByte('\n')
		}
		for x := range treeW {
			top, bottom := tree.at(x, 2*row, t), tree.at(x, 2*row+1, t)
			b.WriteString(halfBlock(colours[top], colours[bottom]))
		}
	}
	return b.String()
}

// halfBlock draws two stacked pixels in one cell: the upper half block in
// the top colour over the bottom colour. An empty pixel shows the terminal's
// own background.
func halfBlock(top, bottom color.Color) string {
	st := lipgloss.NewStyle()
	switch {
	case top == nil && bottom == nil:
		return " "
	case bottom == nil:
		return st.Foreground(top).Render("▀")
	case top == nil:
		return st.Foreground(bottom).Render("▄")
	case top == bottom:
		return st.Foreground(top).Render("█")
	}
	return st.Foreground(top).Background(bottom).Render("▀")
}
