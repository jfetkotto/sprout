package hier

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jfetkotto/svparse/v2/ast"
)

// Logic returns the gates of a logic cell: its expressions as operators,
// its ifs and ?: as multiplexers, a case as one multiplexer, and anything
// harder, such as a loop, as one box. Its inputs and outputs are ports, the
// signals it reads and the variables it assigns. It is nil for any other
// cell.
func (c *Cell) Logic() *Schematic {
	if c.Kind != CellLogic || c.src == nil {
		return nil
	}
	if c.gates == nil {
		c.gates = buildLogic(c)
	}
	return c.gates
}

// SourceLines returns the first and last lines (1-based) of a logic cell's
// source that hold its statements; closing keywords such as end can follow
// the last.
func (c *Cell) SourceLines() (from, to int) {
	if c.src == nil {
		return 0, 0
	}
	from, to = line(c.src), line(c.src)
	ast.Inspect(c.src, func(n ast.Node) bool {
		if n != nil {
			to = max(to, line(n))
		}
		return true
	})
	return from, to
}

type logicBuilder struct {
	sch    *schBuilder
	out    *Schematic
	local  map[string]bool
	inputs []string
	// assigned are the variables written, in the order first written.
	assigned []string
	nets     int
}

type env map[string]string

func (e env) copy() env {
	out := make(env, len(e))
	for k, v := range e {
		out[k] = v
	}
	return out
}

func buildLogic(c *Cell) *Schematic {
	b := &logicBuilder{sch: &schBuilder{scope: c.scope, implicit: c.implicit}, out: &Schematic{}, local: map[string]bool{}}
	e := env{}
	switch d := c.src.(type) {
	case *ast.ContinuousAssign:
		for i := range d.Assigns {
			a := &d.Assigns[i]
			b.assign(a.LHS, b.expr(a.RHS, e), e)
		}
	case *ast.GateInstantiation:
		outs, ins := gateTerminals(d.Gate, c.gate.Terminals)
		var pins []Pin
		for _, x := range ins {
			pins = append(pins, pin("", b.expr(x, e)))
		}
		var names []string
		for _, o := range outs {
			names = append(names, ast.ExprString(o))
		}
		for i, n := range b.gate(d.Gate, pins, names...) {
			b.assign(outs[i], n, e)
		}
	case *ast.Variable: // a net declared with a value
		lhs := &ast.Ident{Name: d.Name}
		lhs.SetPos(d.Pos())
		b.assign(lhs, b.expr(d.InitialExpr, e), e)
	case *ast.Always:
		b.local = localNames(d.Body)
		body := d.Body
		if ts, ok := body.(*ast.TimedStmt); ok {
			body = ts.Body
		}
		// The asynchronous reset goes to the flops' R, not the logic, so
		// its branch is left out.
		if c.reset != "" {
			if f, ok := body.(*ast.If); ok && b.isReset(f.Cond, c) {
				body = f.Else
			}
		}
		if body != nil {
			b.exec(body, e)
		}
	}
	for _, name := range b.inputs {
		b.out.Ports = append(b.out.Ports, SchPort{Name: name, Dir: In})
	}
	for _, name := range b.assigned {
		b.out.Ports = append(b.out.Ports, SchPort{Name: name, Dir: Out, Net: e[name]})
	}
	return b.out
}

// isReset reports whether a condition tests the cell's asynchronous reset and
// nothing else.
func (b *logicBuilder) isReset(x ast.Expr, c *Cell) bool {
	if c.resetText == "" {
		return b.readsOnly(x, c.reset)
	}
	// Part of a signal: the condition must name that part, and read nothing
	// besides it.
	found := false
	ast.Inspect(x, func(n ast.Node) bool {
		if e, ok := n.(ast.Expr); ok && ast.ExprString(e) == c.resetText {
			found = true
		}
		return !found
	})
	rest := *b.sch
	rest.ignore = map[string]bool{c.resetText: true}
	return found && len(rest.reads(x, false)) == 0
}

