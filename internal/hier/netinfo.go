package hier

// The description of a net for a browser's info pane: what the signal is,
// what its indexes and members are made of, and which of them each driver and
// load uses.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jfetkotto/svparse/v2/ast"
	"github.com/jfetkotto/svparse/v2/elab"
	"github.com/jfetkotto/svparse/v2/sema"
)

// InfoRow is one line of a description: a label and its value. Depth indents
// the label under the row it belongs to.
type InfoRow struct {
	Key, Value string
	Depth      int
}

const (
	// maxEnds is the most drivers or loads listed: a clock has thousands.
	maxEnds = 200
	// maxLayout and maxLayoutDepth bound the description of a large type.
	maxLayout      = 64
	maxLayoutDepth = 4
)

// signal is a net of a node resolved to what is declared.
type signal struct {
	kind, typ string
	t         sema.Type // nil for an interface
	at        ast.Position
	// For an interface: its instance, the modport it is seen through, and
	// the array's size when the net is a whole array of them.
	iface   *elab.Node
	modport string
	count   int
}

// NetInfo describes the signal net names in n: what it is, what it is made of,
// and its drivers and loads with the part each uses. ok is false for a net
// that is not a signal, such as a flop's D input.
func (n *Node) NetInfo(net string) (rows []InfoRow, ok bool) {
	if n.src == nil || n.src.Scope == nil {
		return nil, false
	}
	var inst *sema.Instance
	if n.tree != nil && n.tree.model != nil {
		inst = n.tree.model.NewInstance(n.src.Env)
	}
	s, ok := n.signal(net, inst)
	if !ok {
		return nil, false
	}
	add := func(key, value string) { rows = append(rows, InfoRow{Key: key, Value: value}) }
	add("kind", s.kind)
	if s.typ != "" {
		add("type", s.typ)
	}
	if s.t != nil {
		if bits, ok := sema.Bits(s.t); ok {
			add("width", Plural(bits, "bit"))
		}
	}
	if s.at.Line > 0 || s.at.File != "" {
		file := s.at.File
		if file == "" {
			file = n.SourceFile()
		}
		add("declared", fmt.Sprintf("%s:%d", RelPath(file), s.at.Line+1))
	}
	var layout []InfoRow
	switch {
	case s.iface != nil:
		layout = n.members(s)
	case s.t != nil:
		layout = typeLayout(s.t)
	}
	if len(layout) > 0 {
		add("made of", "")
		rows = append(rows, layout...)
	}
	list := func(label string, ends []End) {
		add(label, strconv.Itoa(len(ends)))
		for i, e := range ends {
			if i == maxEnds {
				rows = append(rows, InfoRow{Value: fmt.Sprintf("and %d more", len(ends)-i), Depth: 1})
				break
			}
			rows = append(rows, n.endRows(e, net, s)...)
		}
	}
	list("drivers", n.drivers(net))
	list("loads", n.loads(net))
	return rows, true
}

// endRows describes one driver or load, a row for each part of the signal it
// uses.
func (n *Node) endRows(e End, net string, s signal) []InfoRow {
	name := e.Name()
	row := func(key, value string) InfoRow { return InfoRow{Key: key, Value: value, Depth: 1} }
	if e.Port != nil {
		return []InfoRow{row("all", name)}
	}
	uses := n.uses(e.Cell, e.Pin, e.Out, net)
	pins := e.Cell.In
	if e.Out {
		pins = e.Cell.Out
	}
	iface := e.Pin < len(pins) && pins[e.Pin].Interface
	if s.iface != nil && e.Cell.Node != nil && e.Cell.Node.Name == net && e.Out {
		return []InfoRow{row("all", e.Cell.Name+" (the interface itself)")}
	}
	// Say which each use is when an end does both.
	both := iface || slices.ContainsFunc(uses, func(u use) bool { return u.write }) &&
		slices.ContainsFunc(uses, func(u use) bool { return !u.write })
	modport := ""
	if iface && e.Cell.Kind == CellInstance && e.Cell.Node != nil && e.Cell.Node.src != nil {
		for _, p := range e.Cell.Node.src.Ports {
			if p.Name == pins[e.Pin].Name {
				modport = p.Modport
			}
		}
	}
	var out []InfoRow
	seen := map[string]bool{}
	for _, u := range uses {
		sel, note := describe(u.path, s.t)
		if both {
			way := "reads"
			if u.write {
				way = "writes"
			}
			note = append([]string{way}, note...)
		}
		if modport != "" {
			note = append([]string{"modport " + modport}, note...)
		}
		value := name
		if len(note) > 0 {
			value += " (" + strings.Join(note, ", ") + ")"
		}
		if key := sel + "\x00" + value; !seen[key] {
			seen[key] = true
			out = append(out, row(sel, value))
		}
	}
	if len(out) == 0 {
		// Connected, but the source does not show which part: say so rather
		// than claim it is all of it.
		return []InfoRow{row("?", name)}
	}
	return out
}

