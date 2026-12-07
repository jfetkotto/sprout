package vhdl

import (
	"fmt"
	"strconv"
	"strings"
)

// maxDepth bounds how far one declaration may lead to others, so that ones
// that name each other cannot recurse for ever.
const maxDepth = 32

type base uint8

const (
	bitBase base = iota // std_logic and bit
	intBase
	boolBase
	realBase
	stringBase
	recordBase
)

// typ is a VHDL type as far as SystemVerilog needs it: an element, and the
// index ranges of the arrays of it, outermost first.
type typ struct {
	base   base
	signed bool
	dims   []dim
	fields []field // of a record
}

// dim is an index range in SystemVerilog terms, or open when the declaration
// leaves it to be given.
type dim struct {
	left, right string
	open        bool
}

type field struct {
	name string
	t    typ
}

// builtins are the types of the standard packages, which are not read.
var builtins = map[string]typ{
	"std_logic": {}, "std_ulogic": {}, "bit": {}, "x01": {}, "x01z": {}, "ux01": {}, "ux01z": {},
	"std_logic_vector":  {dims: []dim{{open: true}}},
	"std_ulogic_vector": {dims: []dim{{open: true}}},
	"bit_vector":        {dims: []dim{{open: true}}},
	"unsigned":          {dims: []dim{{open: true}}},
	"signed":            {signed: true, dims: []dim{{open: true}}},
	"integer":           {base: intBase}, "natural": {base: intBase}, "positive": {base: intBase},
	"boolean": {base: boolBase},
	"real":    {base: realBase},
	"string":  {base: stringBase},
}

// scope is what a name can mean where it is written: the generics of an
// entity, and the packages it uses.
type scope struct {
	lib      *library
	uses     []use
	generics map[string]string // by lower-case name, the SystemVerilog name
	depth    int
}

// library is every package read, by name.
type library map[string]*Package

// find looks a name up in the packages visible, or in the one it is qualified
// with, and returns the scope its declaration is read in.
func (s scope) find(pkg, name string, constants bool) (*decl, scope, bool) {
	look := func(p *Package) (*decl, scope, bool) {
		m := p.types
		if constants {
			m = p.constants
		}
		d, ok := m[name]
		if !ok {
			return nil, scope{}, false
		}
		inner := scope{lib: s.lib, depth: s.depth + 1, uses: append([]use{{pkg: p.Name}}, p.uses...)}
		return d, inner, true
	}
	if s.depth >= maxDepth {
		return nil, scope{}, false
	}
	if pkg != "" {
		if p := (*s.lib)[pkg]; p != nil {
			return look(p)
		}
		return nil, scope{}, false
	}
	for _, u := range s.uses {
		if p := (*s.lib)[u.pkg]; p != nil {
			if d, inner, ok := look(p); ok {
				return d, inner, true
			}
		}
	}
	return nil, scope{}, false
}

// name reads "a.b.c" and returns the last part and the one before it.
func (p *parser) name() (pkg string, last token, ok bool) {
	if p.peek().kind != tIdent {
		return "", token{}, false
	}
	last = p.next()
	for p.peek().is(".") && p.at(1).kind == tIdent {
		p.next()
		pkg, last = last.low, p.next()
	}
	return pkg, last, true
}

// subtype resolves a subtype indication such as "std_logic_vector(W-1 downto
// 0)" or "integer range 0 to 7".
func (s scope) subtype(toks []token) (typ, error) {
	p := &parser{toks: toks}
	pkg, name, ok := p.name()
	if !ok {
		return typ{}, fmt.Errorf("no type is named")
	}
	// A resolution function may come first: "resolved std_ulogic".
	for p.peek().kind == tIdent && !p.peek().is("range") {
		pkg, name, _ = p.name()
	}
	t, err := s.named(pkg, name)
	if err != nil {
		return typ{}, err
	}
	// Each bracket gives index ranges for the outermost ones still open.
	given := 0
	for p.take("(") {
		for {
			r := p.upTo(",")
			for given < len(t.dims) && !t.dims[given].open {
				given++
			}
			if given == len(t.dims) {
				return typ{}, fmt.Errorf("%s takes no further index range", name.text)
			}
			d, err := s.indexRange(r)
			if err != nil {
				return typ{}, err
			}
			t.dims = append([]dim(nil), t.dims...)
			t.dims[given] = d
			given++
			if !p.take(",") {
				break
			}
		}
		if !p.take(")") {
			return typ{}, fmt.Errorf("a bracket is not closed")
		}
	}
	// "range a to b" bounds the values of an integer, not its size.
	if p.take("range") {
		p.i = len(p.toks)
	}
	if !p.done() {
		return typ{}, fmt.Errorf("%q is not understood", p.peek().text)
	}
	return t, nil
}