// readsOnly reports whether an expression reads the signal name and no
// other.
func (b *logicBuilder) readsOnly(x ast.Expr, name string) bool {
	r := b.sch.reads(x, false)
	return len(r) == 1 && r[0] == name
}

func (b *logicBuilder) fresh() string {
	b.nets++
	return fmt.Sprintf("·%d", b.nets)
}

// input is the net of a signal read from outside: a port of its own.
func (b *logicBuilder) input(name string) string {
	if !slices.Contains(b.inputs, name) {
		b.inputs = append(b.inputs, name)
	}
	return name
}

// gate adds an operator with the given inputs and outputs, and returns the
// nets of its outputs.
func (b *logicBuilder) gate(label string, ins []Pin, outs ...string) []string {
	label = shorten(label, 24)
	c := &Cell{Kind: CellGate, Name: label, Label: label, In: ins}
	var nets []string
	if len(outs) == 0 {
		outs = []string{""}
	}
	for _, o := range outs {
		n := b.fresh()
		nets = append(nets, n)
		c.Out = append(c.Out, Pin{Name: o, Nets: []string{n}})
	}
	b.out.Cells = append(b.out.Cells, c)
	return nets
}

func (b *logicBuilder) constant(text string) string {
	text = shorten(text, 24)
	n := b.fresh()
	b.out.Cells = append(b.out.Cells, &Cell{Kind: CellConst, Name: text, Label: text, Out: []Pin{{Nets: []string{n}}}})
	return n
}

func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func pin(name, net string) Pin { return Pin{Name: name, Nets: []string{net}} }

// value is the current value of a variable: what the logic last assigned
// it, or else the signal itself, read from outside.
func (b *logicBuilder) value(name string, e env) string {
	if v, ok := e[name]; ok {
		return v
	}
	return b.input(name)
}

var associative = map[string]bool{"&": true, "|": true, "^": true, "&&": true, "||": true, "+": true, "*": true}

var reductions = map[string]bool{"&": true, "|": true, "^": true, "~&": true, "~|": true, "~^": true, "^~": true}

// expr adds the gates computing an expression, and returns its net.
func (b *logicBuilder) expr(x ast.Expr, e env) string {
	switch x := x.(type) {
	case nil:
		return b.constant("?")
	case *ast.Paren:
		return b.expr(x.X, e)
	case *ast.Ident:
		if b.local[x.Name] || b.sch.isSignal(x.Name) {
			return b.value(x.Name, e)
		}
		return b.constant(x.Name) // a parameter, an enum value
	case *ast.Literal:
		return b.constant(x.Text)
	case *ast.MemberSelect:
		// A field of an interface or struct reads as a signal of its own.
		if roots := lvalueRoots(x); len(roots) == 1 && b.sch.isSignal(roots[0]) {
			return b.value(ast.ExprString(x), e)
		}
	case *ast.Unary:
		label := x.Op
		if reductions[x.Op] {
			label = "reduce " + x.Op
		}
		return b.gate(label, []Pin{pin("", b.expr(x.X, e))})[0]
	case *ast.Binary:
		var ins []Pin
		for _, op := range b.operands(x.Op, x) {
			ins = append(ins, pin("", b.expr(op, e)))
		}
		return b.gate(x.Op, ins)[0]
	case *ast.Conditional:
		return b.gate("mux", []Pin{pin("S", b.expr(x.Cond, e)), pin("0", b.expr(x.Else, e)), pin("1", b.expr(x.Then, e))})[0]
	case *ast.Concat:
		var ins []Pin
		for _, el := range x.Elems {
			ins = append(ins, pin("", b.expr(el, e)))
		}
		return b.gate("{ }", ins)[0]
	case *ast.Replicate:
		var ins []Pin
		for _, el := range x.Elems {
			ins = append(ins, pin("", b.expr(el, e)))
		}
		return b.gate("{"+ast.ExprString(x.Count)+"{ }}", ins)[0]
	case *ast.Index:
		if b.constantExpr(x.Index) {
			return b.gate("["+ast.ExprString(x.Index)+"]", []Pin{pin("", b.expr(x.X, e))})[0]
		}
		return b.gate("[ ]", []Pin{pin("", b.expr(x.X, e)), pin("i", b.expr(x.Index, e))})[0]
	case *ast.RangeSelect:
		label := strings.ReplaceAll(strings.TrimPrefix(ast.ExprString(x), ast.ExprString(x.X)), " : ", ":")
		ins := []Pin{pin("", b.expr(x.X, e))}
		for _, bound := range []ast.Expr{x.Left, x.Right} {
			if !b.constantExpr(bound) {
				ins = append(ins, pin("i", b.expr(bound, e)))
			}
		}
		return b.gate(label, ins)[0]
	case *ast.Call:
		var ins []Pin
		for _, a := range x.Args {
			ins = append(ins, pin("", b.expr(a, e)))
		}
		return b.gate(ast.ExprString(x.Func)+"()", ins)[0]
	case *ast.Cast:
		return b.gate(ast.ExprString(x.Type)+"'", []Pin{pin("", b.expr(x.X, e))})[0]
	}
	// Anything else is one box, fed by the signals it reads.
	reads := b.sch.readsExcept(x, false, b.local)
	if len(reads) == 0 {
		return b.constant(ast.ExprString(x))
	}
	var ins []Pin
	for _, r := range reads {
		ins = append(ins, pin(r, b.value(r, e)))
	}
	return b.gate(ast.ExprString(x), ins)[0]
}

