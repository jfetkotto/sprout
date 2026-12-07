package schematic

import (
	"slices"
	"strings"

	"github.com/jfetkotto/sprout/internal/hier"
)

// Wire directions out of a cell, which pick its box-drawing character.
const (
	armL = 1 << iota
	armR
	armU
	armD
)

var wireGlyphs = map[uint8]rune{
	armL: '─', armR: '─', armL | armR: '─',
	armU: '│', armD: '│', armU | armD: '│',
	armR | armD: '┌', armL | armD: '┐', armR | armU: '└', armL | armU: '┘',
	armL | armR | armD: '┬', armL | armR | armU: '┴',
	armU | armD | armR: '├', armU | armD | armL: '┤',
	// A net that branches four ways is a junction, drawn with a dot, so it
	// is not taken for two nets crossing.
	armL | armR | armU | armD: '●',
}

type canvas struct {
	w, h int
	grid [][]Glyph
	// arms holds, by cell (y*w + x), the wire directions of each net
	// through it. It is sparse: most of a large drawing is empty.
	arms map[int]map[int]uint8
}

// newCanvas makes a canvas w by h, with a grid of glyphs if text is set;
// a vector drawing needs only the wires.
func newCanvas(w, h int, text bool) *canvas {
	c := &canvas{w: w, h: h, arms: map[int]map[int]uint8{}}
	if !text {
		return c
	}
	c.grid = make([][]Glyph, h)
	for y := range c.grid {
		c.grid[y] = make([]Glyph, w)
		for x := range c.grid[y] {
			c.grid[y][x] = Glyph{R: ' '}
		}
	}
	return c
}

func (c *canvas) set(x, y int, r rune, cl Class, obj int) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	c.grid[y][x] = Glyph{R: r, Class: cl, Obj: obj}
}

func (c *canvas) text(x, y int, s string, cl Class, obj int) {
	for i, r := range []rune(s) {
		c.set(x+i, y, r, cl, obj)
	}
}

func (c *canvas) arm(x, y, net int, bits uint8) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	i := y*c.w + x
	if c.arms[i] == nil {
		c.arms[i] = map[int]uint8{}
	}
	c.arms[i][net] |= bits
}

func (c *canvas) hline(net, x0, x1, y int) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if x0 == x1 {
		c.arm(x0, y, net, armL|armR)
		return
	}
	for x := x0; x <= x1; x++ {
		var b uint8
		if x > x0 {
			b |= armL
		}
		if x < x1 {
			b |= armR
		}
		c.arm(x, y, net, b)
	}
}

func (c *canvas) vline(net, x, y0, y1 int) {
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	for y := y0; y <= y1; y++ {
		var b uint8
		if y > y0 {
			b |= armU
		}
		if y < y1 {
			b |= armD
		}
		c.arm(x, y, net, b)
	}
}

