// Package tui is sprout's terminal hierarchy browser, built on bubbletea.
package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jfetkotto/sprout/internal/config"
	"github.com/jfetkotto/sprout/internal/design"
	"github.com/jfetkotto/sprout/internal/hier"
)

// Run loads the design and browses it until the user quits. It returns the
// load error, if loading failed.
func Run(opts design.Options, cfg config.Config) error {
	final, err := tea.NewProgram(New(opts, cfg)).Run()
	if err != nil {
		return err
	}
	if m, ok := final.(*Model); ok && m.err != nil {
		return m.err
	}
	return nil
}

// Model is the browser's state.
type Model struct {
	opts design.Options
	st   styles

	// Loading. whimsical (whimsical_loading in the config) draws the scene
	// and, once the design has loaded, keeps it in loaded with the loading
	// screen still up until a key is pressed; keyed records a key pressed
	// before it had loaded, which shows it as soon as it has.
	loading   bool
	spin      int
	err       error
	whimsical bool
	keyed     bool
	loaded    *loadedMsg

	// The design.
	tree               *hier.Tree
	files              int
	errCount, warnings int
	loadTime           time.Duration

	// The visible tree: expanded is indexed by Node.Index; rows are the
	// visible nodes in display order and rowOf maps a node's Index to its
	// row, or -1 when it is hidden inside a collapsed parent.
	expanded []bool
	rows     []*hier.Node
	rowOf    []int
	cursor   int
	offset   int

	width, height int

	// win is the window on screen; see windows.
	win windowID
	// sch is the schematic window's state.
	sch schState
	// srcFiles caches source files read for the info pane, by path.
	srcFiles map[string][]string

	// infoW is the info pane's width as the user set it; 0 sizes it from
	// the terminal. dragging is true while the divider is held with the mouse.
	infoW    int
	dragging bool
	// hideInfo is set when the user has hidden the info pane with i.
	hideInfo bool
	// infoOffset scrolls the info pane; infoFor is the node it was scrolled
	// on, so moving to another node starts that node's info at the top.
	infoOffset int
	infoFor    infoKey

	// Key state: a count typed before a command ("5j"), and the first key
	// of a two-key command ("g", "z") with the count that preceded it.
	count        int
	pending      string
	pendingCount int

	// Search.
	searching bool
	input     string
	searchDir int // +1 for "/", -1 for "?"
	query     string
	literal   bool  // the query is a name (* and #), not a pattern
	matches   []int // node indexes, in preorder
	isMatch   []bool

	msg      string
	msgError bool

	// radix is the base the info pane writes parameter values in.
	radix hier.Radix

	// picker is the open list of space s or space S, or nil; index holds the
	// design's items once space S has asked for them.
	picker *picker
	index  *hier.Index

	// exclude is what the settings leave out of searches.
	exclude hier.Kinds

	// menu is the name of the open menu, or empty.
	menu string

	// help is set while the key binding popup is open; helpOffset scrolls
	// it when it is taller than the screen.
	help       bool
	helpOffset int
}

// New returns a browser that will load the design described by opts.
func New(opts design.Options, cfg config.Config) *Model {
	return &Model{
		opts:      opts,
		st:        newStyles(cfg.Theme, cfg.Loading.Colours),
		loading:   true,
		searchDir: 1,
		sch:       schState{sel: -1, lastObj: -1},
		infoW:     cfg.Layout.InfoWidth,
		whimsical: cfg.Loading.WhimsicalLoading,
		hideInfo:  !cfg.Layout.ShowInfo,
		exclude:   cfg.Search.Excluded(),
	}
}

type loadedMsg struct {
	res  *design.Result
	tree *hier.Tree
	err  error
	took time.Duration
}

type tickMsg struct{}

func tick() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

// Init starts loading the design, off the UI goroutine, and the spinner.
func (m *Model) Init() tea.Cmd {
	opts := m.opts
	load := func() tea.Msg {
		start := time.Now()
		res, err := design.Load(context.Background(), opts)
		if err != nil {
			return loadedMsg{err: err}
		}
		tree := hier.Build(res.Design, res.LibFiles...)
		tree.Unsized = res.Unsized
		return loadedMsg{res: res, tree: tree, took: time.Since(start)}
	}
	return tea.Batch(load, tick())
}

// Update handles one message.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.ensureVisible()
	case tickMsg:
		if m.loading {
			m.spin++
			return m, tick()
		}
	case loadedMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, tea.Quit
		}
		if m.whimsical && !m.keyed {
			m.loaded = &msg // the loading screen stays until a key
			return m, nil
		}
		m.finishLoading(msg)
	case indexTick:
		return m, m.indexMore(msg)
	case tea.MouseClickMsg, tea.MouseMotionMsg, tea.MouseReleaseMsg, tea.MouseWheelMsg:
		if !m.loading {
			m.mouse(msg)
			m.syncInfo()
		}
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" && !m.searching {
			return m, tea.Quit
		}
		if m.loading {
			return m, m.loadingKey(msg)
		}
		cmd := m.key(msg)
		m.syncInfo()
		return m, cmd
	}
	return m, nil
}

