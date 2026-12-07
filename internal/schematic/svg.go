package schematic

import (
	"fmt"
	"html"
	"math"
	"slices"
	"strings"

	"github.com/jfetkotto/sprout/internal/hier"
)

// Unit is the size of a grid cell of a Diagram in pixels. The layout and
// the wires work on the same grid as the terminal's drawing, a wire along
// the middle of a row or column of cells, but the shapes are sized for
// graphics: pins two rows apart, and room for proper gate symbols.
const Unit = 10

// Margin is the space round a Diagram, in pixels: grid cell (x, y) starts
// at (x*Unit+Margin, y*Unit+Margin) in the picture.
const Margin = 20

// Diagram is a schematic drawn as SVG.
type Diagram struct {
	// W and H are the size in pixels.
	W, H int
	// SVG is the drawing: an <svg> element whose parts carry data-obj (an
	// index into Objects), data-pin (as Glyph.Pin counts pins) and
	// data-net (an index into Nets) attributes, for a page to make it
	// interactive.
	SVG string
	// Objects are as in Drawing, with their boxes in grid cells: multiply
	// by Unit for pixels.
	Objects []Object
	Nets    []Net
}

var vectorShapes = shapes{port: vecPort, cell: vecCell, gap: 2, minChan: 6}

// LayoutSVG lays out s and draws it as SVG.
func LayoutSVG(s *hier.Schematic) *Diagram {
	l := newLayout(s, vectorShapes)
	cv := l.vectorWires()
	b := &svgWriter{}
	// A margin, as names stand above their shapes on the top row.
	w, h := cv.w*Unit+2*Margin, cv.h*Unit+2*Margin
	fmt.Fprintf(&b.sb, `<svg xmlns="http://www.w3.org/2000/svg" class="sch" width="%d" height="%d" viewBox="%d %d %d %d">`, w, h, -Margin, -Margin, w, h)
	b.wires(cv, len(l.names))
	b.sb.WriteString(`<g class="objs">`)
	objs, nets := l.objects(func(n *node, obj int) {
		fmt.Fprintf(&b.sb, `<g class="obj %s" data-obj="%d">`, kindClass(n), obj)
		n.svg(b, n.x, n.y, obj)
		b.sb.WriteString(`</g>`)
	})
	b.sb.WriteString(`</g></svg>`)
	return &Diagram{W: w, H: h, SVG: b.sb.String(), Objects: objs, Nets: nets}
}

// vectorWires routes the wires for a vector drawing. A text wire stops a
// cell short of a shape, whose edge character is the pin; a vector one runs
// on to the shape's outline.
func (l *layout) vectorWires() *canvas {
	cv := l.route(false)
	for id, name := range l.names {
		nt := l.nets[name]
		for _, t := range nt.sources {
			p := t.n.out[t.pin]
			cv.hline(id, t.n.x+p.dx, t.n.x+p.dx+1, t.n.y+p.dy)
		}
		for _, t := range nt.sinks {
			p := t.n.in[t.pin]
			cv.hline(id, t.n.x-1, t.n.x, t.n.y+p.dy)
		}
	}
	// Likewise a wire passing a column, whose row there starts a cell after
	// the channel before it ends.
	netID := map[string]int{}
	for id, name := range l.names {
		netID[name] = id
	}
	for _, n := range l.nodes {
		if n.kind == nodeDummy {
			cv.hline(netID[n.net], n.x-1, n.x, n.y)
		}
	}
	return cv
}

func kindClass(n *node) string {
	if n.port != nil {
		return "port"
	}
	switch n.cell.Kind {
	case hier.CellInstance:
		switch {
		case n.cell.Node != nil && n.cell.Node.Unresolved:
			return "inst unresolved"
		case n.cell.Node != nil && n.cell.Node.Library:
			return "inst macro"
		}
		return "inst"
	case hier.CellBlock:
		return "block"
	case hier.CellFlop:
		return "flop"
	case hier.CellLogic:
		return "logic"
	case hier.CellConst:
		return "const"
	}
	return "gate"
}

