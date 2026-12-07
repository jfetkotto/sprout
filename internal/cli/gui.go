package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jfetkotto/sprout/internal/design"
	"github.com/jfetkotto/sprout/internal/gui"
	"github.com/jfetkotto/sprout/internal/hier"
)

// Tests replace these, so as not to open a browser or wait for ctrl-c.
var (
	openBrowser = gui.OpenBrowser
	serveCtx    = func() (context.Context, context.CancelFunc) {
		return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	}
)

// Gui is "sprout gui": load the design, then serve the browser to a web
// browser until ctrl-c. It returns the process exit status.
func Gui(args []string, stdout, stderr io.Writer) int {
	s, err := parse("sprout gui", args, stderr, true)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "sprout gui: %v\n\n%s", err, usage)
		return 2
	}
	cfg, err := loadConfig(s)
	if err != nil {
		fmt.Fprintf(stderr, "sprout gui: %v\n", err)
		return 2
	}
	if err := design.Check(s.Design); err != nil {
		fmt.Fprintf(stderr, "sprout gui: %v\n", err)
		return 1
	}

	ctx, stop := serveCtx()
	defer stop()
	fmt.Fprintln(stdout, "Elaborating"+describe(s.Design)+"...")
	start := time.Now()
	res, err := design.Load(ctx, s.Design)
	if err != nil {
		fmt.Fprintf(stderr, "sprout gui: %v\n", err)
		return 1
	}
	tree := hier.Build(res.Design, res.LibFiles...)
	tree.Unsized = res.Unsized
	took := time.Since(start)
	fmt.Fprintln(stdout, summary(tree, res, took))

	opts := gui.Options{Tree: tree, Result: res, Took: took, Theme: cfg.Theme, Exclude: cfg.Search.Excluded(), Addr: s.Addr}
	if !s.NoOpen {
		opts.Open = openBrowser
	}
	if err := gui.Serve(ctx, opts, stdout); err != nil {
		fmt.Fprintf(stderr, "sprout gui: %v\n", err)
		return 1
	}
	return 0
}

// describe is what is being elaborated, as the terminal browser says it:
// " soc_top from filelists/soc.f".
func describe(o design.Options) string {
	s := ""
	if len(o.Tops) > 0 {
		s = " " + strings.Join(o.Tops, ", ")
	}
	if len(o.Filelists) > 0 {
		s += " from " + strings.Join(o.Filelists, ", ")
	}
	return s
}

// summary is the line printed once the design has loaded.
func summary(t *hier.Tree, res *design.Result, took time.Duration) string {
	var tops []string
	for _, r := range t.Roots {
		tops = append(tops, r.Name)
	}
	s := fmt.Sprintf("Elaborated %s: %s from %s in %.1fs", strings.Join(tops, ", "),
		hier.Plural(len(t.All), "instance"), hier.Plural(len(res.Files), "file"), took.Seconds())
	if e, w := res.Counts(); e+w > 0 {
		s += fmt.Sprintf(" (%s, %s)", hier.Plural(e, "error"), hier.Plural(w, "warning"))
	}
	return s
}
