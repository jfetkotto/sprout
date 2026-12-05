package tui

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/jfetkotto/sprout/internal/hier"
	"github.com/jfetkotto/sprout/internal/schematic"
)

// The schematic window draws what a node contains: its ports at the sides,
// its instances as rectangles, its registers as flip-flops and its logic as
// clouds, wired together. It shows the node selected in the hierarchy, and
// opening an instance in it selects that instance in the hierarchy too.

// schState is the schematic window's state.
type schState struct {
	node *hier.Node
	// cloud is the logic cloud opened in it, whose gates are shown instead.
	cloud    *hier.Cell
	drawings map[*hier.Node]*schematic.Drawing
	gates    map[*hier.Cell]*schematic.Drawing
	// x and y scroll the drawing; sel is the selected object, or -1.
	x, y int
	sel  int
	// pin is the selected object's pin highlighted, numbered as Glyph.Pin
	// numbers them (inputs from 1, outputs from -1), or 0.
	pin int
	// net is the net highlighted, or -1; load is the load of it last
	// jumped to (or whose pin is highlighted), so ] and [ go on from it.
	net  int
	load int
	// trace is the walk ] and [ are taking along a net's loads across the
	// hierarchy, kept while the selection stays on its ends.
	trace *netTrace
	// matches are the objects the search query matches in the drawing
	// shown, found again when either changes; hideMatches is esc turning
	// their highlight off.
	matches     []int
	matchSet    map[int]bool
	matchD      *schematic.Drawing
	matchQ      string
	hideMatches bool
	// labels are netLabels', kept for the drawing and net they are of.
	labels   map[int]rune
	labelD   *schematic.Drawing
	labelNet int
	// drag is set while the drawing is held with the mouse to pan it.
	drag *schDrag
	// lastClick, lastObj and lastPin spot a double click.
	lastClick time.Time
	lastObj   int
	lastPin   int
}

type schDrag struct{ x, y, fromX, fromY int }

// netTrace is a net's loads across the hierarchy, and which of them ] and
// [ last went to.
type netTrace struct {
	net      string // the net it started from, by its name there
	ends     []hier.End
	complete bool
	at       int
}

// traceLimit is the most loads a trace lists, so a clock across a large
// design does not visit every module before the first step.
const traceLimit = 2000

// doubleClick is the longest gap between the clicks of a double click.
const doubleClick = 400 * time.Millisecond

// drawing returns the laid-out schematic of the node shown, laying it out
// the first time.
func (m *Model) drawing() *schematic.Drawing {
	s := &m.sch
	if s.node == nil {
		return nil
	}
	if s.cloud != nil {
		if s.gates == nil {
			s.gates = map[*hier.Cell]*schematic.Drawing{}
		}
		d := s.gates[s.cloud]
		if d == nil {
			d = schematic.Layout(s.cloud.Logic())
			s.gates[s.cloud] = d
		}
		return d
	}
	if s.drawings == nil {
		s.drawings = map[*hier.Node]*schematic.Drawing{}
	}
	d := s.drawings[s.node]
	if d == nil {
		d = schematic.Layout(s.node.Schematic())
		s.drawings[s.node] = d
	}
	return d
}

// showSchematic shows n's schematic from its top left, with nothing
// selected, unless it is already shown.
func (m *Model) showSchematic(n *hier.Node) {
	if n == nil || n == m.sch.node {
		return
	}
	m.sch.node, m.sch.cloud = n, nil
	m.resetView()
}

// resetView shows a drawing from its top left with nothing selected.
func (m *Model) resetView() {
	m.sch.x, m.sch.y, m.sch.sel, m.sch.net, m.sch.pin = 0, 0, -1, -1, 0
}

// openSelected opens the selected instance or block: its schematic is
// shown, and it becomes the hierarchy's selection.
func (m *Model) openSelected() {
	o := m.selectedObject()
	if o != nil && o.Cell != nil && o.Cell.Kind == hier.CellLogic && m.sch.cloud == nil {
		m.sch.cloud = o.Cell
		m.resetView()
		return
	}
	if o == nil || o.Cell == nil || o.Cell.Node == nil {
		if o != nil {
			m.say("Only instances, generate blocks and logic open", true)
		}
		return
	}
	n := o.Cell.Node
	if n.Unresolved {
		m.sayBlackBox(n)
		return
	}
	m.goTo(n)
	m.showSchematic(n)
}

// sayBlackBox explains why a black box does not open.
func (m *Model) sayBlackBox(n *hier.Node) {
	m.say(fmt.Sprintf("%s is a black box: module %s is not defined", n.Name, n.Module), true)
}

// showInParent shows the schematic of n's parent with n selected in it, for
// a node that has no schematic of its own (a black box).
func (m *Model) showInParent(n *hier.Node) {
	m.showSchematic(n.Parent)
	for i, o := range m.drawing().Objects {
		if o.Cell != nil && o.Cell.Node == n {
			m.selectObject(i)
			break
		}
	}
}

// schematicUp shows the parent's schematic, with the node just left
// selected in it.
func (m *Model) schematicUp() {
	if c := m.sch.cloud; c != nil {
		m.leaveCloud()
		return
	}
	from := m.sch.node
	if from == nil || from.Parent == nil {
		m.say("Already at the top", true)
		return
	}
	m.goTo(from.Parent)
	m.showInParent(from)
}

func (m *Model) selectedObject() *schematic.Object {
	d := m.drawing()
	if d == nil || m.sch.sel < 0 || m.sch.sel >= len(d.Objects) {
		return nil
	}
	return &d.Objects[m.sch.sel]
}