// svgWriter builds the SVG text.
type svgWriter struct {
	sb strings.Builder
}

// c is the middle of grid cell v, in pixels, where wires run.
func mid(v int) float64 { return float64(v)*Unit + Unit/2 }

func num(v float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.1f", v), "0"), ".")
}

func esc(s string) string { return html.EscapeString(s) }

// text writes a text element; anchor is start, middle or end.
func (b *svgWriter) text(x, y float64, s, class, anchor string, attrs ...string) {
	fmt.Fprintf(&b.sb, `<text x="%s" y="%s" class="%s"`, num(x), num(y), class)
	if anchor != "start" {
		fmt.Fprintf(&b.sb, ` text-anchor="%s"`, anchor)
	}
	for _, a := range attrs {
		b.sb.WriteString(" " + a)
	}
	fmt.Fprintf(&b.sb, `>%s</text>`, esc(s))
}

func (b *svgWriter) path(class, d string) {
	fmt.Fprintf(&b.sb, `<path class="%s" d="%s"/>`, class, d)
}

// pin writes a pin's name, if it has one, and a target over its end of
// the outline for clicks, both carrying its number. An input is at the
// left edge x, an output at the right.
func (b *svgWriter) pin(x, y float64, name string, obj, pin int) {
	in := pin > 0
	attr := fmt.Sprintf(`data-obj="%d" data-pin="%d"`, obj, pin)
	tw := textW(name, pinFont) + 6
	hx := x - Unit/2
	if !in {
		hx = x - tw
	}
	fmt.Fprintf(&b.sb, `<rect class="pinhit" x="%s" y="%s" width="%s" height="%d" %s/>`, num(hx), num(y-Unit/2), num(tw+Unit/2), Unit, attr)
	if name == "" {
		return
	}
	if in {
		b.text(x+4, y+3.5, name, "pin", "start", attr)
	} else {
		b.text(x-4, y+3.5, name, "pin", "end", attr)
	}
}

// twoWay marks a pin that carries signals both ways with a diamond where its
// wire arrives, at the left edge.
func (b *svgWriter) twoWay(x, y float64) {
	b.path("port-shape two-way", fmt.Sprintf("M%s %sl5 -4l5 4l-5 4z", num(x-5), num(y)))
}

// Font sizes, in pixels: the page draws them in a monospace font, whose
// characters are about 0.6 of the size wide.
const (
	nameFont = 12
	pinFont  = 10
)

func textW(s string, size float64) float64 { return float64(runes(s)) * size * 0.6 }

// units is how many grid cells text needs.
func units(s string, size float64) int { return int(math.Ceil(textW(s, size) / Unit)) }

func longestU(pins []hier.Pin) int {
	w := 0
	for _, p := range pins {
		w = max(w, units(p.Name, pinFont))
	}
	return w
}

