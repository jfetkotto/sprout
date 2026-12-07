package hier

import (
	"slices"
	"strconv"
	"strings"

	"github.com/jfetkotto/svparse/v2/ast"
	"github.com/jfetkotto/svparse/v2/elab"
	"github.com/jfetkotto/svparse/v2/sema"
)

// Schematic is what one node contains, as a netlist to draw: the node's own
// ports, and cells for its child instances and generate blocks, its
// registers and its logic. Nets are named by the signals they carry in the
// node's scope, so two pins on the same signal are connected.
type Schematic struct {
	Ports []SchPort
	Cells []*Cell
}

// PinDir is which way a port or pin carries a signal.
type PinDir uint8

const (
	In PinDir = iota
	Out
	// InOut is an inout port, or an interface port, which can both drive
	// and read.
	InOut
)

// SchPort is one of the node's own ports.
type SchPort struct {
	Name string
	// Net is the net the port is wired to, when it is not Name: in a
	// cloud's gates, an output is wired to whatever computes it.
	Net string
	Dir PinDir
	// Bits is the port's width; 0 when it has no static size.
	Bits int
	Line int
}

// CellKind says what a Cell is drawn as.
type CellKind uint8

const (
	// CellInstance is a child instance: a rectangle.
	CellInstance CellKind = iota
	// CellBlock is a generate block: a rectangle whose pins are the
	// signals of this node it reads and drives, and the interfaces from
	// outside it that are used inside.
	CellBlock
	// CellFlop is a register: a flip-flop.
	CellFlop
	// CellLogic is combinational logic: a continuous assignment, an
	// always_comb (or always @*) block, or the logic inside a clocked
	// process that computes its flops' D inputs. It is drawn as a cloud.
	CellLogic
	// CellGate is an operator inside logic: Label is its symbol ("&",
	// "==", "mux"), its inputs are its operands, and a mux's first input is
	// its select.
	CellGate
	// CellConst is a constant inside logic, Label its text.
	CellConst
)

// Cell is one thing inside a node.
type Cell struct {
	Kind CellKind
	// Name is the instance or block name, the register name, or for logic
	// what it is ("assign", "always_comb", "always_ff logic").
	Name string
	// Label is the module name of an instance and the type of a register.
	Label string
	// Node is the child of an instance or block.
	Node *Node
	// Bits is the width of a register.
	Bits int
	// Line (1-based) is where the cell is written in the node's source.
	Line int
	// In and Out are the cell's pins: inputs on its left, outputs on its
	// right. A flop's are D, the clock (Clock set) and an asynchronous reset
	// R, then Q.
	In, Out []Pin

	// For logic: what it was built from, to draw its gates and show its
	// source.
	src      ast.Node
	scope    *sema.Scope
	implicit map[string]bool
	reset    string
	// resetText is the reset as written, when it is part of a signal.
	resetText string
	gates     *Schematic
	gate      *ast.GateInstance // for a gate primitive, which of src's instances
}

// NetName is the net a port is wired to.
func (p SchPort) NetName() string {
	if p.Net != "" {
		return p.Net
	}
	return p.Name
}

// Pin is one connection of a cell.
type Pin struct {
	Name string
	// Nets are the signals the pin is connected to: one for a plain signal,
	// several for an expression such as {a, b}, none for a constant or an
	// open port.
	Nets  []string
	Clock bool
	// Interface is set on a pin that carries signals both ways, being
	// connected to an interface: an instance's or block's interface
	// connection, and logic that both reads and drives one. Its net is named
	// after the interface instance (or the interface port it came in
	// through). It is among a cell's inputs, and drawn with a diamond.
	Interface bool
	// Text is the select or member of its net that a flop's clock or reset
	// takes, with constant indexes evaluated: "ck[1]", "bus.ck". It is empty
	// for the whole signal.
	Text string
	// Inverted is set on a flop's clock or asynchronous reset that acts on
	// a falling edge (negedge), which is drawn with a bubble.
	Inverted bool
}

// Reads and Drives are the nets a cell reads and drives, a two-way pin's
// among both.
func (c *Cell) Reads() []string {
	var out []string
	for _, p := range c.In {
		out = addAll(out, p.Nets)
	}
	return out
}