// loadingKey handles a key on the loading screen: esc and q quit, and any
// other key goes on to the browser, at once if the design has loaded and as
// soon as it has otherwise.
func (m *Model) loadingKey(k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "esc", "q":
		return tea.Quit
	}
	m.keyed = true
	if m.loaded != nil {
		m.finishLoading(*m.loaded)
	}
	return nil
}

// finishLoading shows a loaded design.
func (m *Model) finishLoading(msg loadedMsg) {
	m.loaded = nil
	m.setTree(msg.tree)
	m.files = len(msg.res.Files)
	m.errCount, m.warnings = msg.res.Counts()
	m.loadTime = msg.took
}

// setTree shows a loaded tree with its tops expanded.
func (m *Model) setTree(t *hier.Tree) {
	m.loading = false
	m.tree = t
	m.expanded = make([]bool, len(t.All))
	m.isMatch = make([]bool, len(t.All))
	m.rowOf = make([]int, len(t.All))
	for i := range m.rowOf {
		m.rowOf[i] = -1
	}
	for _, r := range t.Roots {
		m.expanded[r.Index] = true
	}
	m.rebuild()
}

// current is the node under the cursor.
func (m *Model) current() *hier.Node {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return nil
	}
	return m.rows[m.cursor]
}

// rebuild recomputes the visible rows after an expansion changes, keeping
// the cursor on the same node, or on its nearest visible ancestor when the
// node was folded away.
func (m *Model) rebuild() {
	keep := m.current()
	for _, n := range m.rows {
		m.rowOf[n.Index] = -1
	}
	m.rows = m.rows[:0]
	var add func(n *hier.Node)
	add = func(n *hier.Node) {
		m.rowOf[n.Index] = len(m.rows)
		m.rows = append(m.rows, n)
		if m.expanded[n.Index] {
			for _, c := range n.Children {
				add(c)
			}
		}
	}
	for _, r := range m.tree.Roots {
		add(r)
	}
	for keep != nil && m.rowOf[keep.Index] < 0 {
		keep = keep.Parent
	}
	if keep != nil {
		m.cursor = m.rowOf[keep.Index]
	}
	m.clampCursor()
	m.ensureVisible()
}

// treeHeight is the rows a window's body has: all but the status line and
// the window bar.
func (m *Model) treeHeight() int {
	return max(m.height-2, 1)
}

// scrollOff is the number of rows kept visible above and below the cursor.
func (m *Model) scrollOff() int {
	return min(3, (m.treeHeight()-1)/2)
}

func (m *Model) clampCursor() {
	m.cursor = min(max(m.cursor, 0), max(len(m.rows)-1, 0))
}

// ensureVisible scrolls so the cursor is on screen, with a few rows of
// context above and below it, as vim's 'scrolloff' keeps.
func (m *Model) ensureVisible() {
	h := m.treeHeight()
	so := m.scrollOff()
	if m.cursor < m.offset+so {
		m.offset = m.cursor - so
	}
	if m.cursor > m.offset+h-1-so {
		m.offset = m.cursor - h + 1 + so
	}
	m.offset = min(max(m.offset, 0), max(len(m.rows)-h, 0))
}

func (m *Model) moveTo(row int) {
	m.cursor = row
	m.clampCursor()
	m.ensureVisible()
}

// goTo shows n, expanding its ancestors, and puts the cursor on it. A node
// off screen is brought to the middle, as vim does after a search.
func (m *Model) goTo(n *hier.Node) {
	changed := false
	for p := n.Parent; p != nil; p = p.Parent {
		if !m.expanded[p.Index] {
			m.expanded[p.Index] = true
			changed = true
		}
	}
	if changed {
		m.rebuild()
	}
	row := m.rowOf[n.Index]
	if h := m.treeHeight(); row < m.offset || row >= m.offset+h {
		m.offset = row - h/2
	}
	m.moveTo(row)
}

func (m *Model) setExpanded(n *hier.Node, open bool) {
	if len(n.Children) == 0 || m.expanded[n.Index] == open {
		return
	}
	m.expanded[n.Index] = open
	m.rebuild()
}

func (m *Model) setAll(open bool) {
	for _, n := range m.tree.All {
		m.expanded[n.Index] = open && len(n.Children) > 0
	}
	m.rebuild()
}

func (m *Model) say(s string, isErr bool) {
	m.msg, m.msgError = s, isErr
}

// trimRune drops the last character of s.
func trimRune(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return string(r[:len(r)-1])
}