// wires draws each net as one path of straight runs, with a dot where it
// branches, under a wider transparent path that takes clicks. Each arm of a
// grid cell is half a cell of wire from its middle to its edge; touching
// halves along a row or column join into one run. A cell wired left and
// right with nothing either side, as a text drawing marks a stub, is a
// short tick.
func (b *svgWriter) wires(cv *canvas, nets int) {
	// Runs in half cells: [a, b] along row or column at.
	type span struct{ at, a, b int }
	rows := make([][]span, nets)
	cols := make([][]span, nets)
	dots := make([][][2]int, nets)
	for i, arms := range cv.arms {
		x, y := i%cv.w, i/cv.w
		for id, a := range arms {
			if a&armL != 0 {
				rows[id] = append(rows[id], span{y, 2*x - 1, 2 * x})
			}
			if a&armR != 0 {
				rows[id] = append(rows[id], span{y, 2 * x, 2*x + 1})
			}
			if a&armU != 0 {
				cols[id] = append(cols[id], span{x, 2*y - 1, 2 * y})
			}
			if a&armD != 0 {
				cols[id] = append(cols[id], span{x, 2 * y, 2*y + 1})
			}
			n := 0
			for bit := uint8(1); bit <= armD; bit <<= 1 {
				if a&bit != 0 {
					n++
				}
			}
			if n >= 3 {
				dots[id] = append(dots[id], [2]int{x, y})
			}
		}
	}
	merge := func(ss []span) []span {
		slices.SortFunc(ss, func(p, q span) int {
			if p.at != q.at {
				return p.at - q.at
			}
			return p.a - q.a
		})
		var out []span
		for _, sp := range ss {
			if k := len(out) - 1; k >= 0 && out[k].at == sp.at && sp.a <= out[k].b {
				out[k].b = max(out[k].b, sp.b)
				continue
			}
			out = append(out, sp)
		}
		return out
	}
	half := func(h int) string { return num(float64(h)*Unit/2 + Unit/2) }
	b.sb.WriteString(`<g class="wires">`)
	for id := range nets {
		if len(rows[id]) == 0 && len(cols[id]) == 0 {
			continue
		}
		var d strings.Builder
		for _, sp := range merge(rows[id]) {
			fmt.Fprintf(&d, "M%s %sH%s", half(sp.a), num(mid(sp.at)), half(sp.b))
		}
		for _, sp := range merge(cols[id]) {
			fmt.Fprintf(&d, "M%s %sV%s", num(mid(sp.at)), half(sp.a), half(sp.b))
		}
		fmt.Fprintf(&b.sb, `<g class="net" data-net="%d"><path class="hit" d="%s"/><path class="wire" d="%s"/>`, id, d.String(), d.String())
		slices.SortFunc(dots[id], func(p, q [2]int) int {
			if p[1] != q[1] {
				return p[1] - q[1]
			}
			return p[0] - q[0]
		})
		for _, p := range dots[id] {
			fmt.Fprintf(&b.sb, `<circle class="dot" cx="%s" cy="%s" r="2.5"/>`, num(mid(p[0])), num(mid(p[1])))
		}
		b.sb.WriteString(`</g>`)
	}
	b.sb.WriteString(`</g>`)
}

// Shapes. A shape's outline runs through the middles of its outer grid
// cells, so a wire ends on it; x0, x1, yt and yb below are those edges.

// vecPort draws a port as a flag pointing the way its signal goes: an
// input at the left of the drawing points in, at its right end where the
// wire leaves, an output points out, and an inout points both ways.
func vecPort(p *hier.SchPort) *node {
	n := &node{port: p, h: 2, w: units(p.Name, nameFont) + 3}
	net := []string{p.NetName()}
	if p.Dir == hier.Out {
		n.kind = nodeOutPort
		n.in = []pin{{nets: net}}
		n.svg = func(b *svgWriter, x, y, obj int) {
			x0, ym := mid(x), mid(y)
			b.path("port-shape", fmt.Sprintf("M%s %sh9l5 6l-5 6h-9z", num(x0), num(ym-6)))
			b.text(x0+18, ym+4, p.Name, "name", "start")
		}
		return n
	}
	n.kind = nodeInPort
	n.out = []pin{{dx: n.w - 1, nets: net}}
	n.svg = func(b *svgWriter, x, y, obj int) {
		tip, ym := mid(x+n.w-1), mid(y)
		shape := "M%s %sh9l5 6l-5 6h-9z"
		if p.Dir == hier.InOut {
			shape = "M%s %sh9l5 6l-5 6h-9l-5 -6z"
		}
		b.path("port-shape", fmt.Sprintf(shape, num(tip-14), num(ym-6)))
		b.text(tip-20, ym+4, p.Name, "name", "end")
	}
	return n
}

