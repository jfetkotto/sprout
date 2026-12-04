// Package schematic lays out a node's netlist (hier.Schematic) as a
// drawing on a grid of terminal cells: ports and cells in columns from left
// to right as signals flow, with wires routed between them.
//
// The layout is layered, as Sugiyama's method lays out graphs. Every
// object gets a column (its layer) one past the furthest of the objects
// driving it, so signals flow left to right; feedback, which always passes
// through a flip-flop in synchronous logic, is cut at the flop's output.
// A wire that skips columns passes through each one in a row reserved for
// it, so wires only ever run between neighbouring columns, each net on a
// vertical track of its own in the channel between them. Feedback wires
// drop to a lane of their own under the drawing and run back left along it.
package schematic

import (
	"slices"

	"github.com/jfetkotto/sprout/internal/hier"
)

// Class says what a glyph of the drawing is part of, which the browser
// colours.
type Class uint8

const (
	Blank Class = iota
	Wire
	Box   // the outline of an instance or block
	Flop  // the outline of a flip-flop
	Cloud // the outline of a logic cloud
	Port  // a port's arrow
	Name  // an instance, register, logic or port name
	Label // a module name or type
	PinName
)

// Glyph is one cell of the drawing.
type Glyph struct {
	R     rune
	Class Class
	// Obj is the object the glyph belongs to, plus one; 0 for none.
	Obj int
	// Net is the net a wire glyph carries, plus one, and Net2 the second
	// where two cross; 0 for none.
	Net, Net2 int
	// Pin is the pin a glyph of a cell's pin name or edge is part of: k+1
	// for input k, -(k+1) for output k, and 0 for none.
	Pin int
}

// Net is one signal of the drawing, with the objects it joins.
type Net struct {
	Name string
	// Drivers are where it comes from: an input port, or a cell's output.
	// Loads are where it goes: a cell's input, or an output port.
	Drivers, Loads []End
	// Labels are where its name can be written along its wire in a text
	// drawing, at most one to a horizontal run: the first cell of a space,
	// the name and a space, over its wire and no other, with plain wire
	// either side.
	Labels []Point
}

// Point is a grid cell.
type Point struct{ X, Y int }

// End is one object a net joins: object Obj, through its pin Pin (an index
// into the cell's In or Out, as Out says); a port's Pin is 0.
type End struct {
	Obj int
	Pin int
	Out bool
}

// Object is a port or cell as drawn.
type Object struct {
	Port *hier.SchPort // for a port
	Cell *hier.Cell    // for a cell
	// X, Y, W and H are its box on the drawing.
	X, Y, W, H int
}

// Drawing is a laid-out schematic.
type Drawing struct {
	W, H int
	grid [][]Glyph
	// Objects are the ports and cells, column by column from the left, and
	// top to bottom within a column.
	Objects []Object
	// Nets are the signals, indexed as Glyph.Net counts them.
	Nets []Net
}

// NetNamed returns the index of the net called name, or -1.
func (d *Drawing) NetNamed(name string) int {
	for i, n := range d.Nets {
		if n.Name == name {
			return i
		}
	}
	return -1
}

// NetsAt returns the nets of the wire at (x, y).
func (d *Drawing) NetsAt(x, y int) []int {
	g := d.At(x, y)
	var out []int
	for _, n := range []int{g.Net, g.Net2} {
		if n > 0 {
			out = append(out, n-1)
		}
	}
	return out
}

// At returns the glyph at (x, y), a blank one off the drawing.
func (d *Drawing) At(x, y int) Glyph {
	if y < 0 || y >= d.H || x < 0 || x >= d.W {
		return Glyph{R: ' '}
	}
	return d.grid[y][x]
}

// ObjectAt returns the index of the object whose box holds (x, y), or -1:
// a click anywhere on a cloud, its scalloped corners included, picks it.
func (d *Drawing) ObjectAt(x, y int) int {
	for i, o := range d.Objects {
		if x >= o.X && x < o.X+o.W && y >= o.Y && y < o.Y+o.H {
			return i
		}
	}
	return -1
}

type nodeKind uint8

const (
	nodeCell nodeKind = iota
	nodeInPort
	nodeOutPort
	nodeDummy
)

// node is an object, or a reserved row for a wire passing a column, in the
// layout.
type node struct {
	kind  nodeKind
	port  *hier.SchPort
	cell  *hier.Cell
	net   string // a dummy's net
	layer int
	pos   float64 // for ordering within the layer
	x, y  int
	w, h  int
	in    []pin
	out   []pin
	// draw draws the node in text, svg in vector graphics: a node is shaped
	// for one or the other.
	draw func(c *canvas, x, y, obj int)
	svg  func(b *svgWriter, x, y, obj int)
}

