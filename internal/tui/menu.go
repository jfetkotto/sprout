package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/jfetkotto/sprout/internal/hier"
)

// menuItem is one entry of a menu: the key that picks it, what it says, and
// either the menu it goes on to or what it does.
type menuItem struct {
	key, what string
	sub       string
	run       func(*Model)
	// current marks the setting in force.
	current bool
}

// spaceMenu is the menu space opens, as in Helix: each key either does
// something or opens a further menu.
const spaceMenu = "space"

// radixMenu chooses the radix of parameter values.
const radixMenu = "radix"

// menuItems lists the entries of a menu. Keep it in step with menuItems in
// internal/gui/web/app.js, and with README.md.
func (m *Model) menuItems(name string) []menuItem {
	switch name {
	case spaceMenu:
		return []menuItem{
			{key: "s", what: "search schematic", run: func(m *Model) { m.openPicker(false) }},
			{key: "S", what: "search design", run: func(m *Model) { m.openPicker(true) }},
			{key: "r", what: "parameter radix", sub: radixMenu},
			{key: "?", what: "keys", run: func(m *Model) { m.help, m.helpOffset = true, 0 }},
		}
	case radixMenu:
		var items []menuItem
		for _, r := range hier.Radixes {
			items = append(items, menuItem{
				key: r.String()[:1], what: r.String(), current: r == m.radix,
				run: func(m *Model) {
					m.radix = r
					m.say("Parameter radix: "+r.String(), false)
				},
			})
		}
		return items
	}
	return nil
}

// menuKey handles a key while a menu is open. Any key closes the menu, and
// one it lists then acts, so a mistyped key never reaches the browser.
func (m *Model) menuKey(k tea.KeyPressMsg) {
	items := m.menuItems(m.menu)
	m.menu = ""
	for _, it := range items {
		if it.key != k.String() {
			continue
		}
		if it.run != nil {
			it.run(m)
		} else {
			m.menu = it.sub
		}
		return
	}
}

// menuBox draws the open menu. It has no title: its entries say enough, and a
// small box hides little of the browser.
func (m *Model) menuBox() string {
	var lines []string
	for _, it := range m.menuItems(m.menu) {
		line := m.st.instance.Render(it.key) + "  " + it.what
		if it.current {
			line += " ✓"
		}
		lines = append(lines, line)
	}
	w := width(lines)
	for i, l := range lines {
		lines[i] = fit(l, w) // pad, so the box hides what is under it
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(m.st.border.GetForeground()).
		Padding(0, 1).
		Render(strings.Join(lines, "\n"))
}