func vecCell(cl *hier.Cell) *node {
	switch cl.Kind {
	case hier.CellFlop:
		return vecFlop(cl)
	case hier.CellLogic:
		return vecCloud(cl)
	case hier.CellGate:
		return vecGate(cl)
	case hier.CellConst:
		return vecConst(cl)
	}
	return vecBox(cl)
}

// vecBox draws an instance or generate block as a rectangle, its name
// above, its module (or "generate") inside at the top, and its pins down
// its sides. A generate block's outline is dashed.
func vecBox(cl *hier.Cell) *node {
	label := cl.Label
	if cl.Kind == hier.CellBlock {
		label = "generate"
	}
	rows := max(len(cl.In), len(cl.Out), 1)
	n := &node{cell: cl, h: 2*rows + 4, in: netsOf(cl.In), out: netsOf(cl.Out)}
	n.w = max(units(cl.Name, nameFont)+1, units(label, pinFont)+3, longestU(cl.In)+longestU(cl.Out)+4, 8)
	for i := range n.in {
		n.in[i].dy = 4 + 2*i
	}
	for i := range n.out {
		n.out[i].dy, n.out[i].dx = 4+2*i, n.w-1
	}
	n.svg = func(b *svgWriter, x, y, obj int) {
		x0, x1, yt, yb := mid(x), mid(x+n.w-1), mid(y+1), mid(y+n.h-1)
		b.text(x0, mid(y)+4, cl.Name, "name", "start")
		fmt.Fprintf(&b.sb, `<rect class="box" x="%s" y="%s" width="%s" height="%s" rx="3"/>`, num(x0), num(yt), num(x1-x0), num(yb-yt))
		if borderOf(cl) == libraryBorder {
			// A library cell's border is doubled, as in the text drawing.
			const in = 3
			fmt.Fprintf(&b.sb, `<rect class="box inner" x="%s" y="%s" width="%s" height="%s" rx="2"/>`, num(x0+in), num(yt+in), num(x1-x0-2*in), num(yb-yt-2*in))
		}
		b.text((x0+x1)/2, mid(y+2)+4, label, "label", "middle")
		for i := range cl.In {
			if cl.In[i].Interface {
				b.twoWay(x0, mid(y+n.in[i].dy))
			}
			b.pin(x0, mid(y+n.in[i].dy), cl.In[i].Name, obj, i+1)
		}
		for i := range cl.Out {
			b.pin(x1, mid(y+n.out[i].dy), cl.Out[i].Name, obj, -(i + 1))
		}
	}
	return n
}

// vecFlop draws a register as the usual flip-flop: a box with D and Q, the
// clock as a triangle on its edge, and R for an asynchronous reset, its
// name and range above. A clock or reset acting on a falling edge has a
// bubble just outside the edge, where its wire arrives.
func vecFlop(cl *hier.Cell) *node {
	title := cl.Name
	if i := strings.IndexByte(cl.Label, '['); i >= 0 {
		title += cl.Label[i:]
	}
	const bw = 7
	n := &node{cell: cl, w: max(bw, units(title, nameFont)), in: netsOf(cl.In), out: netsOf(cl.Out)}
	// D, then the clock, then anything else (the reset) below.
	next := 6
	for i, p := range cl.In {
		switch {
		case p.Name == "D":
			n.in[i].dy = 2
		case p.Clock:
			n.in[i].dy = 4
		default:
			n.in[i].dy = next
			next += 2
		}
	}
	bottom := 5
	for _, p := range n.in {
		bottom = max(bottom, p.dy+1)
	}
	n.h = bottom + 1
	for i := range n.out {
		n.out[i].dy, n.out[i].dx = 2+2*i, bw-1
	}
	n.svg = func(b *svgWriter, x, y, obj int) {
		x0, x1, yt, yb := mid(x), mid(x+bw-1), mid(y+1), mid(y+n.h-1)
		b.text(x0, mid(y)+4, title, "name", "start")
		fmt.Fprintf(&b.sb, `<rect class="flop-shape" x="%s" y="%s" width="%s" height="%s"/>`, num(x0), num(yt), num(x1-x0), num(yb-yt))
		for i, p := range cl.In {
			yy := mid(y + n.in[i].dy)
			if p.Inverted {
				fmt.Fprintf(&b.sb, `<circle class="flop-shape bubble" cx="%s" cy="%s" r="3"/>`, num(x0-3), num(yy))
			}
			if p.Clock {
				b.path("clock", fmt.Sprintf("M%s %sl7 5l-7 5", num(x0), num(yy-5)))
				b.pin(x0, yy, "", obj, i+1)
				continue
			}
			b.pin(x0, yy, p.Name, obj, i+1)
		}
		for i, p := range cl.Out {
			b.pin(x1, mid(y+n.out[i].dy), p.Name, obj, -(i + 1))
		}
	}
	return n
}