// selectObject selects object i and scrolls it into view.
func (m *Model) selectObject(i int) {
	d := m.drawing()
	if d == nil || len(d.Objects) == 0 {
		return
	}
	m.sch.sel, m.sch.pin = i, 0
	o := d.Objects[i]
	m.scrollTo(o.X, o.Y, o.W, o.H)
}

// highlightPin selects object i with its pin highlighted (0 for a port,
// which is a pin itself), and lights the pin's net, which ] and [ then go
// on from.
func (m *Model) highlightPin(i, pin int) {
	d := m.drawing()
	m.selectObject(i)
	m.sch.pin = pin
	m.sch.net, m.sch.load = -1, -1
	o := d.Objects[i]
	switch {
	case o.Port != nil:
		m.sch.net = d.NetNamed(o.Port.NetName())
	case pin != 0:
		if p := cellPin(o.Cell, pin); len(p.Nets) > 0 {
			m.sch.net = d.NetNamed(p.Nets[0])
		}
	}
	if m.sch.net < 0 {
		return
	}
	for k, e := range d.Nets[m.sch.net].Loads {
		if e.Obj == i && endPin(e) == pin {
			m.sch.load = k
		}
	}
}

// cellPin is a cell's pin numbered as Glyph.Pin numbers them.
func cellPin(c *hier.Cell, pin int) hier.Pin {
	if pin > 0 {
		return c.In[pin-1]
	}
	return c.Out[-pin-1]
}

// endPin is the pin, numbered as Glyph.Pin numbers them, where a net meets
// an object; 0 for a port.
func endPin(e schematic.End) int {
	o := e.Pin + 1
	if e.Out {
		return -o
	}
	return o
}

// stepPin highlights the selected object's next (dir 1) or previous pin,
// inputs then outputs, wrapping round.
func (m *Model) stepPin(dir int) {
	o := m.selectedObject()
	if o == nil {
		m.say("Select something to step through its pins first", true)
		return
	}
	if o.Port != nil {
		m.highlightPin(m.sch.sel, 0)
		return
	}
	var pins []int
	for k := range o.Cell.In {
		pins = append(pins, k+1)
	}
	for k := range o.Cell.Out {
		pins = append(pins, -(k + 1))
	}
	if len(pins) == 0 {
		m.say(o.Cell.Name+" has no pins", true)
		return
	}
	at := slices.Index(pins, m.sch.pin)
	switch {
	case at < 0 && dir < 0:
		at = len(pins) - 1
	case at < 0:
		at = 0
	default:
		at = (at + dir + len(pins)) % len(pins)
	}
	m.highlightPin(m.sch.sel, pins[at])
}

// scrollTo brings the box at (x, y), w by h, to the middle of the window
// if it is not all in view.
func (m *Model) scrollTo(x, y, w, h int) {
	vw, vh := m.schView()
	if x < m.sch.x || x+w > m.sch.x+vw {
		m.sch.x = x - max((vw-w)/2, 0)
	}
	if y < m.sch.y || y+h > m.sch.y+vh {
		m.sch.y = y - max((vh-h)/2, 0)
	}
	m.panSchematic(0, 0)
}

// showNet highlights net k with nothing selected, and brings it into view:
// where its name is written, or else what drives it.
func (m *Model) showNet(k int) {
	d := m.drawing()
	m.sch.sel, m.sch.net, m.sch.load = -1, k, -1
	n := d.Nets[k]
	switch {
	case len(n.Labels) > 0:
		p := n.Labels[0]
		m.scrollTo(p.X, p.Y, len([]rune(n.Name))+2, 1)
	case len(n.Drivers) > 0:
		o := d.Objects[n.Drivers[0].Obj]
		m.scrollTo(o.X, o.Y, o.W, o.H)
	case len(n.Loads) > 0:
		o := d.Objects[n.Loads[0].Obj]
		m.scrollTo(o.X, o.Y, o.W, o.H)
	}
}

// netLabels is where the highlighted net's name is written over its wire,
// by cell (y*W + x).
func (m *Model) netLabels() map[int]rune {
	d := m.drawing()
	s := &m.sch
	if s.net < 0 || d == nil || s.net >= len(d.Nets) {
		return nil
	}
	if s.labelD == d && s.labelNet == s.net {
		return s.labels
	}
	s.labelD, s.labelNet, s.labels = d, s.net, map[int]rune{}
	n := d.Nets[s.net]
	text := []rune(" " + n.Name + " ")
	for _, p := range n.Labels {
		for i, r := range text {
			s.labels[p.Y*d.W+p.X+i] = r
		}
	}
	return s.labels
}

// schView is the size of the drawing's window on screen.
func (m *Model) schView() (w, h int) {
	treeW, _ := m.panes()
	return treeW, m.treeHeight()
}

// panSchematic scrolls the drawing, keeping it on screen.
func (m *Model) panSchematic(dx, dy int) {
	d := m.drawing()
	if d == nil {
		return
	}
	w, h := m.schView()
	m.sch.x = min(max(m.sch.x+dx, 0), max(d.W-w, 0))
	m.sch.y = min(max(m.sch.y+dy, 0), max(d.H-h, 0))
}

