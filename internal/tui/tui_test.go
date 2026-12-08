package tui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jfetkotto/sprout/internal/config"
	"github.com/jfetkotto/sprout/internal/design"
	"github.com/jfetkotto/sprout/internal/hier"
)

// newModel returns a browser showing the design test data (top with g[0..2]
// each holding u_leaf, then u_fast), in a 100x20 terminal.
func newModel(t *testing.T) *Model {
	t.Helper()
	return newModelWith(t, config.Default())
}

// newModelWith is newModel with the given settings.
func newModelWith(t *testing.T, cfg config.Config) *Model {
	t.Helper()
	res, err := design.Load(context.Background(), design.Options{
		Filelists: []string{filepath.Join("..", "design", "testdata", "lists", "top.f")},
		Tops:      []string{"top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	m := New(design.Options{}, cfg)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	m.Update(loadedMsg{res: res, tree: hier.Build(res.Design)})
	return m
}

// whimsical is the default configuration with whimsical_loading on: the
// scene on the loading screen, and a key to go on to the browser.
func whimsical() config.Config {
	cfg := config.Default()
	cfg.Loading.WhimsicalLoading = true
	return cfg
}

func press(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "delete":
		return tea.KeyPressMsg{Code: tea.KeyDelete}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "home":
		return tea.KeyPressMsg{Code: tea.KeyHome}
	case "end":
		return tea.KeyPressMsg{Code: tea.KeyEnd}
	case "alt+left":
		return tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModAlt}
	}
	if c, ok := strings.CutPrefix(s, "ctrl+"); ok {
		return tea.KeyPressMsg{Code: rune(c[0]), Mod: tea.ModCtrl}
	}
	return tea.KeyPressMsg{Code: []rune(s)[0], Text: s}
}

// keys types a sequence of keys; each key is one rune, or a name in angle
// brackets such as <enter> or <ctrl+d>. As in vim, <lt> is a literal "<".
func keys(m *Model, seq string) tea.Cmd {
	var cmd tea.Cmd
	for seq != "" {
		k := string([]rune(seq)[0])
		if seq[0] == '<' {
			end := strings.IndexByte(seq, '>')
			k = seq[1:end]
			seq = seq[end+1:]
			if k == "lt" {
				k = "<"
			}
		} else {
			seq = seq[len(k):]
		}
		_, cmd = m.Update(press(k))
	}
	return cmd
}

func at(t *testing.T, m *Model, path string) {
	t.Helper()
	if got := m.current().Path; got != path {
		t.Fatalf("cursor on %s, want %s", got, path)
	}
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestInitialView(t *testing.T) {
	m := newModel(t)
	if len(m.rows) != 5 {
		t.Fatalf("rows = %d, want top and its 4 children", len(m.rows))
	}
	at(t, m, "top")
}

func TestHJKL(t *testing.T) {
	m := newModel(t)
	keys(m, "j")
	at(t, m, "top.g[0]")
	keys(m, "l") // open
	if len(m.rows) != 6 {
		t.Fatalf("rows = %d after opening g[0]", len(m.rows))
	}
	at(t, m, "top.g[0]")
	keys(m, "l") // step in
	at(t, m, "top.g[0].u_leaf")
	keys(m, "l") // a leaf: nothing
	at(t, m, "top.g[0].u_leaf")
	keys(m, "h") // a leaf: to the parent
	at(t, m, "top.g[0]")
	keys(m, "h") // close
	if len(m.rows) != 5 {
		t.Fatalf("rows = %d after closing g[0]", len(m.rows))
	}
	keys(m, "hh") // to top, then close top
	at(t, m, "top")
	if len(m.rows) != 1 {
		t.Fatalf("rows = %d after closing top", len(m.rows))
	}
	keys(m, "k") // at the top already
	at(t, m, "top")
}

func TestCountsAndJumps(t *testing.T) {
	m := newModel(t)
	keys(m, "3j")
	at(t, m, "top.g[2]")
	keys(m, "G")
	at(t, m, "top.u_fast")
	keys(m, "gg")
	at(t, m, "top")
	keys(m, "2G")
	at(t, m, "top.g[0]")
	keys(m, "3gg")
	at(t, m, "top.g[1]")
	keys(m, "99j")
	at(t, m, "top.u_fast")
	keys(m, "10k")
	at(t, m, "top")
}

func TestFolds(t *testing.T) {
	m := newModel(t)
	keys(m, "zR")
	if len(m.rows) != 8 {
		t.Fatalf("zR: rows = %d, want 8", len(m.rows))
	}
	keys(m, "jj") // g[0].u_leaf
	at(t, m, "top.g[0].u_leaf")
	keys(m, "zc") // on a leaf: close the parent and land on it
	at(t, m, "top.g[0]")
	keys(m, "za")
	if len(m.rows) != 8 {
		t.Fatalf("za: rows = %d, want 8", len(m.rows))
	}
	keys(m, "jzM") // the cursor folds back to top
	at(t, m, "top")
	if len(m.rows) != 1 {
		t.Fatalf("zM: rows = %d, want 1", len(m.rows))
	}
	keys(m, "zO")
	if len(m.rows) != 8 {
		t.Fatalf("zO: rows = %d, want 8", len(m.rows))
	}
}

func TestSearch(t *testing.T) {
	m := newModel(t)
	keys(m, "/u_leaf<enter>")
	// The match was inside a closed block: it is opened.
	at(t, m, "top.g[0].u_leaf")
	if len(m.matches) != 3 || m.matchPos() != 1 {
		t.Fatalf("matches = %v, pos %d", m.matches, m.matchPos())
	}
	keys(m, "n")
	at(t, m, "top.g[1].u_leaf")
	keys(m, "N")
	at(t, m, "top.g[0].u_leaf")
	keys(m, "N") // wraps
	at(t, m, "top.g[2].u_leaf")
	if !strings.Contains(m.msg, "TOP") {
		t.Errorf("msg = %q, want a wrap notice", m.msg)
	}
	keys(m, "2n") // g[0], then g[1]
	at(t, m, "top.g[1].u_leaf")

	keys(m, "gg?fast<enter>")
	at(t, m, "top.u_fast")
	keys(m, "n") // ? searches backwards, and n follows it: only one match
	at(t, m, "top.u_fast")

	keys(m, "/nothing<enter>")
	if !m.msgError || !strings.Contains(m.msg, "not found") {
		t.Errorf("msg = %q", m.msg)
	}
	at(t, m, "top.u_fast")
}

func TestSearchPrompt(t *testing.T) {
	m := newModel(t)
	keys(m, "/abc<backspace>")
	if !m.searching || m.input.String() != "ab" {
		t.Fatalf("searching %v, input %q", m.searching, &m.input)
	}
	keys(m, "<esc>")
	if m.searching || m.query != "" {
		t.Fatalf("esc should cancel: searching %v, query %q", m.searching, m.query)
	}
	keys(m, "/q<backspace><backspace>")
	if m.searching {
		t.Fatal("backspace on an empty prompt should cancel")
	}
	// q in the prompt is text, not quit.
	if cmd := keys(m, "/q"); isQuit(cmd) || m.input.String() != "q" {
		t.Fatalf("q in the prompt quit, or input = %q", &m.input)
	}
	keys(m, "<esc>")
	// A bare / repeats the last search.
	keys(m, "/u_leaf<enter>gg/<enter>")
	at(t, m, "top.g[0].u_leaf")
}

func TestStarSearchesModule(t *testing.T) {
	m := newModel(t)
	keys(m, "G*") // on u_fast, a leaf: finds every leaf instance and wraps
	if len(m.matches) != 4 {
		t.Fatalf("matches = %d, want 4 leaf instances", len(m.matches))
	}
	at(t, m, "top.g[0].u_leaf")
}

func TestScrolling(t *testing.T) {
	m := newModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 6}) // 4 tree rows
	keys(m, "zR")
	keys(m, "<ctrl+d>")
	if m.cursor != 2 {
		t.Errorf("ctrl+d: cursor %d, want 2", m.cursor)
	}
	keys(m, "G")
	if m.offset != len(m.rows)-4 {
		t.Errorf("G: offset %d, want %d", m.offset, len(m.rows)-4)
	}
	off := m.offset
	keys(m, "H")
	if m.offset != off || m.cursor != off+m.scrollOff() {
		t.Errorf("H: cursor %d, offset %d (was %d)", m.cursor, m.offset, off)
	}
	keys(m, "L")
	if m.offset != off || m.cursor != len(m.rows)-1 {
		t.Errorf("L at the end: cursor %d, offset %d", m.cursor, m.offset)
	}
	keys(m, "<ctrl+u><ctrl+u><ctrl+u><ctrl+u>")
	if m.cursor != 0 || m.offset != 0 {
		t.Errorf("ctrl+u: cursor %d, offset %d", m.cursor, m.offset)
	}
}

