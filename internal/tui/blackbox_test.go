package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jfetkotto/sprout/internal/config"
	"github.com/jfetkotto/sprout/internal/design"
	"github.com/jfetkotto/sprout/internal/hier"
)

// newBlackBoxModel loads a design with black boxes and a library cell.
func newBlackBoxModel(t *testing.T) *Model {
	t.Helper()
	res, err := design.Load(context.Background(), design.Options{
		Files:   []string{filepath.Join("..", "hier", "testdata", "sch_blackbox.sv")},
		LibDirs: []string{filepath.Join("..", "hier", "testdata", "lib")},
	})
	if err != nil {
		t.Fatal(err)
	}
	m := New(design.Options{}, config.Default())
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	m.Update(loadedMsg{res: res, tree: hier.Build(res.Design, res.LibFiles...)})
	return m
}

func TestBlackBoxView(t *testing.T) {
	m := newBlackBoxModel(t)
	keys(m, "/u_cell<enter>")
	out := ansi.Strip(m.View().Content)
	for _, want := range []string{"u_cell (cellx?)", "u_pad (padcell)", "U5", "module not found", "*W = 3", "no definition"} {
		if !strings.Contains(out, want) {
			t.Errorf("view lacks %q:\n%s", want, out)
		}
	}
	keys(m, "/u_pad<enter>")
	if out := ansi.Strip(m.View().Content); !strings.Contains(out, "library cell") {
		t.Errorf("library cell not marked:\n%s", out)
	}
}

func TestBlackBoxSchematic(t *testing.T) {
	m := newBlackBoxModel(t)
	keys(m, "/u_cell<enter>")
	keys(m, "gs")
	if m.sch.node == nil || m.sch.node.Name != "bb_top" {
		t.Fatalf("schematic of %v, want the parent", m.sch.node)
	}
	o := m.selectedObject()
	if o == nil || o.Cell == nil || o.Cell.Name != "u_cell" {
		t.Fatalf("selected %+v, want u_cell", o)
	}
	if out := ansi.Strip(m.View().Content); !strings.Contains(out, "black box") || !strings.Contains(out, "cellx?") {
		t.Errorf("schematic view:\n%s", out)
	}
	// Opening it explains rather than showing an empty drawing.
	m.openSelected()
	if m.sch.node.Name != "bb_top" {
		t.Errorf("opened the black box")
	}
	m.followDown(o.Cell, 1)
	if m.sch.node.Name != "bb_top" {
		t.Errorf("followed a pin into the black box")
	}
	// Every object renders, coloured or not.
	d := m.drawing()
	tones := map[int]int{}
	for y := 0; y < d.H; y++ {
		for x := 0; x < d.W; x++ {
			tones[m.cellTone(d, d.At(x, y))]++
		}
	}
	if tones[1] == 0 || tones[2] == 0 {
		t.Errorf("tones %v: want both library and black box glyphs", tones)
	}
}
