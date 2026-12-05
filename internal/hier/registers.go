package hier

import (
	"slices"

	"github.com/jfetkotto/svparse/v2/ast"
	"github.com/jfetkotto/svparse/v2/elab"
	"github.com/jfetkotto/svparse/v2/sema"
)

// Register is a variable a node's own code stores in a flip-flop: one
// assigned inside a clocked process (always_ff, or always @ with an edge in
// its event list, LRM 9.2.2.4 and 9.4.2).
type Register struct {
	Name string
	// Type is the declared type with this instance's parameter values, such
	// as "logic [31:0]"; Bits is its size, 0 when it has no static size.
	Type string
	Bits int
	// Port is true for an output port the process drives directly.
	Port bool
	// Clock is the signal of the first edge in the process's event list,
	// such as "clk" for always_ff @(posedge clk or negedge rst_n); empty
	// when it is not a plain name. Edge is that edge: "posedge", "negedge"
	// or "edge" (either, LRM 9.4.2).
	Clock string
	Edge  string
	// Line (1-based) is where the register is declared.
	Line int
}

// Registers returns the registers declared and written by n's own code, in
// declaration order. Registers inside a generate block belong to that block's
// node. They are found the first time they are asked for, so loading a large
// design does not pay for nodes nobody looks at.
func (n *Node) Registers() []Register {
	if !n.regsDone {
		n.regs = findRegisters(n.src, n.tree.model)
		n.regsDone = true
	}
	return n.regs
}

// RegisterBits is the total size of n's registers.
func (n *Node) RegisterBits() int {
	total := 0
	for _, r := range n.Registers() {
		total += r.Bits
	}
	return total
}

func findRegisters(e *elab.Node, model *sema.Model) []Register {
	if e == nil || e.Scope == nil || model == nil {
		return nil
	}
	var body []ast.Decl
	if b, ok := e.Decl.(*ast.GenerateBlock); ok {
		body = b.Body
	} else if e.Def != nil {
		if c, ok := e.Def.Decl.(*ast.Container); ok {
			body = c.Body
		}
	}
	found := &regsFound{clocks: map[*sema.Symbol]clock{}}
	f := &regFinder{scope: e.Scope, found: found}
	for _, d := range body {
		ast.Walk(f, d)
	}
	if len(found.syms) == 0 {
		return nil
	}
	inst := model.NewInstance(e.Env)
	out := make([]Register, 0, len(found.syms))
	for _, sym := range found.syms {
		ck := found.clocks[sym]
		r := Register{Name: sym.Name, Port: sym.Kind == sema.SymPort, Clock: ck.name, Edge: ck.edge}
		if sym.Decl != nil {
			r.Line = sym.Decl.Pos().Line + 1
		}
		if t, _ := inst.TypeOf(sym); t != nil {
			r.Type = t.String()
			if b, ok := sema.Bits(t); ok {
				r.Bits = b
			}
		}
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b Register) int { return a.Line - b.Line })
	return out
}

// regsFound collects the registers of one node, in the order they are
// first written.
type regsFound struct {
	syms []*sema.Symbol
	// clocks is the clock of each symbol's first clocked process.
	clocks map[*sema.Symbol]clock
}

// clock is the first edge of a clocked process's event list.
type clock struct{ name, edge string }

// regFinder walks a node's own body, recording each variable assigned inside
// a clocked process. It does not descend into generate constructs, which are
// elaborated as nodes of their own.
type regFinder struct {
	scope *sema.Scope
	found *regsFound
	// inClocked is set inside a clocked process, with that process's clock
	// and the names declared locally in it (temporaries, not state).
	inClocked bool
	clock     clock
	local     map[string]bool
}

func (f *regFinder) Visit(n ast.Node) ast.Visitor {
	switch n := n.(type) {
	case nil:
		return nil
	case *ast.GenerateIf, *ast.GenerateFor, *ast.GenerateCase, *ast.GenerateBlock:
		return nil
	case *ast.Always:
		ck, ok := clockOf(n)
		if !ok {
			return nil // combinational or latch: no flops
		}
		return &regFinder{scope: f.scope, found: f.found, inClocked: true, clock: ck, local: localNames(n.Body)}
	case *ast.Assign:
		if f.inClocked {
			for _, name := range lvalueRoots(n.LHS) {
				f.record(name)
			}
		}
	}
	return f
}

