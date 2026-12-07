package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/jfetkotto/sprout/internal/config"
	"github.com/jfetkotto/sprout/internal/design"
	"github.com/jfetkotto/sprout/internal/hier"
)

func TestVHDLShown(t *testing.T) {
	dir := filepath.Join("..", "design", "testdata", "vhdl")
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join(dir, "mixed.sv"), filepath.Join(dir, "inv.vhd")},
	})
	if err != nil {
		t.Fatal(err)
	}
	m := New(design.Options{}, config.Default())
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 20})
	m.Update(loadedMsg{res: res, tree: hier.Build(res.Design, res.LibFiles...)})
	keys(m, "j")
	text := strings.Join(screen(m), "\n")
	for _, want := range []string{"u_inv (inv) [vhdl]", "VHDL entity (ports only)"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q:\n%s", want, text)
		}
	}
	keys(m, "gs")
	if !strings.Contains(m.msg, "only the ports of entity inv") {
		t.Errorf("opening it says %q", m.msg)
	}
}