// describe writes a path of selects with constant indexes evaluated, and notes
// what the value alone does not say: the expression it was written as, the
// bits it is of a packed signal, and the members a bit range covers.
func describe(path []step, t sema.Type) (sel string, note []string) {
	if len(path) == 0 {
		return "all", nil
	}
	var shown, written strings.Builder
	differs := false
	for _, s := range path {
		if s.member != "" {
			shown.WriteString("." + s.member)
			written.WriteString("." + s.member)
			continue
		}
		value := s.text
		if s.known {
			value = strconv.FormatInt(s.left, 10)
			if s.ranged {
				value += ":" + strconv.FormatInt(s.right, 10)
			}
		}
		differs = differs || value != s.text
		shown.WriteString("[" + value + "]")
		written.WriteString("[" + s.text + "]")
	}
	if differs {
		note = append(note, "written "+written.String())
	}
	if t != nil {
		if hi, lo, covers, ok := bitsOf(t, path); ok {
			if shown.String() != fmt.Sprintf("[%d:%d]", hi, lo) {
				note = append(note, span(hi, lo))
			}
			if covers != "" {
				note = append(note, "covers "+covers)
			}
		}
	}
	return shown.String(), note
}

// bitsOf places a path within a packed value whose parts are not simply its
// own bit numbers (a packed struct, union or array of more than one
// dimension): the bits it takes, and for a bit range of a struct the members
// in it.
func bitsOf(t sema.Type, path []step) (hi, lo int, covers string, ok bool) {
	switch x := sema.Resolve(t).(type) {
	case *sema.PackedArray:
	case *sema.Struct:
		if !x.Packed {
			return 0, 0, "", false
		}
	case *sema.Union:
		if !x.Packed {
			return 0, 0, "", false
		}
	default:
		return 0, 0, "", false
	}
	width, ok := sema.Bits(t)
	if !ok {
		return 0, 0, "", false
	}
	// position is how many elements index i is above the range's right end.
	position := func(r sema.Range, i int64) (int, bool) {
		p := int(i) - r.Right
		if r.Left < r.Right {
			p = -p
		}
		return p, p >= 0 && p < r.Size()
	}
	// slice narrows to the elements of a range, each of size bits.
	slice := func(r sema.Range, s step, size int) bool {
		a, ok1 := position(r, s.left)
		b, ok2 := position(r, s.right)
		if !ok1 || !ok2 {
			return false
		}
		lo, width = lo+min(a, b)*size, (max(a, b)-min(a, b)+1)*size
		return true
	}
	for k, s := range path {
		if s.member == "" && !s.known {
			return 0, 0, "", false
		}
		switch x := sema.Resolve(t).(type) {
		case *sema.Struct:
			if s.member == "" {
				if !s.index && !s.ranged || k != len(path)-1 {
					return 0, 0, "", false
				}
				if !slice(sema.Range{Left: width - 1}, s, 1) {
					return 0, 0, "", false
				}
				return lo + width - 1, lo, covered(x, s), true
			}
			below := 0
			found := false
			for i := len(x.Members) - 1; i >= 0; i-- {
				w, ok := sema.Bits(x.Members[i].Type)
				if !ok {
					return 0, 0, "", false
				}
				if x.Members[i].Name == s.member {
					lo, width, t, found = lo+below, w, x.Members[i].Type, true
					break
				}
				below += w
			}
			if !found {
				return 0, 0, "", false
			}
		case *sema.Union:
			i := slices.IndexFunc(x.Members, func(m sema.Member) bool { return m.Name == s.member })
			if i < 0 {
				return 0, 0, "", false
			}
			t = x.Members[i].Type
			width, ok = sema.Bits(t)
			if !ok {
				return 0, 0, "", false
			}
		case *sema.PackedArray:
			size, ok := sema.Bits(x.Elem)
			if !ok || s.member != "" || !slice(x.Range, s, size) {
				return 0, 0, "", false
			}
			t = x.Elem
		case *sema.Integral:
			if s.member != "" || !x.HasRange || !slice(x.Range, s, 1) {
				return 0, 0, "", false
			}
		default:
			return 0, 0, "", false
		}
	}
	return lo + width - 1, lo, "", true
}

// covered names the members of a packed struct that a bit range of it takes
// any of.
func covered(t *sema.Struct, s step) string {
	lo, hi := int(min(s.left, s.right)), int(max(s.left, s.right))
	var names []string
	below := 0
	for i := len(t.Members) - 1; i >= 0; i-- {
		w, ok := sema.Bits(t.Members[i].Type)
		if !ok {
			return ""
		}
		if below <= hi && below+w-1 >= lo {
			names = append(names, "."+t.Members[i].Name)
		}
		below += w
	}
	slices.Reverse(names)
	return strings.Join(names, " ")
}

