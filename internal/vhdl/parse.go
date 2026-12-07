package vhdl

import (
	"path/filepath"
	"strings"
)

// IsFile reports whether a path, or a bare extension, is a VHDL file's.
func IsFile(path string) bool {
	ext := filepath.Ext("x" + path)
	return strings.EqualFold(ext, ".vhd") || strings.EqualFold(ext, ".vhdl")
}

// File is what was read of one source file.
type File struct {
	Path     string
	Entities []*Entity
	Packages []*Package
}

// Entity is an entity declaration.
type Entity struct {
	Name     string
	Line     int // from 0
	Generics []*Object
	Ports    []*Object
	file     *File
	uses     []use
}

// Object is a generic or a port.
type Object struct {
	Name string
	Line int
	// Mode is a port's: "in", "out", "inout", "buffer" or "linkage".
	Mode    string
	subtype []token
	def     []token // the default value, empty without one
	// odd is set for a generic that is no value, such as a VHDL-2008 type.
	odd bool
}

// Package holds the declarations of a package that types and ranges can name,
// unread until something names them.
type Package struct {
	Name      string
	constants map[string]*decl
	types     map[string]*decl
	uses      []use
}

type decl struct {
	toks []token // a constant's subtype and value, or a type's definition
	sub  bool    // a subtype, whose definition is a subtype indication
}

// use is a "use lib.pkg.item;" clause: the package it makes visible.
type use struct{ pkg string }

type parser struct {
	toks []token
	i    int
}

func (p *parser) peek() token { return p.at(0) }

func (p *parser) at(n int) token {
	if p.i+n < len(p.toks) {
		return p.toks[p.i+n]
	}
	return token{}
}

func (p *parser) next() token {
	t := p.peek()
	if p.i < len(p.toks) {
		p.i++
	}
	return t
}

func (p *parser) done() bool { return p.i >= len(p.toks) }

func (p *parser) take(s string) bool {
	if p.peek().is(s) {
		p.i++
		return true
	}
	return false
}

// upTo returns the tokens before the next of any stop outside brackets, and
// moves to that stop. A closing bracket with none open stops it too.
func (p *parser) upTo(stops ...string) []token {
	start, depth := p.i, 0
	for !p.done() {
		t := p.peek()
		if depth == 0 {
			for _, s := range stops {
				if t.is(s) {
					return p.toks[start:p.i]
				}
			}
		}
		switch {
		case t.is("("):
			depth++
		case t.is(")"):
			if depth == 0 {
				return p.toks[start:p.i]
			}
			depth--
		}
		p.i++
	}
	return p.toks[start:p.i]
}

// skipStatement moves past the next ";" outside brackets.
func (p *parser) skipStatement() {
	p.upTo(";")
	p.next()
}

// Parse reads the entities and packages of a source file. It looks only for
// where they start, so that nothing else, however written, can upset it.
func Parse(path string, src []byte) *File {
	f := &File{Path: path}
	p := &parser{toks: lex(string(src))}
	// A use clause before a unit serves it; keeping all those seen so far
	// can only make too much visible, which does no harm here.
	var uses []use
	for !p.done() {
		switch t := p.peek(); {
		case t.is("use"):
			p.next()
			uses = append(uses, useClauses(p.upTo(";"))...)
		case t.is("entity") && p.at(1).kind == tIdent && p.at(2).is("is"):
			p.next()
			e := &Entity{file: f, uses: uses[:len(uses):len(uses)]}
			name := p.next()
			e.Name, e.Line = name.text, name.line
			p.next()
			p.entity(e)
			f.Entities = append(f.Entities, e)
		case t.is("package") && p.at(1).kind == tIdent && p.at(2).is("is") && !p.at(3).is("new"):
			p.next()
			pk := &Package{Name: p.next().low, constants: map[string]*decl{}, types: map[string]*decl{},
				uses: uses[:len(uses):len(uses)]}
			p.next()
			p.packageBody(pk)
			f.Packages = append(f.Packages, pk)
		default:
			p.next()
		}
	}
	return f
}

