package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// helpSection is one group of the key bindings shown by the help popup.
type helpSection struct {
	title string
	keys  [][2]string // key, what it does
}

// helpSections lists every binding. Keep it in step with key and chord in
// keys.go, and with the table in README.md.
var helpSections = []helpSection{
	{"Move", [][2]string{
		{"j k", "down, up"},
		{"l", "open, or step in"},
		{"h", "close, or go to parent"},
		{"gg G", "first, last row"},
		{"ctrl-d ctrl-u", "half page down, up"},
		{"ctrl-f ctrl-b", "page down, up"},
		{"ctrl-e ctrl-y", "scroll one row"},
		{"H M L", "screen top, middle, bottom"},
	}},
	{"Fold", [][2]string{
		{"zo zc za", "open, close, toggle"},
		{"zO", "open everything below"},
		{"zR zM", "open all, close all"},
		{"zz zt zb", "row to middle, top, bottom"},
	}},
	{"Search", [][2]string{
		{"/ ?", "search (+net -pin filter)"},
		{"up down", "in /, past searches"},
		{"n N esc", "next, previous, clear"},
		{"* #", "same module, fwd, back"},
	}},
	{"View", [][2]string{
		{"i", "show or hide the info pane"},
		{"J K", "scroll the info pane"},
		{"ctrl-w > <", "widen, narrow the tree"},
		{"ctrl-w =", "reset the split"},
		{"gh gs", "hierarchy, schematic window"},
		{"space s S", "find in schematic, design"},
		{"space r", "parameter radix"},
		{"space ?", "this help"},
		{"q", "quit"},
	}},
}

// schematicHelp lists the schematic window's bindings. Keep it in step
// with schKey in schematic.go, and with README.md.
var schematicHelp = []helpSection{
	{"Move", [][2]string{
		{"h j k l", "pan left, down, up, right"},
		{"ctrl-d ctrl-u", "half page down, up"},
		{"ctrl-f ctrl-b", "page down, up"},
		{"0 $", "left, right edge"},
		{"gg G", "top, bottom"},
	}},
	{"Select", [][2]string{
		{"tab shift-tab", "next, previous object"},
		{"enter", "open; on a pin, into logic through it, or follow it"},
		{"backspace u", "up to the parent"},
		{"( )", "previous, next pin of the selection"},
		{"gd", "the net's driver, across modules"},
		{"[ ]", "its previous, next load"},
		{"esc", "clear the selection"},
	}},
	{"Search", [][2]string{
		{"/ ?", "search forward, backward"},
		{"up down", "in /, past searches"},
		{"n N", "next, previous match"},
		{"+net -pin", "only, or without, a kind"},
		{"* #", "search for the selected module"},
	}},
	{"View", [][2]string{
		{"i", "show or hide the info pane"},
		{"J K", "scroll the info pane"},
		{"ctrl-w > <", "widen, narrow the drawing"},
		{"ctrl-w =", "reset the split"},
		{"gh gs", "hierarchy, schematic window"},
		{"space s S", "find in schematic, design"},
		{"space r", "parameter radix"},
		{"space ?", "this help"},
		{"q", "quit"},
	}},
}

// keysHelp is the help for the window on screen.
func (m *Model) keysHelp() []helpSection {
	if m.win == schematicWin {
		return schematicHelp
	}
	return helpSections
}

// helpColumn lays out sections one under another.
func (m *Model) helpColumn(sections []helpSection) []string {
	keyW := 0
	for _, s := range sections {
		for _, k := range s.keys {
			keyW = max(keyW, len(k[0]))
		}
	}
	var out []string
	for i, s := range sections {
		if i > 0 {
			out = append(out, "")
		}
		out = append(out, m.st.label.Render(s.title))
		for _, k := range s.keys {
			out = append(out, m.st.instance.Render(padRight(k[0], keyW))+"  "+k[1])
		}
	}
	return out
}