func TestView(t *testing.T) {
	m := newModel(t)
	keys(m, "/u_leaf<enter>")
	out := m.View().Content
	lines := strings.Split(out, "\n")
	if len(lines) != 20 {
		t.Errorf("view has %d lines, want 20", len(lines))
	}
	for _, want := range []string{"top", "u_leaf (leaf)", "parameters", "= 32'h4", "localparams", "[1/3]"} {
		if !strings.Contains(out, want) {
			t.Errorf("view lacks %q:\n%s", want, out)
		}
	}
	// Narrow terminals drop the info pane.
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	if out := m.View().Content; strings.Contains(out, "parameters") {
		t.Errorf("narrow view has a info pane:\n%s", out)
	}
}

func TestGuides(t *testing.T) {
	m := newModel(t)
	keys(m, "zR")
	want := map[string]string{
		"top":             "",
		"top.g[0]":        "├─",
		"top.g[0].u_leaf": "│ └─",
		"top.u_fast":      "└─",
	}
	for _, n := range m.rows {
		if w, ok := want[n.Path]; ok && guides(n) != w {
			t.Errorf("guides(%s) = %q, want %q", n.Path, guides(n), w)
		}
	}
}

func TestQuit(t *testing.T) {
	m := newModel(t)
	if !isQuit(keys(m, "q")) {
		t.Error("q should quit")
	}
	if !isQuit(keys(m, "<ctrl+c>")) {
		t.Error("ctrl+c should quit")
	}
}