// typeName writes a type with its dimensions in the order the source declares
// them, packed before unpacked.
func typeName(t sema.Type) string {
	var unpacked string
	for {
		switch x := t.(type) {
		case *sema.UnpackedArray:
			unpacked += x.Range.String()
			t = x.Elem
			continue
		case *sema.DynamicArray:
			unpacked += "[]"
			t = x.Elem
			continue
		case *sema.Queue:
			unpacked += "[$]"
			t = x.Elem
			continue
		case *sema.AssocArray:
			unpacked += "[*]"
			if x.Index != nil {
				unpacked = strings.TrimSuffix(unpacked, "[*]") + "[" + x.Index.String() + "]"
			}
			t = x.Elem
			continue
		}
		break
	}
	var packed string
	for {
		x, ok := t.(*sema.PackedArray)
		if !ok {
			break
		}
		packed += x.Range.String()
		t = x.Elem
	}
	name := "?"
	if t != nil {
		name = t.String()
	}
	switch x := t.(type) {
	case *sema.Struct:
		if x.Name == "" {
			name = "struct"
			if x.Packed {
				name += " packed"
			}
		}
	case *sema.Union:
		if x.Name == "" {
			name = "union"
			if x.Packed {
				name += " packed"
			}
		}
	case *sema.Enum:
		if x.Name == "" {
			name = "enum"
		}
	case *sema.Integral:
		if packed != "" && x.HasRange {
			inner := *x
			inner.HasRange = false
			name, packed = inner.String(), packed+x.Range.String()
		}
	}
	if packed != "" {
		name += " " + packed
	}
	if unpacked != "" {
		name += ", unpacked " + unpacked
	}
	return name
}

// typeLayout says what the indexes and members of a type are: each dimension
// of an array, the fields of a struct or union with their bits, and for an
// enum or an array of one the names of its values. A plain vector needs no
// more than its type. The values of an enum that is a field are left out: a
// large one would crowd out the other fields.
func typeLayout(t sema.Type) []InfoRow {
	var rows []InfoRow
	add := func(depth int, key, value string) bool {
		if len(rows) == maxLayout {
			rows = append(rows, InfoRow{Value: "and more", Depth: depth})
		}
		if len(rows) > maxLayout {
			return false
		}
		rows = append(rows, InfoRow{Key: key, Value: value, Depth: depth})
		return true
	}
	var walk func(t sema.Type, depth, base int)
	field := false // inside a struct or union
	walk = func(t sema.Type, depth, base int) {
		if depth > maxLayoutDepth {
			return
		}
		elements := func(r sema.Range, elem sema.Type) {
			if add(depth, r.String(), fmt.Sprintf("%d of %s", r.Size(), typeName(elem))) {
				walk(elem, depth+1, -1)
			}
		}
		switch x := sema.Resolve(t).(type) {
		case *sema.UnpackedArray:
			elements(x.Range, x.Elem)
		case *sema.PackedArray:
			elements(x.Range, x.Elem)
		case *sema.DynamicArray:
			walk(x.Elem, depth, -1)
		case *sema.Queue:
			walk(x.Elem, depth, -1)
		case *sema.AssocArray:
			walk(x.Elem, depth, -1)
		case *sema.Struct:
			// A packed struct's first member holds its top bits.
			top, known := sema.Bits(x)
			for _, m := range x.Members {
				w, ok := sema.Bits(m.Type)
				value := typeName(m.Type)
				at := -1
				if x.Packed && known && ok {
					top -= w
					at = max(base, 0) + top
					value += ", " + span(at+w-1, at)
				}
				if !add(depth, "."+m.Name, value) {
					return
				}
				outer := field
				field = true
				walk(m.Type, depth+1, at)
				field = outer
			}
		case *sema.Union:
			for _, m := range x.Members {
				if !add(depth, "."+m.Name, typeName(m.Type)) {
					return
				}
				outer := field
				field = true
				walk(m.Type, depth+1, base)
				field = outer
			}
		case *sema.Enum:
			if field {
				return
			}
			for _, m := range x.Members {
				v := "?"
				if i, ok := m.Value.Int64(); ok {
					v = strconv.FormatInt(i, 10)
				}
				if !add(depth, v, m.Name) {
					return
				}
			}
		}
	}
	walk(t, 1, -1)
	return rows
}

func span(hi, lo int) string {
	if hi == lo {
		return fmt.Sprintf("bit %d", lo)
	}
	return fmt.Sprintf("bits [%d:%d]", hi, lo)
}