func (f *regFinder) record(name string) {
	if name == "" || f.local[name] {
		return
	}
	sym := f.scope.Lookup(name).Symbol
	if sym == nil || !isVariable(sym) || slices.Contains(f.found.syms, sym) {
		return
	}
	f.found.syms = append(f.found.syms, sym)
	f.found.clocks[sym] = f.clock
}

// clockOf reports whether an always procedure is clocked, and the signal and
// edge of the first edge in its event list. always_ff is clocked by
// definition; a plain always is when its event list has an edge (posedge,
// negedge or edge).
func clockOf(a *ast.Always) (clock, bool) {
	switch a.Kind {
	case "always_comb", "always_latch":
		return clock{}, false
	}
	ts, ok := a.Body.(*ast.TimedStmt)
	if !ok || ts.Control == nil {
		return clock{}, a.Kind == "always_ff"
	}
	for _, ev := range ts.Control.Events {
		if ev.Edge != "" {
			ck := clock{edge: ev.Edge}
			if id, ok := ev.X.(*ast.Ident); ok {
				ck.name = id.Name
			}
			return ck, true
		}
	}
	return clock{}, a.Kind == "always_ff"
}

// localNames are the variables declared inside a statement: block locals and
// loop variables.
func localNames(s ast.Stmt) map[string]bool {
	out := map[string]bool{}
	ast.Inspect(s, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Block:
			for _, d := range n.Decls {
				if v, ok := d.(*ast.Variable); ok {
					out[v.Name] = true
				}
			}
		case *ast.For:
			for _, d := range n.InitDecls {
				if v, ok := d.(*ast.Variable); ok {
					out[v.Name] = true
				}
			}
		case *ast.Foreach:
			for _, name := range n.Vars {
				out[name] = true
			}
		}
		return true
	})
	return out
}

// lvalueRoots returns the variables an assignment target writes: "x" for
// "x[i].f", each element of a concatenation.
func lvalueRoots(e ast.Expr) []string {
	switch e := e.(type) {
	case *ast.Ident:
		return []string{e.Name}
	case *ast.Paren:
		return lvalueRoots(e.X)
	case *ast.Index:
		return lvalueRoots(e.X)
	case *ast.RangeSelect:
		return lvalueRoots(e.X)
	case *ast.WithRange:
		return lvalueRoots(e.X)
	case *ast.MemberSelect:
		return lvalueRoots(e.X)
	case *ast.Concat:
		var out []string
		for _, el := range e.Elems {
			out = append(out, lvalueRoots(el)...)
		}
		return out
	}
	return nil
}

var netTypeNames = map[string]bool{
	"wire": true, "tri": true, "wand": true, "wor": true, "triand": true, "trior": true,
	"tri0": true, "tri1": true, "supply0": true, "supply1": true, "uwire": true, "trireg": true,
}

// isVariable reports whether a symbol is a variable, which can hold state,
// rather than a net (LRM 6.5). An output port counts when it is declared
// with a variable type ("output logic q") or with "var" ("output var q").
func isVariable(sym *sema.Symbol) bool {
	switch sym.Kind {
	case sema.SymVariable:
		v, ok := sym.Decl.(*ast.Variable)
		return !ok || (v.NetQualifier == "" && !netTypeNames[v.Type.Name])
	case sema.SymPort:
		p, ok := portOf(sym)
		if !ok || p.Direction == ast.DirInout {
			return false
		}
		if v, ok := sym.Redeclared.(*ast.Variable); ok {
			return !netTypeNames[v.Type.Name]
		}
		if p.Var {
			return true
		}
		return p.Type.Name != "" && !netTypeNames[p.Type.Name]
	}
	return false
}

// portOf is the declaration of a port as it takes effect: a port of an ANSI
// list written with neither direction nor type takes both from the port
// before it ("input logic a, b"; LRM 23.2.2.3).
func portOf(sym *sema.Symbol) (*ast.Port, bool) {
	if sym.Port != nil {
		return sym.Port, true
	}
	p, ok := sym.Decl.(*ast.Port)
	return p, ok
}