func TestLoading(t *testing.T) {
	m := New(design.Options{Tops: []string{"soc_top"}}, config.Default())
	if out := m.View().Content; !strings.Contains(out, "Elaborating soc_top") {
		t.Errorf("loading view = %q", out)
	}
	if _, cmd := m.Update(press("j")); isQuit(cmd) || !m.loading {
		t.Error("j should neither quit nor end the loading")
	}
	if _, cmd := m.Update(press("q")); !isQuit(cmd) {
		t.Error("q should quit while loading")
	}
	if _, cmd := m.Update(press("esc")); !isQuit(cmd) {
		t.Error("esc should quit while loading")
	}
	if _, cmd := m.Update(press("ctrl+c")); !isQuit(cmd) {
		t.Error("ctrl+c should quit while loading")
	}
	_, cmd := m.Update(loadedMsg{err: errors.New("boom")})
	if !isQuit(cmd) || m.err == nil {
		t.Error("a load error should be kept and quit")
	}
}

func TestEscClearsHighlights(t *testing.T) {
	m := newModel(t)
	keys(m, "/u_leaf<enter>")
	if len(m.matches) != 3 {
		t.Fatalf("matches = %d, want 3", len(m.matches))
	}
	keys(m, "<esc>")
	for i, hit := range m.isMatch {
		if hit {
			t.Fatalf("%s still highlighted after esc", m.tree.All[i].Path)
		}
	}
	if out := m.View().Content; strings.Contains(out, "[1/3]") {
		t.Errorf("match counter still shown after esc:\n%s", out)
	}
	at(t, m, "top.g[0].u_leaf")
	// n searches again with the remembered query, highlighting it again.
	keys(m, "n")
	at(t, m, "top.g[1].u_leaf")
	if len(m.matches) != 3 || !m.isMatch[m.current().Index] {
		t.Errorf("n after esc: matches = %d", len(m.matches))
	}
}

func TestWhimsicalWaitsForKey(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Filelists: []string{filepath.Join("..", "design", "testdata", "lists", "top.f")},
	})
	if err != nil {
		t.Fatal(err)
	}
	loaded := loadedMsg{res: res, tree: hier.Build(res.Design)}

	// By default the design shows as soon as it has loaded.
	m := New(design.Options{}, config.Default())
	m.Update(loaded)
	if m.loading {
		t.Fatal("design not shown at once by default")
	}

	// With whimsical_loading the loading screen stays, however long, until
	// a key.
	m = New(design.Options{}, whimsical())
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	m.Update(loaded)
	for range 200 {
		m.Update(tickMsg{})
	}
	if !m.loading {
		t.Fatal("design shown without a key")
	}
	out := ansi.Strip(m.View().Content)
	for _, want := range []string{"Elaborated top: 8 instances from 2 files", "any key to start, q to quit"} {
		if !strings.Contains(out, want) {
			t.Errorf("waiting view lacks %q:\n%s", want, out)
		}
	}
	if _, cmd := m.Update(press("j")); isQuit(cmd) || m.loading || len(m.rows) == 0 {
		t.Error("a key should go on to the browser")
	}
	if m.cursor != 0 {
		t.Errorf("the key that starts the browser should not act in it: cursor %d", m.cursor)
	}

	// A key before the design has loaded shows it as soon as it has.
	m = New(design.Options{}, whimsical())
	m.Update(press("j"))
	if !m.loading {
		t.Fatal("a key before loading should not end the loading")
	}
	m.Update(loaded)
	if m.loading {
		t.Error("after an early key, the design should show as soon as it loads")
	}

	// q and esc quit while waiting.
	for _, k := range []string{"esc", "q"} {
		m = New(design.Options{}, whimsical())
		m.Update(loaded)
		if _, cmd := m.Update(press(k)); !isQuit(cmd) {
			t.Errorf("%s should quit while waiting for a key", k)
		}
	}

	// A load error is not held back.
	m = New(design.Options{}, whimsical())
	if _, cmd := m.Update(loadedMsg{err: errors.New("boom")}); !isQuit(cmd) {
		t.Error("a load error should quit at once")
	}
}

