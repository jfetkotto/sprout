package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// A window is one view of the design, such as the hierarchy browser. The
// bar on the bottom row names them all and shows which is current; g and a
// window's key switch to it. The node selection is shared, so every window
// shows the node selected in any of them.
type windowID int

const (
	hierarchyWin windowID = iota
	schematicWin
)

type windowDef struct {
	id   windowID
	name string
	// key, after g, switches to the window: "h" makes gh.
	key string
}

// windows lists the windows in the order the bar shows them. A new window
// goes here, with its body drawn in View and its keys handled in key.
var windows = []windowDef{
	{hierarchyWin, "Hierarchy", "h"},
	{schematicWin, "Schematic", "s"},
}

// setWindow puts window id on screen. The schematic shows the node selected
// in the hierarchy.
func (m *Model) setWindow(id windowID) {
	m.win = id
	if id == schematicWin {
		if n := m.current(); n != nil && n.Unresolved && n.Parent != nil {
			m.showInParent(n)
			m.sayBlackBox(n)
			return
		}
		m.showSchematic(m.current())
	}
}

// switchWindow is g followed by a window's key. It reports whether c was
// one.
func (m *Model) switchWindow(c string) bool {
	for _, w := range windows {
		if c == "g"+w.key {
			m.setWindow(w.id)
			return true
		}
	}
	return false
}

// tab is how the bar shows window w: " Hierarchy ".
func tab(w windowDef) string {
	return " " + w.name + " "
}

// windowBar draws the bottom row: a tab for each window, the current one
// highlighted.
func (m *Model) windowBar() string {
	var b strings.Builder
	for _, w := range windows {
		if w.id == m.win {
			b.WriteString(m.st.selected.Render(tab(w)))
			continue
		}
		b.WriteString(m.st.status.Render(tab(w)))
	}
	bar := ansi.Truncate(b.String(), m.width, "…")
	if pad := m.width - ansi.StringWidth(bar); pad > 0 {
		bar += m.st.status.Render(strings.Repeat(" ", pad))
	}
	return bar
}

// windowAt returns the window whose tab is at column x of the bar.
func windowAt(x int) (windowID, bool) {
	left := 0
	for _, w := range windows {
		right := left + ansi.StringWidth(tab(w))
		if x >= left && x < right {
			return w.id, true
		}
		left = right
	}
	return 0, false
}
