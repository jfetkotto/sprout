// Package hier is sprout's own model of an elaborated instance hierarchy.
//
// It is built once from an svparse elab.Design and holds only what the
// browsers show, so the TUI (and later the web GUI) never reach into svparse
// types. Power intent from UPF will be attached to these nodes later.
package hier

import (
	"strconv"
	"strings"

	"github.com/jfetkotto/svparse/v2/elab"
	"github.com/jfetkotto/svparse/v2/sema"
)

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
	Name  string
	Value string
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

	model *sema.Model
}

// Build converts an elaborated design.
func Build(d *elab.Design) *Tree {
	t := &Tree{}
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
		if e.Kind == elab.KindBlock {
			n.Kind = Block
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
		}
		if e.Decl != nil {
			p := e.Decl.Pos()
			n.File, n.Line = p.File, p.Line+1
			if n.File == "" && parent != nil {
				n.File = parent.DefFile
			}
		}
		for _, p := range e.Params {
			n.Params = append(n.Params, Param{
				Name:       p.Name,
				Value:      paramValue(p),
				Overridden: p.Overridden,
				Local:      p.Local,
			})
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

// paramValue formats a parameter's value for people: signed integers (the
// type of a plain "parameter int") in decimal, everything else as svparse
// prints it, which keeps the width and base of a sized literal.
func paramValue(p elab.Param) string {
	switch {
	case !p.Valid:
		return "?"
	case p.IsType:
		if p.TypeValue == nil {
			return "?"
		}
		return p.TypeValue.String()
	case p.Value.Kind == sema.ConstInt && p.Value.Int.Signed():
		if v, ok := p.Value.Int.Int64(); ok {
			return strconv.FormatInt(v, 10)
		}
	}
	return p.Value.String()
}

// Matcher reports whether a node matches a search query.
type Matcher func(*Node) bool

// NewMatcher builds a vim-style smartcase matcher: the query is
// case-insensitive unless it has an upper-case letter. A query with a dot is
// matched against the full path; otherwise against the node's name and its
// module name. An empty query matches nothing.
func NewMatcher(query string) Matcher {
	if query == "" {
		return func(*Node) bool { return false }
	}
	byPath := strings.Contains(query, ".")
	contains := TextMatcher(query)
	return func(n *Node) bool {
		if byPath {
			return contains(n.Path)
		}
		return contains(n.Name) || (n.Module != "" && contains(n.Module))
	}
}

// TextMatcher matches text with a query as NewMatcher does: smartcase, by
// substring. The schematic's search uses it on the names it draws.
func TextMatcher(query string) func(string) bool {
	fold := strings.ToLower(query) == query
	return func(s string) bool {
		if query == "" {
			return false
		}
		if fold {
			s = strings.ToLower(s)
		}
		return strings.Contains(s, query)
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
