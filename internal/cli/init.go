package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/jfetkotto/sprout/internal/config"
)

const initUsage = `Usage: sprout init [--force] [--config file]

Write a settings file holding every default, with comments, to
$XDG_CONFIG_HOME/sprout/config.yaml (~/.config/sprout/config.yaml when
XDG_CONFIG_HOME is not set). An existing file is left alone unless --force
is given.

Flags:
  --force          overwrite an existing file
  --config file    write here instead
`

// Init is sprout init: it writes the default settings file, so there is a
// commented file to edit rather than one to write from the README. It
// returns the exit status: 2 for a usage error, 1 when the file could not
// be written or already exists.
func Init(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sprout init", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	force := fs.Bool("force", false, "")
	path := fs.String("config", "", "")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, initUsage)
			return 0
		}
		fmt.Fprintf(stderr, "sprout init: %v\n\n%s", err, initUsage)
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "sprout init: unexpected argument %q\n\n%s", fs.Arg(0), initUsage)
		return 2
	}
	if *path == "" {
		p, err := config.DefaultPath()
		if err != nil {
			fmt.Fprintf(stderr, "sprout init: %v\n", err)
			return 1
		}
		*path = p
	}
	if err := writeConfig(*path, *force); err != nil {
		fmt.Fprintf(stderr, "sprout init: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Wrote %s\n", *path)
	return 0
}

// writeConfig writes the default settings to path, making its directory.
// Without force an existing file is an error, so init never loses edits.
func writeConfig(path string, force bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if !force {
		flags |= os.O_EXCL
	}
	f, err := os.OpenFile(path, flags, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s already exists; use --force to overwrite it", path)
	}
	if err != nil {
		return err
	}
	if _, err := f.Write(config.DefaultFile); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