func TestLoadingViewCentred(t *testing.T) {
	for _, c := range []struct {
		w, h      int
		whimsical bool
		tree      bool
	}{
		{80, 24, false, false}, // by default: the text alone
		{80, 24, true, true},   // room for the tree
		{80, 10, true, false},  // too short: the text alone
		{30, 24, true, false},  // too narrow
	} {
		cfg := config.Default()
		cfg.Loading.WhimsicalLoading = c.whimsical
		m := New(design.Options{Tops: []string{"soc_top"}}, cfg)
		m.Update(tea.WindowSizeMsg{Width: c.w, Height: c.h})
		m.spin = 99 // fully grown, so the tree's rows are not blank
		lines := strings.Split(ansi.Strip(m.View().Content), "\n")
		if len(lines) != c.h {
			t.Fatalf("%dx%d: view has %d lines", c.w, c.h, len(lines))
		}
		first, last, textRow := -1, -1, -1
		for i, l := range lines {
			if strings.TrimSpace(l) != "" {
				if first < 0 {
					first = i
				}
				last = i
			}
			if strings.Contains(l, "Elaborating") {
				textRow = i
			}
		}
		if textRow != last {
			t.Errorf("%dx%d: the text is not the bottom of the block", c.w, c.h)
		}
		// Centred vertically: as many blank rows above as below, give or
		// take one.
		if above, below := first, c.h-1-last; above-below > 1 || below-above > 1 {
			t.Errorf("%dx%d: %d blank rows above, %d below", c.w, c.h, above, below)
		}
		if hasTree := strings.ContainsAny(strings.Join(lines, ""), "▀▄█"); hasTree != c.tree {
			t.Errorf("%dx%d: tree shown %v, want %v", c.w, c.h, hasTree, c.tree)
		}
		text := lines[textRow]
		if c.w >= 40 {
			left := len(text) - len(strings.TrimLeft(text, " "))
			right := len(text) - len(strings.TrimRight(text, " "))
			if left-right > 1 || right-left > 1 {
				t.Errorf("%dx%d: text not centred: %d left, %d right", c.w, c.h, left, right)
			}
		}
	}
}

func TestResizeKeys(t *testing.T) {
	m := newModel(t) // 100 wide: the info pane starts at 40
	_, d := m.panes()
	if d != 40 {
		t.Fatalf("default info width %d, want 40", d)
	}
	keys(m, "<ctrl+w>>")
	if _, got := m.panes(); got != 39 {
		t.Errorf("ctrl-w >: info %d, want 39", got)
	}
	keys(m, "10<ctrl+w><lt>")
	if _, got := m.panes(); got != 49 {
		t.Errorf("10 ctrl-w <: info %d, want 49", got)
	}
	keys(m, "99<ctrl+w><lt>")
	if tr, got := m.panes(); tr != minPane || got != 100-1-minPane {
		t.Errorf("ctrl-w < past the limit: tree %d, info %d", tr, got)
	}
	keys(m, "<ctrl+w>=")
	if _, got := m.panes(); got != 40 {
		t.Errorf("ctrl-w =: info %d, want the default 40", got)
	}
	// The chord does not move the cursor or leave a pending key.
	at(t, m, "top")
	if m.pending != "" {
		t.Errorf("pending %q after the chord", m.pending)
	}
}

func TestDragDivider(t *testing.T) {
	m := newModel(t)
	treeW, _ := m.panes() // 59
	m.Update(tea.MouseClickMsg{X: treeW, Y: 3, Button: tea.MouseLeft})
	if !m.dragging {
		t.Fatal("a click on the divider should start a drag")
	}
	m.Update(tea.MouseMotionMsg{X: 40, Y: 3, Button: tea.MouseLeft})
	if tr, d := m.panes(); tr != 40 || d != 59 {
		t.Errorf("after drag to 40: tree %d, info %d", tr, d)
	}
	m.Update(tea.MouseMotionMsg{X: 2, Y: 3, Button: tea.MouseLeft})
	if tr, _ := m.panes(); tr != minPane {
		t.Errorf("dragged past the left limit: tree %d, want %d", tr, minPane)
	}
	m.Update(tea.MouseReleaseMsg{X: 2, Y: 3, Button: tea.MouseLeft})
	if m.dragging {
		t.Error("release should end the drag")
	}
	// Motion without a drag changes nothing.
	m.Update(tea.MouseMotionMsg{X: 70, Y: 3})
	if tr, _ := m.panes(); tr != minPane {
		t.Errorf("motion without a drag resized: tree %d", tr)
	}
	if lines := strings.Split(m.View().Content, "\n"); ansi.StringWidth(lines[0]) != 100 {
		t.Errorf("row is %d wide after resizing, want 100", ansi.StringWidth(lines[0]))
	}
}