// schKey handles a key in the schematic window. It reports whether it used
// the key; the ones it leaves (q, space, i, J, K, g and ctrl-w) work as in
// every window.
func (m *Model) schKey(s string, n int) bool {
	d := m.drawing()
	w, h := m.schView()
	switch s {
	case "h", "left":
		m.panSchematic(-2*n, 0)
	case "l", "right":
		m.panSchematic(2*n, 0)
	case "j", "down":
		m.panSchematic(0, n)
	case "k", "up":
		m.panSchematic(0, -n)
	case "ctrl+d":
		m.panSchematic(0, n*max(h/2, 1))
	case "ctrl+u":
		m.panSchematic(0, -n*max(h/2, 1))
	case "ctrl+f", "pgdown":
		m.panSchematic(0, n*max(h-2, 1))
	case "ctrl+b", "pgup":
		m.panSchematic(0, -n*max(h-2, 1))
	case "0", "home":
		m.sch.x = 0
	case "$", "end":
		if d != nil {
			m.sch.x = max(d.W-w, 0)
		}
	case "G":
		if d != nil {
			m.sch.y = max(d.H-h, 0)
		}
	case "tab", "shift+tab":
		if d == nil || len(d.Objects) == 0 {
			return true
		}
		step := n
		if s == "shift+tab" {
			step = -n
		}
		i := m.sch.sel
		if i < 0 && step < 0 {
			i = 0
		}
		m.selectObject(((i+step)%len(d.Objects) + len(d.Objects)) % len(d.Objects))
	case "enter":
		o := m.selectedObject()
		switch {
		case o != nil && o.Cell != nil && o.Cell.Kind == hier.CellLogic && m.sch.pin != 0 && m.sch.cloud == nil:
			m.diveCloud(m.sch.pin)
		case o != nil && (o.Port != nil || m.sch.pin != 0):
			m.follow(m.sch.sel, m.sch.pin)
		default:
			m.openSelected()
		}
	case "backspace", "u":
		m.schematicUp()
	case "esc":
		m.msg = ""
		m.sch.sel, m.sch.pin, m.sch.net = -1, 0, -1
		m.sch.hideMatches = true
	case "n":
		m.schRepeatSearch(m.searchDir, n)
	case "N":
		m.schRepeatSearch(-m.searchDir, n)
	case "*", "#":
		m.schSearchWord(map[string]int{"*": 1, "#": -1}[s])
	case "(", ")":
		m.stepPin(map[string]int{"(": -1, ")": 1}[s])
	case "[", "]":
		if m.sch.net < 0 {
			m.say("Click a wire or a pin to pick a net first", true)
		} else {
			m.stepLoad(map[string]int{"[": -1, "]": 1}[s])
		}
	case "q", " ", "space", "i", "J", "K", "g", "ctrl+w", "/", "?":
		return false
	default:
		// The hierarchy's other keys do nothing here, rather than moving a
		// tree that is out of sight.
	}
	return true
}

// schMouse handles the mouse over the drawing: a click selects what is
// under it, a double click opens it, dragging pans, and the wheel scrolls,
// sideways with shift.
func (m *Model) schMouse(msg tea.Msg) {
	d := m.drawing()
	if d == nil {
		return
	}
	switch msg := msg.(type) {
	case tea.MouseClickMsg:
		x, y := m.sch.x+msg.X, m.sch.y+msg.Y
		i := d.ObjectAt(x, y)
		m.sch.drag = &schDrag{msg.X, msg.Y, m.sch.x, m.sch.y}
		switch {
		case i >= 0 && (d.Objects[i].Port != nil || d.At(x, y).Pin != 0):
			// A pin, or a port: one click highlights it, a second follows.
			pin := d.At(x, y).Pin
			now := time.Now()
			if i == m.sch.lastObj && pin == m.sch.lastPin && now.Sub(m.sch.lastClick) < doubleClick {
				m.sch.lastObj, m.sch.drag = -1, nil
				m.follow(i, pin)
				return
			}
			m.sch.lastClick, m.sch.lastObj, m.sch.lastPin = now, i, pin
			m.highlightPin(i, pin)
			return
		case i < 0:
			m.sch.sel, m.sch.pin = -1, 0
			if nets := d.NetsAt(x, y); len(nets) > 0 {
				// A second click on a crossing picks the other net.
				pick := nets[0]
				if len(nets) > 1 && m.sch.net == nets[0] {
					pick = nets[1]
				}
				m.sch.net, m.sch.load = pick, -1
			} else {
				m.sch.net = -1
			}
			return
		}
		now := time.Now()
		double := i >= 0 && i == m.sch.lastObj && now.Sub(m.sch.lastClick) < doubleClick
		m.sch.lastClick, m.sch.lastObj, m.sch.lastPin = now, i, 0
		m.sch.sel, m.sch.pin = i, 0
		if double {
			m.sch.lastObj = -1
			m.sch.drag = nil
			m.openSelected()
		}
	case tea.MouseMotionMsg:
		if g := m.sch.drag; g != nil {
			m.sch.x, m.sch.y = g.fromX, g.fromY
			m.panSchematic(g.x-msg.X, g.y-msg.Y)
		}
	case tea.MouseReleaseMsg:
		m.sch.drag = nil
	case tea.MouseWheelMsg:
		sideways := msg.Mod.Contains(tea.ModShift)
		switch {
		case msg.Button == tea.MouseWheelLeft, sideways && msg.Button == tea.MouseWheelUp:
			m.panSchematic(-6, 0)
		case msg.Button == tea.MouseWheelRight, sideways && msg.Button == tea.MouseWheelDown:
			m.panSchematic(6, 0)
		case msg.Button == tea.MouseWheelUp:
			m.panSchematic(0, -3)
		case msg.Button == tea.MouseWheelDown:
			m.panSchematic(0, 3)
		}
	}
}

