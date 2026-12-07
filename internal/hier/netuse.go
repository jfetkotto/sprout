package hier

// Which parts of a signal each end of a net uses. A schematic joins pins by
// signal name, so a pin on data[2] and one on all of data look the same; this
// goes back to the source behind a pin to tell them apart. It is worked out
// on demand, for the one net being described, so building and drawing a
// schematic cost no more.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/jfetkotto/svparse/v2/ast"
	"github.com/jfetkotto/svparse/v2/elab"
	"github.com/jfetkotto/svparse/v2/sema"
)

// step is one select applied to a signal: ".addr", "[3]" or "[7:4]".
type step struct {
	member string
	// For an index or a range. known is set when the bounds are constant, in
	// which case lo and hi are their values as the source orders them.
	index, ranged, known bool
	left, right          int64
	text                 string // as written, without the brackets
}

// use is one reference to a signal: the selects applied to it, none for the
// whole of it, and whether it is written.
type use struct {
	path  []step
	write bool
}

// maxBlockDepth bounds the walk into the blocks and instances behind a pin.
const maxBlockDepth = 16

type useFinder struct {
	net   string
	node  *Node
	scope *sema.Scope
	inst  *sema.Instance
	sch   *schBuilder
	local map[string]bool
	found []use
}

func (n *Node) finder(net string, scope *sema.Scope) *useFinder {
	f := &useFinder{net: net, node: n, scope: scope, sch: &schBuilder{scope: scope}}
	if n.tree != nil && n.tree.model != nil && n.src != nil {
		f.inst = n.tree.model.NewInstance(n.src.Env)
	}
	return f
}

// expr records the references to the net in an expression, which is written to
// if write is set: its indexes are read either way.
func (f *useFinder) expr(e ast.Expr, write bool) {
	if e == nil {
		return
	}
	if path, ok := f.chain(e); ok {
		f.found = append(f.found, use{path: path, write: write})
		return
	}
	switch x := e.(type) {
	case *ast.Paren:
		f.expr(x.X, write)
		return
	case *ast.Concat:
		for _, el := range x.Elems {
			f.expr(el, write)
		}
		return
	case *ast.Index:
		f.expr(x.X, write)
		f.expr(x.Index, false)
		return
	case *ast.RangeSelect:
		f.expr(x.X, write)
		f.expr(x.Left, false)
		f.expr(x.Right, false)
		return
	case *ast.MemberSelect:
		f.expr(x.X, write)
		return
	}
	ast.Inspect(e, func(n ast.Node) bool {
		if n == ast.Node(e) {
			return true
		}
		if sub, ok := n.(ast.Expr); ok {
			f.expr(sub, false)
			return false
		}
		return true
	})
}

// chain reads e as the net with selects applied to it, such as a[i].b[3:0],
// recording what the indexes themselves read.
func (f *useFinder) chain(e ast.Expr) ([]step, bool) {
	root := e
	for {
		switch x := root.(type) {
		case *ast.Paren:
			root = x.X
		case *ast.Index:
			root = x.X
		case *ast.RangeSelect:
			root = x.X
		case *ast.MemberSelect:
			root = x.X
		case *ast.Ident:
			// "bus[1]" is the net of an element of an array of interfaces.
			if x.Name != f.net && !strings.HasPrefix(f.net, x.Name+"[") {
				return nil, false
			}
			if f.local[x.Name] {
				return nil, false
			}
			path := f.steps(e)
			if x.Name != f.net {
				if len(path) == 0 || !path[0].index || !path[0].known || f.net != x.Name+"["+strconv.FormatInt(path[0].left, 10)+"]" {
					return nil, false
				}
				path = path[1:]
			}
			return path, true
		default:
			return nil, false
		}
	}
}