func TestClickAndWheel(t *testing.T) {
	m := newModel(t)
	click := func(x, y int) { m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}) }

	click(5, 2) // g[1]: selected and opened
	at(t, m, "top.g[1]")
	if !m.expanded[m.current().Index] || len(m.rows) != 6 {
		t.Fatalf("click should open g[1]: rows %d", len(m.rows))
	}
	click(5, 3) // g[1].u_leaf, a leaf: selected, nothing opens
	at(t, m, "top.g[1].u_leaf")
	if len(m.rows) != 6 {
		t.Errorf("clicking a leaf changed the rows: %d", len(m.rows))
	}
	click(5, 2) // g[1] again: closed
	at(t, m, "top.g[1]")
	if m.expanded[m.current().Index] || len(m.rows) != 5 {
		t.Errorf("second click should close g[1]: rows %d", len(m.rows))
	}
	click(5, 15) // below the last row
	at(t, m, "top.g[1]")
	click(80, 0) // in the info pane
	at(t, m, "top.g[1]")
	m.Update(tea.MouseClickMsg{X: 5, Y: 0, Button: tea.MouseRight}) // only the left button
	at(t, m, "top.g[1]")

	m.Update(tea.WindowSizeMsg{Width: 100, Height: 5})
	keys(m, "zRgg")
	m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if m.offset != 3 {
		t.Errorf("wheel down: offset %d, want 3", m.offset)
	}
	m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if m.offset != 0 {
		t.Errorf("wheel up: offset %d, want 0", m.offset)
	}
}

func TestMouseModeOnlyWhenLoaded(t *testing.T) {
	loading := New(design.Options{}, config.Default())
	if loading.View().MouseMode != tea.MouseModeNone {
		t.Error("the mouse should not be captured while loading")
	}
	if newModel(t).View().MouseMode != tea.MouseModeCellMotion {
		t.Error("the browser should capture the mouse")
	}
}

func TestToggleInfoPane(t *testing.T) {
	m := newModel(t)
	keys(m, "<ctrl+w>>") // info 39
	keys(m, "i")
	if tr, d := m.panes(); tr != 100 || d != 0 {
		t.Fatalf("hidden: tree %d, info %d", tr, d)
	}
	if out := m.View().Content; strings.Contains(out, "│ ") || strings.Contains(out, "children") {
		t.Errorf("hidden pane still drawn:\n%s", out)
	}
	keys(m, "<ctrl+w><lt>") // nothing to resize
	keys(m, "i")
	if _, d := m.panes(); d != 39 {
		t.Errorf("shown again: info %d, want the width it had (39)", d)
	}
	if !strings.Contains(m.View().Content, "children") {
		t.Error("shown pane not drawn")
	}
	// On a narrow terminal the pane cannot show; say so.
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	keys(m, "ii")
	if !m.msgError || !strings.Contains(m.msg, "80 columns") {
		t.Errorf("msg = %q", m.msg)
	}
}

func TestStartHidden(t *testing.T) {
	cfg := config.Default()
	cfg.Layout.ShowInfo = false
	m := newModelWith(t, cfg)
	if _, d := m.panes(); d != 0 {
		t.Fatalf("show_info false: info %d, want hidden", d)
	}
	keys(m, "i")
	if _, d := m.panes(); d != 40 {
		t.Errorf("i: info %d, want 40", d)
	}
}

func TestConfiguredInfoWidth(t *testing.T) {
	cfg := config.Default()
	cfg.Layout.InfoWidth = 30
	m := New(design.Options{}, cfg)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	if tr, d := m.panes(); tr != 69 || d != 30 {
		t.Errorf("tree %d, info %d, want 69 and 30", tr, d)
	}
}

// screen returns the view as plain text lines.
func screen(m *Model) []string {
	return strings.Split(ansi.Strip(m.View().Content), "\n")
}