func (s scope) named(pkg string, name token) (typ, error) {
	if d, inner, ok := s.find(pkg, name.low, false); ok {
		if d.sub {
			return inner.subtype(d.toks)
		}
		return inner.definition(name, d.toks)
	}
	if t, ok := builtins[name.low]; ok {
		return t, nil
	}
	return typ{}, fmt.Errorf("type %s is not declared in a package that was read", name.text)
}

// definition resolves the right-hand side of a type declaration.
func (s scope) definition(name token, toks []token) (typ, error) {
	p := &parser{toks: toks}
	switch {
	case p.take("array"):
		if !p.take("(") {
			break
		}
		var dims []dim
		for {
			d, err := s.indexRange(p.upTo(","))
			if err != nil {
				return typ{}, err
			}
			dims = append(dims, d)
			if !p.take(",") {
				break
			}
		}
		if !p.take(")") || !p.take("of") {
			break
		}
		elem, err := s.subtype(p.toks[p.i:])
		if err != nil {
			return typ{}, err
		}
		elem.dims = append(dims, elem.dims...)
		return elem, nil
	case p.take("record"):
		t := typ{base: recordBase}
		for !p.done() {
			var names []token
			for p.peek().kind == tIdent {
				names = append(names, p.next())
				if !p.take(",") {
					break
				}
			}
			if len(names) == 0 || !p.take(":") {
				return typ{}, fmt.Errorf("record %s is not understood", name.text)
			}
			inner := s
			inner.depth++
			if inner.depth >= maxDepth {
				return typ{}, fmt.Errorf("record %s nests too deeply", name.text)
			}
			ft, err := inner.subtype(p.upTo(";"))
			p.take(";")
			if err != nil {
				return typ{}, err
			}
			for _, n := range names {
				t.fields = append(t.fields, field{name: ident(n.text), t: ft})
			}
		}
		return t, nil
	case p.take("range"): // an integer type
		return typ{base: intBase}, nil
	}
	return typ{}, fmt.Errorf("the kind of type %s is not read", name.text)
}

// indexRange reads "a to b", "a downto b", or an open or named range.
func (s scope) indexRange(toks []token) (dim, error) {
	depth := 0
	for i, t := range toks {
		switch {
		case t.is("("):
			depth++
		case t.is(")"):
			depth--
		case t.is("<>"):
			return dim{open: true}, nil
		case depth == 0 && (t.is("to") || t.is("downto")):
			from := toks[:i]
			// "natural range 7 downto 0"
			for k, f := range from {
				if f.is("range") {
					from = from[k+1:]
					break
				}
			}
			l, err := s.expr(from)
			if err != nil {
				return dim{}, err
			}
			r, err := s.expr(toks[i+1:])
			if err != nil {
				return dim{}, err
			}
			return dim{left: l, right: r}, nil
		}
	}
	return dim{}, fmt.Errorf("the index range %q is not read", spell(toks))
}

func spell(toks []token) string {
	var parts []string
	for _, t := range toks {
		parts = append(parts, t.text)
	}
	return strings.Join(parts, " ")
}

// maxExpr is far longer than any real range; constants that name each other
// many times over would otherwise grow without bound.
const maxExpr = 4096

// expr writes a VHDL expression in SystemVerilog, with package constants
// spelt out.
func (s scope) expr(toks []token) (string, error) {
	if len(toks) == 0 {
		return "", fmt.Errorf("an expression is missing")
	}
	var b strings.Builder
	p := &parser{toks: toks}
	// abs is written as a conditional on what follows it.
	var primary func() (string, error)
	primary = func() (string, error) {
		switch t := p.peek(); {
		case t.kind == tNumber:
			p.next()
			return number(t.text)
		case t.kind == tChar:
			p.next()
			if v := t.low[1:2]; strings.Contains("01xz", v) {
				return "1'b" + v, nil
			}
		case t.kind == tString:
			p.next()
			return bitString(t.low)
		case t.is("("):
			p.next()
			inner := p.upTo()
			if !p.take(")") {
				break
			}
			if len(inner) == 3 && inner[0].is("others") && inner[1].is("=>") && inner[2].kind == tChar {
				if v := inner[2].low[1:2]; strings.Contains("01xz", v) {
					return "'" + v, nil
				}
			}
			deeper := s
			deeper.depth++
			if deeper.depth >= maxDepth {
				return "", fmt.Errorf("the expression nests too deeply")
			}
			e, err := deeper.expr(inner)
			return "(" + e + ")", err
		case t.is("abs"):
			p.next()
			x, err := primary()
			return "((" + x + ") < 0 ? -(" + x + ") : (" + x + "))", err
		case t.kind == tIdent:
			pkg, name, _ := p.name()
			if p.peek().is("(") || p.peek().is("'") {
				return "", fmt.Errorf("%s: functions and attributes are not read", name.text)
			}
			if pkg == "" {
				if g, ok := s.generics[name.low]; ok {
					return g, nil
				}
			}
			if d, inner, ok := s.find(pkg, name.low, true); ok {
				c := &parser{toks: d.toks}
				c.upTo(":=")
				if !c.take(":=") {
					return "", fmt.Errorf("constant %s is given its value elsewhere", name.text)
				}
				e, err := inner.expr(c.toks[c.i:])
				return "(" + e + ")", err
			}
			switch name.low {
			case "true":
				return "1'b1", nil
			case "false":
				return "1'b0", nil
			}
			return "", fmt.Errorf("%s is not a generic or a constant that was read", name.text)
		}
		return "", fmt.Errorf("%q is not understood", p.peek().text)
	}
	for {
		for p.peek().is("-") || p.peek().is("+") {
			b.WriteString(p.next().text)
		}
		x, err := primary()
		if err != nil {
			return "", err
		}
		b.WriteString(x)
		if b.Len() > maxExpr {
			return "", fmt.Errorf("the expression is too long")
		}
		if p.done() {
			return b.String(), nil
		}
		switch op := p.next(); {
		case op.is("+"), op.is("-"), op.is("*"), op.is("/"), op.is("**"):
			b.WriteString(" " + op.text + " ")
		case op.is("mod"), op.is("rem"):
			b.WriteString(" % ")
		default:
			return "", fmt.Errorf("operator %q is not read", op.text)
		}
	}
}