// vecCloud draws logic as a cloud, its name inside at the top and its pins
// down its sides.
func vecCloud(cl *hier.Cell) *node {
	rows := max(len(cl.In), len(cl.Out), 1)
	n := &node{cell: cl, h: 2*rows + 3, in: netsOf(cl.In), out: netsOf(cl.Out)}
	n.w = max(units(cl.Name, nameFont)+6, longestU(cl.In)+longestU(cl.Out)+6, 10)
	for i := range n.in {
		n.in[i].dy = 2 + 2*i
	}
	for i := range n.out {
		n.out[i].dy, n.out[i].dx = 2+2*i, n.w-1
	}
	n.svg = func(b *svgWriter, x, y, obj int) {
		x0, x1, yt, yb := mid(x), mid(x+n.w-1), mid(y), mid(y+n.h-1)
		b.path("cloud", cloudPath(x0, yt, x1, yb))
		b.text((x0+x1)/2, mid(y+1)+2, cl.Name, "name", "middle")
		for i := range cl.In {
			if cl.In[i].Interface {
				b.twoWay(x0, mid(y+n.in[i].dy))
			}
			b.pin(x0, mid(y+n.in[i].dy), cl.In[i].Name, obj, i+1)
		}
		for i := range cl.Out {
			b.pin(x1, mid(y+n.out[i].dy), cl.Out[i].Name, obj, -(i + 1))
		}
	}
	return n
}

// cloudPath is a cloud's outline around a rectangle: a ring of arcs, each
// bulging outwards, going clockwise from the top left.
func cloudPath(x0, y0, x1, y1 float64) string {
	var d strings.Builder
	fmt.Fprintf(&d, "M%s %s", num(x0), num(y0))
	edge := func(ax, ay, bx, by float64) {
		length := math.Hypot(bx-ax, by-ay)
		k := max(1, int(math.Round(length/22)))
		for i := 1; i <= k; i++ {
			t := float64(i) / float64(k)
			px, py := ax+(bx-ax)*t, ay+(by-ay)*t
			r := length / float64(k) * 0.62
			fmt.Fprintf(&d, "A%s %s 0 0 1 %s %s", num(r), num(r), num(px), num(py))
		}
	}
	edge(x0, y0, x1, y0)
	edge(x1, y0, x1, y1)
	edge(x1, y1, x0, y1)
	edge(x0, y1, x0, y0)
	d.WriteString("Z")
	return d.String()
}

// vecConst draws a constant as its text, the wire leaving its end.
func vecConst(cl *hier.Cell) *node {
	n := &node{cell: cl, h: 1, w: units(cl.Label, pinFont) + 2, out: netsOf(cl.Out)}
	for i := range n.out {
		n.out[i].dx = n.w - 1
	}
	n.svg = func(b *svgWriter, x, y, obj int) {
		b.text(mid(x+n.w-1)-3, mid(y)+3.5, cl.Label, "const", "end")
		if len(cl.Out) > 0 {
			b.pin(mid(x+n.w-1), mid(y), "", obj, -1)
		}
	}
	return n
}

