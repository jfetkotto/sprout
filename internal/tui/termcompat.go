package tui

import (
	"bytes"
	"os"
	"strconv"
)

// compatTerminal is the terminal the renderer writes to, with the control
// sequences that some terminals ignore swapped for ones they all know. See
// docs/quirks/old-tmux.md.
//
// It is used whatever the terminal is: TERM does not say which version of a
// terminal is listening, and the replacements do the same job everywhere.
//
// It has every method of term.File, so that bubbletea still sees a terminal,
// and no others: embedding the *os.File would let io.WriteString reach its
// WriteString and pass the translation by.
type compatTerminal struct{ f *os.File }

func (t compatTerminal) Read(p []byte) (int, error) { return t.f.Read(p) }
func (t compatTerminal) Close() error               { return t.f.Close() }
func (t compatTerminal) Fd() uintptr                { return t.f.Fd() }

// Write translates p, which holds whole sequences: bubbletea writes each
// frame in one call.
func (t compatTerminal) Write(p []byte) (int, error) {
	if _, err := t.f.Write(compatSequences(p)); err != nil {
		return 0, err
	}
	return len(p), nil
}

// compatSequences rewrites two sequences:
//
//   - HPA, CSI n `, becomes CHA, CSI n G: both move to column n.
//   - SD, CSI n T, becomes n of RI, ESC M. RI scrolls only with the cursor on
//     the top line of the scroll region, which is where the renderer puts it
//     before an SD, and is what the renderer sends itself when it believes a
//     terminal lacks SD.
//
// Everything else, p itself if there is neither, is returned unchanged.
func compatSequences(p []byte) []byte {
	var out []byte
	done := 0 // how much of p is in out
	for i := 0; ; {
		k := bytes.Index(p[i:], []byte("\x1b["))
		if k < 0 {
			break
		}
		start := i + k
		end := start + 2
		for end < len(p) && p[end] >= '0' && p[end] <= '9' {
			end++
		}
		i = end
		if end == len(p) || p[end] != '`' && p[end] != 'T' {
			continue
		}
		param := p[start+2 : end]
		if p[end] == '`' {
			out = append(append(out, p[done:start+2]...), param...)
			out = append(out, 'G')
		} else {
			n := 1 // as with no number, or 0
			if len(param) > 0 {
				v, err := strconv.Atoi(string(param))
				if err != nil || v > 0xffff {
					continue // no screen is that tall: leave it be
				}
				n = max(v, 1)
			}
			out = append(out, p[done:start]...)
			out = append(out, bytes.Repeat([]byte("\x1bM"), n)...)
		}
		done = end + 1
		i = done
	}
	if done == 0 {
		return p
	}
	return append(out, p[done:]...)
}