// Drives is the nets the cell drives; see Reads.
func (c *Cell) Drives() []string {
	var out []string
	for _, p := range c.Out {
		out = addAll(out, p.Nets)
	}
	for _, p := range c.In {
		if p.Interface {
			out = addAll(out, p.Nets)
		}
	}
	return out
}

// Shown is what the pin is connected to, for an info pane: the part of a
// signal it takes, or else its nets.
func (p Pin) Shown() string {
	if p.Text != "" {
		return p.Text
	}
	return strings.Join(p.Nets, ", ")
}

// Schematic returns what n contains, worked out the first time it is asked
// for.
func (n *Node) Schematic() *Schematic {
	if n.sch == nil {
		n.sch = buildSchematic(n)
	}
	return n.sch
}

func buildSchematic(n *Node) *Schematic {
	s := &Schematic{}
	e := n.src
	if e == nil || e.Scope == nil {
		return s
	}
	b := &schBuilder{scope: e.Scope, node: e, implicit: implicitNets(e)}
	if n.tree != nil && n.tree.model != nil {
		b.inst = n.tree.model.NewInstance(e.Env)
	}
	if n.Kind == Instance {
		s.Ports = b.ports()
	}
	if n.VHDL && n.tree != nil {
		for i, p := range s.Ports {
			if slices.Contains(n.tree.Unsized[n.Module], p.Name) {
				s.Ports[i].Bits = 0
			}
		}
	}
	for _, d := range ownBody(e) {
		b.decl(d)
	}
	byElab := map[*elab.Node]*Node{}
	for _, c := range n.Children {
		byElab[c.src] = c
	}
	for _, c := range e.Children {
		child := byElab[c]
		if child == nil {
			continue
		}
		b.cells = append(b.cells, b.childCell(child))
	}
	s.Cells = b.cells
	slices.SortStableFunc(s.Cells, func(a, b *Cell) int { return a.Line - b.Line })
	if n.Kind == Block {
		s.Ports = b.blockPorts(e.Scope, s.Cells)
	}
	return s
}

// ownBody is the declarations written directly in a node: a module's body,
// or a generate block's.
func ownBody(e *elab.Node) []ast.Decl {
	if g, ok := e.Decl.(*ast.GenerateBlock); ok {
		return g.Body
	}
	if e.Def != nil {
		if c, ok := e.Def.Decl.(*ast.Container); ok {
			return c.Body
		}
	}
	return nil
}

type schBuilder struct {
	scope *sema.Scope
	node  *elab.Node // nil when building the gates of logic
	// implicit are the nets declared by use (LRM 6.10) in the node and the
	// blocks around it, up to its instance.
	implicit map[string]bool
	inst     *sema.Instance
	cells    []*Cell
	// ignore are selects and members, by their text, that reading does not
	// count: a clocked process's clock and reset.
	ignore map[string]bool
}

// implicitNets collects the implicit nets visible in e: its own, and those of
// the generate blocks around it up to and including its instance.
func implicitNets(e *elab.Node) map[string]bool {
	var out map[string]bool
	for n := e; n != nil; n = n.Parent {
		for _, net := range n.ImplicitNets {
			if out == nil {
				out = map[string]bool{}
			}
			out[net.Name] = true
		}
		if n.Kind != elab.KindBlock {
			break
		}
	}
	return out
}

// ports lists the node's own ports in declaration order.
func (b *schBuilder) ports() []SchPort {
	var out []SchPort
	for _, sym := range b.scope.Symbols() {
		if sym.Kind != sema.SymPort {
			continue
		}
		p := SchPort{Name: sym.Name, Dir: In, Bits: b.bits(sym), Line: line(sym.Decl)}
		if d, ok := portOf(sym); ok {
			switch d.Direction {
			case ast.DirOutput:
				p.Dir = Out
			case ast.DirInout, ast.DirRef, ast.DirUnspecified:
				// A port with no direction is an interface port, or an
				// inout by default (LRM 23.2.2.3).
				p.Dir = InOut
			}
		}
		out = append(out, p)
	}
	return out
}

