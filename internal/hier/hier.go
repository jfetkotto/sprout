// Package hier is sprout's own model of an elaborated instance hierarchy.
//
// It is built once from an svparse elab.Design and holds only what the
// browsers show, so the TUI (and later the web GUI) never reach into svparse
// types. Power intent from UPF will be attached to these nodes later.
package hier

import (
	"path/filepath"
	"strconv"

	"github.com/jfetkotto/svparse/v2/ast"
	"github.com/jfetkotto/svparse/v2/elab"
	"github.com/jfetkotto/svparse/v2/sema"

	"github.com/jfetkotto/sprout/internal/vhdl"
)

// Tag marks an instance whose RTL is not all there to see, for a browser to
// show after its module name: " [?]" for a black box, " [vhdl]" for a VHDL
// entity, " [lib]" for a library cell, else "". It is text, not colour, as colours are kept for power
// domains.
func Tag(n *Node) string {
	switch {
	case n.Unresolved:
		return " [?]"
	case n.VHDL:
		return " [vhdl]"
	case n.Library:
		return " [lib]"
	}
	return ""
}

// Kind says what a Node is.
type Kind uint8

const (
	// Instance is an instance of a module, interface or program.
	Instance Kind = iota
	// Block is a generate block: a loop iteration, a selected if/case
	// branch, or a bare begin/end.
	Block
)

func (k Kind) String() string {
	if k == Block {
		return "generate block"
	}
	return "instance"
}

// Param is a parameter with the value it ended up with.
type Param struct {
	Name string
	// Value is the value in the default radix; Show gives the others.
	Value string
	// value is the constant, for a value that has a radix, else nil.
	value *sema.Const
	// Overridden is true when the instantiation set the value.
	Overridden bool
	// Local is true for a localparam, or a parameter that cannot be
	// overridden.
	Local bool
}

// Node is one instance or generate block.
type Node struct {
	Name string
	Kind Kind
	// Module is the definition's name; empty for a block.
	Module string
	// DefKind is "module", "interface" or "program"; empty for a block.
	DefKind string
	// Path is the full hierarchical name, such as "top.g[1].u".
	Path string
	// File and Line (1-based) locate the instantiation or the block; zero
	// for a top.
	File string
	Line int
	// Unresolved is true for a black box: an instance of a module defined
	// nowhere. Module is the name it uses; there is no definition, and
	// nothing below it.
	Unresolved bool
	// Library is true for an instance of a module defined in a library file
	// (a cell or macro model, not the design's own RTL).
	Library bool
	// VHDL is true for an instance of a VHDL entity, of which only the
	// generics and ports are known.
	VHDL bool
	// DefFile and DefLine (1-based) locate the definition of an instance.
	DefFile string
	DefLine int
	Params  []Param

	Parent   *Node
	Children []*Node
	// Depth is 0 for a top.
	Depth int
	// Index is the node's position in Tree.All.
	Index int
	// Descendants is the number of nodes below n. In preorder they are
	// All[Index+1 : Index+1+Descendants].
	Descendants int

	// src and tree let Registers work out a node's registers on demand.
	src      *elab.Node
	tree     *Tree
	regs     []Register
	regsDone bool
	sch      *Schematic
}

// IsLast reports whether n is the last child of its parent. A top is never
// drawn with a connector, so the answer for one does not matter.
func (n *Node) IsLast() bool {
	if n.Parent == nil {
		return true
	}
	return n.Parent.Children[len(n.Parent.Children)-1] == n
}

// Tree is a whole hierarchy.
type Tree struct {
	Roots []*Node
	// All holds every node in preorder (parents before children, siblings in
	// source order), indexed by Node.Index.
	All []*Node
	// Unresolved counts the black boxes.
	Unresolved int
	// Unsized are the ports, by module, of VHDL entities whose size is not
	// known (design.Result.Unsized); set it before any schematic is asked for.
	Unsized map[string][]string

	model *sema.Model
}