func TestRadixMenu(t *testing.T) {
	m := newModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 34})
	keys(m, "jlj") // an instance with parameters
	pane := func() string { return ansi.Strip(strings.Join(m.nodeInfoLines(m.current(), 40), "\n")) }
	if !strings.Contains(pane(), "= 32'h4") {
		t.Fatalf("%s: hex by default:\n%s", m.current().Path, pane())
	}
	keys(m, " r")
	if m.menu != radixMenu {
		t.Fatalf("space r: menu %q", m.menu)
	}
	all := strings.Join(screen(m), "\n")
	for _, want := range []string{"h  hex ✓", "d  decimal", "b  binary", "o  octal"} {
		if !strings.Contains(all, want) {
			t.Errorf("radix menu lacks %q:\n%s", want, all)
		}
	}
	for key, want := range map[string]string{"d": "= 4", "b": "= 32'b100", "o": "= 32'o4", "h": "= 32'h4"} {
		keys(m, " r"+"<esc>")
		keys(m, " r"+key)
		if m.menu != "" || !strings.Contains(strings.Join(screen(m), "\n"), want) {
			t.Errorf("space r %s: menu %q, pane:\n%s", key, m.menu, pane())
		}
	}
	keys(m, " rd rq") // an unlisted key leaves the radix alone
	if m.radix != hier.Decimal {
		t.Errorf("radix %v", m.radix)
	}
}

func TestSpaceMenu(t *testing.T) {
	m := newModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 34})
	keys(m, " ")
	if m.menu != spaceMenu || m.help {
		t.Fatalf("space: menu %q, help %v", m.menu, m.help)
	}
	lines := screen(m)
	// A small box without a title, in the bottom right corner.
	if top, item, bottom := lines[26], lines[30], lines[31]; !strings.HasSuffix(top, "───╮") ||
		!strings.Contains(item, "│ ?  keys") || !strings.HasSuffix(bottom, "╯") || ansi.StringWidth(bottom) != 100 {
		t.Errorf("menu:\n%s\n%s\n%s", top, item, bottom)
	}
	// Any key closes it, and one it does not list does nothing else.
	keys(m, "<esc>")
	for _, k := range []string{"j", "q", "<esc>", " "} {
		keys(m, " ")
		if cmd := keys(m, k); isQuit(cmd) || m.menu != "" || m.help {
			t.Errorf("%q: menu %q, help %v, quit %v", k, m.menu, m.help, isQuit(cmd))
		}
		at(t, m, "top")
	}
	keys(m, " ")
	m.Update(tea.MouseClickMsg{X: 5, Y: 2, Button: tea.MouseLeft})
	if m.menu != "" || len(m.rows) != 5 {
		t.Errorf("a click should only close the menu: menu %q, rows %d", m.menu, len(m.rows))
	}
	// A count typed before it is dropped.
	keys(m, "3 <esc>j")
	at(t, m, m.rows[1].Path)
}

func TestHelpPopup(t *testing.T) {
	m := newModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 34})
	keys(m, " ?")
	if !m.help || m.menu != "" {
		t.Fatal("space ? should open the help")
	}
	lines := screen(m)
	if len(lines) != 34 {
		t.Fatalf("view has %d lines, want 34", len(lines))
	}
	// Bottom right, like Helix: the box ends at the right edge, on the row
	// above the status line, which stays visible, as does the window bar.
	bottom := lines[31]
	if !strings.HasSuffix(bottom, "╯") || ansi.StringWidth(bottom) != 100 {
		t.Errorf("box bottom not in the bottom right corner: %q", bottom)
	}
	if !strings.Contains(lines[32], "top") {
		t.Errorf("status line hidden: %q", lines[32])
	}
	if !strings.Contains(lines[33], "Hierarchy") {
		t.Errorf("window bar hidden: %q", lines[33])
	}
	all := strings.Join(lines, "\n")
	for _, s := range helpSections {
		for _, k := range s.keys {
			if !strings.Contains(all, k[1]) {
				t.Errorf("help lacks %q", k[1])
			}
		}
	}
	if !strings.Contains(all, "─ keys ─") {
		t.Error("box has no title")
	}
	// The tree still shows to the left of the box.
	if !strings.HasPrefix(lines[0], "▾ top (top)") {
		t.Errorf("tree hidden: %q", lines[0])
	}
}

func TestHelpKeys(t *testing.T) {
	m := newModel(t)
	keys(m, " ?jj") // keys go to the popup, not the tree
	at(t, m, "top")
	if !m.help {
		t.Fatal("j closed the help")
	}
	if isQuit(keys(m, "q")) || m.help {
		t.Error("q should close the help, not quit")
	}
	keys(m, " ?<esc>")
	if m.help {
		t.Error("esc should close the help")
	}
	keys(m, " ? ")
	if m.help {
		t.Error("space should close the help")
	}
	keys(m, " ?")
	m.Update(tea.MouseClickMsg{X: 5, Y: 2, Button: tea.MouseLeft})
	if m.help || len(m.rows) != 5 {
		t.Errorf("a click should only close the help: help %v, rows %d", m.help, len(m.rows))
	}
}

