// Package gui will serve the hierarchy browser to a local web browser.
package gui

import (
	"fmt"
	"io"
)

// Run is the "sprout gui" subcommand. It is not built yet.
func Run(args []string, stdout, stderr io.Writer) int {
	fmt.Fprintln(stderr, "sprout gui: the browser interface is not implemented yet; run sprout without \"gui\" for the terminal browser")
	return 2
}
