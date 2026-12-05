package hier

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jfetkotto/sprout/internal/design"
)

func blackBoxTree(t *testing.T) *Tree {
	t.Helper()
	res, err := design.Load(context.Background(), design.Options{
		Files:   []string{filepath.Join("testdata", "sch_blackbox.sv")},
		LibDirs: []string{filepath.Join("testdata", "lib")},
	})
	if err != nil {
		t.Fatal(err)
	}
	unknown := 0
	for _, d := range res.Diagnostics {
		if d.Code == "unknown-module" {
			unknown++
		}
	}
	if unknown != 3 {
		t.Errorf("want 3 unknown-module errors, got %v", res.Diagnostics)
	}
	return Build(res.Design, res.LibFiles...)
}

func TestBlackBoxNodes(t *testing.T) {
	tr := blackBoxTree(t)
	if len(tr.Roots) != 1 || tr.Roots[0].Name != "bb_top" {
		t.Fatalf("roots: %v", tr.Roots)
	}
	if tr.Unresolved != 5 {
		t.Errorf("Unresolved = %d, want 5", tr.Unresolved)
	}
	var names []string
	for _, c := range tr.Roots[0].Children {
		names = append(names, c.Name)
		switch {
		case c.Name == "u_pad":
			if !c.Library || c.Unresolved || c.Module != "padcell" {
				t.Errorf("u_pad: %+v", c)
			}
		case c.Name == "u_plain":
			if c.Library || c.Unresolved {
				t.Errorf("u_plain is design RTL: %+v", c)
			}
		default:
			if !c.Unresolved || c.Library || len(c.Children) != 0 {
				t.Errorf("%s: want a black box: %+v", c.Name, c)
			}
		}
	}
	want := []string{"u_cell", "u[2]", "u[1]", "u[0]", "u_pos", "u_pad", "u_plain"}
	if !slices.Equal(names, want) {
		t.Errorf("children %q, want %q", names, want)
	}
	cell := tr.Roots[0].Children[0]
	if cell.Module != "cellx" || len(cell.Params) != 1 || cell.Params[0].Name != "W" || cell.Params[0].Value != "3" || !cell.Params[0].Overridden {
		t.Errorf("u_cell: module %q params %+v", cell.Module, cell.Params)
	}
	if cell.File == "" || cell.Line != 6 || cell.SourceFile() == "" {
		t.Errorf("u_cell at %s:%d", cell.File, cell.Line)
	}
	if regs := cell.Registers(); len(regs) != 0 {
		t.Errorf("registers of a black box: %v", regs)
	}
	if s := cell.Schematic(); len(s.Cells) != 0 || len(s.Ports) != 0 {
		t.Errorf("schematic of a black box: %+v", s)
	}
}

func TestBlackBoxSchematic(t *testing.T) {
	s := blackBoxTree(t).Roots[0].Schematic()
	for _, c := range []struct {
		name  string
		label string
		nets  map[string][]string
	}{
		{"u_cell", "cellx?", map[string][]string{"A": {"a"}, "Z": {"n"}, "PAD": {"p"}}},
		{"u_pos", "cellx?", map[string][]string{"1": {"a"}, "2": {"n"}, "3": {"p"}}},
		{"u[1]", "celly?", map[string][]string{"I": {"v"}}},
		// An implicit net (ext, floating) is a net like any other.
		{"u_pad", "padcell", map[string][]string{"PAD": {"p"}, "C": {"ext"}}},
		{"u_plain", "plain", map[string][]string{"i": {"a"}, "o": {"floating"}}},
	} {
		cell := cellNamed(s, CellInstance, c.name)
		if cell == nil {
			t.Errorf("%s: no cell", c.name)
			continue
		}
		if cell.Label != c.label {
			t.Errorf("%s: label %q, want %q", c.name, cell.Label, c.label)
		}
		got := pinNets(append(slices.Clone(cell.In), cell.Out...))
		if len(got) != len(c.nets) {
			t.Errorf("%s: pins %v, want %v", c.name, got, c.nets)
		}
		for pin, nets := range c.nets {
			if !slices.Equal(got[pin], nets) {
				t.Errorf("%s.%s: nets %q, want %q", c.name, pin, got[pin], nets)
			}
		}
	}
	// A black box's pins are all on one side, in the order written.
	pos := cellNamed(s, CellInstance, "u_pos")
	if len(pos.Out) != 0 || pos.In[0].Name != "1" || pos.In[2].Name != "3" {
		t.Errorf("u_pos pins: in %v out %v", pos.In, pos.Out)
	}
}
