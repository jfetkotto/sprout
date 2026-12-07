package vhdl

import (
	"fmt"
	"slices"
	"strings"
)

// Warning is something that could not be read or is likely to surprise.
type Warning struct {
	File    string
	Line    int // from 0
	Message string
}

// Spelling is how SystemVerilog writes what it instantiates. VHDL ignores
// case and SystemVerilog does not, so a stub takes the instantiations'
// spelling of its names.
type Spelling struct {
	// Name is the module name as written in an instantiation.
	Name string
	// Others are further spellings of the same name, which will not be found.
	Others []string
	// Members are the generic and port names connected by name, by lower-case
	// name.
	Members map[string]string
}

// Stub is a file's entities as SystemVerilog.
type Stub struct {
	// Text declares an empty module for each entity, every generic and port on
	// the line it has in the VHDL, so that positions in it serve for both.
	Text     string
	Modules  []string
	Warnings []Warning
	// Unsized are the ports, by module, whose size could not be worked out:
	// the text declares them one bit wide, which must not be shown.
	Unsized map[string][]string
}

// Options say which entities to write.
type Options struct {
	// Packages are those of every VHDL file read, which any may use.
	Packages []*Package
	// Used gives the spelling of an entity that SystemVerilog instantiates,
	// by lower-case name. Only such entities are warned about.
	Used map[string]Spelling
	// Skip reports whether a module of this name is not wanted: SystemVerilog
	// defines it, or another entity already has.
	Skip func(name string) bool
}

type writer struct {
	b    strings.Builder
	line int
}

// at writes text on line, or after what is there if that is already passed.
func (w *writer) at(line int, text string) {
	for w.line < line {
		w.b.WriteByte('\n')
		w.line++
	}
	w.b.WriteString(text)
	w.b.WriteByte(' ')
}

// Stubs writes the entities of f.
func Stubs(f *File, opts Options) Stub {
	lib := library{}
	for _, p := range opts.Packages {
		if lib[p.Name] == nil {
			lib[p.Name] = p
		}
	}
	out := Stub{Unsized: map[string][]string{}}
	var w writer
	for _, e := range f.Entities {
		used, isUsed := opts.Used[strings.ToLower(e.Name)]
		name := e.Name
		if isUsed {
			name = used.Name
		}
		module := strings.TrimSpace(ident(name))
		if opts.Skip != nil && opts.Skip(module) {
			continue
		}
		warn := func(line int, format string, args ...any) {
			if isUsed {
				out.Warnings = append(out.Warnings, Warning{File: f.Path, Line: line,
					Message: "VHDL entity " + e.Name + ": " + fmt.Sprintf(format, args...)})
			}
		}
		if len(used.Others) > 0 {
			warn(e.Line, "instantiated as %s and also as %s; only the first is found",
				used.Name, strings.Join(used.Others, ", "))
		}
		member := func(o *Object) string {
			if s, ok := used.Members[strings.ToLower(o.Name)]; ok {
				return ident(s)
			}
			return ident(o.Name)
		}
		s := scope{lib: &lib, uses: e.uses, generics: map[string]string{}}
		type item struct {
			line int
			text string
		}
		var params, ports []item
		for _, g := range e.Generics {
			if g.odd {
				warn(g.Line, "generic %s is not a value, and is not read", g.Name)
				continue
			}
			gname := member(g)
			decl := "parameter " + gname
			t, err := s.subtype(g.subtype)
			var typeText string
			if err == nil {
				var ok bool
				if typeText, ok = t.sv(); !ok {
					typeText = ""
				}
			} else {
				warn(g.Line, "generic %s: %v", g.Name, err)
			}
			// An open string or vector takes its size from its value.
			if typeText != "" {
				decl = "parameter " + typeText + " " + gname
			} else if err == nil && t.base == stringBase {
				decl = "parameter string " + gname
			}
			if len(g.def) > 0 {
				v, err := s.expr(g.def)
				if err != nil {
					warn(g.Line, "default of generic %s: %v", g.Name, err)
				} else {
					decl += " = " + v
				}
			}
			s.generics[strings.ToLower(g.Name)] = gname
			params = append(params, item{g.Line, decl})
		}
		for _, p := range e.Ports {
			pname := member(p)
			dir := map[string]string{"in": "input", "out": "output", "buffer": "output",
				"inout": "inout", "linkage": "inout"}[p.Mode]
			t, err := s.subtype(p.subtype)
			text, ok := "", false
			if err == nil {
				if text, ok = t.sv(); !ok || t.base == stringBase {
					ok, err = false, fmt.Errorf("its size is left open")
				}
			}
			if !ok {
				warn(p.Line, "width of port %s is unknown: %v", p.Name, err)
				text = "logic"
				out.Unsized[module] = append(out.Unsized[module], strings.TrimSpace(pname))
			}
			// An inout of a variable type would not be legal SystemVerilog.
			if dir == "inout" {
				dir = "inout wire"
			}
			ports = append(ports, item{p.Line, dir + " " + text + " " + pname})
		}
		w.at(e.Line, "module "+ident(name))
		last := e.Line
		list := func(open string, items []item) {
			w.at(last, open)
			for i, it := range items {
				sep := ","
				if i == len(items)-1 {
					sep = ""
				}
				last = max(last, it.line)
				w.at(it.line, it.text+sep)
			}
			w.at(last, ")")
		}
		if len(params) > 0 {
			list("#(", params)
		}
		if len(ports) > 0 {
			list("(", ports)
		}
		w.at(last, "; endmodule")
		out.Modules = append(out.Modules, module)
	}
	out.Text = w.b.String()
	slices.SortStableFunc(out.Warnings, func(a, b Warning) int { return a.Line - b.Line })
	return out
}