// pin is where a wire meets a node: its row (dy), and for an output the
// column of the outline it leaves from (dx), so a node narrower than its
// column has the wire run on to the column's edge.
type pin struct {
	dy, dx int
	nets   []string
}

type term struct {
	n   *node
	pin int
}

type net struct {
	name    string
	sources []term
	sinks   []term
}

// Layout lays out s for a terminal, a character to a grid cell.
func Layout(s *hier.Schematic) *Drawing {
	l := newLayout(s, textShapes)
	return l.draw()
}

// shapes sizes the nodes for one kind of drawing, and spaces them.
type shapes struct {
	port func(*hier.SchPort) *node
	cell func(*hier.Cell) *node
	// gap is the rows between a cell and the node above it, minChan the
	// least width of a channel between columns.
	gap, minChan int
}

var textShapes = shapes{port: portNode, cell: cellNode, gap: 1, minChan: 4}

// newLayout places the nodes of s, shaped by sh: everything but the wires.
func newLayout(s *hier.Schematic, sh shapes) *layout {
	l := &layout{nets: map[string]*net{}, sh: sh}
	l.build(s)
	l.assignLayers()
	l.addDummies()
	l.order()
	l.place()
	return l
}

type layout struct {
	sh     shapes
	nodes  []*node
	nets   map[string]*net
	names  []string // nets in the order first seen, for stable output
	layers [][]*node
	// routes are how each net is wired, worked out by addDummies; a net
	// with nothing at one end has none.
	routes map[string]*route
}

func (l *layout) netFor(name string) *net {
	n := l.nets[name]
	if n == nil {
		n = &net{name: name}
		l.nets[name] = n
		l.names = append(l.names, name)
	}
	return n
}

func (l *layout) build(s *hier.Schematic) {
	for i := range s.Ports {
		p := &s.Ports[i]
		l.nodes = append(l.nodes, l.sh.port(p))
	}
	for _, c := range s.Cells {
		l.nodes = append(l.nodes, l.sh.cell(c))
	}
	for _, n := range l.nodes {
		for i, p := range n.out {
			for _, name := range p.nets {
				nt := l.netFor(name)
				nt.sources = append(nt.sources, term{n, i})
			}
		}
		for i, p := range n.in {
			for _, name := range p.nets {
				nt := l.netFor(name)
				nt.sinks = append(nt.sinks, term{n, i})
			}
		}
	}
}

// assignLayers puts input ports in the first column, output ports in the
// last, and each cell one column past the furthest cell driving it.
func (l *layout) assignLayers() {
	idx := map[*node]int{}
	for i, n := range l.nodes {
		idx[n] = i
	}
	type edge struct{ from, to int }
	var comb, fromFlop []edge
	seen := map[edge]bool{}
	for _, name := range l.names {
		nt := l.nets[name]
		for _, s := range nt.sources {
			for _, k := range nt.sinks {
				e := edge{idx[s.n], idx[k.n]}
				if e.from == e.to || seen[e] || k.n.kind == nodeOutPort || s.n.kind == nodeInPort {
					continue
				}
				seen[e] = true
				if s.n.cell != nil && s.n.cell.Kind == hier.CellFlop {
					fromFlop = append(fromFlop, e)
				} else {
					comb = append(comb, e)
				}
			}
		}
	}
	adj := make([][]int, len(l.nodes))
	// Combinational edges first, dropping any that close a loop: there
	// should be none in synchronous logic, but a latch or a mistake can.
	reaches := func(from, to int) bool {
		seenN := make([]bool, len(l.nodes))
		stack := []int{from}
		for len(stack) > 0 {
			v := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if v == to {
				return true
			}
			if seenN[v] {
				continue
			}
			seenN[v] = true
			stack = append(stack, adj[v]...)
		}
		return false
	}
	for _, e := range append(comb, fromFlop...) {
		if !reaches(e.to, e.from) {
			adj[e.from] = append(adj[e.from], e.to)
		}
	}
	// Longest path from the inputs.
	indeg := make([]int, len(l.nodes))
	for _, outs := range adj {
		for _, t := range outs {
			indeg[t]++
		}
	}
	var queue []int
	for i, n := range l.nodes {
		n.layer = 0
		if n.kind == nodeCell {
			n.layer = 1
		}
		if indeg[i] == 0 {
			queue = append(queue, i)
		}
	}
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		for _, t := range adj[v] {
			l.nodes[t].layer = max(l.nodes[t].layer, l.nodes[v].layer+1)
			if indeg[t]--; indeg[t] == 0 {
				queue = append(queue, t)
			}
		}
	}
	last := 1
	for _, n := range l.nodes {
		if n.kind == nodeCell {
			last = max(last, n.layer+1)
		}
	}
	for _, n := range l.nodes {
		if n.kind == nodeOutPort {
			n.layer = last
		}
	}
}