// schRow draws row i of the drawing's window, w cells wide.
func (m *Model) schRow(i, w int) string {
	d := m.drawing()
	if d == nil {
		return ""
	}
	y := m.sch.y + i
	var b strings.Builder
	var run []rune
	var runStyle lipgloss.Style
	runKey := -1
	flush := func() {
		if len(run) > 0 {
			b.WriteString(runStyle.Render(string(run)))
			run = run[:0]
		}
	}
	net := m.sch.net + 1
	labels := m.netLabels()
	var matched map[int]bool
	if !m.sch.hideMatches {
		m.schMatches()
		matched = m.sch.matchSet
	}
	for x := m.sch.x; x < m.sch.x+w; x++ {
		g := d.At(x, y)
		if r, ok := labels[y*d.W+x]; ok {
			g.R = r
		}
		selected := g.Obj > 0 && g.Obj-1 == m.sch.sel
		lit := net > 0 && g.Class == schematic.Wire && (g.Net == net || g.Net2 == net) ||
			selected && m.sch.pin != 0 && g.Pin == m.sch.pin
		found := !selected && g.Obj > 0 && matched[g.Obj-1] && (g.Class == schematic.Name || g.Class == schematic.Label)
		key := int(g.Class)
		tone := 0
		switch {
		case lit:
			key = 200
		case found:
			key += 300
		case selected:
			key += 100
		default:
			tone = m.cellTone(d, g)
			key += 1000 * tone
		}
		if key != runKey {
			flush()
			runKey, runStyle = key, m.schStyle(g.Class, selected)
			switch tone {
			case 1:
				runStyle = runStyle.Foreground(m.st.macro.GetForeground())
			case 2:
				runStyle = runStyle.Foreground(m.st.unresolved.GetForeground())
			}
			if lit {
				runStyle = m.st.match.UnsetUnderline()
			}
			if found {
				runStyle = m.st.match
			}
		}
		run = append(run, g.R)
	}
	flush()
	return b.String()
}

// cellTone says how a glyph of an instance box, its name or its module is
// coloured: 0 as usual, 1 for a library cell, 2 for a black box.
func (m *Model) cellTone(d *schematic.Drawing, g schematic.Glyph) int {
	if g.Obj <= 0 || g.Obj > len(d.Objects) {
		return 0
	}
	switch g.Class {
	case schematic.Box, schematic.Name, schematic.Label:
	default:
		return 0
	}
	c := d.Objects[g.Obj-1].Cell
	if c == nil || c.Kind != hier.CellInstance || c.Node == nil {
		return 0
	}
	switch {
	case c.Node.Unresolved:
		return 2
	case c.Node.Library:
		return 1
	}
	return 0
}

func (m *Model) schStyle(c schematic.Class, selected bool) lipgloss.Style {
	st := m.st
	var s lipgloss.Style
	switch c {
	case schematic.Wire:
		s = st.guide
	case schematic.Box:
		s = st.module
	case schematic.Flop:
		s = st.param
	case schematic.Cloud:
		s = st.block
	case schematic.Port:
		s = st.instance
	case schematic.Name:
		s = st.instance
	case schematic.Label:
		s = st.module
	case schematic.PinName:
		s = st.label
	default:
		return lipgloss.NewStyle()
	}
	if selected {
		if c == schematic.Name {
			return st.selected
		}
		return s.Foreground(st.selected.GetBackground()).Bold(true)
	}
	return s
}

// schInfoLines describes the selected object, or the node shown when
// nothing is selected.
func (m *Model) schInfoLines(w int) []string {
	if m.sch.cloud != nil {
		return m.cloudInfoLines(w)
	}
	o := m.selectedObject()
	if o == nil && m.sch.net >= 0 {
		return m.netInfoLines(w)
	}
	if o == nil {
		return m.nodeInfoLines(m.sch.node, w)
	}
	if o.Cell != nil && o.Cell.Node != nil {
		return m.nodeInfoLines(o.Cell.Node, w)
	}
	kv := m.infoKV(w)
	var out []string
	add := func(k, v string) { out = append(out, kv(k, v)...) }
	at := func(line int) {
		if f := m.sch.node.SourceFile(); f != "" && line > 0 {
			add("at", fmt.Sprintf("%s:%d", hier.RelPath(f), line))
		}
	}
	nets := func(pins []hier.Pin) string {
		var s []string
		for _, p := range pins {
			s = append(s, p.Nets...)
		}
		return strings.Join(s, ", ")
	}
	if p := o.Port; p != nil {
		out = append(out, m.st.title.Render(p.Name), "")
		add("port", map[hier.PinDir]string{hier.In: "input", hier.Out: "output", hier.InOut: "inout"}[p.Dir])
		if p.Bits > 0 {
			add("width", hier.Plural(p.Bits, "bit"))
		}
		at(p.Line)
		return out
	}
	c := o.Cell
	out = append(out, m.st.title.Render(c.Name), "")
	switch c.Kind {
	case hier.CellFlop:
		add("kind", "register")
		if c.Label != "" {
			add("type", c.Label)
		}
		if c.Bits > 0 {
			add("flops", fmt.Sprint(c.Bits))
		}
		for _, p := range c.In {
			switch {
			case p.Clock:
				add("clock", strings.Join(p.Nets, ", "))
			case p.Name == "R":
				add("reset", strings.Join(p.Nets, ", "))
			case p.Name == "D":
				add("D", strings.Join(p.Nets, ", "))
			}
		}
	case hier.CellLogic:
		add("kind", "logic")
		if s := nets(c.In); s != "" {
			add("reads", s)
		}
		if s := nets(c.Out); s != "" {
			add("drives", s)
		}
	}
	at(c.Line)
	if c.Kind == hier.CellLogic {
		out = append(out, m.sourceSection(c, w)...)
	}
	return out
}

