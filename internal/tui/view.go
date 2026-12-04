package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jfetkotto/sprout/internal/hier"
)

var spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// View draws the screen.
func (m *Model) View() tea.View {
	var v tea.View
	switch {
	case m.loading:
		v = tea.NewView(m.loadingView())
	case m.help && m.width > 0:
		v = tea.NewView(m.overlayHelp(m.browserView()))
	default:
		v = tea.NewView(m.browserView())
	}
	v.AltScreen = true
	if !m.loading {
		// Cell motion reports drags (for the divider) and the wheel without
		// flooding the program with every movement of an idle mouse.
		v.MouseMode = tea.MouseModeCellMotion
	}
	v.WindowTitle = "sprout"
	if m.tree != nil && len(m.tree.Roots) > 0 {
		v.WindowTitle = "sprout: " + m.tree.Roots[0].Name
	}
	return v
}

func (m *Model) loadingView() string {
	what := "the design"
	if len(m.opts.Tops) > 0 {
		what = strings.Join(m.opts.Tops, ", ")
	}
	from := ""
	if len(m.opts.Filelists) > 0 {
		from = " from " + strings.Join(m.opts.Filelists, ", ")
	}
	line := m.st.title.Render(spinner[m.spin%len(spinner)]) + " Elaborating " + what + from + m.st.label.Render("  (q to quit)")
	if l := m.loaded; l != nil {
		// Done, and waiting for a key to go on to the browser.
		var tops []string
		for _, r := range l.tree.Roots {
			tops = append(tops, r.Name)
		}
		line = m.st.title.Render("✓") + fmt.Sprintf(" Elaborated %s: %s from %s",
			strings.Join(tops, ", "), plural(len(l.tree.All), "instance"), plural(len(l.res.Files), "file")) +
			m.st.label.Render("  (any key to start, q to quit)")
	}
	if m.width == 0 || m.height == 0 {
		// No window size yet: there is nothing to centre in.
		return "\n  " + line + "\n"
	}
	content := ansi.Truncate(line, m.width, "…")
	// The scene goes above the text when there is room for both.
	if m.whimsical && m.height >= treeRows+3 && m.width >= treeW+2 {
		content = m.renderScene(m.spin, sceneWidth(m.width)) + "\n\n" + content
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

// infoMinWidth is the narrowest terminal that gets a info pane, and
// minPane the narrowest either pane can be resized to.
const (
	infoMinWidth = 80
	minPane      = 20
)

// panes returns the widths of the tree and the info pane; the divider
// between them takes one more column. The info pane is 0 wide when hidden
// and on a narrow terminal.
func (m *Model) panes() (treeW, infoW int) {
	if m.hideInfo || m.width < infoMinWidth {
		return m.width, 0
	}
	d := m.infoW
	if d == 0 {
		d = min(max(m.width*2/5, 32), 64)
	}
	d = min(max(d, minPane), m.width-1-minPane)
	return m.width - d - 1, d
}

// setInfoWidth resizes the info pane, within the limits panes applies.
func (m *Model) setInfoWidth(d int) {
	if m.width >= infoMinWidth {
		d = min(max(d, minPane), m.width-1-minPane)
	}
	m.infoW = max(d, minPane)
}

func (m *Model) browserView() string {
	if m.width == 0 {
		return ""
	}
	h := m.treeHeight()
	treeW, infoW := m.panes()
	var info []string
	if infoW > 0 {
		info = m.infoWindow(m.infoLines(infoW-1), h)
	}
	sepStyle := m.st.border
	if m.dragging {
		sepStyle = sepStyle.Foreground(m.st.selected.GetBackground())
	}
	sep := sepStyle.Render("│")

	var b strings.Builder
	for i := range h {
		row := m.offset + i
		line := ""
		switch {
		case m.win == schematicWin:
			line = m.schRow(i, treeW)
		case row < len(m.rows):
			line = m.renderRow(m.rows[row], row == m.cursor, treeW)
		}
		b.WriteString(fit(line, treeW))
		if infoW > 0 {
			d := ""
			if i < len(info) {
				d = info[i]
			}
			b.WriteString(sep)
			b.WriteByte(' ')
			b.WriteString(fit(d, infoW-1))
		}
		b.WriteByte('\n')
	}
	b.WriteString(m.statusLine())
	b.WriteByte('\n')
	b.WriteString(m.windowBar())
	return b.String()
}

// fit truncates or pads a styled string to exactly w cells.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = ansi.Truncate(s, w, "…")
	if pad := w - ansi.StringWidth(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}

// guides draws the tree lines in front of a node: a continuation bar for
// each ancestor that has siblings after it, then the node's own connector.
func guides(n *hier.Node) string {
	if n.Depth == 0 {
		return ""
	}
	parts := make([]string, n.Depth)
	a := n
	for d := n.Depth - 1; d >= 0; d-- {
		last := a.IsLast()
		switch {
		case d == n.Depth-1 && last:
			parts[d] = "└─"
		case d == n.Depth-1:
			parts[d] = "├─"
		case last:
			parts[d] = "  "
		default:
			parts[d] = "│ "
		}
		a = a.Parent
	}
	return strings.Join(parts, "")
}

func (m *Model) marker(n *hier.Node) string {
	switch {
	case len(n.Children) == 0:
		if n.Depth == 0 {
			return "  "
		}
		return "─ "
	case m.expanded[n.Index]:
		return "▾ "
	default:
		return "▸ "
	}
}

func (m *Model) renderRow(n *hier.Node, selected bool, w int) string {
	g, mk := guides(n), m.marker(n)
	mod := ""
	if n.Module != "" {
		mod = " (" + n.Module + ")"
	}
	if selected {
		return m.st.selected.Render(fit(g+mk+n.Name+mod, w))
	}
	name := m.st.instance
	if n.Kind == hier.Block {
		name = m.st.block
	}
	if m.isMatch[n.Index] {
		name = m.st.match
	}
	return m.st.guide.Render(g) + m.st.label.Render(mk) + name.Render(n.Name) + m.st.module.Render(mod)
}

// infoKey is what the info pane describes: a node, or an object of a
// schematic.
type infoKey struct {
	win  windowID
	node *hier.Node
	obj  int
}

// syncInfo starts the info pane at the top when the selection has moved
// since it was scrolled.
func (m *Model) syncInfo() {
	k := infoKey{win: m.win, node: m.current()}
	if m.win == schematicWin {
		k.node, k.obj = m.sch.node, m.sch.sel
	}
	if k != m.infoFor {
		m.infoFor, m.infoOffset = k, 0
	}
}

// scrollInfo scrolls the info pane by delta rows, within its content.
func (m *Model) scrollInfo(delta int) {
	_, infoW := m.panes()
	if infoW == 0 {
		return
	}
	m.syncInfo()
	maxOff := max(len(m.infoLines(infoW-1))-m.treeHeight(), 0)
	m.infoOffset = min(max(m.infoOffset+delta, 0), maxOff)
}

// infoWindow returns the h rows of the info pane's lines that are scrolled
// into view. When some are out of view, the first and last rows say how many
// lines are hidden above and below instead.
func (m *Model) infoWindow(lines []string, h int) []string {
	m.syncInfo()
	if len(lines) <= h {
		m.infoOffset = 0
		return lines
	}
	m.infoOffset = min(max(m.infoOffset, 0), len(lines)-h)
	off := m.infoOffset
	win := slices.Clone(lines[off : off+h])
	if h < 3 {
		return win // no room to spare for the markers
	}
	if off > 0 {
		win[0] = m.st.label.Render(fmt.Sprintf("↑ %d more (K)", off+1))
	}
	if below := len(lines) - off - h; below > 0 {
		win[h-1] = m.st.label.Render(fmt.Sprintf("↓ %d more (J)", below+1))
	}
	return win
}

// infoLines is the right-hand pane: what the window has selected.
func (m *Model) infoLines(w int) []string {
	if m.win == schematicWin {
		return m.schInfoLines(w)
	}
	return m.nodeInfoLines(m.current(), w)
}

// infoKV returns a function that lays out one labelled value of the info
// pane, w cells wide, wrapping a long value under its label.
func (m *Model) infoKV(w int) func(k, v string) []string {
	const labelW = 10
	return func(k, v string) []string {
		var out []string
		vw := max(w-labelW, 8)
		for i, chunk := range wrap(v, vw) {
			label := ""
			if i == 0 {
				label = k
			}
			out = append(out, m.st.label.Render(fmt.Sprintf("%-*s", labelW, label))+chunk)
		}
		return out
	}
}

// nodeInfoLines describes a node: where it is, its parameters and its
// registers.
func (m *Model) nodeInfoLines(n *hier.Node, w int) []string {
	if n == nil {
		return nil
	}
	var out []string
	lines := m.infoKV(w)
	kv := func(k, v string) { out = append(out, lines(k, v)...) }
	nameStyle := m.st.title
	if n.Kind == hier.Block {
		nameStyle = nameStyle.Foreground(m.st.block.GetForeground())
	}
	out = append(out, nameStyle.Render(n.Name), "")
	kv("path", n.Path)
	if n.Kind == hier.Block {
		kv("kind", "generate block")
	} else {
		kv(n.DefKind, m.st.module.Render(n.Module))
	}
	if n.File != "" {
		kv("instance", fmt.Sprintf("%s:%d", relPath(n.File), n.Line))
	}
	if n.DefFile != "" {
		kv("defined", fmt.Sprintf("%s:%d", relPath(n.DefFile), n.DefLine))
	}
	kv("children", fmt.Sprint(len(n.Children)))
	if n.Descendants != len(n.Children) {
		kv("below", fmt.Sprint(n.Descendants))
	}

	var params, locals []hier.Param
	for _, p := range n.Params {
		if p.Local {
			locals = append(locals, p)
		} else {
			params = append(params, p)
		}
	}
	section := func(title string, ps []hier.Param) {
		if len(ps) == 0 {
			return
		}
		nameW := 0
		for _, p := range ps {
			nameW = max(nameW, len(p.Name))
		}
		out = append(out, "", m.st.label.Render(title))
		for _, p := range ps {
			mark := " "
			if p.Overridden {
				mark = m.st.match.UnsetUnderline().Render("*")
			}
			out = append(out, fmt.Sprintf(" %s%-*s %s", mark, nameW, p.Name, m.st.param.Render("= "+p.Value)))
		}
	}
	section("parameters", params)
	section("localparams", locals)
	for _, p := range params {
		if p.Overridden {
			out = append(out, m.st.label.Render(" * set by the instantiation"))
			break
		}
	}
	return append(out, m.registerLines(n)...)
}

// wrap breaks s into lines of at most w cells, preferring to break after a
// dot or a slash so hierarchical names and file paths split between levels.
func wrap(s string, w int) []string {
	if ansi.StringWidth(s) <= w || strings.Contains(s, "\x1b") {
		return []string{s}
	}
	var out []string
	for len(s) > w {
		cut := strings.LastIndexAny(s[:w], "./") + 1
		if cut <= 0 {
			cut = w
		}
		out = append(out, s[:cut])
		s = s[cut:]
	}
	return append(out, s)
}

// relPath shows a path relative to the working directory when it is under
// it, which is shorter and is what a user would type.
func relPath(p string) string {
	wd, err := os.Getwd()
	if err != nil {
		return p
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	if r, err := filepath.Rel(wd, abs); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	return p
}

// helpHint is shown at the right of the status line, for anyone who does
// not know the keys.
const helpHint = "Press <space> for help"

func (m *Model) statusLine() string {
	st := m.st.status
	if m.searching {
		prefix := "/"
		if m.searchDir < 0 {
			prefix = "?"
		}
		return st.Render(fit(prefix+m.input+"█", m.width))
	}

	var left string
	switch {
	case m.msg != "" && m.msgError:
		left = m.st.statusErr.Render(" " + m.msg)
	case m.msg != "":
		left = st.Render(" " + m.msg)
	case m.win == schematicWin:
		l, _ := m.schStatus()
		left = st.Render(" " + l)
	case m.current() != nil:
		left = st.Render(" " + m.current().Path)
	}

	var right []string
	if pend := m.showCmd(); pend != "" {
		right = append(right, st.Render(pend))
	}
	if m.query != "" && len(m.matches) > 0 && m.win == hierarchyWin {
		pos := "-"
		if p := m.matchPos(); p > 0 {
			pos = fmt.Sprint(p)
		}
		right = append(right, st.Render(fmt.Sprintf("[%s/%d]", pos, len(m.matches))))
	}
	if m.errCount > 0 {
		right = append(right, m.st.statusErr.Render(fmt.Sprintf("E%d", m.errCount)))
	}
	if m.warnings > 0 {
		right = append(right, m.st.statusWarn.Render(fmt.Sprintf("W%d", m.warnings)))
	}
	if m.win == schematicWin {
		if _, r := m.schStatus(); r != "" {
			right = append(right, st.Render(r))
		}
	} else {
		right = append(right, st.Render(fmt.Sprintf("%d/%d", m.cursor+1, len(m.rows))))
	}
	r := strings.Join(right, st.Render("  ")) + st.Render(" ")
	// The hint comes last, and only when it fits beside the whole of the
	// left side: the path or message matters more.
	if hint := m.st.status.Faint(true).Render(helpHint); ansi.StringWidth(left)+ansi.StringWidth(hint)+ansi.StringWidth(r)+2 <= m.width {
		r = strings.TrimSuffix(r, st.Render(" ")) + st.Render("  ") + hint + st.Render(" ")
	}

	space := m.width - ansi.StringWidth(r)
	left = fit(left, max(space, 0))
	if pad := space - ansi.StringWidth(left); pad > 0 {
		left += st.Render(strings.Repeat(" ", pad))
	}
	return lipgloss.NewStyle().MaxWidth(m.width).Render(left + r)
}

// showCmd is the partial command typed so far, as vim's 'showcmd' shows it.
func (m *Model) showCmd() string {
	s := ""
	if m.count > 0 {
		s = fmt.Sprint(m.count)
	}
	if m.pending != "" {
		if m.pendingCount > 1 {
			s += fmt.Sprint(m.pendingCount)
		}
		if m.pending == "ctrl+w" {
			s += "^W"
		} else {
			s += m.pending
		}
	}
	return s
}

// registerLines lists the registers of a node: the variables its own code
// assigns in clocked processes, with this instance's widths. The clock is
// given once in the heading when every register shares it, else on each row.
func (m *Model) registerLines(n *hier.Node) []string {
	regs := n.Registers()
	if len(regs) == 0 {
		return nil
	}
	nameW, typeW, bitsW := 0, 0, 0
	clock, oneClock := clockLabel(regs[0]), true
	anyPort := false
	for _, r := range regs {
		anyPort = anyPort || r.Port
		nameW = max(nameW, len(r.Name))
		typeW = max(typeW, len(r.Type))
		bitsW = max(bitsW, len(fmt.Sprint(r.Bits)))
		oneClock = oneClock && clockLabel(r) == clock
	}
	out := []string{"", m.st.label.Render(registerHeading(regs, n.RegisterBits()))}
	for _, r := range regs {
		bits := "?"
		if r.Bits > 0 {
			bits = fmt.Sprint(r.Bits)
		}
		line := fmt.Sprintf("  %-*s %s %*s", nameW, r.Name, m.st.param.Render(fmt.Sprintf("%-*s", typeW, r.Type)), bitsW, bits)
		// port and the clock are columns of their own, so the clocks line
		// up whether or not a row is a port.
		notes := ""
		if anyPort {
			notes += map[bool]string{true: "  port", false: "      "}[r.Port]
		}
		if ck := clockLabel(r); !oneClock && ck != "" {
			notes += "  " + ck
		}
		if notes = strings.TrimRight(notes, " "); notes != "" {
			line += m.st.label.Render(notes)
		}
		out = append(out, line)
	}
	return out
}

// registerHeading sums up a node's registers in words, such as
// "3 registers, 24 flip-flops, all clocked by ↑clk". A clock and its edge
// count as one clocking, so registers on both edges of clk are "multi
// clock", and each row then gives its own.
func registerHeading(regs []hier.Register, flops int) string {
	head := plural(len(regs), "register") + ", " + plural(flops, "flip-flop")
	var clocks []string
	named := true
	for _, r := range regs {
		if ck := clockLabel(r); ck == "" {
			named = false
		} else if !slices.Contains(clocks, ck) {
			clocks = append(clocks, ck)
		}
	}
	switch {
	case len(clocks) == 1 && named && len(regs) == 1:
		head += ", clocked by " + clocks[0]
	case len(clocks) == 1 && named:
		head += ", all clocked by " + clocks[0]
	case len(clocks) > 1:
		head += ", multi clock"
	}
	return head
}

// edgeArrows show which edge of its clock a register is clocked on.
var edgeArrows = map[string]string{"posedge": "↑", "negedge": "↓", "edge": "↕"}

// clockLabel is a register's clock with an arrow for its edge, such as
// "↑clk"; empty when the clock is not a plain signal name.
func clockLabel(r hier.Register) string {
	if r.Clock == "" {
		return ""
	}
	return edgeArrows[r.Edge] + r.Clock
}

// plural is "1 register" or "3 registers".
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
