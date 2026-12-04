package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jfetkotto/sprout/internal/config"
	"github.com/jfetkotto/sprout/internal/design"
	"github.com/jfetkotto/sprout/internal/hier"
)

// schModel returns a browser on the schematic test design (sch_top: a
// counter, a comparator and a buffer instance), in a w x h terminal, on the
// schematic window.
func schModel(t *testing.T, w, h int) *Model {
	t.Helper()
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("..", "hier", "testdata", "sch.sv")},
		Tops:  []string{"sch_top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	m := New(design.Options{}, config.Default())
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m.Update(loadedMsg{res: res, tree: hier.Build(res.Design)})
	keys(m, "gs")
	if m.win != schematicWin {
		t.Fatal("gs did not open the schematic")
	}
	return m
}

// selectNamed tabs to the object named name.
func selectNamed(t *testing.T, m *Model, name string) {
	t.Helper()
	for range m.drawing().Objects {
		keys(m, "<tab>")
		if o := m.selectedObject(); o.Cell != nil && o.Cell.Name == name || o.Port != nil && o.Port.Name == name {
			return
		}
	}
	t.Fatalf("no object %s", name)
}

func TestSchematicWindow(t *testing.T) {
	m := schModel(t, 200, 40)
	if m.sch.node.Path != "sch_top" || m.sch.sel != -1 {
		t.Errorf("shows %s, selected %d", m.sch.node.Path, m.sch.sel)
	}
	all := strings.Join(screen(m), "\n")
	for _, want := range []string{"clk ▸", "┤D   Q├", "next state", "┌─ u_buf", "▸ hit", "sch_top", "-/"} {
		if !strings.Contains(all, want) {
			t.Errorf("screen lacks %q:\n%s", want, all)
		}
	}
	if bar := screen(m)[39]; !strings.Contains(bar, "Schematic") {
		t.Errorf("bar = %q", bar)
	}
	// The hierarchy's keys do not reach the hidden tree.
	rows := len(m.rows)
	keys(m, "zMjj")
	if len(m.rows) != rows || m.cursor != 0 {
		t.Errorf("hierarchy moved: rows %d, cursor %d", len(m.rows), m.cursor)
	}
	keys(m, "gh")
	if m.win != hierarchyWin {
		t.Error("gh did not go back")
	}
}

func TestSchematicFollowsHierarchy(t *testing.T) {
	m := schModel(t, 120, 40)
	keys(m, "gh")
	m.goTo(m.tree.Roots[0].Children[len(m.tree.Roots[0].Children)-1])
	keys(m, "gs")
	if m.sch.node != m.current() {
		t.Errorf("schematic of %s, hierarchy on %s", m.sch.node.Path, m.current().Path)
	}
}

func TestSchematicSelect(t *testing.T) {
	m := schModel(t, 120, 40)
	n := len(m.drawing().Objects)
	keys(m, "<tab>")
	if m.sch.sel != 0 {
		t.Errorf("tab selected %d", m.sch.sel)
	}
	keys(m, "<shift+tab>")
	if m.sch.sel != n-1 {
		t.Errorf("shift-tab from the first selected %d, want the last, %d", m.sch.sel, n-1)
	}
	selectNamed(t, m, "count")
	info := strings.Join(m.infoLines(40), "\n")
	for _, want := range []string{"count", "register", "clock", "clk", "reset", "rst_n", "sch.sv:"} {
		if !strings.Contains(info, want) {
			t.Errorf("flop info lacks %q:\n%s", want, info)
		}
	}
	keys(m, "<enter>")
	if m.sch.node.Path != "sch_top" || !m.msgError {
		t.Errorf("enter on a flop: shows %s, message %q", m.sch.node.Path, m.msg)
	}
	selectNamed(t, m, "next state")
	if info := strings.Join(m.infoLines(40), "\n"); !strings.Contains(info, "reads") || !strings.Contains(info, "en") {
		t.Errorf("logic info:\n%s", info)
	}
	keys(m, "<esc>")
	if m.sch.sel != -1 || !strings.Contains(strings.Join(m.infoLines(40), "\n"), "sch_top") {
		t.Error("esc should clear the selection, and the pane describe the node")
	}
}

func TestSchematicOpenAndUp(t *testing.T) {
	m := schModel(t, 120, 40)
	selectNamed(t, m, "u_buf")
	keys(m, "<enter>")
	if m.sch.node.Path != "sch_top.u_buf" || m.current().Path != "sch_top.u_buf" {
		t.Fatalf("enter: schematic %s, hierarchy %s", m.sch.node.Path, m.current().Path)
	}
	if !strings.Contains(strings.Join(screen(m), "\n"), "always_comb") {
		t.Error("u_buf's schematic lacks its always_comb")
	}
	keys(m, "<backspace>")
	if m.sch.node.Path != "sch_top" || m.current().Path != "sch_top" {
		t.Fatalf("backspace: schematic %s, hierarchy %s", m.sch.node.Path, m.current().Path)
	}
	if o := m.selectedObject(); o == nil || o.Cell == nil || o.Cell.Name != "u_buf" {
		t.Errorf("coming back up should select u_buf, got %+v", o)
	}
	keys(m, "u")
	if !m.msgError || m.sch.node.Path != "sch_top" {
		t.Error("u at the top should say so")
	}
}