// schStatus is the status line's left and right parts for the schematic.
func (m *Model) schStatus() (left, right string) {
	if m.sch.node != nil {
		left = m.sch.node.Path
	}
	if c := m.sch.cloud; c != nil {
		left += fmt.Sprintf(" › %s (line %d)", c.Name, c.Line)
	}
	d := m.drawing()
	if d == nil {
		return left, ""
	}
	if what := m.schShown(); what != "" {
		left += " › " + what
	}
	pos := "-"
	if m.sch.sel >= 0 {
		pos = fmt.Sprint(m.sch.sel + 1)
	}
	return left, fmt.Sprintf("%s/%d", pos, len(d.Objects))
}

// schShown names what is selected, or with nothing selected the highlighted
// net, for the status line, so it can be read without the info pane: a
// highlighted pin with its net, an instance with its module, a gate or
// constant by its symbol, a port or net marked as one.
func (m *Model) schShown() string {
	d := m.drawing()
	o := m.selectedObject()
	switch {
	case o != nil && o.Port == nil && m.sch.pin != 0:
		p := cellPin(o.Cell, m.sch.pin)
		if m.sch.net >= 0 && m.sch.net < len(d.Nets) {
			return fmt.Sprintf("%s (net %s)", hier.PinName(o.Cell, p), d.Nets[m.sch.net].Name)
		}
		return hier.PinName(o.Cell, p)
	case o != nil && o.Port != nil:
		return "port " + o.Port.Name
	case o != nil && o.Cell.Kind == hier.CellInstance:
		return fmt.Sprintf("%s (%s)", o.Cell.Name, o.Cell.Label)
	case o != nil && (o.Cell.Kind == hier.CellGate || o.Cell.Kind == hier.CellConst):
		return o.Cell.Label
	case o != nil:
		return o.Cell.Name
	case m.sch.net >= 0 && m.sch.net < len(d.Nets):
		return "net " + d.Nets[m.sch.net].Name
	}
	return ""
}

// follow follows the signal of a pin of object i (pin as Glyph.Pin counts
// it), or of a port. Within a drawing it jumps to the other end of the
// wire: an input to its driver, an output to its loads, one after another.
// An instance's pin goes down into the instance, to the port it connects
// to, and a port goes up to the parent, on to the driver of an input or the
// loads of an output there.
func (m *Model) follow(i, pin int) {
	d := m.drawing()
	o := d.Objects[i]
	switch {
	case o.Port != nil:
		m.followPort(o.Port)
	case o.Cell.Node != nil:
		m.followDown(o.Cell, pin)
	case pin > 0:
		if ni := m.pinNet(o.Cell.In[pin-1]); ni >= 0 {
			m.jumpToDriver(ni)
		}
	case pin < 0:
		if ni := m.pinNet(o.Cell.Out[-pin-1]); ni >= 0 {
			m.jumpToLoad(ni, 1)
		}
	}
}

// pinNet is the net a pin is wired to in the drawing shown, or -1, saying
// so, for a pin left open.
func (m *Model) pinNet(p hier.Pin) int {
	if len(p.Nets) == 0 {
		m.say(p.Name+" is not connected", true)
		return -1
	}
	return m.drawing().NetNamed(p.Nets[0])
}

// jumpToDriver highlights net ni and selects what drives it.
func (m *Model) jumpToDriver(ni int) {
	d := m.drawing()
	m.sch.net, m.sch.load = ni, -1
	n := d.Nets[ni]
	if len(n.Drivers) == 0 {
		m.say(n.Name+" has no driver here", true)
		return
	}
	e := n.Drivers[0]
	m.selectObject(e.Obj)
	m.sch.pin = endPin(e)
	if d.Objects[e.Obj].Port != nil {
		m.sch.pin = 0
	}
	m.say(fmt.Sprintf("%s is driven by %s", n.Name, m.endName(e)), false)
}

// jumpToLoad highlights net ni and selects its next load (dir 1) or its
// previous one (-1), wrapping round, with the pin the net meets.
func (m *Model) jumpToLoad(ni, dir int) {
	d := m.drawing()
	n := d.Nets[ni]
	if len(n.Loads) == 0 {
		m.sch.net, m.sch.load = ni, -1
		m.say(n.Name+" goes nowhere here", true)
		return
	}
	next := 0
	switch {
	case m.sch.net != ni || m.sch.load < 0:
		if dir < 0 {
			next = len(n.Loads) - 1
		}
	default:
		next = (m.sch.load + dir + len(n.Loads)) % len(n.Loads)
	}
	m.sch.net, m.sch.load = ni, next
	e := n.Loads[next]
	m.selectObject(e.Obj)
	m.sch.pin = endPin(e)
	if d.Objects[e.Obj].Port != nil {
		m.sch.pin = 0
	}
	m.say(fmt.Sprintf("%s goes to %s (%d of %d)", n.Name, m.endName(e), next+1, len(n.Loads)), false)
}

// endName names where a net meets an object: "u_alu.y", "count.D", or
// "port pc".
func (m *Model) endName(e schematic.End) string {
	o := m.drawing().Objects[e.Obj]
	if o.Port != nil {
		return "port " + o.Port.Name
	}
	pins := o.Cell.In
	if e.Out {
		pins = o.Cell.Out
	}
	if e.Pin < len(pins) {
		return hier.PinName(o.Cell, pins[e.Pin])
	}
	return o.Cell.Name
}

// followDown goes into an instance or block through one of its pins.
func (m *Model) followDown(c *hier.Cell, pin int) {
	var p hier.Pin
	switch {
	case pin > 0:
		p = c.In[pin-1]
	case pin < 0:
		p = c.Out[-pin-1]
	default:
		return
	}
	if c.Node != nil && c.Node.Unresolved {
		m.sayBlackBox(c.Node)
		return
	}
	m.goTo(c.Node)
	m.showSchematic(c.Node)
	d := m.drawing()
	if c.Kind == hier.CellInstance {
		for i, o := range d.Objects {
			if o.Port != nil && o.Port.Name == p.Name {
				m.selectObject(i)
				m.sch.net = d.NetNamed(p.Name)
				m.say(fmt.Sprintf("Into %s through %s", c.Name, p.Name), false)
				return
			}
		}
		return
	}
	// A block's pins are the parent's signals, which it uses by name.
	if len(p.Nets) == 0 {
		return
	}
	if ni := d.NetNamed(p.Nets[0]); ni >= 0 {
		if pin > 0 {
			m.jumpToLoad(ni, 1)
		} else {
			m.jumpToDriver(ni)
		}
	}
}