// operands flattens a chain of one associative operator, so a & b & c is
// one gate with three inputs.
func (b *logicBuilder) operands(op string, x ast.Expr) []ast.Expr {
	for {
		p, ok := x.(*ast.Paren)
		if !ok {
			break
		}
		x = p.X
	}
	bin, ok := x.(*ast.Binary)
	if !ok || bin.Op != op {
		return []ast.Expr{x}
	}
	if !associative[op] {
		return []ast.Expr{bin.X, bin.Y}
	}
	return append(b.operands(op, bin.X), b.operands(op, bin.Y)...)
}

// constantExpr reports whether an expression reads no signal, as 3 and
// WIDTH-1 do.
func (b *logicBuilder) constantExpr(x ast.Expr) bool {
	return len(b.sch.readsExcept(x, false, b.local)) == 0
}

// assign records that the target now holds net v.
func (b *logicBuilder) assign(lhs ast.Expr, v string, e env) {
	switch t := lhs.(type) {
	case *ast.Paren:
		b.assign(t.X, v, e)
		return
	case *ast.Ident:
		b.set(t.Name, v, e)
		return
	case *ast.MemberSelect:
		if roots := lvalueRoots(t); len(roots) == 1 && b.sch.isSignal(roots[0]) {
			b.set(ast.ExprString(t), v, e)
			return
		}
	case *ast.Concat:
		var names []string
		for _, el := range t.Elems {
			names = append(names, ast.ExprString(el))
		}
		outs := b.gate("split", []Pin{pin("", v)}, names...)
		for i, el := range t.Elems {
			b.assign(el, outs[i], e)
		}
		return
	}
	// A part of a variable: the rest keeps its value.
	roots := lvalueRoots(lhs)
	if len(roots) != 1 {
		return
	}
	root := roots[0]
	ins := []Pin{pin("", b.value(root, e)), pin("=", v)}
	for _, idx := range b.sch.readsExcept(lhs, true, b.local) {
		ins = append(ins, pin("i", b.value(idx, e)))
	}
	label := strings.TrimPrefix(ast.ExprString(lhs), root) + " ="
	b.set(root, b.gate(label, ins)[0], e)
}

func (b *logicBuilder) set(name, v string, e env) {
	e[name] = v
	if !b.local[name] && !slices.Contains(b.assigned, name) {
		b.assigned = append(b.assigned, name)
	}
}