func (b *schBuilder) bits(sym *sema.Symbol) int {
	if b.inst == nil {
		return 0
	}
	if t, _ := b.inst.TypeOf(sym); t != nil {
		if n, ok := sema.Bits(t); ok {
			return n
		}
	}
	return 0
}

func line(n ast.Node) int {
	if n == nil {
		return 0
	}
	return n.Pos().Line + 1
}

// decl adds the cells of one declaration of the node's own body.
func (b *schBuilder) decl(d ast.Decl) {
	switch d := d.(type) {
	case *ast.GenerateRegion:
		// "generate ... endgenerate" only brackets module items and adds no
		// scope (LRM 27.3), so what it holds belongs to this node. Generate
		// constructs in it are ignored here: their blocks are child nodes.
		for _, x := range d.Body {
			b.decl(x)
		}
	case *ast.Variable:
		// A net declared with a value, "wire w = a & b;", is a continuous
		// assignment (LRM 6.10). A variable's is only its initial value.
		if d.InitialExpr == nil || (d.NetQualifier == "" && !netTypeNames[d.Type.Name]) {
			return
		}
		c := &Cell{Kind: CellLogic, Name: "assign", Line: line(d), src: d, scope: b.scope, implicit: b.implicit}
		b.addLogic(c, b.reads(d.InitialExpr, false), b.signals([]string{d.Name}))
	case *ast.GateInstantiation:
		for i := range d.Instances {
			g := &d.Instances[i]
			outs, ins := gateTerminals(d.Gate, g.Terminals)
			if len(outs) == 0 {
				continue // a bidirectional switch drives neither side
			}
			name := d.Gate
			if g.Name != "" {
				name += " " + g.Name
			}
			c := &Cell{Kind: CellLogic, Name: name, Line: line(g), src: d, gate: g, scope: b.scope, implicit: b.implicit}
			var o, in []string
			for _, x := range outs {
				o = addAll(o, b.targets(x))
				in = addAll(in, b.reads(x, true))
			}
			for _, x := range ins {
				in = addAll(in, b.reads(x, false))
			}
			b.addLogic(c, in, o)
		}
	case *ast.ContinuousAssign:
		c := &Cell{Kind: CellLogic, Name: "assign", Line: line(d), src: d, scope: b.scope, implicit: b.implicit}
		var outs, ins []string
		for i := range d.Assigns {
			a := &d.Assigns[i]
			outs = addAll(outs, b.targets(a.LHS))
			ins = addAll(ins, b.reads(a.LHS, true))
			ins = addAll(ins, b.reads(a.RHS, false))
		}
		b.addLogic(c, ins, outs)
	case *ast.Always:
		if ck, ok := clockOf(d); ok {
			b.clocked(d, ck)
			return
		}
		name := d.Kind
		if name == "always" {
			name = "always @*"
		}
		c := &Cell{Kind: CellLogic, Name: name, Line: line(d), src: d, scope: b.scope, implicit: b.implicit}
		local := localNames(d.Body)
		var outs, ins []string
		ast.Inspect(d.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Assign:
				for _, r := range b.lvalues(n.LHS) {
					if !local[r] {
						outs = addAll(outs, b.signals([]string{r}))
					}
				}
				ins = addAll(ins, b.readsExcept(n.LHS, true, local))
				ins = addAll(ins, b.readsExcept(n.RHS, false, local))
				return false
			case *ast.Call:
				for _, x := range b.callWrites(n) {
					for _, r := range b.lvalues(x) {
						if !local[r] {
							outs = addAll(outs, b.signals([]string{r}))
						}
					}
				}
				ins = addAll(ins, b.readsExcept(n, false, local))
				return false
			case ast.Expr:
				ins = addAll(ins, b.readsExcept(n, false, local))
				return false
			}
			return true
		})
		b.addLogic(c, ins, outs)
	}
}

// gateTerminals splits a gate primitive's terminals into those it drives and
// those it reads (LRM 28.4, 28.5, 28.8): the first is the output of most
// gates, every one but the last of a buf or not, and a pull gate has only an
// output. A bidirectional switch (tran and the like) has none.
func gateTerminals(gate string, t []ast.Expr) (outs, ins []ast.Expr) {
	switch gate {
	case "buf", "not":
		if len(t) > 1 {
			return t[:len(t)-1], t[len(t)-1:]
		}
	case "pullup", "pulldown":
		return t, nil
	case "tran", "rtran", "tranif0", "tranif1", "rtranif0", "rtranif1":
		return nil, nil
	}
	if len(t) > 0 {
		return t[:1], t[1:]
	}
	return nil, nil
}

