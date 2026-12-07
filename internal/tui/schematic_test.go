package tui

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jfetkotto/sprout/internal/config"
	"github.com/jfetkotto/sprout/internal/design"
	"github.com/jfetkotto/sprout/internal/hier"
	"github.com/jfetkotto/sprout/internal/schematic"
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
	for _, want := range []string{"clk ▸", "┤D   Q├", "always_ff logic", "┌─ u_buf", "▸ hit", "sch_top", "-/"} {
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
	selectNamed(t, m, "always_ff logic")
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
	// A click on the body of a cell (not a pin) selects it.
	cell := -1
	for i, o := range m.drawing().Objects {
		if o.Cell != nil && o.X+1 < 30 && o.Y+1 < 10 {
			cell = i
			break
		}
	}
	if cell < 0 {
		t.Fatal("no cell in view")
	}
	o := m.drawing().Objects[cell]
	m.Update(tea.MouseClickMsg{X: o.X + 1, Y: o.Y + 1, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: o.X + 1, Y: o.Y + 1, Button: tea.MouseLeft})
	if m.sch.sel != cell {
		t.Errorf("click selected %d, want %d", m.sch.sel, cell)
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
	keys(m, " ?")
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

// objectNamed returns the index of the cell or port called name.
func objectNamed(t *testing.T, m *Model, name string) int {
	t.Helper()
	for i, o := range m.drawing().Objects {
		if o.Cell != nil && o.Cell.Name == name || o.Port != nil && o.Port.Name == name {
			return i
		}
	}
	t.Fatalf("no object %s", name)
	return -1
}

// clickPin clicks pin (as Glyph.Pin counts it) of the object called name,
// or the object itself for a port with pin 0, scrolling it into view first.
// followPin double-clicks a pin of object name, which follows it.
func followPin(t *testing.T, m *Model, name string, pin int) {
	t.Helper()
	clickPin(t, m, name, pin)
	at := m.sch.lastObj
	x, y := m.sch.x, m.sch.y
	d := m.drawing()
	o := d.Objects[at]
	for gy := o.Y; gy < o.Y+o.H; gy++ {
		for gx := o.X; gx < o.X+o.W; gx++ {
			if g := d.At(gx, gy); g.Pin == pin && (pin != 0 || g.Class != 0) {
				m.Update(tea.MouseClickMsg{X: gx - x, Y: gy - y, Button: tea.MouseLeft})
				m.Update(tea.MouseReleaseMsg{X: gx - x, Y: gy - y, Button: tea.MouseLeft})
				return
			}
		}
	}
}

// clickPin clicks a pin of object name once, which highlights it.
func clickPin(t *testing.T, m *Model, name string, pin int) {
	t.Helper()
	i := objectNamed(t, m, name)
	m.selectObject(i)
	m.sch.sel = -1
	d := m.drawing()
	o := d.Objects[i]
	for y := o.Y; y < o.Y+o.H; y++ {
		for x := o.X; x < o.X+o.W; x++ {
			if g := d.At(x, y); g.Pin == pin && (pin != 0 || g.Class != 0) {
				m.sch.lastObj = -1 // never a double click with an earlier one
				m.Update(tea.MouseClickMsg{X: x - m.sch.x, Y: y - m.sch.y, Button: tea.MouseLeft})
				m.Update(tea.MouseReleaseMsg{X: x - m.sch.x, Y: y - m.sch.y, Button: tea.MouseLeft})
				return
			}
		}
	}
	t.Fatalf("no pin %d on %s", pin, name)
}

func selectedName(m *Model) string {
	o := m.selectedObject()
	switch {
	case o == nil:
		return ""
	case o.Port != nil:
		return "port " + o.Port.Name
	}
	return o.Cell.Name
}

func TestClickWire(t *testing.T) {
	m := schModel(t, 200, 40)
	d := m.drawing()
	// Find a glyph of the net hit and click it.
	ni := d.NetNamed("hit")
	for y := range d.H {
		for x := range d.W {
			if g := d.At(x, y); g.Class != 0 && g.Net == ni+1 && g.Net2 == 0 && x < 120 {
				m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
				if m.sch.net != ni || m.sch.sel != -1 {
					t.Fatalf("click on hit's wire: net %d, sel %d", m.sch.net, m.sch.sel)
				}
				info := strings.Join(m.infoLines(60), "\n")
				for _, want := range []string{"hit", "driver", "assign.hit", "loads", "port hit"} {
					if !strings.Contains(info, want) {
						t.Errorf("net info lacks %q:\n%s", want, info)
					}
				}
				// It is drawn highlighted.
				if !strings.Contains(m.schRow(y, 120), "\x1b[") {
					t.Error("no styling on the highlighted row")
				}
				keys(m, "<esc>")
				if m.sch.net != -1 {
					t.Error("esc should clear the net")
				}
				return
			}
		}
	}
	t.Fatal("no wire for hit")
}

func TestFollowWithinDrawing(t *testing.T) {
	m := schModel(t, 200, 40)
	d := m.drawing()
	// A click on held's D highlights the pin and its net, count.
	clickPin(t, m, "held", 1)
	if selectedName(m) != "held" || m.sch.pin != 1 || d.Nets[m.sch.net].Name != "count" {
		t.Fatalf("click D of held: on %q pin %d net %d", selectedName(m), m.sch.pin, m.sch.net)
	}
	// The pin is drawn highlighted.
	o := d.Objects[m.sch.sel]
	lit := false
	for y := o.Y; y < o.Y+o.H; y++ {
		for x := o.X; x < o.X+o.W; x++ {
			if d.At(x, y).Pin == 1 && strings.Contains(m.schRow(y-m.sch.y, 200), "\x1b[") {
				lit = true
			}
		}
	}
	if !lit {
		t.Error("the pin is not drawn highlighted")
	}
	if l, _ := m.schStatus(); !strings.HasSuffix(l, " › held.D (net count)") {
		t.Errorf("status %q", l)
	}
	// gd goes to the driver: count's Q.
	keys(m, "gd")
	if selectedName(m) != "count" || m.sch.pin != -1 {
		t.Errorf("gd: on %q pin %d", selectedName(m), m.sch.pin)
	}
	// ] steps through the loads, each with its pin, across the hierarchy,
	// and [ steps back.
	var seen []string
	for range 5 {
		keys(m, "]")
		seen = append(seen, m.sch.node.Path+": "+selectedName(m))
		if e := m.sch.trace.ends[m.sch.trace.at]; !m.atEnd(e) {
			t.Errorf("] to %s: not on it", e.Name())
		}
	}
	want := []string{"sch_top: held", "sch_top: always_ff logic", "sch_top: assign", "sch_top: g[0]", "sch_top: g[1]"}
	if !slices.Equal(seen, want) {
		t.Errorf("] went %v", seen)
	}
	if !strings.Contains(m.msg, "count goes to g[1].count (5 of 5)") {
		t.Errorf("message %q", m.msg)
	}
	keys(m, "]")
	if m.sch.node.Path != "sch_top" || selectedName(m) != "held" {
		t.Errorf("] did not wrap: %s %q", m.sch.node.Path, selectedName(m))
	}
	keys(m, "[")
	if selectedName(m) != "g[1]" {
		t.Errorf("[ did not wrap back: %q", selectedName(m))
	}
	// From a load's pin, ] goes on to the load after it.
	m.showSchematic(m.tree.Roots[0])
	clickPin(t, m, "held", 1)
	keys(m, "]")
	if selectedName(m) != "always_ff logic" {
		t.Errorf("] from held.D: on %q", selectedName(m))
	}
	// A double click follows: held's D to count's Q.
	followPin(t, m, "held", 1)
	if selectedName(m) != "count" {
		t.Errorf("double click D of held: on %q", selectedName(m))
	}
	// ( and ) step through a selection's pins, inputs then outputs.
	selectNamed(t, m, "held")
	keys(m, ")")
	if m.sch.pin != 1 {
		t.Errorf(") pin %d", m.sch.pin)
	}
	keys(m, "(")
	c := d.Objects[m.sch.sel].Cell
	if len(c.Out) == 0 || m.sch.pin != -len(c.Out) {
		t.Errorf("( wrapped to pin %d", m.sch.pin)
	}
	// enter follows a highlighted pin.
	selectNamed(t, m, "held")
	keys(m, ")<enter>")
	if selectedName(m) != "count" {
		t.Errorf("enter on D of held: on %q", selectedName(m))
	}
}

func TestFollowAcrossHierarchy(t *testing.T) {
	m := schModel(t, 200, 40)
	// u_buf's a pin goes down to its port a.
	followPin(t, m, "u_buf", 1)
	if m.sch.node.Path != "sch_top.u_buf" || selectedName(m) != "port a" {
		t.Fatalf("down: in %s on %q", m.sch.node.Path, selectedName(m))
	}
	if m.current().Path != "sch_top.u_buf" {
		t.Error("the hierarchy should follow")
	}
	// Port a goes back up, to what drives a there: held.
	followPin(t, m, "a", 0)
	if m.sch.node.Path != "sch_top" || selectedName(m) != "held" {
		t.Errorf("up: in %s on %q", m.sch.node.Path, selectedName(m))
	}
	// An output port goes up to the loads: u_buf's y drives the top's shown.
	followPin(t, m, "u_buf", -1)
	followPin(t, m, "y", 0)
	if selectedName(m) != "port shown" {
		t.Errorf("up from y: on %q", selectedName(m))
	}
	// A port of the top has nowhere to go.
	followPin(t, m, "clk", 0)
	if !m.msgError || m.sch.node.Path != "sch_top" {
		t.Errorf("top port: %q", m.msg)
	}
}

func TestOpenCloud(t *testing.T) {
	m := schModel(t, 200, 40)
	selectNamed(t, m, "assign")
	keys(m, "<enter>")
	if m.sch.cloud == nil || m.sch.cloud.Name != "assign" {
		t.Fatal("enter did not open the cloud")
	}
	d := m.drawing()
	var gate bool
	for _, o := range d.Objects {
		if o.Cell != nil && o.Cell.Label == "==" {
			gate = true
		}
	}
	if !gate {
		t.Error("no == gate")
	}
	view := m.View().Content
	if !strings.Contains(view, "╭") || !strings.Contains(view, "› assign") {
		t.Errorf("gate view:\n%s", view)
	}
	// The info pane shows the source, numbered.
	info := ansi.Strip(strings.Join(m.infoLines(80), "\n"))
	if !strings.Contains(info, "16 ") || !strings.Contains(info, "assign hit = (count == limit);") {
		t.Errorf("info:\n%s", info)
	}
	// An output port follows back up, to hit's load in the node.
	followPin(t, m, "hit", 0)
	if m.sch.cloud != nil || selectedName(m) != "port hit" {
		t.Errorf("up from hit: cloud %v, on %q", m.sch.cloud, selectedName(m))
	}
	// Backspace leaves a cloud with it selected.
	selectNamed(t, m, "assign")
	keys(m, "<enter><backspace>")
	if m.sch.cloud != nil || selectedName(m) != "assign" || m.sch.node.Path != "sch_top" {
		t.Errorf("backspace: cloud %v, on %q in %s", m.sch.cloud, selectedName(m), m.sch.node.Path)
	}
}

func TestSelectCloudSource(t *testing.T) {
	m := schModel(t, 200, 40)
	selectNamed(t, m, "assign")
	info := ansi.Strip(strings.Join(m.infoLines(80), "\n"))
	for _, want := range []string{"kind", "logic", "────", "Source  line 16", "16 ", "assign hit = (count == limit);"} {
		if !strings.Contains(info, want) {
			t.Errorf("info lacks %q:\n%s", want, info)
		}
	}
}

func TestOpenCloudSource(t *testing.T) {
	m := schModel(t, 200, 40)
	selectNamed(t, m, "always_ff logic")
	keys(m, "<enter>")
	info := ansi.Strip(strings.Join(m.infoLines(80), "\n"))
	for _, want := range []string{"Source  lines 12-14", "12 ", "always_ff", "14 ", "count + 1'b1"} {
		if !strings.Contains(info, want) {
			t.Errorf("info lacks %q:\n%s", want, info)
		}
	}
	if strings.Contains(info, "held <= count") {
		t.Errorf("info runs on past the block:\n%s", info)
	}
}

func TestRightClickUp(t *testing.T) {
	m := schModel(t, 200, 40)
	selectNamed(t, m, "u_buf")
	keys(m, "<enter>")
	if m.sch.node.Path != "sch_top.u_buf" {
		t.Fatalf("in %s", m.sch.node.Path)
	}
	m.Update(tea.MouseClickMsg{X: 5, Y: 5, Button: tea.MouseRight})
	if m.sch.node.Path != "sch_top" || selectedName(m) != "u_buf" {
		t.Errorf("right click: in %s on %q", m.sch.node.Path, selectedName(m))
	}
	// Out of logic too.
	selectNamed(t, m, "assign")
	keys(m, "<enter>")
	m.Update(tea.MouseClickMsg{X: 5, Y: 5, Button: tea.MouseRight})
	if m.sch.cloud != nil || selectedName(m) != "assign" {
		t.Errorf("right click in logic: cloud %v, on %q", m.sch.cloud, selectedName(m))
	}
}

func TestSchematicSearch(t *testing.T) {
	m := schModel(t, 200, 40)
	// By module name: only u_buf is a sch_buf here.
	keys(m, "/sch_buf<enter>")
	if m.searching || selectedName(m) != "u_buf" {
		t.Fatalf("/sch_buf selected %q", selectedName(m))
	}
	if !strings.Contains(m.msg, "1 of 1") {
		t.Errorf("message %q", m.msg)
	}
	// The match is highlighted, with the query kept in the hierarchy.
	if len(m.schMatches()) != 1 || m.query != "sch_buf" {
		t.Errorf("matches %v, query %q", m.schMatches(), m.query)
	}
	// n wraps round a single match.
	keys(m, "n")
	if selectedName(m) != "u_buf" || !strings.Contains(m.msg, "BOTTOM") {
		t.Errorf("n: on %q, %q", selectedName(m), m.msg)
	}

	// By name: from nothing selected, count matches the flop first, as
	// objects come before nets.
	keys(m, "<esc>/count<enter>")
	if selectedName(m) != "count" {
		t.Errorf("/count selected %q", selectedName(m))
	}

	// Several matches: n and N move between them in drawing order.
	keys(m, "/l<enter>")
	ms := m.schMatches()
	if len(ms) < 3 {
		t.Fatalf("/l matched %v", ms)
	}
	first := m.sch.sel
	keys(m, "n")
	second := m.sch.sel
	keys(m, "N")
	if first == second || m.sch.sel != first {
		t.Errorf("n N: %d %d %d", first, second, m.sch.sel)
	}

	// esc turns the highlight off; n brings it back.
	keys(m, "<esc>")
	if !m.sch.hideMatches {
		t.Error("esc kept the highlight")
	}
	keys(m, "n")
	if m.sch.hideMatches {
		t.Error("n left the highlight off")
	}

	// Nothing found.
	keys(m, "/nothing_here<enter>")
	if !m.msgError || !strings.Contains(m.msg, "not found") {
		t.Errorf("message %q", m.msg)
	}

	// * searches for the selected instance's module.
	selectNamed(t, m, "u_buf")
	keys(m, "*")
	if m.query != "sch_buf" {
		t.Errorf("* searched for %q", m.query)
	}

	// The matches follow the drawing: inside u_buf, nothing is a sch_buf.
	keys(m, "<enter>")
	if len(m.schMatches()) != 0 {
		t.Errorf("matches inside u_buf: %v", m.schMatches())
	}
}

func TestSchematicSearchNets(t *testing.T) {
	m := schModel(t, 200, 40)
	d := m.drawing()
	// hit is a port and a net: the port comes first, then the net.
	keys(m, "/hit<enter>")
	if selectedName(m) != "port hit" {
		t.Fatalf("/hit selected %q", selectedName(m))
	}
	keys(m, "n")
	if m.sch.sel != -1 || m.sch.net < 0 || d.Nets[m.sch.net].Name != "hit" {
		t.Fatalf("n: sel %d, net %d", m.sch.sel, m.sch.net)
	}
	if !strings.Contains(m.msg, "2 of 2") {
		t.Errorf("message %q", m.msg)
	}
	// The info pane describes the net.
	if info := ansi.Strip(strings.Join(m.infoLines(60), "\n")); !strings.Contains(info, "driver") {
		t.Errorf("info:\n%s", info)
	}
	// N goes back to the port.
	keys(m, "N")
	if selectedName(m) != "port hit" {
		t.Errorf("N selected %q", selectedName(m))
	}
	// * with only a net highlighted searches for it.
	keys(m, "<esc>")
	m.showNet(d.NetNamed("held"))
	keys(m, "*")
	if m.query != "held" {
		t.Errorf("* searched for %q", m.query)
	}
	// A cloud's made-up nets are not matched.
	selectNamed(t, m, "assign")
	keys(m, "<enter>/·<enter>")
	if !strings.Contains(m.msg, "not found") {
		t.Errorf("made-up nets matched: %q", m.msg)
	}
}

func TestNetLabels(t *testing.T) {
	m := schModel(t, 200, 40)
	d := m.drawing()
	ni := d.NetNamed("limit")
	n := d.Nets[ni]
	if len(n.Labels) == 0 {
		t.Fatal("limit has nowhere for its name")
	}
	p := n.Labels[0]
	// Not shown until the net is highlighted.
	if strings.Contains(ansi.Strip(m.schRow(p.Y-m.sch.y, 200)), " limit ") {
		t.Error("label shown without the net highlighted")
	}
	m.showNet(ni)
	row := ansi.Strip(m.schRow(p.Y-m.sch.y, 200))
	if !strings.Contains(row, "─ limit ─") {
		t.Errorf("row %q lacks the label", row)
	}
	// It covers only limit's wire.
	for i := range len(" limit ") {
		g := d.At(p.X+i, p.Y)
		if g.Class != schematic.Wire || g.Net != ni+1 || g.Net2 != 0 || g.R != '─' {
			t.Errorf("label covers %+v at %d", g, p.X+i)
		}
	}
}

func TestSchematicStatusShown(t *testing.T) {
	m := schModel(t, 200, 40)
	d := m.drawing()
	status := func() string { l, _ := m.schStatus(); return l }
	if strings.Contains(status(), "›") {
		t.Errorf("nothing selected: %q", status())
	}
	selectNamed(t, m, "u_buf")
	if !strings.HasSuffix(status(), " › u_buf (sch_buf)") {
		t.Errorf("instance: %q", status())
	}
	m.showNet(d.NetNamed("held"))
	if !strings.HasSuffix(status(), " › net held") {
		t.Errorf("net: %q", status())
	}
	keys(m, "/hit<enter>")
	if !strings.HasSuffix(status(), " › port hit") {
		t.Errorf("port: %q", status())
	}
	// Too narrow for it all: the start of the path goes, not the end.
	selectNamed(t, m, "u_buf")
	m.msg = ""
	m.width = 30
	lines := strings.Split(ansi.Strip(m.View().Content), "\n")
	line := lines[len(lines)-2]
	if !strings.Contains(line, "…") || !strings.Contains(line, "u_buf (sch_buf)") {
		t.Errorf("narrow status %q", line)
	}
}

func TestTraceDriverAcrossHierarchy(t *testing.T) {
	m := schModel(t, 200, 40)
	// shown is driven from inside u_buf: gd goes down to its logic.
	m.showNet(m.drawing().NetNamed("shown"))
	keys(m, "gd")
	if m.sch.node.Path != "sch_top.u_buf" || selectedName(m) != "always_comb" || m.sch.pin != -1 {
		t.Fatalf("gd on shown: %s %q pin %d", m.sch.node.Path, selectedName(m), m.sch.pin)
	}
	if !strings.Contains(m.msg, "shown is driven by always_comb.y in sch_top.u_buf") {
		t.Errorf("message %q", m.msg)
	}
	if m.current().Path != "sch_top.u_buf" {
		t.Error("the hierarchy should follow")
	}
	// a in u_buf comes from held, up in the top.
	m.showNet(m.drawing().NetNamed("a"))
	keys(m, "gd")
	if m.sch.node.Path != "sch_top" || selectedName(m) != "held" {
		t.Errorf("gd on a: %s %q", m.sch.node.Path, selectedName(m))
	}
	// y in u_buf goes up and out to the top's port shown.
	for _, n := range m.tree.All {
		if n.Path == "sch_top.u_buf" {
			m.showSchematic(n)
		}
	}
	m.showNet(m.drawing().NetNamed("y"))
	keys(m, "]")
	if m.sch.node.Path != "sch_top" || selectedName(m) != "port shown" {
		t.Errorf("] on y: %s %q", m.sch.node.Path, selectedName(m))
	}
}

func TestEnterDivesIntoCloud(t *testing.T) {
	m := schModel(t, 200, 40)
	// ] from count's Q reaches the assign's count pin; enter opens the
	// assign with its port count highlighted.
	m.showNet(m.drawing().NetNamed("count"))
	for range 3 {
		keys(m, "]")
	}
	if selectedName(m) != "assign" || m.sch.pin == 0 {
		t.Fatalf("] reached %q pin %d", selectedName(m), m.sch.pin)
	}
	keys(m, "<enter>")
	if m.sch.cloud == nil || m.sch.cloud.Name != "assign" || selectedName(m) != "port count" {
		t.Fatalf("enter: cloud %v, on %q", m.sch.cloud, selectedName(m))
	}
	if d := m.drawing(); m.sch.net < 0 || d.Nets[m.sch.net].Name != "count" {
		t.Errorf("net %d", m.sch.net)
	}
	// ] goes on inside, to the == that reads count.
	keys(m, "]")
	if o := m.selectedObject(); o == nil || o.Cell == nil || o.Cell.Label != "==" {
		t.Errorf("] inside: on %q", selectedName(m))
	}
	// An output pin dives to its port: hit.
	keys(m, "<backspace>")
	clickPin(t, m, "assign", -1)
	keys(m, "<enter>")
	if m.sch.cloud == nil || selectedName(m) != "port hit" {
		t.Errorf("enter on hit: cloud %v, on %q", m.sch.cloud, selectedName(m))
	}
	// On an instance's pin, enter goes into the instance through it.
	keys(m, "<backspace>")
	clickPin(t, m, "u_buf", 1)
	keys(m, "<enter>")
	if m.sch.node.Path != "sch_top.u_buf" || selectedName(m) != "port a" {
		t.Errorf("enter on u_buf.a: %s %q", m.sch.node.Path, selectedName(m))
	}
}

// A search in the schematic finds things by full path, and only what the
// drawing shows.
func TestSchematicSearchScope(t *testing.T) {
	m := schModel(t, 200, 40)
	search := func(q string) {
		keys(m, "<esc>/"+q+"<enter>")
	}
	net := func() string {
		if m.sch.sel >= 0 || m.sch.net < 0 {
			return ""
		}
		return m.drawing().Nets[m.sch.net].Name
	}
	search("sch_top.held")
	if o := m.selectedObject(); o == nil && net() != "held" || o != nil && o.Cell.Name != "held" {
		t.Errorf("/sch_top.held: on %q, net %q (%s)", selectedName(m), net(), m.msg)
	}
	// A pin, by its instance's path.
	search("u_buf.a")
	if selectedName(m) != "u_buf" || m.sch.pin == 0 || cellPin(m.selectedObject().Cell, m.sch.pin).Name != "a" {
		t.Errorf("/u_buf.a: on %q pin %d (%s)", selectedName(m), m.sch.pin, m.msg)
	}
	// The instance's own path does not also stop at each of its pins.
	search("sch_top.u_buf")
	if ms := m.schMatches(); len(ms) != 1 || ms[0].Pin != 0 {
		t.Errorf("/sch_top.u_buf matched %v", ms)
	}
	// A pattern.
	search("^(hit|shown)$")
	if ms := m.schMatches(); len(ms) != 4 { // two ports and their nets
		t.Errorf("pattern matched %v", ms)
	}
	// Nothing below the drawing, or above it.
	search("sch_top.u_buf.a_missing")
	if len(m.schMatches()) != 0 || !m.msgError {
		t.Errorf("matched %v", m.schMatches())
	}
	search("sch_top.u_buf")
	keys(m, "<enter>")
	if m.sch.node.Path != "sch_top.u_buf" {
		t.Fatalf("in %s", m.sch.node.Path)
	}
	for _, q := range []string{"held", "sch_top.held", "u_buf.u_buf"} {
		search(q)
		if len(m.schMatches()) != 0 {
			t.Errorf("/%s inside u_buf matched %v", q, m.schMatches())
		}
	}
	search("sch_top.u_buf.y")
	if len(m.schMatches()) == 0 {
		t.Errorf("/sch_top.u_buf.y found nothing: %s", m.msg)
	}
}

// * searches for the name as it stands, not as a pattern.
func TestSearchWordIsLiteral(t *testing.T) {
	m := schModel(t, 200, 40)
	selectNamed(t, m, "u_buf")
	keys(m, "*")
	if !m.literal {
		t.Error("* searched with a pattern")
	}
	keys(m, "/u_<enter>")
	if m.literal {
		t.Error("a typed search stayed literal")
	}
}