func (f *useFinder) steps(e ast.Expr) []step {
	switch x := e.(type) {
	case *ast.Paren:
		return f.steps(x.X)
	case *ast.MemberSelect:
		return append(f.steps(x.X), step{member: x.Member})
	case *ast.Index:
		path := f.steps(x.X)
		f.expr(x.Index, false)
		s := step{index: true, text: ast.ExprString(x.Index)}
		s.left, s.known = f.constant(x.Index)
		s.right = s.left
		return append(path, s)
	case *ast.RangeSelect:
		path := f.steps(x.X)
		f.expr(x.Left, false)
		f.expr(x.Right, false)
		op := ":"
		switch x.Kind {
		case ast.RangePlus:
			op = "+:"
		case ast.RangeMinus:
			op = "-:"
		}
		s := step{ranged: true, text: ast.ExprString(x.Left) + op + ast.ExprString(x.Right)}
		l, ok1 := f.constant(x.Left)
		r, ok2 := f.constant(x.Right)
		if ok1 && ok2 {
			s.known, s.left, s.right = true, l, r
			// "[b+:w]" and "[b-:w]" are the w elements up or down from b.
			switch x.Kind {
			case ast.RangePlus:
				s.left, s.right = l+r-1, l
			case ast.RangeMinus:
				s.left, s.right = l, l-r+1
			}
		}
		return append(path, s)
	}
	return nil
}

// constant is the value of an index that reads no signal or local variable: a
// literal, parameter, enum value or genvar.
func (f *useFinder) constant(e ast.Expr) (int64, bool) {
	if f.inst == nil || len(f.sch.reads(e, false)) > 0 {
		return 0, false
	}
	local := false
	ast.Inspect(e, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && f.local[id.Name] {
			local = true
		}
		return !local
	})
	if local {
		return 0, false
	}
	c, _ := f.inst.Eval(f.scope, e)
	return c.Int64()
}

// process records the references in an always block: what its assignments
// write, and everything else as read.
func (f *useFinder) process(body ast.Stmt) {
	f.local = localNames(body)
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Assign:
			f.expr(n.LHS, true)
			if n.Op != "=" && n.Op != "<=" {
				f.expr(n.LHS, false)
			}
			f.expr(n.RHS, false)
			return false
		case *ast.Call:
			for _, x := range f.sch.callWrites(n) {
				f.expr(x, true)
			}
			f.expr(n, false)
			return false
		case ast.Expr:
			f.expr(n, false)
			return false
		}
		return true
	})
}

// cell records every reference to the net by one cell of f's node.
func (f *useFinder) cell(c *Cell, depth int) {
	switch c.Kind {
	case CellLogic, CellFlop:
		switch d := c.src.(type) {
		case *ast.ContinuousAssign:
			for i := range d.Assigns {
				f.expr(d.Assigns[i].LHS, true)
				f.expr(d.Assigns[i].RHS, false)
			}
		case *ast.Variable: // a net declared with a value
			if d.Name == f.net {
				f.found = append(f.found, use{write: true})
			}
			f.expr(d.InitialExpr, false)
		case *ast.GateInstantiation:
			outs, ins := gateTerminals(d.Gate, c.gate.Terminals)
			for _, x := range outs {
				f.expr(x, true)
			}
			for _, x := range ins {
				f.expr(x, false)
			}
		case *ast.Always:
			f.process(d.Body)
		}
	case CellInstance:
		if c.Node == nil || c.Node.src == nil {
			return
		}
		for _, p := range c.Node.src.Ports {
			f.port(c.Node, p, depth)
		}
	case CellBlock:
		if c.Node == nil || c.Node.src == nil || depth >= maxBlockDepth {
			return
		}
		// Inside the block its genvar is a constant, so look from there.
		in := c.Node.finder(f.net, c.Node.src.Scope)
		if _, own := c.Node.src.Scope.Own(f.net); own {
			return
		}
		for _, inner := range c.Node.Schematic().Cells {
			in.cell(inner, depth+1)
		}
		f.found = append(f.found, in.found...)
	}
}

