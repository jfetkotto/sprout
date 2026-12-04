// Package gui serves the hierarchy browser to a local web browser.
package gui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/jfetkotto/sprout/internal/config"
	"github.com/jfetkotto/sprout/internal/design"
	"github.com/jfetkotto/sprout/internal/hier"
)

// Options say what to serve and where.
type Options struct {
	Tree   *hier.Tree
	Result *design.Result
	// Took is how long the design took to load.
	Took  time.Duration
	Theme config.Theme
	// Addr is the host:port to listen on; empty means a free port on the
	// loopback interface.
	Addr string
	// Open opens a URL in the user's browser; nil leaves that to the user.
	Open func(url string) error
}

// Serve serves the browser until ctx is done, then shuts down.
func Serve(ctx context.Context, opts Options, stdout io.Writer) error {
	addr := opts.Addr
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           newHandler(opts, isLoopback(ln.Addr())),
		ReadHeaderTimeout: 10 * time.Second,
	}
	url := "http://" + displayAddr(ln.Addr())
	fmt.Fprintf(stdout, "Serving %s (ctrl-c to stop)\n", url)
	if opts.Open != nil {
		if err := opts.Open(url); err != nil {
			fmt.Fprintf(stdout, "Could not open a browser (%v): open %s yourself\n", err, url)
		}
	}

	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shut); err != nil {
		return err
	}
	if err := <-done; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func isLoopback(a net.Addr) bool {
	t, ok := a.(*net.TCPAddr)
	return ok && t.IP.IsLoopback()
}

// displayAddr is a listening address as a user would type it: localhost
// rather than 127.0.0.1, and the machine's address rather than 0.0.0.0.
func displayAddr(a net.Addr) string {
	t, ok := a.(*net.TCPAddr)
	if !ok {
		return a.String()
	}
	switch {
	case t.IP.IsLoopback():
		return fmt.Sprintf("localhost:%d", t.Port)
	case t.IP.IsUnspecified():
		return fmt.Sprintf("0.0.0.0:%d", t.Port)
	}
	return t.String()
}

// Run is the "sprout gui" subcommand. It is not wired up yet.
func Run(args []string, stdout, stderr io.Writer) int {
	fmt.Fprintln(stderr, "sprout gui: the browser interface is not implemented yet; run sprout without \"gui\" for the terminal browser")
	return 2
}