// callWrites are the arguments of a call to a task or function of the scope
// that the callee writes: its output, inout and ref arguments (LRM 13.5).
// Calls it cannot resolve to a declaration, such as methods, write nothing.
func (b *schBuilder) callWrites(c *ast.Call) []ast.Expr {
	id, ok := c.Func.(*ast.Ident)
	if !ok {
		return nil
	}
	sym := b.scope.Lookup(id.Name).Symbol
	if sym == nil {
		return nil
	}
	var formals []ast.Arg
	switch d := sym.Decl.(type) {
	case *ast.Task:
		formals = d.Args
	case *ast.Function:
		formals = d.Args
	default:
		return nil
	}
	// A formal written with no direction has the previous one's (LRM 13.5.2).
	dirs := make([]ast.Direction, len(formals))
	prev := ast.DirInput
	for i, f := range formals {
		if f.Direction != ast.DirUnspecified {
			prev = f.Direction
		}
		dirs[i] = prev
	}
	writes := func(i int) bool {
		return i >= 0 && i < len(formals) && (dirs[i] == ast.DirOutput || dirs[i] == ast.DirInout || (dirs[i] == ast.DirRef && !formals[i].Const))
	}
	var out []ast.Expr
	for i, a := range c.Args {
		switch a := a.(type) {
		case *ast.Empty:
		case *ast.NamedArg:
			for j, f := range formals {
				if f.Name == a.Name && writes(j) && a.Value != nil {
					out = append(out, a.Value)
				}
			}
		default:
			if writes(i) {
				out = append(out, a)
			}
		}
	}
	return out
}

// addLogic adds a logic cell reading ins and driving outs. A signal it both
// drives and reads is an output only: the cloud holds the loop. Not so an
// interface, whose members go each way: it is a two-way pin, among the inputs
// as an instance's is.
func (b *schBuilder) addLogic(c *Cell, ins, outs []string) {
	var twoWay []string
	for _, s := range ins {
		switch {
		case !slices.Contains(outs, s):
			c.In = append(c.In, Pin{Name: s, Nets: []string{s}})
		case b.isInterfaceNet(s):
			c.In = append(c.In, Pin{Name: s, Nets: []string{s}, Interface: true})
			twoWay = append(twoWay, s)
		}
	}
	for _, s := range outs {
		if !slices.Contains(twoWay, s) {
			c.Out = append(c.Out, Pin{Name: s, Nets: []string{s}})
		}
	}
	b.cells = append(b.cells, c)
}

