package design

import (
	"strings"
	"testing"
)

// An import outside any module is in the compilation-unit scope, which reaches
// later files only when the files are one unit (LRM 3.12.1).
func TestLoadSingleCompilationUnit(t *testing.T) {
	sources := map[string]string{
		"p.sv":   "package p; typedef logic [3:0] nibble_t; endpackage\n",
		"a.sv":   "import p::*;\nmodule a; endmodule\n",
		"top.sv": "module top #(parameter nibble_t N = 0) (); a u_a(); endmodule\n",
		"sub.f":  "-mfcu\n",
	}
	files := []string{"p.sv", "a.sv", "top.sv"}
	unknown := func(res *Result) bool {
		for _, d := range res.Diagnostics {
			if strings.Contains(d.Message, "nibble_t") {
				return true
			}
		}
		return false
	}
	if res := loadSources(t, files, sources, Options{Tops: []string{"top"}}); !unknown(res) {
		t.Errorf("separate units: the import reached another file: %v", res.Diagnostics)
	}
	for name, tc := range map[string]struct {
		list []string
		opts Options
	}{
		"option":        {files, Options{SingleUnit: true}},
		"file list":     {append([]string{"-mfcu"}, files...), Options{}},
		"included list": {append([]string{"-f sub.f"}, files...), Options{}},
	} {
		tc.opts.Tops = []string{"top"}
		if res := loadSources(t, tc.list, sources, tc.opts); unknown(res) {
			t.Errorf("%s: %v", name, res.Diagnostics)
		}
	}
}