func useClauses(toks []token) []use {
	var out []use
	// lib.pkg.item {, lib.pkg.item}
	var name []string
	flush := func() {
		if len(name) >= 3 && name[0] != "ieee" && name[0] != "std" {
			out = append(out, use{pkg: name[1]})
		}
		name = nil
	}
	for _, t := range toks {
		switch {
		case t.is(","):
			flush()
		case !t.is("."):
			name = append(name, t.low)
		}
	}
	flush()
	return out
}

func (p *parser) entity(e *Entity) {
	for {
		switch {
		case p.take("generic"):
			e.Generics = p.interfaceList(false)
		case p.take("port"):
			e.Ports = p.interfaceList(true)
		default:
			return
		}
		p.take(";")
	}
}

// interfaceList reads "( a, b : in t := v; ... )".
func (p *parser) interfaceList(ports bool) []*Object {
	if !p.take("(") {
		return nil
	}
	var out []*Object
	for !p.done() && !p.peek().is(")") {
		if !p.take("constant") {
			p.take("signal")
		}
		if t := p.peek(); t.is("type") || t.is("package") || t.is("function") || t.is("procedure") ||
			t.is("pure") || t.is("impure") {
			p.next()
			name := p.next()
			out = append(out, &Object{Name: name.text, Line: name.line, odd: true})
			p.upTo(";")
			p.take(";")
			continue
		}
		var names []token
		for p.peek().kind == tIdent {
			names = append(names, p.next())
			if !p.take(",") {
				break
			}
		}
		if len(names) == 0 || !p.take(":") {
			p.upTo(";")
			p.take(";")
			continue
		}
		mode := "in"
		for _, m := range []string{"in", "out", "inout", "buffer", "linkage"} {
			if p.take(m) {
				mode = m
				break
			}
		}
		subtype := p.upTo(";", ":=")
		var def []token
		if p.take(":=") {
			def = p.upTo(";")
		}
		p.take(";")
		for _, n := range names {
			o := &Object{Name: n.text, Line: n.line, subtype: subtype, def: def}
			if ports {
				o.Mode = mode
			}
			out = append(out, o)
		}
	}
	p.take(")")
	return out
}

// packageBody reads a package declaration's constants and types, up to its
// "end".
func (p *parser) packageBody(pk *Package) {
	for !p.done() {
		switch t := p.next(); {
		case t.is("end"):
			p.skipStatement()
			return
		case t.is("use"):
			pk.uses = append(pk.uses, useClauses(p.upTo(";"))...)
			p.take(";")
		case t.is("constant"):
			var names []token
			for p.peek().kind == tIdent {
				names = append(names, p.next())
				if !p.take(",") {
					break
				}
			}
			p.take(":")
			d := &decl{toks: p.upTo(";")}
			p.take(";")
			for _, n := range names {
				pk.constants[n.low] = d
			}
		case t.is("subtype"):
			name := p.next()
			p.take("is")
			pk.types[name.low] = &decl{toks: p.upTo(";"), sub: true}
			p.take(";")
		case t.is("type"):
			name := p.next()
			if !p.take("is") {
				p.skipStatement() // an incomplete type
				continue
			}
			start := p.i
			switch {
			case p.take("record"):
				for !p.done() && !(p.peek().is("end") && p.at(1).is("record")) {
					p.next()
				}
				pk.types[name.low] = &decl{toks: p.toks[start:p.i]}
				p.skipStatement()
			case p.take("protected"):
				for !p.done() && !(p.peek().is("end") && p.at(1).is("protected")) {
					p.next()
				}
				p.skipStatement()
			default:
				pk.types[name.low] = &decl{toks: p.upTo(";")}
				p.take(";")
			}
		case t.is("component"):
			for !p.done() && !(p.peek().is("end") && p.at(1).is("component")) {
				p.next()
			}
			p.skipStatement()
		case t.is(";"):
		default:
			p.skipStatement()
		}
	}
}