// gateKind is the symbol an operator is drawn as.
type gateKind int

const (
	gateBox gateKind = iota
	gateAnd
	gateOr
	gateXor
	gateNot
	gateMux
)

// gateOf picks an operator's symbol, and whether it inverts: a bubble on
// its output.
func gateOf(label string) (gateKind, bool) {
	switch strings.TrimPrefix(label, "reduce ") {
	case "&", "&&":
		return gateAnd, false
	case "~&":
		return gateAnd, true
	case "|", "||":
		return gateOr, false
	case "~|":
		return gateOr, true
	case "^":
		return gateXor, false
	case "~^", "^~":
		return gateXor, true
	case "!", "~":
		return gateNot, true
	case "mux":
		return gateMux, false
	}
	return gateBox, false
}

// vecGate draws an operator: AND, OR and XOR (and their inverses, and the
// reductions) and NOT as the standard symbols, a multiplexer as a
// trapezoid with its select coming up into its bottom, and anything else,
// such as + or ==, as a box with the operator inside.
func vecGate(cl *hier.Cell) *node {
	kind, inv := gateOf(cl.Label)
	if kind == gateMux && len(cl.In) >= 2 {
		return vecMux(cl)
	}
	if kind == gateMux || len(cl.Out) != 1 || kind != gateBox && slices.ContainsFunc(cl.In, func(p hier.Pin) bool { return p.Name != "" }) {
		kind = gateBox
	}
	n := &node{cell: cl, in: netsOf(cl.In), out: netsOf(cl.Out)}
	rows := max(len(cl.In), len(cl.Out), 1)
	n.h = 2*rows + 1
	if kind == gateBox {
		n.w = max(5, longestU(cl.In)+longestU(cl.Out)+units(cl.Label, nameFont)+4)
	} else {
		n.w = 6
		if reduce := strings.HasPrefix(cl.Label, "reduce "); reduce {
			n.w = 7
		}
	}
	for i := range n.in {
		n.in[i].dy = 1 + 2*i
	}
	for i := range n.out {
		n.out[i].dy, n.out[i].dx = 1+2*i, n.w-1
	}
	if len(cl.Out) == 1 {
		n.out[0].dy = (n.h - 1) / 2
	}
	n.svg = func(b *svgWriter, x, y, obj int) {
		x0, x1, yt, yb := mid(x), mid(x+n.w-1), mid(y), mid(y+n.h-1)
		ym := (yt + yb) / 2
		body := x1
		if inv {
			body = x1 - 7
			fmt.Fprintf(&b.sb, `<circle class="gate-shape" cx="%s" cy="%s" r="3"/>`, num(x1-3.5), num(ym))
		}
		// back is where an input meets the symbol's back edge at row y.
		back := func(float64) float64 { return x0 }
		switch kind {
		case gateAnd:
			r := (yb - yt) / 2
			rx := min(r, (body-x0)*0.6)
			b.path("gate-shape", fmt.Sprintf("M%s %sH%sA%s %s 0 0 1 %s %sA%s %s 0 0 1 %s %sH%sZ",
				num(x0), num(yt), num(body-rx), num(rx), num(r), num(body), num(ym), num(rx), num(r), num(body-rx), num(yb), num(x0)))
		case gateOr, gateXor:
			bx := x0
			if kind == gateXor {
				bx = x0 + 5
				b.path("gate-line", fmt.Sprintf("M%s %sQ%s %s %s %s", num(x0), num(yt), num(x0+0.3*(body-bx)), num(ym), num(x0), num(yb)))
			}
			bw := body - bx
			b.path("gate-shape", fmt.Sprintf("M%s %sQ%s %s %s %sQ%s %s %s %sQ%s %s %s %sZ",
				num(bx), num(yt), num(bx+0.6*bw), num(yt), num(body), num(ym), num(bx+0.6*bw), num(yb), num(bx), num(yb), num(bx+0.3*bw), num(ym), num(bx), num(yt)))
			back = func(yy float64) float64 {
				t := (yy - yt) / (yb - yt)
				return bx + 0.6*bw*t*(1-t)
			}
		case gateNot:
			b.path("gate-shape", fmt.Sprintf("M%s %sL%s %sL%s %sZ", num(x0), num(yt), num(body), num(ym), num(x0), num(yb)))
		default:
			fmt.Fprintf(&b.sb, `<rect class="gate-shape" x="%s" y="%s" width="%s" height="%s" rx="4"/>`, num(x0), num(yt), num(x1-x0), num(yb-yt))
			b.text((x0+x1)/2, ym+4, cl.Label, "op", "middle")
		}
		if kind != gateBox && kind != gateNot && strings.HasPrefix(cl.Label, "reduce ") {
			b.text((x0+body)/2-2, ym+3.5, "R", "op-small", "middle")
		}
		for i := range cl.In {
			yy := mid(y + n.in[i].dy)
			if bx := back(yy); bx > x0+0.5 {
				b.path("gate-line", fmt.Sprintf("M%s %sH%s", num(x0), num(yy), num(bx)))
			}
			b.pin(x0, yy, cl.In[i].Name, obj, i+1)
		}
		for i := range cl.Out {
			b.pin(x1, mid(y+n.out[i].dy), cl.Out[i].Name, obj, -(i + 1))
		}
	}
	return n
}

