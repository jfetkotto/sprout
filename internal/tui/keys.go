package tui

import (
	"fmt"
	"sort"

	tea "charm.land/bubbletea/v2"

	"github.com/jfetkotto/sprout/internal/hier"
)

// maxCount bounds a typed count, so holding a digit down cannot overflow.
const maxCount = 99999

// key handles a key press in normal (browsing) mode, vim style.
func (m *Model) key(k tea.KeyPressMsg) tea.Cmd {
	if m.searching {
		m.searchKey(k)
		return nil
	}
	s := k.String()
	if m.picker != nil {
		m.pickerKey(k)
		return nil
	}
	if m.help {
		m.helpKey(s)
		return nil
	}
	if m.menu != "" {
		m.menuKey(k)
		return m.pickerCmd()
	}

	if m.pending != "" {
		p, n := m.pending, m.pendingCount
		m.pending, m.pendingCount = "", 0
		m.chord(p+s, n)
		return nil
	}
	if len(s) == 1 && s[0] >= '0' && s[0] <= '9' && (s != "0" || m.count > 0) {
		m.count = min(m.count*10+int(s[0]-'0'), maxCount)
		return nil
	}
	counted := m.count > 0
	n := max(m.count, 1)
	m.count = 0
	if s != "esc" {
		m.msg = ""
	}
	if m.win == schematicWin && m.schKey(s, n) {
		return nil
	}
	h := m.treeHeight()

	switch s {
	case "q":
		return tea.Quit
	case "esc":
		m.msg = ""
		m.clearHighlights()
	case "j", "down":
		m.moveTo(m.cursor + n)
	case "k", "up":
		m.moveTo(m.cursor - n)
	case "l", "right", "enter":
		m.openOrDescend()
	case "h", "left":
		m.closeOrAscend()
	case "g", "z", "ctrl+w":
		m.pending, m.pendingCount = s, n
	case "G":
		// "5G" goes to row 5, a plain G to the bottom.
		if counted {
			m.moveTo(n - 1)
		} else {
			m.moveTo(len(m.rows) - 1)
		}
	case "ctrl+d":
		m.scroll(n * max(h/2, 1))
	case "ctrl+u":
		m.scroll(-n * max(h/2, 1))
	case "ctrl+f", "pgdown":
		m.scroll(n * max(h-2, 1))
	case "ctrl+b", "pgup":
		m.scroll(-n * max(h-2, 1))
	case "ctrl+e":
		m.scrollView(n)
	case "ctrl+y":
		m.scrollView(-n)
	case "H":
		// As in vim, H and L stop 'scrolloff' rows from the edge unless the
		// view is already at the start or end of the tree.
		so := m.scrollOff()
		if m.offset == 0 {
			so = 0
		}
		m.moveTo(m.offset + max(n-1, so))
	case "M":
		last := min(m.offset+h, len(m.rows)) - 1
		m.moveTo((m.offset + last) / 2)
	case "L":
		last := min(m.offset+h, len(m.rows)) - 1
		so := m.scrollOff()
		if last == len(m.rows)-1 {
			so = 0
		}
		m.moveTo(last - max(n-1, so))
	case "home":
		m.moveTo(0)
	case "end":
		m.moveTo(len(m.rows) - 1)
	case "space":
		m.menu = spaceMenu
	case "J":
		m.scrollInfo(n)
	case "K":
		m.scrollInfo(-n)
	case "i":
		m.hideInfo = !m.hideInfo
		if !m.hideInfo && m.width < infoMinWidth {
			m.say(fmt.Sprintf("The info pane needs a terminal at least %d columns wide", infoMinWidth), true)
		}
	case "/":
		m.startSearch(1)
	case "?":
		m.startSearch(-1)
	case "n":
		m.repeatSearch(m.searchDir, n)
	case "N":
		m.repeatSearch(-m.searchDir, n)
	case "*":
		m.searchWord(1)
	case "#":
		m.searchWord(-1)
	}
	return nil
}

// chord handles a two-key command.
func (m *Model) chord(c string, n int) {
	cur := m.current()
	if m.switchWindow(c) {
		return
	}
	if m.win == schematicWin {
		switch {
		case c == "gg":
			m.sch.x, m.sch.y = 0, 0
			return
		case c == "gd":
			if m.sch.net < 0 {
				m.say("Click a wire or a pin to pick a net first", true)
			} else {
				m.traceDriver()
			}
			return
		case c[0] == 'z':
			return // the folds are the hierarchy's
		}
	}
	switch c {
	case "gg":
		m.moveTo(n - 1)
	case "zo":
		m.setExpanded(cur, true)
	case "zO":
		m.openSubtree(cur)
	case "zc":
		if len(cur.Children) > 0 && m.expanded[cur.Index] {
			m.setExpanded(cur, false)
		} else if cur.Parent != nil {
			m.setExpanded(cur.Parent, false)
		}
	case "za":
		m.setExpanded(cur, !m.expanded[cur.Index])
	case "zR":
		m.setAll(true)
	case "zM":
		m.setAll(false)
	case "zz":
		m.offset = m.cursor - m.treeHeight()/2
		m.ensureVisible()
	case "zt":
		m.offset = m.cursor
		m.ensureVisible()
	case "zb":
		m.offset = m.cursor - m.treeHeight() + 1
		m.ensureVisible()
	case "ctrl+w>", "ctrl+w<", "ctrl+w=":
		// As in vim, ctrl-w > widens the current window, the tree, so it
		// narrows the info pane. There is nothing to resize while the pane
		// is hidden.
		_, d := m.panes()
		if d == 0 {
			return
		}
		switch c[len(c)-1] {
		case '>':
			m.setInfoWidth(d - n)
		case '<':
			m.setInfoWidth(d + n)
		case '=':
			m.infoW = 0
		}
	}
}