// helpBody returns the popup's lines: one column when it fits in maxH rows,
// otherwise two side by side if they fit in maxW columns, otherwise one
// column to be scrolled.
func (m *Model) helpBody(maxH, maxW int) []string {
	one := m.helpColumn(m.keysHelp())
	if len(one) <= maxH {
		return one
	}
	if two := m.helpTwoColumns(); width(two) <= maxW {
		return two
	}
	return one
}

// width is the widest of some lines.
func width(lines []string) int {
	w := 0
	for _, l := range lines {
		w = max(w, ansi.StringWidth(l))
	}
	return w
}

// helpTwoColumns lays the sections out in two columns side by side.
func (m *Model) helpTwoColumns() []string {
	sections := m.keysHelp()
	half := (len(sections) + 1) / 2
	left, right := m.helpColumn(sections[:half]), m.helpColumn(sections[half:])
	leftW := width(left)
	out := make([]string, max(len(left), len(right)))
	for i := range out {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		out[i] = fit(l, leftW) + "   " + r
	}
	return out
}

// helpBox draws the popup, sized to fit above the status line. When even two
// columns do not fit, it shows a window of the lines starting at helpOffset,
// which j and k move.
func (m *Model) helpBox() string {
	const chrome = 2 // the top and bottom border
	maxH := max(m.treeHeight()-chrome, 1)
	maxW := max(m.width-4, 1) // borders and padding
	body := m.helpBody(maxH, maxW)
	scrolls := len(body) > maxH
	m.helpOffset = min(max(m.helpOffset, 0), max(len(body)-maxH, 0))
	if scrolls {
		body = body[m.helpOffset : m.helpOffset+maxH]
	}
	w := min(width(body), maxW)
	for i, l := range body {
		body[i] = fit(l, w) // pad, so the box hides what is under it
	}
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(m.st.border.GetForeground()).
		Padding(0, 1).
		Render(strings.Join(body, "\n"))
	box = setBorderTitle(box, " keys ", m.st.title)
	if scrolls {
		lines := strings.Split(box, "\n")
		lines[len(lines)-1] = titleLine(lines[len(lines)-1], " j k scroll ", m.st.label)
		box = strings.Join(lines, "\n")
	}
	return box
}

// setBorderTitle writes a title into the top border of a box, near its left
// corner, as Helix labels its popups.
func setBorderTitle(box, title string, st lipgloss.Style) string {
	top, rest, _ := strings.Cut(box, "\n")
	return titleLine(top, title, st) + "\n" + rest
}

// titleLine writes title over a border line, two cells in from its start,
// unless the line is too short to hold it.
func titleLine(line, title string, st lipgloss.Style) string {
	w, tw := ansi.StringWidth(line), ansi.StringWidth(title)
	if w < tw+4 {
		return line
	}
	return ansi.Cut(line, 0, 2) + st.Render(title) + ansi.Cut(line, 2+tw, w)
}

// overlay draws a popup over the browser in its bottom right corner, just
// above the status line, where Helix shows its menus.
func (m *Model) overlay(base, box string) string {
	x := max(m.width-lipgloss.Width(box), 0)
	y := max(m.treeHeight()-lipgloss.Height(box), 0)
	return lipgloss.NewCompositor(
		lipgloss.NewLayer(base),
		lipgloss.NewLayer(box).X(x).Y(y).Z(1),
	).Render()
}

func padRight(s string, w int) string {
	return s + strings.Repeat(" ", max(w-len(s), 0))
}

// helpKey handles a key while the help popup is open: it closes the popup or
// scrolls it, and nothing else reaches the browser.
func (m *Model) helpKey(s string) {
	switch s {
	case "space", "esc", "q", "enter":
		m.help = false
	case "j", "down", "ctrl+e":
		m.helpOffset++
	case "k", "up", "ctrl+y":
		m.helpOffset--
	}
}