// signal finds what net names in n.
func (n *Node) signal(net string, inst *sema.Instance) (signal, bool) {
	if s, ok := n.interfaceSignal(net); ok {
		return s, true
	}
	sym := n.src.Scope.Lookup(net).Symbol
	if sym == nil {
		for e := n.src; e != nil; e = e.Parent {
			for _, in := range e.ImplicitNets {
				if in.Name == net {
					return signal{kind: "implicit net", t: sema.Vector(sema.BaseLogic, false, sema.Range{Left: in.Width - 1}), at: in.At}, true
				}
			}
		}
		return signal{}, false
	}
	s := signal{}
	switch sym.Kind {
	case sema.SymVariable:
		s.kind = "variable"
	case sema.SymNet:
		s.kind = "net"
	case sema.SymPort:
		s.kind = "port"
		if d, ok := portOf(sym); ok {
			switch d.Direction {
			case ast.DirInput:
				s.kind = "input port"
			case ast.DirOutput:
				s.kind = "output port"
			case ast.DirInout:
				s.kind = "inout port"
			case ast.DirRef:
				s.kind = "ref port"
			}
		}
	default:
		return signal{}, false
	}
	if sym.Decl != nil {
		s.at = sym.Decl.Pos()
	}
	if inst != nil {
		if t, _ := inst.TypeOf(sym); !sema.IsInvalid(t) {
			s.t, s.typ = t, typeName(t)
		}
	}
	return s, true
}

// interfaceSignal finds the interface a net is named after: an instance of one
// declared in n or a block around it, or an interface port of its module.
func (n *Node) interfaceSignal(net string) (signal, bool) {
	var s signal
	found := func(kind string, iface *elab.Node, modport string) (signal, bool) {
		if iface == nil || iface.Def == nil {
			return signal{}, false
		}
		s.kind, s.iface, s.modport = kind, iface, modport
		s.typ = iface.Def.Name
		if modport != "" {
			s.typ += "." + modport
		}
		if s.count > 0 {
			s.typ += fmt.Sprintf(", array of %d", s.count)
		}
		// Where the net is declared: the port, or else the instance.
		if sym := n.src.Scope.Lookup(net).Symbol; sym != nil && sym.Decl != nil {
			s.at = sym.Decl.Pos()
		} else if iface.Decl != nil {
			s.at = iface.Decl.Pos()
		}
		return s, true
	}
	for e := n.src; e != nil; e = e.Parent {
		for _, c := range e.Children {
			if c.Name == net && c.Def != nil && c.Def.Kind == sema.DefInterface {
				return found("interface", c, "")
			}
		}
		if e.Kind != elab.KindInstance {
			continue
		}
		for _, p := range e.Ports {
			if p.Name != net {
				continue
			}
			if p.Interface != nil {
				return found("interface port", p.Interface, p.Modport)
			}
			if len(p.Elements) > 0 {
				s.count = len(p.Elements)
				return found("interface port", p.Elements[0].Interface, p.Modport)
			}
		}
		break
	}
	return signal{}, false
}

// members lists an interface's signals, with the directions the modport gives
// them where it is seen through one.
func (n *Node) members(s signal) []InfoRow {
	c, ok := s.iface.Def.Decl.(*ast.Container)
	if !ok || s.iface.Scope == nil {
		return nil
	}
	dirs := map[string]string{}
	ast.Inspect(c, func(x ast.Node) bool {
		if m, ok := x.(*ast.Modport); ok && m.Name == s.modport {
			for _, p := range m.Ports {
				switch p.Direction {
				case ast.DirInput:
					dirs[p.Name] = "input"
				case ast.DirOutput:
					dirs[p.Name] = "output"
				case ast.DirInout:
					dirs[p.Name] = "inout"
				}
			}
		}
		return true
	})
	var inst *sema.Instance
	if n.tree != nil && n.tree.model != nil {
		inst = n.tree.model.NewInstance(s.iface.Env)
	}
	var rows []InfoRow
	for _, sym := range s.iface.Scope.Symbols() {
		switch sym.Kind {
		case sema.SymVariable, sema.SymNet, sema.SymPort:
		default:
			continue
		}
		if s.modport != "" && dirs[sym.Name] == "" {
			continue // not visible through the modport
		}
		value := "?"
		if inst != nil {
			if t, _ := inst.TypeOf(sym); !sema.IsInvalid(t) {
				value = typeName(t)
			}
		}
		if d := dirs[sym.Name]; d != "" {
			value = d + " " + value
		}
		if len(rows) == maxLayout {
			return append(rows, InfoRow{Value: "and more", Depth: 1})
		}
		rows = append(rows, InfoRow{Key: "." + sym.Name, Value: value, Depth: 1})
	}
	return rows
}