// exec runs a statement over the values in e, which it updates.
func (b *logicBuilder) exec(s ast.Stmt, e env) {
	switch s := s.(type) {
	case nil:
	case *ast.Block:
		for _, st := range s.Stmts {
			b.exec(st, e)
		}
	case *ast.TimedStmt:
		b.exec(s.Body, e)
	case *ast.Assign:
		v := b.expr(s.RHS, e)
		if op, ok := strings.CutSuffix(s.Op, "="); ok && op != "" && op != "<" {
			// a += b and the like
			v = b.gate(op, []Pin{pin("", b.expr(s.LHS, e)), pin("", v)})[0]
		}
		b.assign(s.LHS, v, e)
	case *ast.If:
		sel := b.expr(s.Cond, e)
		then, other := e.copy(), e.copy()
		b.exec(s.Then, then)
		b.exec(s.Else, other)
		b.merge(e, sel, []env{other, then}, []string{"0", "1"})
	case *ast.Case:
		sel := b.expr(s.Subject, e)
		var envs []env
		var labels []string
		var dflt env
		for _, it := range s.Items {
			ie := e.copy()
			b.exec(it.Body, ie)
			if it.Default {
				dflt = ie
				continue
			}
			var vals []string
			for _, x := range it.Exprs {
				vals = append(vals, ast.ExprString(x))
			}
			envs = append(envs, ie)
			labels = append(labels, shorten(strings.Join(vals, ","), 12))
		}
		if dflt == nil {
			dflt = e.copy()
		}
		b.merge(e, sel, append(envs, dflt), append(labels, "default"))
	default:
		b.opaque(s, e)
	}
}

// merge joins the values the branches of an if or case left, through a
// multiplexer for each variable they disagree on.
func (b *logicBuilder) merge(e env, sel string, envs []env, labels []string) {
	var names []string
	for _, name := range b.assigned {
		for _, be := range envs {
			if be[name] != e[name] && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	for _, name := range names {
		ins := []Pin{pin("S", sel)}
		same := true
		var first string
		for i, be := range envs {
			v, ok := be[name]
			if !ok {
				v = b.value(name, e)
			}
			if i == 0 {
				first = v
			} else if v != first {
				same = false
			}
			ins = append(ins, pin(labels[i], v))
		}
		if same {
			b.set(name, first, e)
			continue
		}
		b.set(name, b.gate("mux", ins)[0], e)
	}
}

// opaque adds a statement it does not break down, such as a loop, as one
// box from what it reads to what it writes.
func (b *logicBuilder) opaque(s ast.Stmt, e env) {
	var reads, writes []string
	ast.Inspect(s, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Assign:
			for _, r := range lvalueRoots(n.LHS) {
				if !b.local[r] {
					writes = addAll(writes, b.sch.signals([]string{r}))
				}
			}
			reads = addAll(reads, b.sch.readsExcept(n.LHS, true, b.local))
			reads = addAll(reads, b.sch.readsExcept(n.RHS, false, b.local))
			return false
		case *ast.Call:
			for _, x := range b.sch.callWrites(n) {
				for _, r := range lvalueRoots(x) {
					if !b.local[r] {
						writes = addAll(writes, b.sch.signals([]string{r}))
					}
				}
			}
			reads = addAll(reads, b.sch.readsExcept(n, false, b.local))
			return false
		case ast.Expr:
			reads = addAll(reads, b.sch.readsExcept(n, false, b.local))
			return false
		}
		return true
	})
	var ins []Pin
	for _, r := range reads {
		ins = append(ins, pin(r, b.value(r, e)))
	}
	label := strings.ToLower(strings.TrimPrefix(fmt.Sprintf("%T", s), "*ast."))
	if len(writes) == 0 {
		return
	}
	outs := b.gate(label, ins, writes...)
	for i, w := range writes {
		b.set(w, outs[i], e)
	}
}