// leaveCloud goes back from a cloud's gates to the node's schematic, with
// the cloud selected, and returns it.
func (m *Model) leaveCloud() *hier.Cell {
	c := m.sch.cloud
	m.sch.cloud = nil
	m.resetView()
	for i, o := range m.drawing().Objects {
		if o.Cell == c {
			m.selectObject(i)
		}
	}
	return c
}

// followPort goes up from a port of the node shown to the parent, on to the
// driver of an input or the first load of an output there. From a cloud's
// gates, up is the node's schematic, through the cloud's matching pin.
func (m *Model) followPort(p *hier.SchPort) {
	if m.sch.cloud != nil {
		c := m.leaveCloud()
		if p.Dir == hier.Out {
			for _, cp := range c.Out {
				if cp.Name == p.Name {
					if ni := m.pinNet(cp); ni >= 0 {
						m.jumpToLoad(ni, 1)
					}
					return
				}
			}
			return
		}
		// An input may be a field, apb.psel, of the signal the cloud reads.
		root := p.Name
		if i := strings.IndexAny(root, ".["); i > 0 {
			root = root[:i]
		}
		for _, cp := range c.In {
			if cp.Name == root {
				if ni := m.pinNet(cp); ni >= 0 {
					m.jumpToDriver(ni)
				}
				return
			}
		}
		return
	}
	from := m.sch.node
	if from.Parent == nil {
		m.say(p.Name+" is a port of the top", true)
		return
	}
	m.goTo(from.Parent)
	m.showSchematic(from.Parent)
	d := m.drawing()
	for _, o := range d.Objects {
		if o.Cell == nil || o.Cell.Node != from {
			continue
		}
		pins := o.Cell.In
		if p.Dir == hier.Out {
			pins = o.Cell.Out
		}
		for _, cp := range pins {
			if cp.Name != p.Name {
				continue
			}
			ni := m.pinNet(cp)
			switch {
			case ni < 0:
			case p.Dir == hier.Out:
				m.jumpToLoad(ni, 1)
			default:
				m.jumpToDriver(ni)
			}
			return
		}
	}
}

// netInfoLines describes the net highlighted: what drives it and where it
// goes.
func (m *Model) netInfoLines(w int) []string {
	n := m.drawing().Nets[m.sch.net]
	kv := m.infoKV(w)
	out := []string{m.st.title.Render(n.Name), ""}
	out = append(out, kv("kind", "net")...)
	list := func(label string, ends []schematic.End) {
		for i, e := range ends {
			k := ""
			if i == 0 {
				k = label
			}
			out = append(out, kv(k, m.endName(e))...)
		}
	}
	list("driver", n.Drivers)
	list("loads", n.Loads)
	return out
}

// cloudInfoLines is the info pane over a cloud's gates: what is selected,
// then the cloud's source.
func (m *Model) cloudInfoLines(w int) []string {
	c := m.sch.cloud
	kv := m.infoKV(w)
	var out []string
	switch o := m.selectedObject(); {
	case o != nil && o.Cell != nil:
		out = append(out, m.st.title.Render(o.Cell.Name), "")
		kind := "operator"
		if o.Cell.Kind == hier.CellConst {
			kind = "constant"
		}
		out = append(out, kv("kind", kind)...)
	case o != nil && o.Port != nil:
		dir := "input"
		if o.Port.Dir == hier.Out {
			dir = "output"
		}
		out = append(out, m.st.title.Render(o.Port.Name), "")
		out = append(out, kv("kind", dir)...)
	case m.sch.net >= 0:
		out = m.netInfoLines(w)
	default:
		out = append(out, m.st.title.Render(c.Name), "")
		if f := m.sch.node.SourceFile(); f != "" {
			out = append(out, kv("at", fmt.Sprintf("%s:%d", hier.RelPath(f), c.Line))...)
		}
	}
	return append(out, m.sourceSection(c, w)...)
}

// sourceSection is a logic cell's source as the info pane's last section:
// a rule across the pane to set it apart from the description above, a
// heading naming the lines, then the code.
func (m *Model) sourceSection(c *hier.Cell, w int) []string {
	file := m.sch.node.SourceFile()
	from, to := m.sourceRange(c, file)
	heading := m.st.title.Render("Source")
	switch {
	case from > 0 && from == to:
		heading += m.st.label.Render(fmt.Sprintf("  line %d", from))
	case from > 0:
		heading += m.st.label.Render(fmt.Sprintf("  lines %d-%d", from, to))
	}
	out := []string{"", m.st.label.Render(strings.Repeat("─", max(w, 1))), heading, ""}
	return append(out, m.sourceLines(file, from, to)...)
}

func (m *Model) sourceRange(c *hier.Cell, file string) (from, to int) {
	return c.SourceRange(m.fileLines(file))
}

// sourceLines is lines from to to of a file, numbered and coloured.
func (m *Model) sourceLines(file string, from, to int) []string {
	lines := m.fileLines(file)
	if from < 1 {
		return []string{m.st.label.Render("(source not found)")}
	}
	numW := len(fmt.Sprint(to))
	var out []string
	for i := from; i <= to; i++ {
		num := m.st.label.Render(fmt.Sprintf("%*d ", numW, i))
		out = append(out, num+m.highlight(strings.ReplaceAll(lines[i-1], "\t", "  ")))
	}
	return out
}