// port records what connection p of the child instance does with the net.
func (f *useFinder) port(child *Node, p elab.PortBinding, depth int) {
	switch {
	case p.Interface != nil || len(p.Elements) > 0:
		// What the child does with the members of its interface port.
		if f.sch.node == nil || depth >= maxBlockDepth || !f.reaches(p) {
			return
		}
		in := child.finder(p.Name, child.src.Scope)
		in.sch.node = child.src
		for _, inner := range child.Schematic().Cells {
			in.cell(inner, depth+1)
		}
		f.found = append(f.found, f.element(p, in.found)...)
	case p.Expr != nil:
		f.expr(p.Expr, p.Direction == ast.DirOutput)
		if child.Unresolved {
			f.expr(p.Expr, true)
		}
	}
}

// element narrows a child's uses of an array of interfaces to the one element
// f's net is, dropping that index; uses of the other elements are not of this
// net. They are kept as they are when the net is the whole array.
func (f *useFinder) element(p elab.PortBinding, found []use) []use {
	var mine []string // the indexes of the elements the net is, "[1]"
	for _, el := range p.Elements {
		if f.sch.interfaceNet(el.Interface) == f.net {
			mine = append(mine, strings.TrimPrefix(el.Name, p.Name))
		}
	}
	if len(mine) != 1 || len(p.Elements) == 1 {
		return found
	}
	var out []use
	for _, u := range found {
		switch {
		case len(u.path) == 0 || !u.path[0].index || !u.path[0].known:
			out = append(out, u) // may be any element
		case mine[0] == "["+strconv.FormatInt(u.path[0].left, 10)+"]":
			out = append(out, use{path: u.path[1:], write: u.write})
		}
	}
	return out
}

// reaches reports whether an interface connection is to the interface f's net
// names.
func (f *useFinder) reaches(p elab.PortBinding) bool {
	if p.Interface != nil {
		return f.sch.interfaceNet(p.Interface) == f.net
	}
	return slices.ContainsFunc(p.Elements, func(el elab.InterfaceElement) bool {
		return f.sch.interfaceNet(el.Interface) == f.net
	})
}

// uses are the references to net behind pin k of cell c, an output when out
// is set. A block's or an interface user's are those of the cells inside it.
func (n *Node) uses(c *Cell, k int, out bool, net string) []use {
	if n.src == nil || n.src.Scope == nil {
		return nil
	}
	pins := c.In
	if out {
		pins = c.Out
	}
	if k >= len(pins) {
		return nil
	}
	p := pins[k]
	scope := n.src.Scope
	if c.scope != nil {
		scope = c.scope
	}
	f := n.finder(net, scope)
	f.sch.node = n.src
	switch c.Kind {
	case CellFlop:
		if p.Clock || p.Name == "R" {
			return []use{{}}
		}
		a, ok := c.src.(*ast.Always)
		if !ok {
			return nil
		}
		if out {
			f.process(a.Body)
		} else {
			// D is a copy: only what is assigned to this register.
			ast.Inspect(a.Body, func(x ast.Node) bool {
				if as, ok := x.(*ast.Assign); ok && slices.Contains(lvalueRoots(as.LHS), c.Name) {
					f.expr(as.RHS, false)
				}
				return true
			})
		}
	case CellInstance:
		if c.Node == nil || c.Node.src == nil {
			return nil
		}
		if c.Node.DefKind == "interface" && out && c.Node.Name == net {
			return []use{{write: true}}
		}
		for _, pb := range c.Node.src.Ports {
			if pb.Name == p.Name {
				f.port(c.Node, pb, 0)
			}
		}
		if c.Node.Unresolved && len(f.found) == 0 {
			return nil
		}
	default:
		f.cell(c, 0)
	}
	// An output pin is what is written and an input what is read, except for
	// an interface, whose users do both through their one pin, and for logic
	// or a block that reads what it drives, which the schematic draws as an
	// output only: its reads are listed there or nowhere.
	loop := out && (c.Kind == CellLogic || c.Kind == CellBlock) &&
		!slices.ContainsFunc(c.In, func(in Pin) bool { return slices.Contains(in.Nets, net) })
	if p.Interface || loop || c.Node != nil && c.Node.Unresolved {
		return f.found
	}
	return slices.DeleteFunc(f.found, func(u use) bool { return u.write != out })
}