// route is how a net is wired: lo is the column of its main driver, hi of
// its furthest sink to the right; back holds the terminals it reaches by
// the lane underneath.
type route struct {
	lo, hi  int
	dummies map[int]*node
	back    []term // sinks left of or level with the driver, and stray sources
	backSrc []term
}

// addDummies works out each net's route and reserves a row for it in each
// column it passes without stopping.
func (l *layout) addDummies() {
	l.routes = map[string]*route{}
	for _, name := range l.names {
		nt := l.nets[name]
		if len(nt.sources) == 0 || len(nt.sinks) == 0 {
			continue
		}
		r := &route{lo: nt.sources[0].n.layer, dummies: map[int]*node{}}
		for _, s := range nt.sources {
			r.lo = min(r.lo, s.n.layer)
		}
		r.hi = r.lo
		for _, k := range nt.sinks {
			if k.n.layer > r.lo {
				r.hi = max(r.hi, k.n.layer)
			} else {
				r.back = append(r.back, k)
			}
		}
		for _, s := range nt.sources {
			if s.n.layer > r.lo && s.n.layer >= r.hi {
				r.backSrc = append(r.backSrc, s)
			}
		}
		for layer := r.lo + 1; layer < r.hi; layer++ {
			d := &node{kind: nodeDummy, net: name, layer: layer, h: 1,
				in: []pin{{nets: []string{name}}}, out: []pin{{nets: []string{name}}}}
			r.dummies[layer] = d
			l.nodes = append(l.nodes, d)
		}
		l.routes[name] = r
	}
	last := 0
	for _, n := range l.nodes {
		last = max(last, n.layer)
	}
	l.layers = make([][]*node, last+1)
	for _, n := range l.nodes {
		l.layers[n.layer] = append(l.layers[n.layer], n)
	}
}

// neighbours returns the nodes wired to n in the column before it (prev
// set) or after it.
func (l *layout) neighbours(n *node, prev bool) []*node {
	var out []*node
	pins := n.in
	if !prev {
		pins = n.out
	}
	for _, p := range pins {
		for _, name := range p.nets {
			r := l.routes[name]
			if r == nil {
				continue
			}
			want := n.layer - 1
			if !prev {
				want = n.layer + 1
			}
			if d := r.dummies[want]; d != nil {
				out = append(out, d)
				continue
			}
			nt := l.nets[name]
			terms := nt.sources
			if !prev {
				terms = nt.sinks
			}
			for _, t := range terms {
				if t.n.layer == want {
					out = append(out, t.n)
				}
			}
		}
	}
	return out
}

// order sorts each column to keep wires short and crossings few: by the
// average position of each node's neighbours, sweeping right, left, then
// right again.
func (l *layout) order() {
	for _, layer := range l.layers {
		for i, n := range layer {
			n.pos = float64(i)
		}
	}
	sweep := func(layer []*node, prev bool) {
		for _, n := range layer {
			nb := l.neighbours(n, prev)
			if len(nb) == 0 {
				continue
			}
			sum := 0.0
			for _, m := range nb {
				sum += m.pos
			}
			n.pos = sum / float64(len(nb))
		}
		slices.SortStableFunc(layer, func(a, b *node) int {
			switch {
			case a.pos < b.pos:
				return -1
			case a.pos > b.pos:
				return 1
			}
			return 0
		})
		for i, n := range layer {
			n.pos = float64(i)
		}
	}
	for pass := range 3 {
		if pass%2 == 0 {
			for i := 1; i < len(l.layers); i++ {
				sweep(l.layers[i], true)
			}
		} else {
			for i := len(l.layers) - 2; i >= 0; i-- {
				sweep(l.layers[i], false)
			}
		}
	}
}

// place gives each node its row, column by column, as level with the
// wires coming into it as room allows.
func (l *layout) place() {
	// netY is where each net leaves each column: its source's pin or its
	// dummy's row.
	netY := map[string]map[int]int{}
	setY := func(name string, layer, y int) {
		if netY[name] == nil {
			netY[name] = map[int]int{}
		}
		if _, ok := netY[name][layer]; !ok {
			netY[name][layer] = y
		}
	}
	for li, layer := range l.layers {
		cursor := 0
		var prev *node
		for _, n := range layer {
			want, count := 0, 0
			for _, p := range n.in {
				for _, name := range p.nets {
					if y, ok := netY[name][li-1]; ok {
						want += y - p.dy
						count++
					}
				}
			}
			if prev != nil && (prev.kind == nodeCell || n.kind == nodeCell) {
				cursor += l.sh.gap // blank rows between cells
			}
			n.y = cursor
			if count > 0 {
				n.y = max(cursor, want/count)
			}
			cursor = n.y + n.h
			prev = n
			for _, p := range n.out {
				for _, name := range p.nets {
					setY(name, li, n.y+p.dy)
				}
			}
		}
	}
}
