package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jfetkotto/sprout/internal/hier"
)

// picker is the list space s and space S open, as Helix's pickers: type to
// narrow it, move with the arrows, and enter goes to the item.
type picker struct {
	// design is set for the whole design (space S); otherwise the picker is
	// over one schematic: node's, or the gates of cloud in it.
	design bool
	node   *hier.Node
	cloud  *hier.Cell
	items  []hier.Item // of the one schematic

	query string
	// note says what the query's filters leave, or what is wrong with one.
	note string
	// found is the best of what the query matches, total how many do.
	found   []hier.Item
	total   int
	sel     int
	top     int // the first row shown
	ranked  time.Time
	waiting bool // an indexTick is on its way
}

const (
	// pickLimit is the most matches a picker lists.
	pickLimit = 500
	// indexStep is how long the design index reads between keys, and
	// rankEvery how often the list is brought up to date while it does.
	indexStep = 30 * time.Millisecond
	rankEvery = 250 * time.Millisecond
)

// indexTick asks for the design index to read some more.
type indexTick struct{ p *picker }

func nextIndexTick(p *picker) tea.Cmd {
	p.waiting = true
	return tea.Tick(time.Millisecond, func(time.Time) tea.Msg { return indexTick{p} })
}

// openPicker is space s (design false) and space S.
func (m *Model) openPicker(design bool) {
	p := &picker{design: design}
	if design {
		if m.index == nil {
			m.index = hier.NewIndex(m.tree)
		}
	} else {
		// In the hierarchy, the schematic is the one gs would show.
		n, cloud := m.current(), (*hier.Cell)(nil)
		if m.win == schematicWin {
			n, cloud = m.sch.node, m.sch.cloud
		}
		if n == nil {
			return
		}
		if n.Unresolved {
			m.sayBlackBox(n)
			return
		}
		p.node, p.cloud = n, cloud
		s := n.Schematic()
		if cloud != nil {
			s = cloud.Logic()
		}
		p.items = hier.Items(n, s)
	}
	m.picker = p
	m.rank()
}

// pickerCmd starts the design index reading, when a picker needs it and it is
// not already.
func (m *Model) pickerCmd() tea.Cmd {
	p := m.picker
	if p == nil || !p.design || p.waiting {
		return nil
	}
	if done, total := m.index.Progress(); done == total {
		return nil
	}
	return nextIndexTick(p)
}

// indexMore reads more of the design for the picker that asked, if it is
// still open.
func (m *Model) indexMore(t indexTick) tea.Cmd {
	t.p.waiting = false
	if m.picker != t.p {
		return nil // closed: the index carries on when next opened
	}
	done := m.index.Step(indexStep)
	if done || time.Since(t.p.ranked) >= rankEvery {
		m.rank()
	}
	if done {
		return nil
	}
	return nextIndexTick(t.p)
}

// rank finds the picker's query afresh.
func (m *Model) rank() {
	p := m.picker
	items := p.items
	if p.design {
		items = m.index.Items()
	}
	q, bad := hier.ParseQuery(p.query, m.exclude)
	p.note = q.Showing()
	if bad != "" {
		p.note = bad
	}
	p.found, p.total = hier.Rank(items, q, pickLimit)
	p.ranked = time.Now()
	p.sel = min(p.sel, max(len(p.found)-1, 0))
}

// pickerKey handles a key while a picker is open.
func (m *Model) pickerKey(k tea.KeyPressMsg) {
	p := m.picker
	page := max(m.pickerRows()-1, 1)
	query := p.query
	switch k.String() {
	case "esc", "ctrl+[":
		m.picker = nil
		return
	case "enter":
		if p.sel < len(p.found) {
			m.picker = nil
			m.jump(p, p.found[p.sel])
		}
		return
	case "up", "ctrl+p", "shift+tab":
		m.pickerMove(-1)
	case "down", "ctrl+n", "tab":
		m.pickerMove(1)
	case "pgup":
		p.sel = max(p.sel-page, 0)
	case "pgdown":
		p.sel = max(min(p.sel+page, len(p.found)-1), 0)
	case "home":
		p.sel = 0
	case "end":
		p.sel = max(len(p.found)-1, 0)
	case "backspace", "ctrl+h":
		if p.query != "" {
			p.query = trimRune(p.query)
		}
	case "ctrl+u":
		p.query = ""
	case "ctrl+w":
		p.query = trimWord(p.query)
	default:
		p.query += k.Text
	}
	if p.query != query {
		p.sel, p.top = 0, 0
		m.rank()
	}
}

// pickerMove moves the selection, wrapping round as Helix does.
func (m *Model) pickerMove(by int) {
	p := m.picker
	if n := len(p.found); n > 0 {
		p.sel = ((p.sel+by)%n + n) % n
	}
}

// jump goes to an item picked in p.
func (m *Model) jump(p *picker, it hier.Item) {
	if it.Kind.IsNode() {
		m.jumpToNode(it.Node)
		return
	}
	n, cloud := it.Node, p.cloud
	m.win = schematicWin
	m.goTo(n)
	if m.sch.node != n || m.sch.cloud != cloud {
		m.sch.node, m.sch.cloud = n, cloud
		m.resetView()
	}
	d := m.drawing()
	m.sch.sel, m.sch.pin, m.sch.net = -1, 0, -1
	if it.Kind == hier.ItemNet {
		if k := d.NetNamed(it.Name); k >= 0 {
			m.showNet(k)
			return
		}
	}
	for i, o := range d.Objects {
		switch c := o.Cell; {
		case it.Kind == hier.ItemPort && o.Port != nil && o.Port.Name == it.Name:
			m.highlightPin(i, 0)
			return
		case it.Kind == hier.ItemRegister && c != nil && c.Kind == hier.CellFlop && c.Name == it.Name:
			m.selectObject(i)
			return
		case it.Kind == hier.ItemPin && c != nil && c.Kind == hier.CellInstance && c.Name == it.Of:
			for k, pin := range c.In {
				if pin.Name == it.Name {
					m.highlightPin(i, k+1)
					return
				}
			}
			for k, pin := range c.Out {
				if pin.Name == it.Name {
					m.highlightPin(i, -k-1)
					return
				}
			}
		}
	}
	m.say(it.Label()+" is not drawn in the schematic of "+n.Path, true)
}

