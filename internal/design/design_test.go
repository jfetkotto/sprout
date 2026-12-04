package design

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func abs(t *testing.T, p string) string {
	t.Helper()
	a, err := filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestReadFilelist(t *testing.T) {
	l, err := ReadFilelist("testdata/lists/top.f")
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, f := range l.Files {
		files = append(files, abs(t, f))
	}
	want := []string{abs(t, "testdata/rtl/leaf.sv"), abs(t, "testdata/rtl/top.sv")}
	if !slices.Equal(files, want) {
		t.Errorf("files = %q, want %q", files, want)
	}
	if len(l.IncludeDirs) != 1 || abs(t, l.IncludeDirs[0]) != abs(t, "testdata/inc") {
		t.Errorf("include dirs = %q", l.IncludeDirs)
	}
	if !slices.Equal(l.Defines, []string{"WIDTH=4", "FAST"}) {
		t.Errorf("defines = %q", l.Defines)
	}
}

func TestReadFilelistSelfInclusion(t *testing.T) {
	_, err := ReadFilelist("testdata/lists/self.f")
	if err == nil || !strings.Contains(err.Error(), "includes itself") {
		t.Fatalf("err = %v, want an inclusion loop error", err)
	}
}

func TestReadFilelistMissing(t *testing.T) {
	if _, err := ReadFilelist("testdata/lists/nope.f"); err == nil {
		t.Fatal("want an error for a missing list")
	}
}

func TestDefineMap(t *testing.T) {
	m := DefineMap([]string{"A", "B=1", "B=2"})
	if v, ok := m["A"]; !ok || v != "" {
		t.Errorf("A = %q, %v", v, ok)
	}
	if m["B"] != "2" {
		t.Errorf("B = %q, want the later definition", m["B"])
	}
}

func TestLoad(t *testing.T) {
	res, err := Load(context.Background(), Options{Filelists: []string{"testdata/lists/top.f"}, Tops: []string{"top"}})
	if err != nil {
		t.Fatal(err)
	}
	if e, _ := res.Counts(); e != 0 {
		t.Fatalf("%d errors: %v", e, res.Diagnostics)
	}
	top := res.Design.Tops[0]
	var names []string
	for _, c := range top.Children {
		names = append(names, c.Name)
	}
	// Three loop iterations from the `include'd LEAF_COUNT, and u_fast from
	// the +define+FAST in the list.
	if want := []string{"g[0]", "g[1]", "g[2]", "u_fast"}; !slices.Equal(names, want) {
		t.Errorf("children = %q, want %q", names, want)
	}
}

func TestLoadCommandLineDefineWins(t *testing.T) {
	res, err := Load(context.Background(), Options{
		Filelists: []string{"testdata/lists/top.f"},
		Defines:   []string{"WIDTH=9"},
	})
	if err != nil {
		t.Fatal(err)
	}
	p, ok := res.Design.Find("top.g[0].u_leaf").Param("W")
	if !ok || p.Value.String() != "32'sh00000009" {
		t.Errorf("W = %v, want 9", p.Value)
	}
}

func TestLoadErrors(t *testing.T) {
	ctx := context.Background()
	if _, err := Load(ctx, Options{}); err == nil {
		t.Error("no files: want an error")
	}
	if _, err := Load(ctx, Options{Files: []string{"testdata/rtl/missing.sv"}}); err == nil {
		t.Error("missing file: want an error")
	}
	_, err := Load(ctx, Options{Filelists: []string{"testdata/lists/top.f"}, Tops: []string{"nosuch"}})
	if err == nil || !strings.Contains(err.Error(), "nosuch") {
		t.Errorf("unknown top: err = %v", err)
	}
}

func TestCheck(t *testing.T) {
	if err := Check(Options{Filelists: []string{"testdata/lists/top.f"}}); err != nil {
		t.Errorf("good list: %v", err)
	}
	for _, o := range []Options{
		{},
		{Filelists: []string{"testdata/lists/nope.f"}},
		{Files: []string{"testdata/rtl/missing.sv"}},
	} {
		if err := Check(o); err == nil {
			t.Errorf("Check(%+v): want an error", o)
		}
	}
}