// mouse handles the mouse: drag the divider to resize the panes, click a
// row to select it and open or close it, and scroll with the wheel.
func (m *Model) mouse(msg tea.Msg) {
	treeW, infoW := m.panes()
	h := m.treeHeight()
	if m.picker != nil {
		m.pickerMouse(msg)
		return
	}
	if m.menu != "" {
		if _, ok := msg.(tea.MouseClickMsg); ok {
			m.menu = ""
		}
		return
	}
	if m.help {
		// The popup covers the browser: a click closes it, and the wheel
		// scrolls it.
		switch msg := msg.(type) {
		case tea.MouseClickMsg:
			m.help = false
		case tea.MouseWheelMsg:
			switch msg.Button {
			case tea.MouseWheelUp:
				m.helpOffset--
			case tea.MouseWheelDown:
				m.helpOffset++
			}
		}
		return
	}
	switch msg := msg.(type) {
	case tea.MouseClickMsg:
		if msg.Button == tea.MouseLeft && msg.Y == m.height-1 {
			if w, ok := windowAt(msg.X); ok {
				m.setWindow(w)
			}
			return
		}
		// A right click in the schematic goes up: out of logic, or to the
		// parent.
		if msg.Button == tea.MouseRight && m.win == schematicWin && msg.Y < h && msg.X < treeW {
			m.schematicUp()
			return
		}
		if msg.Button != tea.MouseLeft || msg.Y >= h {
			return
		}
		// The divider is one column wide; a column either side also grabs
		// it, as a one-cell target is hard to hit.
		if infoW > 0 && msg.X >= treeW-1 && msg.X <= treeW+1 {
			m.dragging = true
			return
		}
		if m.win == schematicWin {
			if msg.X < treeW {
				m.schMouse(msg)
			}
			return
		}
		if row := m.offset + msg.Y; msg.X < treeW && row < len(m.rows) {
			n := m.rows[row]
			m.moveTo(row)
			m.setExpanded(n, !m.expanded[n.Index]) // a leaf: no-op
		}
	case tea.MouseMotionMsg:
		if m.dragging {
			m.setInfoWidth(m.width - 1 - msg.X)
		} else if m.win == schematicWin {
			m.schMouse(msg)
		}
	case tea.MouseReleaseMsg:
		m.dragging = false
		m.schMouse(msg)
	case tea.MouseWheelMsg:
		// The wheel scrolls the pane under the pointer.
		scroll := m.scrollView
		if infoW > 0 && msg.X > treeW {
			scroll = m.scrollInfo
		} else if m.win == schematicWin {
			m.schMouse(msg)
			return
		}
		switch msg.Button {
		case tea.MouseWheelUp:
			scroll(-3)
		case tea.MouseWheelDown:
			scroll(3)
		}
	}
}

// openOrDescend is l: open a closed node, or step into an open one.
func (m *Model) openOrDescend() {
	cur := m.current()
	if cur == nil || len(cur.Children) == 0 {
		return
	}
	if !m.expanded[cur.Index] {
		m.setExpanded(cur, true)
		return
	}
	m.moveTo(m.cursor + 1)
}

// closeOrAscend is h: close an open node, or step out to the parent.
func (m *Model) closeOrAscend() {
	cur := m.current()
	if cur == nil {
		return
	}
	if len(cur.Children) > 0 && m.expanded[cur.Index] {
		m.setExpanded(cur, false)
		return
	}
	if cur.Parent != nil {
		m.moveTo(m.rowOf[cur.Parent.Index])
	}
}

// openSubtree is zO: open n and everything below it.
func (m *Model) openSubtree(n *hier.Node) {
	for _, d := range m.tree.All[n.Index : n.Index+1+n.Descendants] {
		m.expanded[d.Index] = len(d.Children) > 0
	}
	m.rebuild()
}

// scroll moves the view and the cursor together, as ctrl-d and ctrl-f do.
func (m *Model) scroll(delta int) {
	m.offset += delta
	m.offset = min(max(m.offset, 0), max(len(m.rows)-m.treeHeight(), 0))
	m.moveTo(m.cursor + delta)
}