// Build converts an elaborated design. Modules defined in libFiles are
// library cells.
func Build(d *elab.Design, libFiles ...string) *Tree {
	t := &Tree{}
	lib := map[string]bool{}
	for _, f := range libFiles {
		lib[filepath.Clean(f)] = true
	}
	if d == nil {
		return t
	}
	if d.Count > 0 {
		t.All = make([]*Node, 0, d.Count)
	}
	if d.Comp != nil {
		t.model = d.Comp.Model()
	}
	var rec func(e *elab.Node, parent *Node) *Node
	rec = func(e *elab.Node, parent *Node) *Node {
		n := &Node{Name: e.Name, Parent: parent, Index: len(t.All), src: e, tree: t}
		if parent == nil {
			n.Path = e.Name
		} else {
			n.Path = parent.Path + "." + e.Name
			n.Depth = parent.Depth + 1
		}
		switch e.Kind {
		case elab.KindBlock:
			n.Kind = Block
		case elab.KindUnresolved:
			n.Unresolved = true
			n.Module = e.ModuleName
			n.DefKind = "module"
			t.Unresolved++
			for i, o := range e.Overrides {
				name := o.Name
				if name == "" {
					name = "#" + strconv.Itoa(i+1)
				}
				v := "?"
				if o.Expr != nil {
					v = ast.ExprString(o.Expr)
				}
				n.Params = append(n.Params, Param{Name: name, Value: v, Overridden: true})
			}
		}
		if e.Def != nil {
			n.Module = e.Def.Name
			n.DefKind = e.Def.Kind.String()
			n.DefFile = e.Def.File
			if e.Def.Decl != nil {
				n.DefLine = e.Def.Pos().Line + 1
				if p := e.Def.Pos(); p.File != "" {
					n.DefFile = p.File
				}
			}
			n.VHDL = vhdl.IsFile(n.DefFile)
			n.Library = !n.VHDL && lib[filepath.Clean(n.DefFile)]
		}
		if e.Decl != nil {
			p := e.Decl.Pos()
			n.File, n.Line = p.File, p.Line+1
			if n.File == "" && parent != nil {
				n.File = parent.DefFile
			}
		}
		for _, p := range e.Params {
			param := Param{Name: p.Name, Value: paramValue(p), Overridden: p.Overridden, Local: p.Local}
			if param.Value != "?" && !p.IsType {
				c := p.Value
				param.value = &c
			}
			n.Params = append(n.Params, param)
		}
		t.All = append(t.All, n)
		n.Children = make([]*Node, 0, len(e.Children))
		for _, c := range e.Children {
			n.Children = append(n.Children, rec(c, n))
		}
		n.Descendants = len(t.All) - n.Index - 1
		return n
	}
	for _, top := range d.Tops {
		t.Roots = append(t.Roots, rec(top, nil))
	}
	return t
}

// paramValue formats a parameter's value for people, integers in the default
// radix.
func paramValue(p elab.Param) string {
	switch {
	case !p.Valid:
		return "?"
	case !p.IsType && p.Value.Invalid():
		// svparse gave up on the value without saying so; never show
		// "<invalid>" as if it were one.
		return "?"
	case p.IsType:
		if p.TypeValue == nil {
			return "?"
		}
		return p.TypeValue.String()
	}
	return formatConst(p.Value, Hex)
}

// Matcher reports whether a node matches a search query.
type Matcher func(*Node) bool

// NewMatcher matches nodes as TextMatcher matches text: against the full path
// for a query that IsPath, else against the node's name and its module name.
// An empty query matches nothing.
func NewMatcher(query string) Matcher { return Query{Text: query}.NodeMatcher() }

// NodeMatcher matches nodes with the query; see NewMatcher.
func (q Query) NodeMatcher() Matcher {
	if q.Empty() {
		return func(*Node) bool { return false }
	}
	byPath := q.IsPath()
	match := q.Matcher()
	return func(n *Node) bool {
		if !q.Wants(n.ItemKind()) {
			return false
		}
		if byPath {
			return match(n.Path)
		}
		return match(n.Name) || (n.Module != "" && match(n.Module))
	}
}

// Find returns the indexes (into All) of the nodes m matches, in preorder.
func (t *Tree) Find(m Matcher) []int {
	var out []int
	for i, n := range t.All {
		if m(n) {
			out = append(out, i)
		}
	}
	return out
}
