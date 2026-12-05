package design

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/svparse/v2/elab"
)

func TestReadFilelistLibraries(t *testing.T) {
	l, err := ReadFilelist("testdata/libs/design.f")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Files) != 1 || len(l.LibDirs) != 3 || !slices.Equal(l.LibExts, []string{".v", ".sv"}) {
		t.Errorf("files %q dirs %+v exts %q", l.Files, l.LibDirs, l.LibExts)
	}
	if d := l.LibDirs[0]; d.Line != 2 || !strings.HasSuffix(d.Path, filepath.Join("libs", "ydir")) {
		t.Errorf("first dir %+v", d)
	}
	if _, err := ReadFilelist("testdata/libs/models.f"); err == nil {
		t.Error("a missing -f in a design list must fail")
	}
	m, err := ReadLibList("testdata/libs/models.f")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Files) != 0 || len(m.Libs) != 2 || len(m.Missing) != 1 || m.Missing[0].Line != 4 {
		t.Errorf("lib list: files %q libs %+v missing %+v", m.Files, m.Libs, m.Missing)
	}
	if _, err := ReadLibList("testdata/libs/nope.f"); err == nil {
		t.Error("a missing library list must fail")
	}
}

func children(n *elab.Node) map[string]*elab.Node {
	out := map[string]*elab.Node{}
	for _, c := range n.Children {
		out[c.Name] = c
	}
	return out
}

func TestLoadLibraries(t *testing.T) {
	opts := Options{
		Filelists: []string{"testdata/libs/design.f"},
		Libs:      []string{"testdata/libs/models.f"},
	}
	if err := Check(opts); err != nil {
		t.Fatalf("Check: %v", err)
	}
	res, err := Load(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	var missing, unknown []string
	for _, d := range res.Diagnostics {
		switch d.Code {
		case CodeMissingLibrary:
			missing = append(missing, d.Message)
		case "unknown-module":
			unknown = append(unknown, d.Message)
		default:
			t.Errorf("diagnostic: %v", d)
		}
	}
	// notyet.v, absent/more.f and the nodir directory.
	if len(missing) != 3 {
		t.Errorf("missing-library warnings: %q", missing)
	}
	if len(unknown) != 1 || !strings.Contains(unknown[0], `"celle"`) {
		t.Errorf("unknown modules: %q", unknown)
	}
	var tops []string
	for _, n := range res.Design.Tops {
		tops = append(tops, n.Name)
	}
	if !slices.Equal(tops, []string{"chip"}) {
		t.Errorf("tops %q, want only the design's own", tops)
	}
	kids := children(res.Design.Tops[0])
	for _, name := range []string{"u_a", "u_c", "u_d"} {
		if c := kids[name]; c == nil || c.Kind != elab.KindInstance {
			t.Errorf("%s did not resolve", name)
		}
	}
	if c := kids["u_a"]; c != nil && children(c)["u_b"] == nil {
		t.Error("cellb, used by a -y model, was not found in a second round")
	}
	if c := kids["u_e"]; c == nil || c.Kind != elab.KindUnresolved || c.ModuleName != "celle" {
		t.Errorf("u_e: %+v", c)
	}
	var libs []string
	for _, f := range res.LibFiles {
		libs = append(libs, filepath.Base(f))
	}
	slices.Sort(libs)
	if !slices.Equal(libs, []string{"cella.v", "cellb.v", "cellc.sv", "celld.v"}) {
		t.Errorf("library files %q (unused.v must not be read)", libs)
	}
}

func TestLoadLibExtsDefault(t *testing.T) {
	// Without +libext+, .v then .sv are tried.
	res, err := Load(context.Background(), Options{
		Files:   []string{"testdata/libs/chip.sv"},
		LibDirs: []string{"testdata/libs/ysv"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if c := children(res.Design.Tops[0])["u_c"]; c == nil || c.Kind != elab.KindInstance {
		t.Errorf("cellc.sv not found with the default extensions")
	}
}

func TestLoadVLibNotTop(t *testing.T) {
	// A -v file is a library: its unused modules are not tops.
	res, err := Load(context.Background(), Options{Filelists: []string{"testdata/libs/vlib.f"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Design.Tops) != 1 || res.Design.Tops[0].Name != "chip" {
		t.Errorf("tops: %d", len(res.Design.Tops))
	}
}
