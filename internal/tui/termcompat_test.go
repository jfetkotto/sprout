package tui

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/term"
)

var _ term.File = compatTerminal{}

func TestCompatSequences(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "",
		"plain `text` T":         "plain `text` T",
		"\x1b[10`x":              "\x1b[10Gx",
		"\x1b[`":                 "\x1b[G",
		"a\x1b[3Tb":              "a\x1bM\x1bM\x1bMb",
		"\x1b[T":                 "\x1bM",
		"\x1b[0T":                "\x1bM",
		"\x1b[2`\x1b[2T\x1b[5`.": "\x1b[2G\x1bM\x1bM\x1b[5G.",
		// Not ours: other sequences, ones with more than a number, and ones
		// cut short or absurd.
		"\x1b[4;9H\x1b[2S\x1b[1;2T":  "\x1b[4;9H\x1b[2S\x1b[1;2T",
		"\x1b[>2T\x1b[38;5;1mT":      "\x1b[>2T\x1b[38;5;1mT",
		"\x1b[12":                    "\x1b[12",
		"\x1b[":                      "\x1b[",
		"\x1b[99999999999999999999T": "\x1b[99999999999999999999T",
		"\x1b\x1b[1`":                "\x1b\x1b[1G",
	} {
		if got := string(compatSequences([]byte(in))); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}

func TestCompatTerminalWrite(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	// io.WriteString must not find a way round Write.
	n, err := io.WriteString(compatTerminal{w}, "\x1b[3T")
	if n != 4 || err != nil {
		t.Errorf("wrote %d, %v", n, err)
	}
	w.Close()
	if got, _ := io.ReadAll(r); string(got) != "\x1bM\x1bM\x1bM" {
		t.Errorf("terminal got %q", got)
	}
}

// What the real renderer sends, scrolling and changing scattered cells, holds
// neither sequence once translated. If this fails after an update of
// ultraviolet, see docs/quirks/old-tmux.md.
func TestRendererOutputIsCompatible(t *testing.T) {
	hpa := regexp.MustCompile("\x1b\\[[0-9]*`")
	sd := regexp.MustCompile("\x1b\\[[0-9]*T")
	const w, h = 60, 12
	frame := func(top int, mark string) string {
		var b strings.Builder
		for i := range h - 1 {
			// The marks are far apart, with text that stays between them.
			fmt.Fprintf(&b, "row %02d %s the part of the row that stays %s end\n", top+i, mark, mark)
		}
		b.WriteString("status line, which stays put")
		return b.String()
	}
	for _, env := range []string{"TERM=tmux-256color", "TERM=screen", "TERM=xterm-256color"} {
		var raw bytes.Buffer
		r := uv.NewTerminalRenderer(&raw, []string{env})
		r.SetFullscreen(true)
		r.SetScrollOptim(true)
		screen := uv.NewScreenBuffer(w, h)
		for _, f := range []string{frame(30, "a"), frame(25, "a"), frame(25, "b"), frame(29, "b")} {
			uv.NewStyledString(f).Draw(screen, screen.Bounds())
			r.Render(screen.RenderBuffer)
			if err := r.Flush(); err != nil {
				t.Fatal(err)
			}
		}
		// Without this the test would pass having tested nothing.
		if env == "TERM=tmux-256color" && (!hpa.Match(raw.Bytes()) || !sd.Match(raw.Bytes())) {
			t.Errorf("%s: the renderer sent no HPA or no SD: %q", env, raw.String())
		}
		got := compatSequences(raw.Bytes())
		if hpa.Match(got) || sd.Match(got) {
			t.Errorf("%s: left in: %q", env, got)
		}
	}
}