// number writes a VHDL numeric literal, decimal or based, as an SV one.
func number(text string) (string, error) {
	s := strings.ReplaceAll(strings.ToLower(text), "_", "")
	if radix, rest, ok := strings.Cut(s, "#"); ok {
		digits, exp, _ := strings.Cut(rest, "#")
		r, err := strconv.Atoi(radix)
		if err == nil && r >= 2 && r <= 16 && exp == "" {
			if v, err := strconv.ParseInt(digits, r, 64); err == nil {
				return strconv.FormatInt(v, 10), nil
			}
		}
		return "", fmt.Errorf("the number %s is not read", text)
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		return strconv.FormatInt(v, 10), nil
	}
	mantissa, exp, ok := strings.Cut(s, "e")
	if v, err := strconv.ParseInt(mantissa, 10, 64); ok && err == nil {
		if n, err := strconv.Atoi(strings.TrimPrefix(exp, "+")); err == nil && n >= 0 && n < 19 {
			for range n {
				v *= 10
			}
			return strconv.FormatInt(v, 10), nil
		}
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		return s, nil
	}
	return "", fmt.Errorf("the number %s is not read", text)
}

// bitString writes "0101", x"FF" and the like as sized SV literals; any other
// string stays a string.
func bitString(low string) (string, error) {
	prefix, body, _ := strings.Cut(low, `"`)
	body = strings.TrimSuffix(body, `"`)
	digits := strings.ReplaceAll(body, "_", "")
	switch prefix {
	case "":
		if digits != "" && strings.Trim(digits, "01xz") == "" {
			return fmt.Sprintf("%d'b%s", len(digits), digits), nil
		}
		return `"` + strings.ReplaceAll(body, `\`, `\\`) + `"`, nil
	case "b":
		if digits != "" && strings.Trim(digits, "01xz") == "" {
			return fmt.Sprintf("%d'b%s", len(digits), digits), nil
		}
	case "o":
		if digits != "" && strings.Trim(digits, "01234567xz") == "" {
			return fmt.Sprintf("%d'o%s", 3*len(digits), digits), nil
		}
	case "x":
		if digits != "" && strings.Trim(digits, "0123456789abcdefxz") == "" {
			return fmt.Sprintf("%d'h%s", 4*len(digits), digits), nil
		}
	}
	return "", fmt.Errorf("the literal %s is not read", low)
}

// sv writes the type as SystemVerilog, on one line; false if a size is left
// open.
func (t typ) sv() (string, bool) {
	var dims strings.Builder
	for _, d := range t.dims {
		if d.open {
			return "", false
		}
		fmt.Fprintf(&dims, " [%s:%s]", d.left, d.right)
	}
	switch t.base {
	case intBase:
		if len(t.dims) == 0 {
			return "int", true
		}
		return "logic signed" + dims.String() + " [31:0]", true
	case boolBase:
		return "bit" + dims.String(), true
	case realBase, stringBase:
		if len(t.dims) > 0 {
			return "", false
		}
		return map[base]string{realBase: "real", stringBase: "string"}[t.base], true
	case recordBase:
		var b strings.Builder
		b.WriteString("struct packed {")
		for _, f := range t.fields {
			s, ok := f.t.sv()
			if !ok || f.t.base == realBase || f.t.base == stringBase {
				return "", false
			}
			fmt.Fprintf(&b, " %s %s;", s, f.name)
		}
		b.WriteString(" }" + dims.String())
		return b.String(), len(t.fields) > 0 && b.Len() <= maxExpr
	}
	if t.signed {
		return "logic signed" + dims.String(), true
	}
	return "logic" + dims.String(), true
}