// fileLines reads a source file, once.
func (m *Model) fileLines(path string) []string {
	if m.srcFiles == nil {
		m.srcFiles = map[string][]string{}
	}
	if l, ok := m.srcFiles[path]; ok {
		return l
	}
	data, err := os.ReadFile(path)
	var lines []string
	if err == nil {
		lines = strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	}
	m.srcFiles[path] = lines
	return lines
}

var svKeywords = map[string]bool{
	"always": true, "always_comb": true, "always_ff": true, "always_latch": true, "assign": true,
	"begin": true, "end": true, "if": true, "else": true, "case": true, "casez": true, "casex": true,
	"endcase": true, "default": true, "for": true, "while": true, "posedge": true, "negedge": true,
	"or": true, "unique": true, "priority": true, "inside": true, "logic": true, "int": true,
	"foreach": true, "repeat": true, "return": true,
}

// highlight colours a line of SystemVerilog: keywords, numbers and
// comments.
func (m *Model) highlight(line string) string {
	var b strings.Builder
	rs := []rune(line)
	for i := 0; i < len(rs); {
		r := rs[i]
		switch {
		case r == '/' && i+1 < len(rs) && rs[i+1] == '/':
			b.WriteString(m.st.label.Render(string(rs[i:])))
			return b.String()
		case isWordStart(r):
			j := i
			for j < len(rs) && (isWordStart(rs[j]) || rs[j] >= '0' && rs[j] <= '9' || rs[j] == '$') {
				j++
			}
			w := string(rs[i:j])
			if svKeywords[w] {
				b.WriteString(m.st.module.Bold(true).Render(w))
			} else {
				b.WriteString(w)
			}
			i = j
		case r >= '0' && r <= '9' || r == '\'':
			j := i
			for j < len(rs) && (rs[j] == '\'' || rs[j] == '_' || rs[j] >= '0' && rs[j] <= '9' ||
				rs[j] >= 'a' && rs[j] <= 'f' || rs[j] >= 'A' && rs[j] <= 'F' || strings.ContainsRune("hHbBdDoOsSxXzZ", rs[j])) {
				j++
			}
			b.WriteString(m.st.param.Render(string(rs[i:j])))
			i = j
		default:
			b.WriteRune(r)
			i++
		}
	}
	return b.String()
}