// clocked adds the flops of a clocked process, and a cloud for the logic
// that computes their D inputs unless every register simply copies one
// signal. The cloud is named after the process ("always_ff logic"), as the
// other clouds are after their source, so that in a state machine it is not
// mistaken for the next-state logic, which is often an always_comb.
func (b *schBuilder) clocked(a *ast.Always, ck clock) {
	local := localNames(a.Body)
	reset, resetX, resetEdge := asyncReset(a)
	// A clock or reset that is a whole signal is left out of the data by its
	// name. One that is a bit or member of a signal is left out only where
	// that is what is written, as the rest of the signal may well be data: an
	// interface carries its clock beside everything else.
	var names []string
	data := *b
	data.ignore = map[string]bool{}
	for _, e := range []struct {
		name string
		x    ast.Expr
	}{{ck.name, ck.x}, {reset, resetX}} {
		switch {
		case e.name == "":
		case isName(e.x):
			names = append(names, e.name)
		default:
			data.ignore[ast.ExprString(e.x)] = true
		}
	}
	skip := func(name string) bool { return local[name] || slices.Contains(names, name) }

	var regs []string
	copies := map[string][]string{} // a register's sources when it only copies
	simple := true
	var ins []string
	ast.Inspect(a.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Assign:
			roots := b.lvalues(n.LHS)
			for _, r := range roots {
				if !skip(r) {
					regs = addAll(regs, b.signals([]string{r}))
				}
			}
			ins = addAll(ins, data.readsExcept(n.LHS, true, local))
			rhs := data.readsExcept(n.RHS, false, local)
			ins = addAll(ins, rhs)
			id, isIdent := n.RHS.(*ast.Ident)
			switch {
			case !isConst(n.RHS) && (!isIdent || len(roots) != 1):
				simple = false
			case isIdent && len(roots) == 1:
				copies[roots[0]] = addAll(copies[roots[0]], b.signals([]string{id.Name}))
			}
			return false
		case *ast.EventTerm:
			return false
		case ast.Expr:
			for _, r := range data.readsExcept(n, false, local) {
				if !slices.Contains(names, r) {
					simple = false
				}
				ins = addAll(ins, []string{r})
			}
			return false
		}
		return true
	})
	ins = slices.DeleteFunc(ins, func(s string) bool { return slices.Contains(names, s) })
	for _, r := range regs {
		if len(copies[r]) != 1 {
			simple = false
		}
	}

	var next *Cell
	if !simple {
		next = &Cell{Kind: CellLogic, Name: a.Kind + " logic", Line: line(a), src: a, scope: b.scope, implicit: b.implicit, reset: reset}
		if resetX != nil && !isName(resetX) {
			next.resetText = ast.ExprString(resetX)
		}
		for _, s := range ins {
			next.In = append(next.In, Pin{Name: s, Nets: []string{s}})
		}
	}
	for _, r := range regs {
		sym := b.scope.Lookup(arrayName(r)).Symbol
		f := &Cell{Kind: CellFlop, Name: r, Bits: b.bits(sym), Line: line(a)}
		if sym != nil {
			f.Line = line(sym.Decl)
			if b.inst != nil {
				if t, _ := b.inst.TypeOf(sym); t != nil {
					f.Label = t.String()
				}
			}
		}
		d := Pin{Name: "D"}
		if next != nil {
			net := r + " D" // a space: it cannot clash with a signal
			next.Out = append(next.Out, Pin{Name: r, Nets: []string{net}})
			d.Nets = []string{net}
		} else {
			d.Nets = copies[r]
		}
		f.In = append(f.In, d, Pin{Name: ">", Nets: b.eventNets(ck.name, ck.x), Text: b.partText(ck.x), Clock: true, Inverted: ck.edge == "negedge"})
		if reset != "" {
			f.In = append(f.In, Pin{Name: "R", Nets: b.eventNets(reset, resetX), Text: b.partText(resetX), Inverted: resetEdge == "negedge"})
		}
		f.Out = []Pin{{Name: "Q", Nets: []string{r}}}
		b.cells = append(b.cells, f)
	}
	if next != nil {
		b.cells = append(b.cells, next)
	}
}

// isName reports whether an event's expression is a whole signal.
func isName(x ast.Expr) bool {
	if p, ok := x.(*ast.Paren); ok {
		return isName(p.X)
	}
	_, ok := x.(*ast.Ident)
	return ok
}

// partText is the text of a clock or reset that is part of a signal, or empty
// for a whole one.
func (b *schBuilder) partText(x ast.Expr) string {
	if x == nil || isName(x) {
		return ""
	}
	return eventText(b.inst, b.scope, x)
}

// asyncReset is the signal of a clocked process's second edge, that edge's
// expression and the edge, as in always_ff @(posedge clk or negedge rst_n);
// empty when there is none.
func asyncReset(a *ast.Always) (name string, x ast.Expr, edge string) {
	ts, ok := a.Body.(*ast.TimedStmt)
	if !ok || ts.Control == nil {
		return "", nil, ""
	}
	edges := 0
	for _, ev := range ts.Control.Events {
		if ev.Edge == "" {
			continue
		}
		edges++
		if edges == 2 {
			if name := eventSignal(ev.X); name != "" {
				return name, ev.X, ev.Edge
			}
		}
	}
	return "", nil, ""
}

// isConst reports whether an expression reads no names, as '0 and 4'b1 do.
func isConst(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if _, ok := n.(*ast.Ident); ok {
			found = true
		}
		return !found
	})
	return !found
}