// jumpToNode goes to an instance or block: in the hierarchy, to its row; in
// the schematic, to its box in its parent's drawing. A top has no parent, so
// its own drawing is shown.
func (m *Model) jumpToNode(n *hier.Node) {
	m.goTo(n)
	if m.win != schematicWin {
		return
	}
	parent := n.Parent
	if parent == nil {
		parent = n
	}
	if m.sch.node != parent || m.sch.cloud != nil {
		m.sch.node, m.sch.cloud = parent, nil
		m.resetView()
	}
	if n != parent {
		m.showInParent(n)
	}
}

// pickerSize is the picker's inside width and the rows it has for matches:
// most of the screen, as Helix's pickers take.
func (m *Model) pickerSize() (w, rows int) {
	const chrome = 4 // borders, the prompt and the rule under it
	return max(min(m.width*9/10, m.width)-4, 20), max(m.treeHeight()*9/10-chrome, 1)
}

func (m *Model) pickerRows() int {
	_, rows := m.pickerSize()
	return rows
}

// pickerBox draws the picker: the prompt with how many matched, and the
// matches, each with its kind, name and where it is.
func (m *Model) pickerBox() string {
	p := m.picker
	w, rows := m.pickerSize()
	count := fmt.Sprintf("%d", p.total)
	if p.design {
		count += fmt.Sprintf("/%d", len(m.index.Items()))
		if done, total := m.index.Progress(); done < total {
			count += fmt.Sprintf("  indexing %d%%", done*100/total)
		}
	} else {
		count += fmt.Sprintf("/%d", len(p.items))
	}
	if p.note != "" {
		count = ansi.Truncate(p.note, max(w/2, 1), "…") + "  " + count
	}
	prompt := fit("> "+p.query+"█", max(w-ansi.StringWidth(count)-1, 1)) + " " + m.st.label.Render(count)
	lines := []string{fit(prompt, w), m.st.border.Render(strings.Repeat("─", w))}

	p.top = min(max(p.top, p.sel-rows+1), p.sel)
	kindW := len(hier.ItemInterface.String())
	nameW := 0
	shown := p.found[min(p.top, len(p.found)):min(p.top+rows, len(p.found))]
	for _, it := range shown {
		nameW = max(nameW, ansi.StringWidth(it.Label()))
	}
	nameW = min(nameW, max(w/2, 10))
	for i := range rows {
		if i >= len(shown) {
			lines = append(lines, fit("", w))
			continue
		}
		it := shown[i]
		where := it.Where()
		// The end of a path says most about where it is.
		if room := w - kindW - nameW - 4; ansi.StringWidth(where) > room && room > 1 {
			where = ansi.TruncateLeft(where, ansi.StringWidth(where)-room+1, "…")
		}
		kind := fmt.Sprintf("%-*s", kindW, it.Kind)
		name := fit(it.Label(), nameW)
		if p.top+i == p.sel {
			lines = append(lines, m.st.selected.Render(fit("> "+kind+" "+name+"  "+where, w)))
			continue
		}
		lines = append(lines, fit("  "+m.st.label.Render(kind)+" "+m.st.instance.Render(name)+"  "+m.st.module.Render(where), w))
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(m.st.border.GetForeground()).
		Padding(0, 1).
		Render(strings.Join(lines, "\n"))
}

// pickerAt is where the picker's box goes: the middle of the browser.
func (m *Model) pickerAt(box string) (x, y int) {
	return max((m.width-lipgloss.Width(box))/2, 0), max((m.treeHeight()-lipgloss.Height(box))/2, 0)
}

// overlayPicker draws the picker over the browser.
func (m *Model) overlayPicker(base string) string {
	box := m.pickerBox()
	x, y := m.pickerAt(box)
	return lipgloss.NewCompositor(
		lipgloss.NewLayer(base),
		lipgloss.NewLayer(box).X(x).Y(y).Z(1),
	).Render()
}

// pickerMouse: the wheel moves the selection, a click on a row goes to it,
// and a click outside closes the picker.
func (m *Model) pickerMouse(msg tea.Msg) {
	p := m.picker
	switch msg := msg.(type) {
	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelUp:
			p.sel = max(p.sel-1, 0)
		case tea.MouseWheelDown:
			p.sel = max(min(p.sel+1, len(p.found)-1), 0)
		}
	case tea.MouseClickMsg:
		box := m.pickerBox()
		x, y := m.pickerAt(box)
		if msg.X < x || msg.X >= x+lipgloss.Width(box) || msg.Y < y || msg.Y >= y+lipgloss.Height(box) {
			m.picker = nil
			return
		}
		// Past the border, the prompt and the rule.
		if i := p.top + msg.Y - y - 3; msg.Y-y >= 3 && msg.Y-y < 3+m.pickerRows() && i < len(p.found) {
			m.picker = nil
			m.jump(p, p.found[i])
		}
	}
}