func isWordStart(r rune) bool {
	return r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// schMatches returns what the search query matches in the drawing shown:
// instances and blocks by name, module or path (a query with a dot), other
// objects by name, then nets by name. An object is its index, and net k is
// len(Objects)+k, so the matches are in drawing order, objects first.
// Nets the gates of logic made up, whose names start with "·", are left
// out.
func (m *Model) schMatches() []int {
	d := m.drawing()
	s := &m.sch
	if d == s.matchD && m.query == s.matchQ {
		return s.matches
	}
	s.matchD, s.matchQ, s.matches, s.matchSet = d, m.query, nil, map[int]bool{}
	if d == nil || m.query == "" {
		return nil
	}
	match := hier.TextMatcher(m.query)
	byPath := strings.Contains(m.query, ".")
	for i, o := range d.Objects {
		var ok bool
		switch {
		case o.Port != nil:
			ok = !byPath && match(o.Port.Name)
		case o.Cell.Node != nil && byPath:
			ok = match(o.Cell.Node.Path)
		case o.Cell.Kind == hier.CellInstance:
			ok = match(o.Cell.Name) || match(o.Cell.Label)
		default:
			ok = !byPath && match(o.Cell.Name)
		}
		if ok {
			s.matches = append(s.matches, i)
			s.matchSet[i] = true
		}
	}
	for k, n := range d.Nets {
		if !strings.HasPrefix(n.Name, "·") && match(n.Name) {
			s.matches = append(s.matches, len(d.Objects)+k)
		}
	}
	return s.matches
}

// schAt is where the search goes on from: the selected object, the
// highlighted net, or -1, numbered as schMatches numbers them.
func (m *Model) schAt() int {
	switch {
	case m.sch.sel >= 0:
		return m.sch.sel
	case m.sch.net >= 0:
		return len(m.drawing().Objects) + m.sch.net
	}
	return -1
}

// schRepeatSearch selects the match n on in direction dir from the
// selection, wrapping as vim does.
func (m *Model) schRepeatSearch(dir, n int) {
	if m.query == "" {
		m.say("No previous search", true)
		return
	}
	m.sch.hideMatches = false
	ms := m.schMatches()
	if len(ms) == 0 {
		m.say("Pattern not found in this schematic: "+m.query, true)
		return
	}
	d := m.drawing()
	at, wrapped := m.schAt(), false
	for range n {
		var i int
		if dir > 0 {
			i = sort.SearchInts(ms, at+1)
			if i == len(ms) {
				i, wrapped = 0, true
			}
		} else {
			if at < 0 {
				at = len(d.Objects) + len(d.Nets)
			}
			i = sort.SearchInts(ms, at) - 1
			if i < 0 {
				i, wrapped = len(ms)-1, true
			}
		}
		at = ms[i]
	}
	if at < len(d.Objects) {
		m.selectObject(at)
	} else {
		m.showNet(at - len(d.Objects))
	}
	k := sort.SearchInts(ms, at) + 1
	prefix := map[bool]string{true: "/", false: "?"}[dir > 0]
	switch {
	case wrapped && dir > 0:
		m.say(fmt.Sprintf("search hit BOTTOM, continuing at TOP (%d of %d)", k, len(ms)), true)
	case wrapped:
		m.say(fmt.Sprintf("search hit TOP, continuing at BOTTOM (%d of %d)", k, len(ms)), true)
	default:
		m.say(fmt.Sprintf("%s%s (%d of %d)", prefix, m.query, k, len(ms)), false)
	}
}

// schSearchWord is * and #: search for the module of the selected instance,
// the name of anything else, or with nothing selected, the highlighted net.
func (m *Model) schSearchWord(dir int) {
	o := m.selectedObject()
	q := ""
	switch {
	case o == nil && m.sch.net >= 0:
		q = m.drawing().Nets[m.sch.net].Name
	case o == nil:
		m.say("Select something to search for first", true)
		return
	case o.Port != nil:
		q = o.Port.Name
	case o.Cell.Kind == hier.CellInstance:
		q = o.Cell.Label
	default:
		q = o.Cell.Name
	}
	m.searchDir = dir
	m.setQuery(q)
	m.schRepeatSearch(dir, 1)
}

// Across the hierarchy.

// traceDriver is gd: it goes to what drives the highlighted net, across
// module edges where that is unambiguous (hier.Node.Driver). In a cloud's
// gates, and where the net has no single driver, it stays in the drawing.
func (m *Model) traceDriver() {
	d := m.drawing()
	if m.sch.cloud != nil {
		m.jumpToDriver(m.sch.net)
		return
	}
	from := m.sch.node
	name := d.Nets[m.sch.net].Name
	e, ok := from.Driver(name)
	if !ok {
		m.jumpToDriver(m.sch.net)
		return
	}
	m.goToEnd(e)
	m.say(fmt.Sprintf("%s is driven by %s", name, m.endWhere(e, from)), false)
}

// stepLoad is ] and [: it goes to the highlighted net's next (dir 1) or
// previous load, across module edges (hier.Node.Loads), wrapping round.
// Stepping on from an end of the walk keeps to it; otherwise it starts
// again from the net highlighted, from the pin highlighted if that is one
// of its loads. In a cloud's gates it stays in the drawing.
func (m *Model) stepLoad(dir int) {
	if m.sch.cloud != nil {
		m.jumpToLoad(m.sch.net, dir)
		return
	}
	t := m.sch.trace
	if t == nil || t.at < 0 || t.at >= len(t.ends) || !m.atEnd(t.ends[t.at]) {
		d := m.drawing()
		name := d.Nets[m.sch.net].Name
		ends, complete := m.sch.node.Loads(name, traceLimit)
		t = &netTrace{net: name, ends: ends, complete: complete, at: -1}
		for k, e := range ends {
			if m.atEnd(e) {
				t.at = k
			}
		}
		m.sch.trace = t
	}
	if len(t.ends) == 0 {
		m.say(t.net+" goes nowhere", true)
		return
	}
	from := m.sch.node
	switch {
	case t.at < 0 && dir < 0:
		t.at = len(t.ends) - 1
	case t.at < 0:
		t.at = 0
	default:
		t.at = (t.at + dir + len(t.ends)) % len(t.ends)
	}
	e := t.ends[t.at]
	m.goToEnd(e)
	m.sch.trace = t // goToEnd may have shown another node
	total := fmt.Sprint(len(t.ends))
	if !t.complete {
		total += "+"
	}
	m.say(fmt.Sprintf("%s goes to %s (%d of %s)", t.net, m.endWhere(e, from), t.at+1, total), false)
}

// endWhere names end e for a message about a walk from node from: with
// the node's path when it is elsewhere.
func (m *Model) endWhere(e hier.End, from *hier.Node) string {
	if e.Node == from {
		return e.Name()
	}
	return e.Name() + " in " + e.Node.Path
}

// goToEnd shows e's node, selects its object with the pin highlighted, and
// lights its net.
func (m *Model) goToEnd(e hier.End) {
	if e.Node != m.sch.node {
		m.goTo(e.Node)
		m.showSchematic(e.Node)
	}
	d := m.drawing()
	for i, o := range d.Objects {
		if e.Port != nil && o.Port == e.Port || e.Cell != nil && o.Cell == e.Cell {
			m.selectObject(i)
			break
		}
	}
	m.sch.pin = 0
	if e.Cell != nil {
		m.sch.pin = e.Pin + 1
		if e.Out {
			m.sch.pin = -m.sch.pin
		}
	}
	m.sch.net, m.sch.load = d.NetNamed(e.Net), -1
}

// atEnd reports whether the selection is on e: its object, with its pin
// highlighted.
func (m *Model) atEnd(e hier.End) bool {
	o := m.selectedObject()
	if o == nil || e.Node != m.sch.node || m.sch.cloud != nil {
		return false
	}
	if e.Port != nil {
		return o.Port == e.Port
	}
	pin := e.Pin + 1
	if e.Out {
		pin = -pin
	}
	return o.Cell == e.Cell && m.sch.pin == pin
}

// diveCloud is enter on a pin of the selected logic cloud: it opens the
// cloud's gates with the port for that pin highlighted and its net lit, so
// a walk with ] can go on inside. An input's port may be a field or an
// element of the pin's signal (apb.psel for apb).
func (m *Model) diveCloud(pin int) {
	c := m.selectedObject().Cell
	name := cellPin(c, pin).Name
	m.sch.cloud = c
	m.resetView()
	for i, o := range m.drawing().Objects {
		if p := o.Port; p != nil && (p.Name == name || strings.HasPrefix(p.Name, name+".") || strings.HasPrefix(p.Name, name+"[")) {
			m.highlightPin(i, 0)
			m.say(fmt.Sprintf("Into %s through %s", c.Name, p.Name), false)
			return
		}
	}
}