// blockEdge is where a generate block meets the node around it: the signals
// its cells read from outside, and those they drive there. Only signals
// declared outside the block count; one the block reads and drives is an
// output.
func (b *schBuilder) blockEdge(own *sema.Scope, cells []*Cell) (in, out []Pin) {
	var reads, drives, ifaces []string
	for _, ic := range cells {
		for _, p := range ic.In {
			reads = addAll(reads, p.Nets)
			if p.Interface {
				ifaces = addAll(ifaces, p.Nets)
			}
		}
		for _, p := range ic.Out {
			drives = addAll(drives, p.Nets)
		}
	}
	outside := func(name string) bool {
		sym, ok := own.Own(arrayName(name))
		return !ok || sym == nil
	}
	// An interface from outside is two-way if something inside is connected
	// to it both ways, or the block as a whole reads and drives it. One
	// declared in the block drives its own net there and is no pin.
	var twoWay []string
	for _, s := range reads {
		switch {
		case !outside(s):
		case slices.Contains(ifaces, s) || slices.Contains(drives, s) && b.isInterfaceNet(s):
			in = append(in, Pin{Name: s, Nets: []string{s}, Interface: true})
			twoWay = append(twoWay, s)
		case !slices.Contains(drives, s) && b.isSignal(s):
			in = append(in, Pin{Name: s, Nets: []string{s}})
		}
	}
	for _, s := range drives {
		if outside(s) && b.isSignal(s) && !slices.Contains(twoWay, s) {
			out = append(out, Pin{Name: s, Nets: []string{s}})
		}
	}
	return in, out
}

// blockPorts are a generate block's ports: the signals it takes from the
// node around it and the ones it drives there, which the block is drawn with
// in that node's schematic. An interface is an inout port.
func (b *schBuilder) blockPorts(own *sema.Scope, cells []*Cell) []SchPort {
	in, out := b.blockEdge(own, cells)
	var ports []SchPort
	add := func(pins []Pin, dir PinDir) {
		for _, p := range pins {
			sp := SchPort{Name: p.Name, Dir: dir}
			if p.Interface {
				sp.Dir = InOut
			}
			if sym := b.scope.Lookup(arrayName(p.Name)).Symbol; sym != nil {
				sp.Bits, sp.Line = b.bits(sym), line(sym.Decl)
			}
			ports = append(ports, sp)
		}
	}
	add(in, In)
	add(out, Out)
	return ports
}

// childCell is a child instance or generate block as a cell.
func (b *schBuilder) childCell(c *Node) *Cell {
	if c.Kind == Block {
		cell := &Cell{Kind: CellBlock, Name: c.Name, Node: c, Line: c.Line}
		cell.In, cell.Out = b.blockEdge(c.src.Scope, c.Schematic().Cells)
		return cell
	}
	cell := &Cell{Kind: CellInstance, Name: c.Name, Label: c.Module, Node: c, Line: c.Line}
	if c.Unresolved {
		// A black box: no directions are known, so every connection is a pin
		// on one side, on whatever it reads or could drive.
		cell.Label = c.Module + "?"
		for i, pb := range c.src.Ports {
			p := Pin{Name: pb.Name}
			if p.Name == "" {
				p.Name = strconv.Itoa(i + 1)
			}
			if pb.Expr != nil {
				p.Nets = addAll(b.reads(pb.Expr, false), b.targets(pb.Expr))
			}
			cell.In = append(cell.In, p)
		}
		return cell
	}
	if c.VHDL {
		cell.Label += " [vhdl]"
	}
	if c.DefKind == "interface" {
		// An interface is a bundle the modules on it share: it drives a net
		// of its own name, which its users read.
		cell.Out = append(cell.Out, Pin{Name: c.Name, Nets: []string{c.Name}})
	}
	for _, pb := range c.src.Ports {
		p := Pin{Name: pb.Name}
		switch {
		case pb.Interface != nil:
			p.Nets, p.Interface = []string{b.interfaceNet(pb.Interface)}, true
		case len(pb.Elements) > 0:
			// An array of interfaces: one net per element, as {a, b} has.
			for _, el := range pb.Elements {
				p.Nets = addAll(p.Nets, []string{b.interfaceNet(el.Interface)})
			}
			p.Interface = true
		case pb.Expr != nil:
			if pb.Direction == ast.DirOutput {
				p.Nets = b.targets(pb.Expr)
			} else {
				p.Nets = b.reads(pb.Expr, false)
			}
		}
		if pb.Direction == ast.DirOutput {
			cell.Out = append(cell.Out, p)
		} else {
			cell.In = append(cell.In, p)
		}
	}
	return cell
}

