package design

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// loadSources writes the named sources to a directory and loads the file list
// that names them, in order; lines beginning '+' or '-' are copied as is.
func loadSources(t *testing.T, list []string, sources map[string]string, opts Options) *Result {
	t.Helper()
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range sources {
		write(name, text)
	}
	write("files.f", strings.Join(list, "\n")+"\n")
	opts.Filelists = []string{filepath.Join(dir, "files.f")}
	res, err := Load(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// instances are the names of the first top's children, space separated.
func instances(res *Result) string {
	var names []string
	for _, c := range res.Design.Tops[0].Children {
		names = append(names, c.Name)
	}
	return strings.Join(names, " ")
}

// probe instantiates a leaf named by whether each macro is defined.
const probe = `module leaf; endmodule
module top;
` + "`ifdef A\n  leaf u_a();\n`endif\n`ifdef B\n  leaf u_b();\n`endif\n`ifdef C\n  leaf u_c();\n`endif\n" + `endmodule
`

// A file list's files share their macros in order, as one compilation unit
// (LRM 3.12.1, 22.5.1).
func TestLoadMacrosCarryBetweenFiles(t *testing.T) {
	for name, tc := range map[string]struct {
		list    []string
		sources map[string]string
		defines []string
		want    string
	}{
		"earlier file": {
			list:    []string{"a.sv", "top.sv"},
			sources: map[string]string{"a.sv": "`define A\n", "top.sv": probe},
			want:    "u_a",
		},
		"later file": {
			list:    []string{"top.sv", "a.sv"},
			sources: map[string]string{"a.sv": "`define A\n", "top.sv": probe},
			want:    "",
		},
		"undef": {
			list:    []string{"a.sv", "u.sv", "top.sv"},
			sources: map[string]string{"a.sv": "`define A\n`define B\n", "u.sv": "`undef A\n", "top.sv": probe},
			want:    "u_b",
		},
		"command line, undefined by a file": {
			list:    []string{"u.sv", "top.sv"},
			sources: map[string]string{"u.sv": "`undef A\n", "top.sv": probe},
			defines: []string{"A", "C"},
			want:    "u_c",
		},
		"library files stand alone": {
			list: []string{"a.sv", "-v lib.v", "top.sv"},
			sources: map[string]string{
				"a.sv":   "`define A\n",
				"lib.v":  "`define B\n`ifdef A\nmodule leaked; endmodule\n`endif\n",
				"top.sv": probe,
			},
			want: "u_a",
		},
	} {
		t.Run(name, func(t *testing.T) {
			res := loadSources(t, tc.list, tc.sources, Options{Defines: tc.defines, Tops: []string{"top"}})
			if got := instances(res); got != tc.want {
				t.Errorf("instances %q, want %q", got, tc.want)
			}
			if errs, _ := res.Counts(); errs != 0 {
				t.Errorf("diagnostics: %v", res.Diagnostics)
			}
		})
	}
}

// A library file does not see the design's macros.
func TestLoadLibraryDoesNotSeeDesignMacros(t *testing.T) {
	res := loadSources(t, []string{"a.sv", "-v lib.v", "top.sv"}, map[string]string{
		"a.sv":   "`define A\n",
		"lib.v":  "module leaf;\n`ifdef A\n  leaf2 u_leaked();\n`endif\nendmodule\nmodule leaf2; endmodule\n",
		"top.sv": "module top;\n  leaf u_leaf();\nendmodule\n",
	}, Options{Tops: []string{"top"}})
	if n := len(res.Design.Tops[0].Children[0].Children); n != 0 {
		t.Errorf("the library file saw the design's macro: %d instances", n)
	}
}
