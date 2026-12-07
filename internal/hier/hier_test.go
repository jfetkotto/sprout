package hier

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jfetkotto/sprout/internal/design"
	"github.com/jfetkotto/svparse/v2/elab"
)

func load(t *testing.T) *Tree {
	t.Helper()
	res, err := design.Load(context.Background(), design.Options{
		Filelists: []string{filepath.Join("..", "design", "testdata", "lists", "top.f")},
		Tops:      []string{"top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return Build(res.Design)
}

func TestBuild(t *testing.T) {
	tr := load(t)
	if len(tr.Roots) != 1 || tr.Roots[0].Name != "top" {
		t.Fatalf("roots = %v", tr.Roots)
	}
	var paths []string
	for i, n := range tr.All {
		if n.Index != i {
			t.Errorf("%s: Index %d at position %d", n.Path, n.Index, i)
		}
		paths = append(paths, n.Path)
	}
	want := []string{
		"top",
		"top.g[0]", "top.g[0].u_leaf",
		"top.g[1]", "top.g[1].u_leaf",
		"top.g[2]", "top.g[2].u_leaf",
		"top.u_fast",
	}
	if !slices.Equal(paths, want) {
		t.Errorf("preorder = %q,\nwant %q", paths, want)
	}

	top := tr.Roots[0]
	if top.Descendants != 7 || top.Module != "top" || top.DefKind != "module" || top.File != "" {
		t.Errorf("top = %+v", top)
	}
	g0 := top.Children[0]
	if g0.Kind != Block || g0.Module != "" || g0.Depth != 1 || g0.IsLast() {
		t.Errorf("g[0] = %+v", g0)
	}
	if !top.Children[3].IsLast() {
		t.Error("u_fast should be the last child")
	}

	leaf := g0.Children[0]
	if leaf.Module != "leaf" || leaf.Line != 5 || filepath.Base(leaf.File) != "top.sv" ||
		filepath.Base(leaf.DefFile) != "leaf.sv" || leaf.DefLine != 1 {
		t.Errorf("leaf location = %s:%d defined %s:%d", leaf.File, leaf.Line, leaf.DefFile, leaf.DefLine)
	}
	wantParams := []Param{
		{Name: "W", Value: "32'h4", Overridden: true},
		{Name: "W2", Value: "32'h8", Local: true},
	}
	got := slices.Clone(leaf.Params)
	for i := range got {
		if d := got[i].Show(Decimal); d != []string{"4", "8"}[i] {
			t.Errorf("%s in decimal = %s", got[i].Name, d)
		}
		got[i].value = nil
	}
	if !slices.Equal(got, wantParams) {
		t.Errorf("params = %+v, want %+v", leaf.Params, wantParams)
	}
	if p := top.Children[3].Params[0]; p.Value != "32'h1" || p.Overridden {
		t.Errorf("u_fast W = %+v, want the default 1", p)
	}
}

func TestMatcher(t *testing.T) {
	tr := load(t)
	paths := func(q string) []string {
		var out []string
		for _, i := range tr.Find(NewMatcher(q)) {
			out = append(out, tr.All[i].Path)
		}
		return out
	}
	// By module name, case-insensitively.
	if got := paths("LEAF"); len(got) != 0 {
		t.Errorf("LEAF (upper case is case-sensitive) = %q", got)
	}
	if got := paths("leaf"); len(got) != 4 {
		t.Errorf("leaf = %q, want the four leaf instances", got)
	}
	// A dot searches full paths.
	if got := paths("g[1].u"); !slices.Equal(got, []string{"top.g[1].u_leaf"}) {
		t.Errorf("g[1].u = %q", got)
	}
	if got := paths(""); got != nil {
		t.Errorf("empty query = %q", got)
	}
}

func TestBuildNil(t *testing.T) {
	if tr := Build(nil); len(tr.All) != 0 {
		t.Errorf("Build(nil) = %+v", tr)
	}
}

func TestParamValueInvalid(t *testing.T) {
	if got := paramValue(elab.Param{Valid: true}); got != "?" {
		t.Errorf("zero value with Valid set = %q, want ?", got)
	}
}
