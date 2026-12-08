package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jfetkotto/sprout/internal/hier"
)

// pick opens a picker from the menu, types query, and lets the design index
// finish.
func pick(t *testing.T, m *Model, which, query string) {
	t.Helper()
	cmd := keys(m, " "+which)
	for cmd != nil {
		msg, ok := cmd().(indexTick)
		if !ok {
			break
		}
		_, cmd = m.Update(msg)
	}
	if m.picker == nil {
		t.Fatalf("space %s opened no picker: %s", which, m.msg)
	}
	keys(m, query)
}

func choose(t *testing.T, m *Model, kind, path string) {
	t.Helper()
	for i, it := range m.picker.found {
		if it.Kind.String() == kind && it.Path() == path {
			for range i {
				keys(m, "<down>")
			}
			keys(m, "<enter>")
			if m.picker != nil {
				t.Fatal("enter left the picker open")
			}
			return
		}
	}
	var have []string
	for _, it := range m.picker.found {
		have = append(have, it.Kind.String()+" "+it.Path())
	}
	t.Fatalf("no %s %s among %v", kind, path, have)
}

func netShown(m *Model) string {
	if m.sch.net < 0 {
		return ""
	}
	return m.drawing().Nets[m.sch.net].Name
}

func TestSchematicPicker(t *testing.T) {
	m := schModel(t, 120, 40)
	pick(t, m, "s", "")
	screenText := strings.Join(screen(m), "\n")
	for _, want := range []string{"> █", "instance  u_buf", "sch_top"} {
		if !strings.Contains(screenText, want) {
			t.Errorf("picker lacks %q:\n%s", want, screenText)
		}
	}
	for _, it := range m.picker.items {
		if !it.Kind.IsNode() && it.Node.Path != "sch_top" {
			t.Errorf("space s lists %s, from another schematic", it.Path())
		}
	}
	// Letters are typed, not taken as commands.
	keys(m, "qj")
	if m.picker == nil || m.picker.query.String() != "qj" || m.picker.total != 0 {
		t.Fatalf("query %q, %d found", &m.picker.query, m.picker.total)
	}
	keys(m, "<backspace><backspace>limit")
	choose(t, m, "port", "sch_top.limit")
	if selectedName(m) != "port limit" || netShown(m) != "limit" {
		t.Errorf("port: on %q, net %q", selectedName(m), netShown(m))
	}
	pick(t, m, "s", "count")
	choose(t, m, "net", "sch_top.count")
	if m.sch.sel >= 0 || netShown(m) != "count" {
		t.Errorf("net: on %q, net %q", selectedName(m), netShown(m))
	}
	pick(t, m, "s", "count")
	choose(t, m, "register", "sch_top.count")
	if selectedName(m) != "count" {
		t.Errorf("register: on %q", selectedName(m))
	}
	pick(t, m, "s", "u_buf.y")
	choose(t, m, "pin", "sch_top.u_buf.y")
	if selectedName(m) != "u_buf" || m.sch.pin >= 0 || cellPin(m.selectedObject().Cell, m.sch.pin).Name != "y" {
		t.Errorf("pin: on %q pin %d", selectedName(m), m.sch.pin)
	}
	pick(t, m, "s", "ubuf")
	keys(m, "<esc>")
	if m.picker != nil {
		t.Error("esc left the picker open")
	}
}

func TestDesignPicker(t *testing.T) {
	m := schModel(t, 120, 40)
	// A port inside an instance: its schematic opens, and the hierarchy
	// follows.
	pick(t, m, "S", "u_buf.a")
	choose(t, m, "port", "sch_top.u_buf.a")
	if m.sch.node.Path != "sch_top.u_buf" || selectedName(m) != "port a" || m.current().Path != "sch_top.u_buf" {
		t.Errorf("in %s on %q, cursor %s", m.sch.node.Path, selectedName(m), m.current().Path)
	}
	// An instance, from the schematic: selected in its parent's drawing.
	pick(t, m, "S", "ubuf")
	choose(t, m, "instance", "sch_top.u_buf")
	if m.sch.node.Path != "sch_top" || selectedName(m) != "u_buf" {
		t.Errorf("in %s on %q", m.sch.node.Path, selectedName(m))
	}
	// From the hierarchy, the cursor goes to it and the window stays.
	keys(m, "gh")
	pick(t, m, "S", `g\[1\]\.u$`)
	choose(t, m, "instance", "sch_top.g[1].u")
	if m.win != hierarchyWin || m.current().Path != "sch_top.g[1].u" {
		t.Errorf("window %v, cursor %s", m.win, m.current().Path)
	}
	// The index is kept, and a reopened picker is complete at once.
	if cmd := keys(m, " S"); cmd != nil {
		t.Error("the design was indexed again")
	}
	if done, total := m.index.Progress(); done != total {
		t.Errorf("index %d of %d", done, total)
	}
}

