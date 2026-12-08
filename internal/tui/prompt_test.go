package tui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestLineEdit(t *testing.T) {
	// | marks the cursor.
	for _, c := range []struct{ from, key, want string }{
		{"ab|c", "left", "a|bc"},
		{"|abc", "left", "|abc"},
		{"ab|c", "right", "abc|"},
		{"abc|", "right", "abc|"},
		{"ab|c", "home", "|abc"},
		{"ab|c", "ctrl+e", "abc|"},
		{"a.bb cc|", "alt+left", "a.bb |cc"},
		{"a.bb |cc", "ctrl+left", "a.|bb cc"},
		{"|a.bb cc", "alt+right", "a|.bb cc"},
		{"a|.bb cc", "alt+f", "a.bb| cc"},
		{"ab|c", "backspace", "a|c"},
		{"|abc", "backspace", "|abc"},
		{"ab|c", "delete", "ab|"},
		{"abc|", "ctrl+d", "abc|"},
		{"a.bb|cc", "ctrl+w", "a.|cc"},
		{"a.|cc", "ctrl+w", "a|cc"},
		{"aa bb  |", "ctrl+w", "aa |"},
		{"a.|bb cc", "alt+d", "a.| cc"},
		{"ab|cd", "ctrl+u", "|cd"},
		{"ab|cd", "ctrl+k", "ab|"},
		{"é|ü", "backspace", "|ü"},
	} {
		var l promptLine
		before, after, _ := strings.Cut(c.from, "|")
		l.set(before + after)
		l.at = len([]rune(before))
		l.edit(c.key, "")
		if got := string(l.text[:l.at]) + "|" + string(l.text[l.at:]); got != c.want {
			t.Errorf("%s on %q = %q, want %q", c.key, c.from, got, c.want)
		}
	}
}

// A long line scrolls to keep its cursor in sight, in the width given.
func TestLineRender(t *testing.T) {
	var l promptLine
	l.set("abcdefghij")
	for at, want := range map[int]string{
		10: "/fghij█",
		7:  "/cdefgh",
		0:  "/abcdef",
	} {
		l.at = at
		got := ansi.Strip(l.render(lipgloss.NewStyle(), "/", 7))
		if got != want {
			t.Errorf("cursor at %d: %q, want %q", at, got, want)
		}
	}
}

func TestSearchEditing(t *testing.T) {
	m := newModel(t)
	keys(m, "/u_laf<left><left>e<home>x<delete><end>!<backspace>")
	if got := m.input.String(); got != "x_leaf" {
		t.Fatalf("input %q", got)
	}
	// Backspace with the cursor at the start of a line leaves the prompt open.
	keys(m, "<home><backspace>")
	if !m.searching || m.input.String() != "x_leaf" {
		t.Fatalf("searching %v, input %q", m.searching, &m.input)
	}
	keys(m, "<delete>u<enter>")
	if m.query != "u_leaf" {
		t.Fatalf("query %q", m.query)
	}
}

func TestSearchHistory(t *testing.T) {
	m := newModel(t)
	keys(m, "/u_leaf<enter>?fast<enter>/u_fast<enter>/<enter>/gone<esc>")
	want := func(seq, text string) {
		t.Helper()
		keys(m, seq)
		if got := m.input.String(); got != text {
			t.Errorf("after %s: %q, want %q", seq, got, text)
		}
	}
	// Newest first, shared by / and ?, and nothing that was not entered.
	want("/<up>", "u_fast")
	want("<up>", "fast")
	want("<up>", "u_leaf")
	want("<up>", "u_leaf")
	want("<down>", "fast")
	want("<down><down>", "")
	// Only what starts as typed is recalled, and down brings the typing back.
	want("u_<up>", "u_fast")
	want("<up>", "u_leaf")
	want("<down><down>", "u_")
	// ctrl-p takes no notice of what was typed.
	want("<ctrl+u><ctrl+p><ctrl+p>", "fast")
	// An edited recall is what the next one has to start with.
	want("<ctrl+u>u<up><backspace><backspace><backspace>", "u_f")
	want("<up>", "u_fast")
	// A search entered again moves to the newest.
	keys(m, "<esc>/u_leaf<enter>")
	want("/<up>", "u_leaf")
	want("<up>", "u_fast")
}

func TestPickerEditing(t *testing.T) {
	m := schModel(t, 120, 40)
	pick(t, m, "s", "limt")
	var sel int
	keys(m, "<left>i")
	if m.picker.query.String() != "limit" || m.picker.total == 0 {
		t.Fatalf("query %q, %d found", &m.picker.query, m.picker.total)
	}
	// Moving in the query leaves the list's selection alone.
	keys(m, "<down>")
	sel = m.picker.sel
	keys(m, "<left><ctrl+a>")
	if m.picker.sel != sel || m.picker.query.at != 0 {
		t.Errorf("sel %d, cursor %d", m.picker.sel, m.picker.query.at)
	}
}