// scrollView moves the view and keeps the cursor on screen, as ctrl-e and
// ctrl-y do.
func (m *Model) scrollView(delta int) {
	h := m.treeHeight()
	m.offset = min(max(m.offset+delta, 0), max(len(m.rows)-h, 0))
	m.cursor = min(max(m.cursor, m.offset), m.offset+h-1)
	m.clampCursor()
}

func (m *Model) startSearch(dir int) {
	m.searching, m.searchDir = true, dir
	m.input.set("")
	m.searches.rest()
}

// searchKey handles a key while the search prompt is open.
func (m *Model) searchKey(k tea.KeyPressMsg) {
	switch k.String() {
	case "enter":
		m.searching = false
		q := m.input.String()
		if q != "" {
			m.searches.add(q)
			m.literal = false
		} else {
			q = m.query // a bare "/" repeats the last search, as in vim
		}
		if q == "" {
			return
		}
		m.setQuery(q)
		if m.win == schematicWin {
			m.sch.hideMatches = false
			m.schRepeatSearch(m.searchDir, 1)
			return
		}
		m.repeatSearch(m.searchDir, 1)
	case "esc", "ctrl+c", "ctrl+[":
		m.searching = false
	case "up":
		m.searches.recall(&m.input, -1, true)
	case "down":
		m.searches.recall(&m.input, 1, true)
	case "ctrl+p":
		m.searches.recall(&m.input, -1, false)
	case "ctrl+n":
		m.searches.recall(&m.input, 1, false)
	default:
		if key := k.String(); (key == "backspace" || key == "ctrl+h") && len(m.input.text) == 0 {
			m.searching = false
			return
		}
		before := m.input.String()
		m.input.edit(k.String(), k.Text)
		if m.input.String() != before {
			m.searches.rest() // an edited line is a new one to recall from
		}
	}
}

// setQuery finds every node the query matches, across the whole tree and
// not only the visible rows.
func (m *Model) setQuery(q string) {
	for _, i := range m.matches {
		m.isMatch[i] = false
	}
	m.query = q
	m.matches = nil
	if parsed, bad := m.parsed(); bad == "" {
		m.matches = m.tree.Find(parsed.NodeMatcher())
	}
	for _, i := range m.matches {
		m.isMatch[i] = true
	}
}

// parsed is the last search with its filters read; bad says why one could not
// be. A name searched for by * or # has none, and looks at every kind.
func (m *Model) parsed() (q hier.Query, bad string) {
	if m.literal {
		return hier.Query{Text: m.query, Literal: true}, ""
	}
	return hier.ParseQuery(m.query, m.exclude)
}

// setWord searches for a name as it stands, as * and # do.
func (m *Model) setWord(q string) {
	m.literal = true
	m.setQuery(q)
}

// clearHighlights is esc, like vim's :nohlsearch: matches stop being
// highlighted, but the query is kept so n and N can search again.
func (m *Model) clearHighlights() {
	for _, i := range m.matches {
		m.isMatch[i] = false
	}
	m.matches = nil
}

// repeatSearch jumps n matches on in direction dir from the cursor, wrapping
// at either end of the tree.
func (m *Model) repeatSearch(dir, n int) {
	if m.query == "" {
		m.say("No previous search", true)
		return
	}
	if m.matches == nil {
		m.setQuery(m.query) // highlights were cleared with esc
	}
	if len(m.matches) == 0 {
		switch q, bad := m.parsed(); {
		case bad != "":
			m.say(bad, true)
		case !q.WantsNodes():
			m.say("Not found: "+hier.NoNodes, true)
		default:
			m.say("Pattern not found: "+m.query, true)
		}
		return
	}
	at := m.current().Index
	wrapped := false
	for range n {
		var i int
		if dir > 0 {
			i = sort.SearchInts(m.matches, at+1)
			if i == len(m.matches) {
				i, wrapped = 0, true
			}
		} else {
			i = sort.SearchInts(m.matches, at) - 1
			if i < 0 {
				i, wrapped = len(m.matches)-1, true
			}
		}
		at = m.matches[i]
	}
	m.goTo(m.tree.All[at])
	switch {
	case wrapped && dir > 0:
		m.say("search hit BOTTOM, continuing at TOP", true)
	case wrapped:
		m.say("search hit TOP, continuing at BOTTOM", true)
	default:
		m.say(fmt.Sprintf("%s%s", map[bool]string{true: "/", false: "?"}[dir > 0], m.query), false)
	}
}

// searchWord is * and #: search for the module under the cursor (or the
// block's name), which finds the other instances of the same module.
func (m *Model) searchWord(dir int) {
	cur := m.current()
	q := cur.Module
	if q == "" {
		q = cur.Name
	}
	m.searchDir = dir
	m.setWord(q)
	m.repeatSearch(dir, 1)
}

// matchPos returns the 1-based position of the cursor's node among the
// matches, or 0 when it is not one.
func (m *Model) matchPos() int {
	cur := m.current()
	if cur == nil || !m.isMatch[cur.Index] {
		return 0
	}
	return sort.SearchInts(m.matches, cur.Index) + 1
}
