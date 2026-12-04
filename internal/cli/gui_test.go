package cli

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestGui(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	list := filepath.Join("..", "design", "testdata", "lists", "top.f")
	// Stop serving as soon as Gui says it is, as ctrl-c would.
	var stop context.CancelFunc
	serveCtx = func() (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(context.Background())
		stop = cancel
		return ctx, cancel
	}
	stopper := func(w io.Writer) io.Writer { return &stopWriter{w: w, stop: func() { stop() }} }
	opened := ""
	openBrowser = func(url string) error { opened = url; return nil }

	var out, errOut bytes.Buffer
	if code := Gui([]string{"-f", list, "--top", "top", "--addr", "127.0.0.1:0"}, stopper(&out), &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	for _, want := range []string{"Elaborating top from " + list, "Elaborated top: 8 instances from 2 files", "Serving http://localhost:"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
	if !strings.HasPrefix(opened, "http://localhost:") {
		t.Errorf("opened %q", opened)
	}

	opened = ""
	if code := Gui([]string{"-f", list, "--no-open"}, stopper(io.Discard), io.Discard); code != 0 || opened != "" {
		t.Errorf("--no-open: exit %d, opened %q", code, opened)
	}

	for _, c := range []struct {
		args []string
		want int
	}{
		{[]string{"-h"}, 0},
		{[]string{"--bogus"}, 2},
		{[]string{}, 2},
		{[]string{"-f", list, "--config", filepath.Join(t.TempDir(), "none.yaml")}, 2},
		{[]string{"-f", "missing.f"}, 1},
		{[]string{"-f", list, "--top", "nosuch"}, 1},
		{[]string{"-f", list, "--addr", "256.0.0.1:0"}, 1},
	} {
		if code := Gui(c.args, io.Discard, io.Discard); code != c.want {
			t.Errorf("%q: exit %d, want %d", c.args, code, c.want)
		}
	}
	// The terminal browser does not take the web flags.
	if code := Run([]string{"-f", list, "--no-open"}, io.Discard, io.Discard); code != 2 {
		t.Errorf("sprout --no-open: exit %d, want 2", code)
	}
}

// stopWriter calls stop once something written to it says the server is up.
type stopWriter struct {
	w    io.Writer
	stop func()
}

func (s *stopWriter) Write(p []byte) (int, error) {
	if bytes.HasPrefix(p, []byte("Serving ")) {
		s.stop()
	}
	return s.w.Write(p)
}