// vecMux draws a multiplexer: a trapezoid with its choices down the left,
// each named (0 and 1, or a case's values), and the select, its first
// input, entering from below as the symbol has it. The router brings every
// input in from the left, so the select's pin is on the bottom row, and a
// line inside the shape takes it round and up into the bottom edge.
func vecMux(cl *hier.Cell) *node {
	data := len(cl.In) - 1
	// The choices on rows 1, 3, 5..., the select two rows below the last.
	n := &node{cell: cl, in: netsOf(cl.In), out: netsOf(cl.Out), h: 2*data + 3}
	labels := cl.In[1:]
	n.w = max(6, longestU(labels)+5)
	for i := range data {
		n.in[i+1].dy = 1 + 2*i
	}
	n.in[0].dy = 2*data + 1
	n.out[0].dy, n.out[0].dx = data, n.w-1
	n.svg = func(b *svgWriter, x, y, obj int) {
		x0, x1 := mid(x), mid(x+n.w-1)
		yt, yb := mid(y)-3, mid(y+2*data-1)+7
		slope := min(10.0, (yb-yt)/4)
		b.path("gate-shape", fmt.Sprintf("M%s %sL%s %sL%s %sL%s %sZ",
			num(x0+4), num(yt), num(x1), num(yt+slope), num(x1), num(yb-slope), num(x0+4), num(yb)))
		for i := range data {
			yy := mid(y + n.in[i+1].dy)
			b.path("gate-line", fmt.Sprintf("M%s %sH%s", num(x0), num(yy), num(x0+4)))
			b.pin(x0, yy, "", obj, i+2)
			b.text(x0+7, yy+3.5, labels[i].Name, "pin", "start", fmt.Sprintf(`data-obj="%d" data-pin="%d"`, obj, i+2))
		}
		// The select: along the bottom row, then up into the bottom edge.
		sy := mid(y + n.in[0].dy)
		// Right of the choices' names, short of the slope's end.
		mx := max((x0+4+x1)/2, min(x0+7+float64(longest(labels))*pinFont*0.6+6, x1-8))
		edge := yb - slope*(mx-x0-4)/(x1-x0-4)
		b.path("gate-line", fmt.Sprintf("M%s %sH%sV%s", num(x0), num(sy), num(mx), num(edge)))
		b.pin(x0, sy, "", obj, 1)
		b.text(mx+4, sy-3, "S", "op-small", "start")
		b.pin(x1, mid(y+n.out[0].dy), "", obj, -1)
	}
	return n
}