func TestHelpLayouts(t *testing.T) {
	m := newModel(t)
	// Too short for one column, wide enough for two: no scrolling.
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	keys(m, " ?")
	all := strings.Join(screen(m), "\n")
	if strings.Contains(all, "scroll ─") || !strings.Contains(all, "quit") || !strings.Contains(all, "down, up") {
		t.Errorf("two-column help:\n%s", all)
	}
	// Too small for either: one column that scrolls, with a hint.
	m.Update(tea.WindowSizeMsg{Width: 70, Height: 10})
	lines := screen(m)
	if !strings.Contains(strings.Join(lines, "\n"), "─ j k scroll ─") {
		t.Errorf("no scroll hint:\n%s", strings.Join(lines, "\n"))
	}
	for _, l := range lines {
		if strings.Contains(l, "…") {
			t.Errorf("help truncated instead of scrolled: %q", l)
		}
	}
	first := lines[1]
	keys(m, "jjj")
	if screen(m)[1] == first {
		t.Error("j did not scroll the help")
	}
	keys(m, strings.Repeat("j", 100)) // stops at the end
	if !strings.Contains(strings.Join(screen(m), "\n"), "quit") {
		t.Error("scrolled past the end")
	}
	keys(m, strings.Repeat("k", 100))
	if screen(m)[1] != first {
		t.Error("k did not scroll back to the start")
	}
}

func TestRegistersInInfoPane(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("..", "hier", "testdata", "regs.sv")},
		Tops:  []string{"regs_top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	m := New(design.Options{}, config.Default())
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m.Update(loadedMsg{res: res, tree: hier.Build(res.Design)})
	if all := strings.Join(screen(m), "\n"); strings.Contains(all, "registers") {
		t.Errorf("regs_top has no registers, but the pane lists some:\n%s", all)
	}
	keys(m, "/u_wide<enter>")
	all := strings.Join(screen(m), "\n")
	// q, a and b are on the rising edge of clk and cnt on the falling one.
	for _, want := range []string{"4 registers, 27 flip-flops, multi clock", "q   logic [7:0] 8  port  ↑clk", "cnt logic [2:0] 3        ↓clk"} {
		if !strings.Contains(all, want) {
			t.Errorf("pane lacks %q:\n%s", want, all)
		}
	}
}

// regsModel shows the register test design in a short terminal, with the
// cursor on u_wide, whose info is taller than the pane.
func regsModel(t *testing.T) *Model {
	t.Helper()
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("..", "hier", "testdata", "regs.sv")},
		Tops:  []string{"regs_top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	m := New(design.Options{}, config.Default())
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 9}) // 8 rows above the status line
	m.Update(loadedMsg{res: res, tree: hier.Build(res.Design)})
	keys(m, "j")
	at(t, m, "regs_top.u_wide")
	return m
}

// pane returns the info pane's rows as plain text.
func pane(m *Model) []string {
	treeW, _ := m.panes()
	lines := screen(m)
	lines = lines[:len(lines)-1] // the status line
	for i, l := range lines {
		lines[i] = strings.TrimSpace(ansi.Cut(l, treeW+2, m.width))
	}
	return lines
}

func TestScrollInfoPane(t *testing.T) {
	m := regsModel(t)
	total := len(m.infoLines(func() int { _, w := m.panes(); return w - 1 }()))
	h := m.treeHeight()
	p := pane(m)
	if p[0] != "u_wide" || !strings.HasPrefix(p[h-1], "↓") {
		t.Fatalf("top of the pane:\n%s", strings.Join(p, "\n"))
	}
	if want := fmt.Sprintf("↓ %d more (J)", total-h+1); p[h-1] != want {
		t.Errorf("bottom marker %q, want %q", p[h-1], want)
	}

	keys(m, "J")
	if p := pane(m); p[0] != "↑ 2 more (K)" {
		t.Errorf("after J the first row is %q", p[0])
	}
	keys(m, "99J") // to the end: the last register shows, no bottom marker
	p = pane(m)
	if m.infoOffset != total-h || !strings.HasPrefix(p[h-1], "cnt") {
		t.Errorf("at the end (offset %d of %d):\n%s", m.infoOffset, total-h, strings.Join(p, "\n"))
	}
	keys(m, "3K")
	if m.infoOffset != total-h-3 {
		t.Errorf("3K: offset %d, want %d", m.infoOffset, total-h-3)
	}
	// The cursor is not moved by scrolling the pane.
	at(t, m, "regs_top.u_wide")

	// Another node starts at the top.
	keys(m, "J")
	keys(m, "k")
	if m.infoOffset != 0 {
		t.Errorf("after moving: offset %d, want 0", m.infoOffset)
	}
	keys(m, "jJ") // u_wide again, scrolled
	keys(m, "jk") // away and back with no redraw between: still the top
	if m.infoOffset != 0 {
		t.Errorf("after moving away and back: offset %d, want 0", m.infoOffset)
	}
}