func TestSchematicPan(t *testing.T) {
	m := schModel(t, 50, 12) // smaller than the drawing
	d := m.drawing()
	w, h := m.schView()
	if d.W <= w || d.H <= h {
		t.Fatalf("drawing %dx%d fits the %dx%d view", d.W, d.H, w, h)
	}
	keys(m, "hk")
	if m.sch.x != 0 || m.sch.y != 0 {
		t.Errorf("panned off the top left: %d,%d", m.sch.x, m.sch.y)
	}
	keys(m, "3l2j")
	if m.sch.x != 6 || m.sch.y != 2 {
		t.Errorf("3l2j: %d,%d", m.sch.x, m.sch.y)
	}
	keys(m, "$G")
	if m.sch.x != d.W-w || m.sch.y != d.H-h {
		t.Errorf("$G: %d,%d, want %d,%d", m.sch.x, m.sch.y, d.W-w, d.H-h)
	}
	keys(m, "100l100j")
	if m.sch.x != d.W-w || m.sch.y != d.H-h {
		t.Error("panned past the bottom right")
	}
	keys(m, "gg")
	if m.sch.x != 0 || m.sch.y != 0 {
		t.Errorf("gg: %d,%d", m.sch.x, m.sch.y)
	}
	// Selecting something off screen scrolls to it.
	selectNamed(t, m, "hit")
	o := m.selectedObject()
	if o.X < m.sch.x || o.X >= m.sch.x+w || o.Y < m.sch.y || o.Y >= m.sch.y+h {
		t.Errorf("hit at %d,%d is out of the view at %d,%d", o.X, o.Y, m.sch.x, m.sch.y)
	}
}

func TestSchematicMouse(t *testing.T) {
	m := schModel(t, 50, 12)
	o := m.drawing().Objects[0]
	click := tea.MouseClickMsg{X: o.X, Y: o.Y, Button: tea.MouseLeft}
	m.Update(click)
	m.Update(tea.MouseReleaseMsg{X: o.X, Y: o.Y, Button: tea.MouseLeft})
	if m.sch.sel != 0 {
		t.Errorf("click selected %d", m.sch.sel)
	}
	// The wheel scrolls; with shift, sideways.
	m.Update(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelDown})
	if m.sch.y != 3 {
		t.Errorf("wheel: y %d", m.sch.y)
	}
	m.Update(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelDown, Mod: tea.ModShift})
	if m.sch.x != 6 || m.sch.y != 3 {
		t.Errorf("shift-wheel: %d,%d", m.sch.x, m.sch.y)
	}
	m.Update(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelLeft})
	if m.sch.x != 0 {
		t.Errorf("wheel left: x %d", m.sch.x)
	}
	// Dragging pans the other way to the pointer, as grabbing paper does.
	m.Update(tea.MouseClickMsg{X: 20, Y: 8, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: 16, Y: 6, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: 16, Y: 6, Button: tea.MouseLeft})
	if m.sch.x != 4 || m.sch.y != 5 {
		t.Errorf("drag: %d,%d", m.sch.x, m.sch.y)
	}
}

func TestSchematicDoubleClick(t *testing.T) {
	m := schModel(t, 200, 40)
	var buf int
	for i, o := range m.drawing().Objects {
		if o.Cell != nil && o.Cell.Name == "u_buf" {
			buf = i
		}
	}
	o := m.drawing().Objects[buf]
	click := tea.MouseClickMsg{X: o.X + 1, Y: o.Y + 1, Button: tea.MouseLeft}
	m.Update(click)
	m.sch.lastClick = time.Now().Add(-time.Second) // too slow: not a double click
	m.Update(click)
	if m.sch.node.Path != "sch_top" {
		t.Fatal("two slow clicks opened it")
	}
	m.Update(click)
	if m.sch.node.Path != "sch_top.u_buf" {
		t.Errorf("double click: shows %s", m.sch.node.Path)
	}
}

func TestSchematicHelp(t *testing.T) {
	m := schModel(t, 120, 40)
	keys(m, " ")
	all := strings.Join(screen(m), "\n")
	if !strings.Contains(all, "pan left") || strings.Contains(all, "open, close, toggle") {
		t.Errorf("schematic help:\n%s", all)
	}
}

func TestClickSchematicTab(t *testing.T) {
	m := newModel(t)
	x := len(tab(windows[0])) + 1
	m.Update(tea.MouseClickMsg{X: x, Y: 19, Button: tea.MouseLeft})
	if m.win != schematicWin || m.sch.node != m.current() {
		t.Errorf("click on the Schematic tab: window %d", m.win)
	}
}
