package tui

import (
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// promptLine is the text of a prompt, / ? or a picker's, with a cursor in it.
type promptLine struct {
	text []rune
	at   int // the rune the cursor is on; len(text) when after the last
}

func (l *promptLine) String() string { return string(l.text) }

// set replaces the text and puts the cursor after it.
func (l *promptLine) set(s string) {
	l.text = []rune(s)
	l.at = len(l.text)
}

func (l *promptLine) insert(s string) {
	r := []rune(s)
	l.text = slices.Insert(l.text, l.at, r...)
	l.at += len(r)
}

// cut removes the runes from i up to j and leaves the cursor at i.
func (l *promptLine) cut(i, j int) {
	l.text = slices.Delete(l.text, i, j)
	l.at = i
}

// Words end at spaces and at the dots of a path.
func wordGap(r rune) bool { return r == ' ' || r == '.' }

// wordLeft and wordRight are where the cursor goes to move over one word.
func (l *promptLine) wordLeft() int {
	i := l.at
	for i > 0 && wordGap(l.text[i-1]) {
		i--
	}
	for i > 0 && !wordGap(l.text[i-1]) {
		i--
	}
	return i
}

func (l *promptLine) wordRight() int {
	i := l.at
	for i < len(l.text) && wordGap(l.text[i]) {
		i++
	}
	for i < len(l.text) && !wordGap(l.text[i]) {
		i++
	}
	return i
}

// edit applies an editing key, or inserts what the key typed. The keys are
// those of a shell, which vim's and Helix's prompts mostly share.
func (l *promptLine) edit(key, typed string) {
	switch key {
	case "left", "ctrl+b":
		l.at = max(l.at-1, 0)
	case "right", "ctrl+f":
		l.at = min(l.at+1, len(l.text))
	case "home", "ctrl+a":
		l.at = 0
	case "end", "ctrl+e":
		l.at = len(l.text)
	case "alt+left", "ctrl+left", "alt+b":
		l.at = l.wordLeft()
	case "alt+right", "ctrl+right", "alt+f":
		l.at = l.wordRight()
	case "backspace", "ctrl+h":
		if l.at > 0 {
			l.cut(l.at-1, l.at)
		}
	case "delete", "ctrl+d":
		if l.at < len(l.text) {
			l.cut(l.at, l.at+1)
		}
	case "ctrl+w", "alt+backspace":
		// Back over the spaces and then the word, but not the dot before it.
		i := l.at
		for i > 0 && l.text[i-1] == ' ' {
			i--
		}
		for i > 0 && !wordGap(l.text[i-1]) {
			i--
		}
		if i == l.at && i > 0 {
			i-- // the cursor is just after a dot
		}
		l.cut(i, l.at)
	case "alt+d":
		l.cut(l.at, l.wordRight())
	case "ctrl+u":
		l.cut(0, l.at)
	case "ctrl+k":
		l.cut(l.at, len(l.text))
	default:
		if typed != "" {
			l.insert(typed)
		}
	}
}

// render draws the line in width cells, in style st, with the cursor shown. A
// line too long for them scrolls so that the cursor stays in sight.
func (l *promptLine) render(st lipgloss.Style, prefix string, width int) string {
	under, after := "█", ""
	if l.at < len(l.text) {
		under, after = string(l.text[l.at]), string(l.text[l.at+1:])
	}
	room := max(width-ansi.StringWidth(prefix)-max(ansi.StringWidth(under), 1), 0)
	before := string(l.text[:l.at])
	for ansi.StringWidth(before) > room {
		_, n := utf8.DecodeRuneInString(before)
		before = before[n:]
	}
	before = prefix + before
	after = ansi.Truncate(after, max(width-ansi.StringWidth(before)-ansi.StringWidth(under), 0), "")
	pad := strings.Repeat(" ", max(width-ansi.StringWidth(before+under+after), 0))
	if l.at < len(l.text) {
		return st.Render(before) + st.Reverse(!st.GetReverse()).Render(under) + st.Render(after+pad)
	}
	return st.Render(before + under + pad)
}

// historyMax is the most searches remembered.
const historyMax = 100

// history is the searches typed at / and ?, oldest first, recalled with the
// arrows as vim does.
type history struct {
	entries []string
	// at is the entry recalled, len(entries) when none is.
	at int
	// typed is what was in the prompt before the first recall.
	typed string
}

// add remembers a search as the newest, once.
func (h *history) add(s string) {
	h.entries = slices.DeleteFunc(h.entries, func(e string) bool { return e == s })
	h.entries = append(h.entries, s)
	if over := len(h.entries) - historyMax; over > 0 {
		h.entries = slices.Delete(h.entries, 0, over)
	}
	h.rest()
}

// rest ends recalling: the next recall starts from the newest.
func (h *history) rest() { h.at = len(h.entries) }

// recall puts the next older (by -1) or newer (by 1) entry in l. With match,
// only entries starting with what was typed are recalled. Going past the
// newest brings back what was typed.
func (h *history) recall(l *promptLine, by int, match bool) {
	if h.at == len(h.entries) {
		h.typed = l.String()
	}
	for i := h.at + by; i >= 0 && i < len(h.entries); i += by {
		if !match || strings.HasPrefix(h.entries[i], h.typed) {
			h.at = i
			l.set(h.entries[i])
			return
		}
	}
	if by > 0 && h.at < len(h.entries) {
		h.rest()
		l.set(h.typed)
	}
}