func TestWheelScrollsPaneUnderPointer(t *testing.T) {
	m := regsModel(t)
	treeW, _ := m.panes()
	m.Update(tea.MouseWheelMsg{X: treeW + 5, Y: 2, Button: tea.MouseWheelDown})
	if m.infoOffset != 3 {
		t.Errorf("wheel over the info pane: offset %d, want 3", m.infoOffset)
	}
	m.Update(tea.MouseWheelMsg{X: 3, Y: 2, Button: tea.MouseWheelUp})
	if m.infoOffset != 3 {
		t.Errorf("wheel over the tree scrolled the info pane: offset %d", m.infoOffset)
	}
	m.Update(tea.MouseWheelMsg{X: treeW + 5, Y: 2, Button: tea.MouseWheelUp})
	if m.infoOffset != 0 {
		t.Errorf("wheel up over the info pane: offset %d, want 0", m.infoOffset)
	}
}

func TestScrollInfoShortOrHidden(t *testing.T) {
	m := newModel(t) // 20 rows: the info fits
	keys(m, "5J")
	if m.infoOffset != 0 {
		t.Errorf("J scrolled info that fits: offset %d", m.infoOffset)
	}
	if strings.Contains(strings.Join(pane(m), "\n"), "more (") {
		t.Error("markers shown for info that fits")
	}
	m = regsModel(t)
	keys(m, "iJ")
	if m.infoOffset != 0 {
		t.Errorf("J scrolled a hidden pane: offset %d", m.infoOffset)
	}
}

func TestWindowBar(t *testing.T) {
	m := newModel(t)
	lines := screen(m)
	if len(lines) != 20 {
		t.Fatalf("view has %d lines, want 20", len(lines))
	}
	if bar := lines[19]; !strings.HasPrefix(bar, " Hierarchy ") || ansi.StringWidth(bar) != 100 {
		t.Errorf("window bar = %q", bar)
	}
	if !strings.Contains(lines[18], "1/5") {
		t.Errorf("status line not above the bar: %q", lines[18])
	}
	// Tree rows end above the status line.
	if m.treeHeight() != 18 {
		t.Errorf("treeHeight = %d, want 18", m.treeHeight())
	}
}

func TestSwitchWindow(t *testing.T) {
	m := newModel(t)
	keys(m, "jlj")
	at(t, m, "top.g[0].u_leaf")
	rows := len(m.rows)
	keys(m, "gh")
	if m.win != hierarchyWin || len(m.rows) != rows {
		t.Errorf("gh: window %d, rows %d (was %d)", m.win, len(m.rows), rows)
	}
	at(t, m, "top.g[0].u_leaf")
	if m.pending != "" {
		t.Errorf("gh left %q pending", m.pending)
	}
	keys(m, "gx") // not a window: nothing happens
	at(t, m, "top.g[0].u_leaf")
	keys(m, "gg")
	at(t, m, "top")
}

func TestClickWindowBar(t *testing.T) {
	m := newModel(t)
	keys(m, "j")
	m.win = windowID(99)
	m.Update(tea.MouseClickMsg{X: 3, Y: 19, Button: tea.MouseLeft})
	if m.win != hierarchyWin {
		t.Errorf("click on the Hierarchy tab: window %d", m.win)
	}
	// A click on the bar or the status line never moves the tree cursor.
	m.Update(tea.MouseClickMsg{X: 60, Y: 19, Button: tea.MouseLeft})
	m.Update(tea.MouseClickMsg{X: 3, Y: 18, Button: tea.MouseLeft})
	at(t, m, "top.g[0]")
}

func TestTinyTerminal(t *testing.T) {
	m := newModel(t)
	for _, h := range []int{1, 2, 3} {
		m.Update(tea.WindowSizeMsg{Width: 10, Height: h})
		keys(m, "jG zR gg")
		if out := m.View().Content; out == "" {
			t.Errorf("height %d: empty view", h)
		}
	}
}

func TestHelpHint(t *testing.T) {
	m := newModel(t)
	line := ansi.Strip(m.statusLine())
	if !strings.HasSuffix(line, helpHint+" ") || ansi.StringWidth(line) != 100 {
		t.Errorf("status line %q", line)
	}
	// It makes way for the path on a narrow terminal.
	m.Update(tea.WindowSizeMsg{Width: 30, Height: 20})
	if line := ansi.Strip(m.statusLine()); strings.Contains(line, "Press") {
		t.Errorf("narrow status line %q", line)
	}
	// And in the schematic.
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	keys(m, "gs")
	if line := ansi.Strip(m.statusLine()); !strings.HasSuffix(line, helpHint+" ") {
		t.Errorf("schematic status line %q", line)
	}
}