// interfaceNet is the net an interface port is connected to: the interface
// instance's own name ("bus", "bus[1]") when it is declared in this node or a
// generate block around it, or else the name of the interface port of the
// enclosing module it came in through (for an element of a port that is an
// array of interfaces, the whole port).
func (b *schBuilder) interfaceNet(iface *elab.Node) string {
	for n := b.node; n != nil; n = n.Parent {
		if iface.Parent == n {
			return iface.Name
		}
		if n.Kind != elab.KindInstance {
			continue
		}
		for _, pb := range n.Ports {
			if pb.Interface == iface {
				return pb.Name
			}
			for _, el := range pb.Elements {
				if el.Interface == iface {
					return pb.Name // an element of an array port: the port's net
				}
			}
		}
		break
	}
	return iface.Name
}

// interfaceElem names a select of an element of an array of interfaces
// declared here or around, bus[i] or grid[i][j], as the element's own net,
// "bus[1]", evaluating the indexes (genvars included). It reports false for
// anything else, including an index that is not constant, which could select
// any element and so stays on the array's name.
func (b *schBuilder) interfaceElem(x *ast.Index) (string, bool) {
	if b.node == nil || b.inst == nil {
		return "", false
	}
	var indexes []ast.Expr
	var e ast.Expr = x
	for ix, ok := x, true; ok; ix, ok = e.(*ast.Index) {
		indexes = append(indexes, ix.Index)
		e = ix.X
	}
	id, ok := e.(*ast.Ident)
	if !ok {
		return "", false
	}
	if sym := b.scope.Lookup(id.Name).Symbol; sym == nil || sym.Kind != sema.SymInstance {
		return "", false
	}
	name := id.Name
	for _, index := range slices.Backward(indexes) {
		c, _ := b.inst.Eval(b.scope, index)
		if c.Invalid() {
			return "", false
		}
		v, ok := c.Int64()
		if !ok {
			return "", false
		}
		name += "[" + strconv.FormatInt(v, 10) + "]"
	}
	if b.ifaceElement(name) == nil {
		return "", false
	}
	return name, true
}

// ifaceElement is the interface instance called name ("bus[1]") declared in
// this node or a generate block around it, or nil.
func (b *schBuilder) ifaceElement(name string) *elab.Node {
	for n := b.node; n != nil; n = n.Parent {
		for _, c := range n.Children {
			if c.Name == name && c.Def != nil && c.Def.Kind.String() == "interface" {
				return c
			}
		}
		if n.Kind != elab.KindBlock {
			break
		}
	}
	return nil
}

// arrayName is a net's name without any element indexes: "bus" for "bus[1]".
func arrayName(net string) string {
	name, _, _ := strings.Cut(net, "[")
	return name
}

// lvalues is lvalueRoots, but with a select of an element of an array of
// interfaces (bus[i].ck) naming the element (bus[1]).
func (b *schBuilder) lvalues(e ast.Expr) []string {
	switch x := e.(type) {
	case *ast.Index:
		if name, ok := b.interfaceElem(x); ok {
			return []string{name}
		}
		return b.lvalues(x.X)
	case *ast.MemberSelect:
		return b.lvalues(x.X)
	case *ast.Paren:
		return b.lvalues(x.X)
	case *ast.RangeSelect:
		return b.lvalues(x.X)
	case *ast.WithRange:
		return b.lvalues(x.X)
	case *ast.Concat:
		var out []string
		for _, el := range x.Elems {
			out = append(out, b.lvalues(el)...)
		}
		return out
	}
	return lvalueRoots(e)
}

// targets are the signals among those an expression writes.
func (b *schBuilder) targets(e ast.Expr) []string {
	return b.signals(b.lvalues(e))
}