func TestPickerBox(t *testing.T) {
	m := schModel(t, 100, 30)
	pick(t, m, "s", "")
	lines := screen(m)
	if len(lines) != 30 {
		t.Fatalf("view has %d lines", len(lines))
	}
	for _, l := range lines {
		if ansi.StringWidth(l) > 100 {
			t.Errorf("line too wide: %q", l)
		}
	}
	// The wheel moves, and up from the top wraps.
	m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if m.picker.sel != 1 {
		t.Errorf("wheel: sel %d", m.picker.sel)
	}
	keys(m, "<up><up>")
	if m.picker.sel != len(m.picker.found)-1 {
		t.Errorf("up from the top: sel %d of %d", m.picker.sel, len(m.picker.found))
	}
	// A click on a row goes to it; one outside closes.
	keys(m, "<home>")
	box := m.pickerBox()
	x, y := m.pickerAt(box)
	want := m.picker.found[2]
	m.Update(tea.MouseClickMsg{X: x + 5, Y: y + 5, Button: tea.MouseLeft})
	if m.picker != nil || m.current() == nil {
		t.Fatalf("click on %s left the picker open", want.Path())
	}
	pick(t, m, "s", "")
	m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft})
	if m.picker != nil {
		t.Error("a click outside left the picker open")
	}
}

func TestSearchFilters(t *testing.T) {
	m := schModel(t, 120, 40)
	pick(t, m, "s", "+port limit")
	if m.picker.total != 1 || m.picker.found[0].Kind != hier.ItemPort {
		t.Errorf("+port limit: %v", m.picker.found)
	}
	if text := strings.Join(screen(m), "\n"); !strings.Contains(text, "only port") {
		t.Errorf("picker does not say what it shows:\n%s", text)
	}
	keys(m, "<ctrl+u>-p ")
	if text := strings.Join(screen(m), "\n"); !strings.Contains(text, "-p: port or pin?") || m.picker.total == 0 {
		t.Errorf("ambiguous filter, %d found:\n%s", m.picker.total, text)
	}
	keys(m, "<esc>")

	// In the schematic, / honours them.
	keys(m, "/+net limit<enter>")
	if netShown(m) != "limit" || m.sch.sel >= 0 {
		t.Errorf("/+net limit: on %q, net %q", selectedName(m), netShown(m))
	}
	keys(m, "<esc>/+pin y<enter>")
	if selectedName(m) != "u_buf" || m.sch.pin >= 0 {
		t.Errorf("/+pin y: on %q pin %d, %s", selectedName(m), m.sch.pin, m.msg)
	}
	keys(m, "<esc>/-p limit<enter>")
	if m.msg != "-p: port or pin?" {
		t.Errorf("/-p: %q", m.msg)
	}
	// The hierarchy has no nets.
	keys(m, "gh/+net limit<enter>")
	if !strings.Contains(m.msg, "space S") {
		t.Errorf("/+net in the hierarchy: %q", m.msg)
	}
	// What the settings leave out, a + brings back.
	pins, _ := hier.KindsNamed([]string{"pin"})
	m.exclude = pins
	pick(t, m, "s", "u_buf")
	for _, it := range m.picker.found {
		if it.Kind == hier.ItemPin {
			t.Fatalf("excluded pin listed: %s", it.Path())
		}
	}
	keys(m, "<ctrl+u>+all u_buf")
	n := 0
	for _, it := range m.picker.found {
		if it.Kind == hier.ItemPin {
			n++
		}
	}
	if n == 0 {
		t.Error("+all left the pins out")
	}
}