// ident writes a VHDL name as a SystemVerilog one, escaping what SystemVerilog
// reserves and VHDL's own extended names.
func ident(name string) string {
	if len(name) > 1 && name[0] == '\\' {
		if name[len(name)-1] == '\\' {
			name = name[1 : len(name)-1]
		} else {
			name = name[1:]
		}
		name = strings.Join(strings.Fields(name), "_")
		return `\` + name + " "
	}
	if reserved[name] {
		return `\` + name + " "
	}
	return name
}

// reserved are SystemVerilog's keywords (LRM Table B.1).
var reserved = func() map[string]bool {
	m := map[string]bool{}
	for _, k := range strings.Fields(`accept_on alias always always_comb always_ff always_latch and assert
		assign assume automatic before begin bind bins binsof bit break buf bufif0 bufif1 byte case casex
		casez cell chandle checker class clocking cmos config const constraint context continue cover
		covergroup coverpoint cross deassign default defparam design disable dist do edge else end endcase
		endchecker endclass endclocking endconfig endfunction endgenerate endgroup endinterface endmodule
		endpackage endprimitive endprogram endproperty endsequence endspecify endtable endtask enum event
		eventually expect export extends extern final first_match for force foreach forever fork forkjoin
		function generate genvar global highz0 highz1 if iff ifnone ignore_bins illegal_bins implements
		implies import incdir include initial inout input inside instance int integer interconnect
		interface intersect join join_any join_none large let liblist library local localparam logic
		longint macromodule matches medium modport module nand negedge nettype new nexttime nmos nor
		noshowcancelled not notif0 notif1 null or output package packed parameter pmos posedge primitive
		priority program property protected pull0 pull1 pulldown pullup pulsestyle_ondetect
		pulsestyle_onevent pure rand randc randcase randsequence rcmos real realtime ref reg reject_on
		release repeat restrict return rnmos rpmos rtran rtranif0 rtranif1 s_always s_eventually
		s_nexttime s_until s_until_with scalared sequence shortint shortreal showcancelled signed small
		soft solve specify specparam static string strong strong0 strong1 struct super supply0 supply1
		sync_accept_on sync_reject_on table tagged task this throughout time timeprecision timeunit tran
		tranif0 tranif1 tri tri0 tri1 triand trior trireg type typedef union unique unique0 unsigned until
		until_with untyped use uwire var vectored virtual void wait wait_order wand weak weak0 weak1 while
		wildcard wire with within wor xnor xor`) {
		m[k] = true
	}
	return m
}()
