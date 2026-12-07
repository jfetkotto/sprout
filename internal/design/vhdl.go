package design

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/jfetkotto/svparse/v2/ast"
	"github.com/jfetkotto/svparse/v2/diag"
	"github.com/jfetkotto/svparse/v2/preprocessor"

	"github.com/jfetkotto/sprout/internal/vhdl"
)

// CodeVHDL is the code of the warnings about what could not be read of VHDL.
const CodeVHDL = "vhdl"

// vhdlSources are the VHDL files of a design. They are all read before any is
// turned into SystemVerilog, as an entity may use any file's packages and its
// names are spelt as the SystemVerilog, read meanwhile, spells them.
type vhdlSources struct {
	files    []*vhdl.File
	entities map[string]bool // lower-case names
}

func (v *vhdlSources) read(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	f := vhdl.Parse(path, []byte(strings.TrimPrefix(string(data), "\ufeff")))
	v.files = append(v.files, f)
	if v.entities == nil {
		v.entities = map[string]bool{}
	}
	for _, e := range f.Entities {
		v.entities[strings.ToLower(e.Name)] = true
	}
	return nil
}

// has reports whether some entity is named so, in any case.
func (v *vhdlSources) has(name string) bool { return v.entities[strings.ToLower(name)] }

type vhdlResult struct {
	parsed  []parsedFile
	paths   []string
	modules map[string]bool     // those defined from VHDL
	unsized map[string][]string // see Result.Unsized
	diags   []diag.Diagnostic
}

// stubs turns the entities into SystemVerilog modules, parsed under the VHDL
// files' own paths. A module SystemVerilog defines is not replaced.
func (v *vhdlSources) stubs(sv []parsedFile) vhdlResult {
	out := vhdlResult{modules: map[string]bool{}, unsized: map[string][]string{}}
	if len(v.files) == 0 {
		return out
	}
	defined, wanted := map[string]bool{}, map[string]bool{}
	for _, p := range sv {
		if p.file != nil {
			names(p.file, defined, wanted)
		}
	}
	var packages []*vhdl.Package
	for _, f := range v.files {
		packages = append(packages, f.Packages...)
	}
	used := v.spellings(sv, defined)
	taken := map[string]string{} // lower-case name to the file that defines it
	for _, f := range v.files {
		path := f.Path
		stub := vhdl.Stubs(f, vhdl.Options{Packages: packages, Used: used, Skip: func(name string) bool {
			if defined[name] {
				return true
			}
			low := strings.ToLower(name)
			if first, ok := taken[low]; ok {
				out.diags = append(out.diags, vhdlWarning(path, 0,
					fmt.Sprintf("VHDL entity %s is also declared in %s, which is used", name, first)))
				return true
			}
			taken[low] = path
			return false
		}})
		out.paths = append(out.paths, path)
		for _, w := range stub.Warnings {
			out.diags = append(out.diags, vhdlWarning(w.File, w.Line, w.Message))
		}
		for _, m := range stub.Modules {
			out.modules[m] = true
		}
		for m, ports := range stub.Unsized {
			out.unsized[m] = ports
		}
		if stub.Text != "" {
			pre := preprocessor.PreprocessDetailed(path, stub.Text, includeResolver{}, preprocessor.Options{})
			out.parsed = append(out.parsed, parseTokens(path, pre))
		}
	}
	return out
}

func vhdlWarning(file string, line int, message string) diag.Diagnostic {
	return diag.Diagnostic{Code: CodeVHDL, Severity: diag.Warning, Message: message,
		Range: ast.Position{File: file, Line: line, EndLine: line}}
}

// spellings is how the SystemVerilog writes each entity it instantiates, and
// the generics and ports it connects by name.
func (v *vhdlSources) spellings(sv []parsedFile, defined map[string]bool) map[string]vhdl.Spelling {
	out := map[string]vhdl.Spelling{}
	for _, p := range sv {
		if p.file == nil {
			continue
		}
		ast.Inspect(p.file, func(n ast.Node) bool {
			in, ok := n.(*ast.Instantiation)
			if !ok || defined[in.ModuleType] || !v.has(in.ModuleType) {
				return true
			}
			low := strings.ToLower(in.ModuleType)
			s, seen := out[low]
			if !seen {
				s = vhdl.Spelling{Name: in.ModuleType, Members: map[string]string{}}
			} else if s.Name != in.ModuleType && !slices.Contains(s.Others, in.ModuleType) {
				s.Others = append(s.Others, in.ModuleType)
			}
			member := func(name string) {
				// An escaped name is VHDL's own once the backslash is off.
				key := strings.ToLower(strings.TrimPrefix(name, `\`))
				if name != "" && s.Members[key] == "" {
					s.Members[key] = strings.TrimPrefix(name, `\`)
				}
			}
			for _, o := range in.ParamOverrides {
				member(o.Name)
			}
			for _, inst := range in.Instances {
				for _, c := range inst.Connections {
					member(c.Name)
				}
			}
			out[low] = s
			return true
		})
	}
	return out
}