// eventNets is the net of a clock or reset, called name by eventSignal.
func (b *schBuilder) eventNets(name string, x ast.Expr) []string {
	if t := b.targets(x); len(t) == 1 && arrayName(t[0]) == name {
		return t
	}
	return b.signals([]string{name})
}

// isInterfaceNet reports whether a net is an interface: an instance of one,
// an array of them or an element, or an interface port.
func (b *schBuilder) isInterfaceNet(name string) bool {
	if b.node == nil {
		return false
	}
	if arrayName(name) != name {
		return b.ifaceElement(name) != nil
	}
	sym := b.scope.Lookup(name).Symbol
	if sym == nil {
		return false
	}
	switch sym.Kind {
	case sema.SymInstance:
		for n := b.node; n != nil; n = n.Parent {
			for _, c := range n.Children {
				if arrayName(c.Name) == name && c.Def != nil && c.Def.Kind.String() == "interface" {
					return true
				}
			}
			if n.Kind != elab.KindBlock {
				break
			}
		}
	case sema.SymPort:
		n := b.node
		for n.Kind == elab.KindBlock && n.Parent != nil {
			n = n.Parent
		}
		for _, p := range n.Ports {
			if p.Name == name {
				return p.Interface != nil || len(p.Elements) > 0
			}
		}
	}
	return false
}

// signals keeps the names that are signals (variables, nets and ports) of
// the node, dropping parameters, functions, types and the like.
func (b *schBuilder) signals(names []string) []string {
	var out []string
	for _, n := range names {
		if b.isSignal(n) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func (b *schBuilder) isSignal(name string) bool {
	if arrayName(name) != name {
		return b.ifaceElement(name) != nil // from interfaceElem
	}
	sym := b.scope.Lookup(name).Symbol
	if sym == nil {
		return b.implicit[name]
	}
	switch sym.Kind {
	case sema.SymVariable, sema.SymNet, sema.SymPort, sema.SymInstance:
		return true
	}
	return false
}

// reads returns the signals an expression reads. For an assignment target
// (lhs set) the written variable is not read, but its indexes are.
func (b *schBuilder) reads(e ast.Expr, lhs bool) []string {
	return b.readsExcept(e, lhs, nil)
}

func (b *schBuilder) readsExcept(e ast.Expr, lhs bool, local map[string]bool) []string {
	if e == nil {
		return nil
	}
	var names []string
	var walk func(e ast.Expr, target bool)
	walk = func(e ast.Expr, target bool) {
		switch e.(type) {
		case *ast.Index, *ast.MemberSelect:
			if !target && len(b.ignore) > 0 && b.ignore[ast.ExprString(e)] {
				return
			}
		}
		switch x := e.(type) {
		case *ast.Ident:
			if !target && !local[x.Name] {
				names = append(names, x.Name)
			}
			return
		case *ast.Index:
			if name, ok := b.interfaceElem(x); ok {
				if !target {
					names = append(names, name)
				}
				for ix := x; ix != nil; ix, _ = ix.X.(*ast.Index) {
					walk(ix.Index, false)
				}
				return
			}
			walk(x.X, target)
			walk(x.Index, false)
			return
		case *ast.RangeSelect:
			walk(x.X, target)
			walk(x.Left, false)
			walk(x.Right, false)
			return
		case *ast.WithRange:
			walk(x.X, target)
			return
		case *ast.MemberSelect:
			walk(x.X, target)
			return
		case *ast.Paren:
			walk(x.X, target)
			return
		case *ast.Concat:
			for _, el := range x.Elems {
				walk(el, target)
			}
			return
		case *ast.Call:
			// The function's name is not a signal; its arguments are read.
			for _, a := range x.Args {
				walk(a, false)
			}
			return
		}
		if target {
			return
		}
		ast.Inspect(e, func(n ast.Node) bool {
			if n == ast.Node(e) {
				return true
			}
			if sub, ok := n.(ast.Expr); ok {
				walk(sub, false)
				return false
			}
			return true
		})
	}
	walk(e, lhs)
	return b.signals(names)
}

// addAll appends the names of more not already in list.
func addAll(list, more []string) []string {
	for _, s := range more {
		if !slices.Contains(list, s) {
			list = append(list, s)
		}
	}
	return list
}