// inkWires turns the wire directions into glyphs. Two nets through one cell
// cross there without connecting.
func (c *canvas) inkWires() {
	for i, nets := range c.arms {
		var all uint8
		for _, b := range nets {
			all |= b
		}
		r := wireGlyphs[all]
		ids := make([]int, 0, len(nets))
		for id := range nets {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		if len(nets) > 1 {
			r = '┼'
			if all&(armU|armD) == 0 {
				r = '─'
			} else if all&(armL|armR) == 0 {
				r = '│'
			}
		}
		if r == 0 {
			continue
		}
		g := Glyph{R: r, Class: Wire, Net: ids[0] + 1}
		if len(ids) > 1 {
			g.Net2 = ids[1] + 1
		}
		c.grid[i/c.w][i%c.w] = g
	}
}

// chanEntry is a net's business in one channel: the rows it arrives on
// from the left and leaves on to the right, and whether it goes down to
// its lane.
type chanEntry struct {
	net         string
	left, right []leftEnd
	bottom      bool
	track       int // column offset in the channel, -1 for a straight wire
}

// leftEnd is where a wire enters a channel from the left: its row, and the
// node it comes from, with the column of the pin's outline. A wire leaves a
// pin just past its outline, and a dummy at the start of its column.
type leftEnd struct {
	y  int
	n  *node
	dx int
}

func (e leftEnd) start() int {
	if e.n == nil {
		return 0
	}
	if e.n.kind == nodeDummy {
		return e.n.x
	}
	return e.n.x + e.dx + 1
}

func (e *chanEntry) rows() []int {
	var rows []int
	for _, l := range e.left {
		rows = append(rows, l.y)
	}
	for _, l := range e.right {
		rows = append(rows, l.y)
	}
	slices.Sort(rows)
	return slices.Compact(rows)
}

// draw routes the wires and draws everything in text.
func (l *layout) draw() *Drawing {
	cv := l.route(true)
	cv.inkWires()
	labels := cv.labels(l.names)

	// The objects, on top.
	d := &Drawing{W: cv.w, H: cv.h, grid: cv.grid}
	d.Objects, d.Nets = l.objects(func(n *node, obj int) {
		n.draw(cv, n.x, n.y, obj+1)
		markPins(cv, n)
	})
	for i := range d.Nets {
		d.Nets[i].Labels = labels[i]
	}
	return d
}

// labels finds where each net's name fits along its wire: on each row it
// runs along, the first stretch of " name " over plain wire (no other net
// crossing, no branch or turn), with a cell of plain wire either side, so
// it reads "─ name ─".
func (c *canvas) labels(names []string) [][]Point {
	cells := make([][]int, len(names))
	for i, arms := range c.arms {
		for id, a := range arms {
			if a&(armL|armR) != 0 {
				cells[id] = append(cells[id], i)
			}
		}
	}
	out := make([][]Point, len(names))
	for id, cs := range cells {
		slices.Sort(cs)
		need := runes(names[id]) + 4 // " name " and the wire either side
		for start := 0; start < len(cs); {
			// A run: consecutive cells of one row.
			end := start + 1
			for end < len(cs) && cs[end] == cs[end-1]+1 && cs[end]/c.w == cs[start]/c.w {
				end++
			}
			free := 0
			for k := start + 1; k < end-1; k++ {
				// Plain wire: this net alone, straight across, not where it
				// branches or turns.
				if arms := c.arms[cs[k]]; len(arms) == 1 && arms[id] == armL|armR {
					free++
				} else {
					free = 0
				}
				if free == need {
					first := cs[k-need+2]
					out[id] = append(out[id], Point{first % c.w, first / c.w})
					break
				}
			}
			start = end
		}
	}
	return out
}

// objects lists the ports and cells column by column, calling each with
// its index, and the nets with what they join.
func (l *layout) objects(each func(n *node, obj int)) ([]Object, []Net) {
	var objs []Object
	objOf := map[*node]int{}
	for _, layer := range l.layers {
		for _, n := range layer {
			if n.kind == nodeDummy {
				continue
			}
			objs = append(objs, Object{Port: n.port, Cell: n.cell, X: n.x, Y: n.y, W: n.w, H: n.h})
			objOf[n] = len(objs) - 1
			each(n, len(objs)-1)
		}
	}
	var nets []Net
	for _, name := range l.names {
		nt := l.nets[name]
		dn := Net{Name: name}
		for _, s := range nt.sources {
			dn.Drivers = append(dn.Drivers, end(objOf[s.n], s, true))
		}
		for _, k := range nt.sinks {
			dn.Loads = append(dn.Loads, end(objOf[k.n], k, false))
		}
		nets = append(nets, dn)
	}
	return objs, nets
}

// route places the columns and channels, and draws the wires on a new
// canvas, with a grid of glyphs if text is set. Every net is drawn, its id
// its index in l.names.
func (l *layout) route(text bool) *canvas {
	nl := len(l.layers)
	// Column widths.
	colW := make([]int, nl)
	for i, layer := range l.layers {
		colW[i] = 1
		for _, n := range layer {
			colW[i] = max(colW[i], n.w)
		}
	}
	// What each channel carries.
	chans := make([]map[string]*chanEntry, max(nl-1, 0))
	for i := range chans {
		chans[i] = map[string]*chanEntry{}
	}
	entry := func(c int, name string) *chanEntry {
		e := chans[c][name]
		if e == nil {
			e = &chanEntry{net: name, track: -1}
			chans[c][name] = e
		}
		return e
	}
	srcEnd := func(t term) leftEnd {
		p := t.n.out[t.pin]
		return leftEnd{t.n.y + p.dy, t.n, p.dx}
	}
	sinkRow := func(t term) int { return t.n.y + t.n.in[t.pin].dy }
	type lane struct {
		net   string
		chans []int
	}
	var lanes []*lane
	for _, name := range l.names {
		r := l.routes[name]
		if r == nil {
			continue
		}
		nt := l.nets[name]
		for c := r.lo; c < r.hi; c++ {
			e := entry(c, name)
			for _, s := range nt.sources {
				if s.n.layer == c {
					e.left = append(e.left, srcEnd(s))
				}
			}
			if d := r.dummies[c]; d != nil {
				e.left = append(e.left, leftEnd{d.y, d, 0})
			}
			for _, k := range nt.sinks {
				if k.n.layer == c+1 && k.n.layer > r.lo {
					e.right = append(e.right, leftEnd{y: sinkRow(k)})
				}
			}
			if d := r.dummies[c+1]; d != nil {
				e.right = append(e.right, leftEnd{y: d.y})
			}
		}
		if len(r.back) == 0 && len(r.backSrc) == 0 {
			continue
		}
		ln := &lane{net: name}
		lanes = append(lanes, ln)
		if r.lo < len(chans) {
			e := entry(r.lo, name)
			e.bottom = true
			if r.hi == r.lo {
				for _, s := range nt.sources {
					if s.n.layer == r.lo {
						e.left = append(e.left, srcEnd(s))
					}
				}
			}
			ln.chans = append(ln.chans, r.lo)
		}
		for _, k := range r.back {
			if c := k.n.layer - 1; c >= 0 {
				e := entry(c, name)
				e.bottom = true
				e.right = append(e.right, leftEnd{y: sinkRow(k)})
				ln.chans = append(ln.chans, c)
			}
		}
		for _, s := range r.backSrc {
			if c := s.n.layer; c < len(chans) {
				e := entry(c, name)
				e.bottom = true
				e.left = append(e.left, srcEnd(s))
				ln.chans = append(ln.chans, c)
			}
		}
	}

	// Tracks: a net that changes row, or goes to its lane, has a column of
	// its own in the channel. One arriving on a row another leaves on must
	// be left of it, or their wires along that row would run together.
	chanW := make([]int, len(chans))
	for c, entries := range chans {
		var need []*chanEntry
		for _, name := range l.names {
			if e := entries[name]; e != nil && (e.bottom || len(e.rows()) > 1) {
				need = append(need, e)
			}
		}
		for i, e := range trackOrder(need) {
			e.track = i
		}
		chanW[c] = max(len(need)+2, l.sh.minChan)
	}

	colX := make([]int, nl)
	colX[0] = 1
	for i := 1; i < nl; i++ {
		colX[i] = colX[i-1] + colW[i-1] + chanW[i-1]
	}
	bottom := 0
	for _, n := range l.nodes {
		n.x = colX[n.layer]
		if n.kind == nodeDummy {
			n.w = colW[n.layer]
		}
		bottom = max(bottom, n.y+n.h)
	}
	w := colX[nl-1] + colW[nl-1] + 1
	h := bottom + 1
	if len(lanes) > 0 {
		h = bottom + 1 + len(lanes) + 1
	}
	cv := newCanvas(w, h, text)
	netID := map[string]int{}
	for i, name := range l.names {
		netID[name] = i
	}

	// Wires in the channels.
	laneY := map[string]int{}
	for i, ln := range lanes {
		laneY[ln.net] = bottom + 1 + i
	}
	trackX := map[string][]int{}
	for c, entries := range chans {
		x0, x1 := colX[c]+colW[c], colX[c+1]-1
		for _, e := range entries {
			id := netID[e.net]
			tx := x0 + 1 + e.track
			if e.track < 0 {
				tx = x1
			}
			for _, le := range e.left {
				cv.hline(id, le.start(), tx, le.y)
			}
			for _, re := range e.right {
				cv.hline(id, tx, x1, re.y)
			}
			if e.track >= 0 {
				rows := e.rows()
				y0, y1 := rows[0], rows[len(rows)-1]
				if e.bottom {
					y1 = laneY[e.net]
					trackX[e.net] = append(trackX[e.net], tx)
				}
				cv.vline(id, tx, y0, y1)
			}
		}
	}
	for _, ln := range lanes {
		xs := trackX[ln.net]
		if len(xs) > 0 {
			cv.hline(netID[ln.net], slices.Min(xs), slices.Max(xs), laneY[ln.net])
		}
	}
	// Dummies carry their net across their column.
	for _, n := range l.nodes {
		if n.kind == nodeDummy {
			cv.hline(netID[n.net], n.x, n.x+n.w-1, n.y)
		}
	}
	// Stubs for nets with nothing at the other end.
	for _, name := range l.names {
		nt := l.nets[name]
		if l.routes[name] != nil {
			continue
		}
		for _, s := range nt.sources {
			p := s.n.out[s.pin]
			x := s.n.x + p.dx + 1
			cv.hline(netID[name], x, x, s.n.y+p.dy)
		}
		for _, k := range nt.sinks {
			cv.hline(netID[name], k.n.x-1, k.n.x-1, k.n.y+k.n.in[k.pin].dy)
		}
	}
	return cv
}

func end(obj int, t term, out bool) End {
	if t.n.port != nil {
		return End{Obj: obj, Out: out}
	}
	return End{Obj: obj, Pin: t.pin, Out: out}
}

// markPins marks the glyphs of each pin of a cell, its edge and its name,
// so a click on them can follow the pin's signal.
func markPins(c *canvas, n *node) {
	if n.cell == nil {
		return
	}
	mark := func(x0, x1, y, pin int) {
		for x := x0; x <= x1; x++ {
			if x >= 0 && y >= 0 && x < c.w && y < c.h {
				c.grid[y][x].Pin = pin
			}
		}
	}
	for i, p := range n.in {
		mark(n.x, n.x+runes(n.cell.In[i].Name), n.y+p.dy, i+1)
	}
	for i, p := range n.out {
		mark(n.x+p.dx-runes(n.cell.Out[i].Name), n.x+p.dx, n.y+p.dy, -(i + 1))
	}
}

// trackOrder orders the nets needing tracks in a channel, left to right: a
// net must be left of any net that leaves on a row it arrives on. Where
// that cannot be met, it gives way to the net with the fewest constraints.
func trackOrder(es []*chanEntry) []*chanEntry {
	n := len(es)
	before := make([][]bool, n)
	for i := range before {
		before[i] = make([]bool, n)
	}
	for i, a := range es {
		for j, b := range es {
			if i == j {
				continue
			}
			for _, la := range a.left {
				for _, rb := range b.right {
					if la.y == rb.y {
						before[i][j] = true
					}
				}
			}
		}
	}
	done := make([]bool, n)
	var out []*chanEntry
	for len(out) < n {
		best, bestIn := -1, n+1
		for j := range es {
			if done[j] {
				continue
			}
			in := 0
			for i := range es {
				if !done[i] && before[i][j] {
					in++
				}
			}
			if in < bestIn {
				best, bestIn = j, in
			}
		}
		done[best] = true
		out = append(out, es[best])
	}
	return out
}

// Shapes.

func runes(s string) int { return len([]rune(s)) }

func longest(pins []hier.Pin) int {
	w := 0
	for _, p := range pins {
		w = max(w, runes(p.Name))
	}
	return w
}

func netsOf(pins []hier.Pin) []pin {
	out := make([]pin, len(pins))
	for i, p := range pins {
		out[i] = pin{nets: p.Nets}
	}
	return out
}

func portNode(p *hier.SchPort) *node {
	n := &node{port: p, h: 1}
	switch p.Dir {
	case hier.Out:
		n.kind = nodeOutPort
		n.w = runes(p.Name) + 2
		n.in = []pin{{nets: []string{p.NetName()}}}
		n.draw = func(c *canvas, x, y, obj int) {
			c.text(x, y, "▸", Port, obj)
			c.text(x+2, y, p.Name, Name, obj)
		}
	default:
		n.kind = nodeInPort
		n.w = runes(p.Name) + 2
		arrow := "▸"
		if p.Dir == hier.InOut {
			arrow = "◆"
		}
		n.out = []pin{{dx: n.w - 1, nets: []string{p.NetName()}}}
		n.draw = func(c *canvas, x, y, obj int) {
			c.text(x, y, p.Name, Name, obj)
			c.text(x+n.w-1, y, arrow, Port, obj)
		}
	}
	return n
}

func cellNode(cl *hier.Cell) *node {
	switch cl.Kind {
	case hier.CellFlop:
		return flopNode(cl)
	case hier.CellLogic:
		return cloudNode(cl)
	case hier.CellGate:
		return gateNode(cl)
	case hier.CellConst:
		return constNode(cl)
	}
	return boxNode(cl)
}

// gateNode draws an operator as a small box with rounded corners, its
// symbol on top, its inputs on the left and its result on the right:
//
//	╭─ == ─╮
//	┤      ├
//	┤      │
//	╰──────╯
//
// A multiplexer's inputs are named: S, its select, then the value for
// each choice.
func gateNode(cl *hier.Cell) *node {
	li, lo := longest(cl.In), longest(cl.Out)
	inner := max(runes(cl.Label)+4, li+lo+2, 4)
	rows := max(len(cl.In), len(cl.Out), 1)
	n := &node{cell: cl, w: inner + 2, h: rows + 2, in: netsOf(cl.In), out: netsOf(cl.Out)}
	for i := range n.in {
		n.in[i].dy = 1 + i
	}
	for i := range n.out {
		n.out[i].dy, n.out[i].dx = 1+i, n.w-1
	}
	n.draw = func(c *canvas, x, y, obj int) {
		w := n.w
		c.text(x, y, "╭"+strings.Repeat("─", w-2)+"╮", Box, obj)
		c.text(x+(w-runes(cl.Label))/2, y, cl.Label, Name, obj)
		for r := range rows {
			yy := y + 1 + r
			c.text(x, yy, "│"+strings.Repeat(" ", w-2)+"│", Box, obj)
			if r < len(cl.In) {
				c.set(x, yy, '┤', Box, obj)
				c.text(x+1, yy, cl.In[r].Name, PinName, obj)
			}
			if r < len(cl.Out) {
				c.set(x+w-1, yy, '├', Box, obj)
				c.text(x+w-1-runes(cl.Out[r].Name), yy, cl.Out[r].Name, PinName, obj)
			}
		}
		c.text(x, y+n.h-1, "╰"+strings.Repeat("─", w-2)+"╯", Box, obj)
	}
	return n
}

// constNode draws a constant as its text, with the wire leaving its end.
func constNode(cl *hier.Cell) *node {
	n := &node{cell: cl, w: runes(cl.Label), h: 1, out: netsOf(cl.Out)}
	for i := range n.out {
		n.out[i].dx = n.w - 1
	}
	n.draw = func(c *canvas, x, y, obj int) {
		c.text(x, y, cl.Label, Label, obj)
	}
	return n
}

// boxNode draws an instance or block as a rectangle with its name on the
// top edge, its module under it, and its ports along the sides:
//
//	┌─ u_fetch ──────┐
//	│ cpu_fetch      │
//	┤clk          pc├
//	┤stall     instr├
//	└────────────────┘
func boxNode(cl *hier.Cell) *node {
	label := cl.Label
	if cl.Kind == hier.CellBlock {
		label = "generate block"
	}
	li, lo := longest(cl.In), longest(cl.Out)
	inner := max(runes(label)+2, runes(cl.Name)+3, li+lo+3, 6)
	rows := max(len(cl.In), len(cl.Out), 1)
	n := &node{cell: cl, w: inner + 2, h: rows + 3, in: netsOf(cl.In), out: netsOf(cl.Out)}
	for i := range n.in {
		n.in[i].dy = 2 + i
	}
	for i := range n.out {
		n.out[i].dy, n.out[i].dx = 2+i, n.w-1
	}
	bd := borderOf(cl)
	n.draw = func(c *canvas, x, y, obj int) {
		w := n.w
		c.text(x, y, bd.tl+strings.Repeat(bd.h, w-2)+bd.tr, Box, obj)
		c.text(x+2, y, " "+cl.Name+" ", Name, obj)
		c.text(x, y+1, bd.v+strings.Repeat(" ", w-2)+bd.v, Box, obj)
		c.text(x+2, y+1, label, Label, obj)
		for r := range rows {
			yy := y + 2 + r
			c.text(x, yy, bd.v+strings.Repeat(" ", w-2)+bd.v, Box, obj)
			if r < len(cl.In) {
				edge := bd.pinL
				if cl.In[r].Interface {
					edge = twoWayPin
				}
				c.set(x, yy, edge, Box, obj)
				c.text(x+1, yy, cl.In[r].Name, PinName, obj)
			}
			if r < len(cl.Out) {
				c.set(x+w-1, yy, bd.pinR, Box, obj)
				c.text(x+w-1-runes(cl.Out[r].Name), yy, cl.Out[r].Name, PinName, obj)
			}
		}
		c.text(x, y+n.h-1, bd.bl+strings.Repeat(bd.h, w-2)+bd.br, Box, obj)
	}
	return n
}

// twoWayPin marks where a wire meets a pin that carries signals both ways, on
// an interface, as an inout port is marked.
const twoWayPin = '◆'

// border is the set of glyphs a box is drawn with. The border, not colour,
// tells a library cell or a black box from the design's own RTL, since
// colours are kept for power domains.
type border struct {
	tl, tr, bl, br, h, v string
	// pinL and pinR are where a wire meets the left and right edges.
	pinL, pinR rune
}

var (
	// plainBorder is the design's own instances and generate blocks.
	plainBorder = border{"┌", "┐", "└", "┘", "─", "│", '┤', '├'}
	// libraryBorder is doubled: a cell or macro from a library file, a
	// finished component.
	libraryBorder = border{"╔", "╗", "╚", "╝", "═", "║", '╢', '╟'}
	// blackBoxBorder is dashed: an outline with nothing known inside.
	blackBoxBorder = border{"┌", "┐", "└", "┘", "╌", "╎", '┤', '├'}
)

func borderOf(cl *hier.Cell) border {
	switch {
	case cl.Kind != hier.CellInstance || cl.Node == nil:
		return plainBorder
	case cl.Node.Unresolved:
		return blackBoxBorder
	case cl.Node.Library:
		return libraryBorder
	}
	return plainBorder
}

// flopNode draws a register as a flip-flop: its name and range above,
// D and Q, the clock's triangle and an asynchronous reset:
//
//	count[15:0]
//	┌─────┐
//	┤D   Q├
//	┤>    │
//	┤R    │
//	└─────┘
func flopNode(cl *hier.Cell) *node {
	title := cl.Name
	if i := strings.IndexByte(cl.Label, '['); i >= 0 {
		title += cl.Label[i:]
	}
	const bw = 7
	n := &node{cell: cl, w: max(bw, runes(title)), in: netsOf(cl.In), out: netsOf(cl.Out)}
	n.h = 2 + len(cl.In) + 1
	for i := range n.in {
		n.in[i].dy = 2 + i
	}
	for i := range n.out {
		n.out[i].dy, n.out[i].dx = 2+i, bw-1
	}
	n.draw = func(c *canvas, x, y, obj int) {
		c.text(x, y, title, Name, obj)
		c.text(x, y+1, "┌"+strings.Repeat("─", bw-2)+"┐", Flop, obj)
		for i := range max(len(cl.In), 1) {
			yy := y + 2 + i
			c.text(x, yy, "│"+strings.Repeat(" ", bw-2)+"│", Flop, obj)
			if i < len(cl.In) {
				// A falling-edge clock or reset has a bubble for its edge.
				edge := '┤'
				if cl.In[i].Inverted {
					edge = '○'
				}
				c.set(x, yy, edge, Flop, obj)
				name, cls := cl.In[i].Name, PinName
				if cl.In[i].Clock {
					name, cls = ">", Flop
				}
				c.text(x+1, yy, name, cls, obj)
			}
		}
		if len(cl.Out) > 0 {
			c.set(x+bw-1, y+2, '├', Flop, obj)
			c.text(x+bw-2, y+2, "Q", PinName, obj)
		}
		c.text(x, y+n.h-1, "└"+strings.Repeat("─", bw-2)+"┘", Flop, obj)
	}
	return n
}

// cloudNode draws logic as a cloud, with what it reads on the left and what
// it drives on the right:
//
//	 .-~~-.-~~-.-.
//	(   assign    )
//	(count     irq)
//	 '-..-'-..-'-'
func cloudNode(cl *hier.Cell) *node {
	li, lo := longest(cl.In), longest(cl.Out)
	inner := max(runes(cl.Name)+2, li+lo+3, 8)
	rows := max(len(cl.In), len(cl.Out), 1)
	n := &node{cell: cl, w: inner + 2, h: rows + 3, in: netsOf(cl.In), out: netsOf(cl.Out)}
	for i := range n.in {
		n.in[i].dy = 2 + i
	}
	for i := range n.out {
		n.out[i].dy, n.out[i].dx = 2+i, n.w-1
	}
	n.draw = func(c *canvas, x, y, obj int) {
		w := n.w
		c.text(x+1, y, bumps(".-~~-", w-2, '.'), Cloud, obj)
		pad := (w - 2 - runes(cl.Name)) / 2
		for r := range rows + 1 {
			c.text(x, y+1+r, "("+strings.Repeat(" ", w-2)+")", Cloud, obj)
		}
		c.text(x+1+pad, y+1, cl.Name, Name, obj)
		for r := range rows {
			yy := y + 2 + r
			if r < len(cl.In) {
				if cl.In[r].Interface {
					c.set(x, yy, twoWayPin, Cloud, obj)
				}
				c.text(x+1, yy, cl.In[r].Name, PinName, obj)
			}
			if r < len(cl.Out) {
				c.text(x+w-1-runes(cl.Out[r].Name), yy, cl.Out[r].Name, PinName, obj)
			}
		}
		c.text(x+1, y+n.h-1, bumps("'-..-", w-2, '\''), Cloud, obj)
	}
	return n
}

// bumps repeats unit to n characters, ending in end, for a cloud's edge.
func bumps(unit string, n int, end rune) string {
	if n <= 0 {
		return ""
	}
	s := []rune(strings.Repeat(unit, n/len(unit)+1))[:n]
	s[n-1] = end
	if n > 2 && s[n-2] == end {
		s[n-2] = '-'
	}
	return string(s)
}
