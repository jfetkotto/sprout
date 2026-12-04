// Package cli parses sprout's command line and starts the terminal browser.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/jfetkotto/sprout/internal/config"
	"github.com/jfetkotto/sprout/internal/design"
	"github.com/jfetkotto/sprout/internal/tui"
)

const usage = `sprout: Structural Parser for RTL Organisation and UPF Topology

Usage:
  sprout [flags] [files...]   browse the elaborated hierarchy in the terminal
  sprout gui [flags]          browse it in a web browser (not implemented yet)
  sprout version              print the version

Flags:
  -f listfile      read a file list: sources, -f lists, +incdir+, +define+;
                   paths are relative to the list (repeatable)
  --top module     elaborate this module as a root (repeatable); by default
                   every module nothing instantiates
  -I dir           add an include directory (repeatable)
  -D name[=value]  define a macro (repeatable)
  --config file    settings file (default: ~/.config/sprout/config.yaml)

Example:
  sprout -f filelists/soc.f --top soc_top
`

type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ",") }
func (l *listFlag) Set(s string) error { *l = append(*l, s); return nil }

// Settings is a parsed command line.
type Settings struct {
	Design     design.Options
	ConfigPath string
	UI         tui.UI
}

// Parse reads the flags of the terminal browser. It returns flag.ErrHelp for
// -h, after printing the usage.
func Parse(args []string, stderr io.Writer) (*Settings, error) {
	fs := flag.NewFlagSet("sprout", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	var lists, tops, incs, defs listFlag
	fs.Var(&lists, "f", "")
	fs.Var(&tops, "top", "")
	fs.Var(&incs, "I", "")
	fs.Var(&defs, "D", "")
	cfgPath := fs.String("config", "", "")
	// --grow is left out of the usage: it is for watching the loading
	// screen's tree, not for browsing.
	grow := fs.Bool("grow", false, "")
	if err := fs.Parse(splitAttached(args)); err != nil {
		return nil, err
	}
	s := &Settings{
		Design: design.Options{
			Filelists:   lists,
			Files:       fs.Args(),
			IncludeDirs: incs,
			Defines:     defs,
			Tops:        tops,
		},
		ConfigPath: *cfgPath,
		UI:         tui.UI{FullGrow: *grow},
	}
	if len(lists) == 0 && fs.NArg() == 0 {
		return nil, errors.New("no design given: use -f <filelist> or name source files")
	}
	return s, nil
}

// Run is the default subcommand: parse the flags, load the settings and run
// the terminal browser, which loads the design itself so it can show
// progress. It returns the process exit status.
func Run(args []string, stdout, stderr io.Writer) int {
	s, err := Parse(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "sprout: %v\n\n%s", err, usage)
		return 2
	}
	path, required := s.ConfigPath, true
	if path == "" {
		required = false
		if path, err = config.DefaultPath(); err != nil {
			fmt.Fprintf(stderr, "sprout: %v\n", err)
			return 2
		}
	}
	cfg, err := config.Load(path, required)
	if err != nil {
		fmt.Fprintf(stderr, "sprout: %v\n", err)
		return 2
	}
	if err := design.Check(s.Design); err != nil {
		fmt.Fprintf(stderr, "sprout: %v\n", err)
		return 1
	}
	if err := tui.Run(s.Design, cfg, uiOptions(s, cfg)); err != nil {
		fmt.Fprintf(stderr, "sprout: %v\n", err)
		return 1
	}
	return 0
}

// uiOptions combines the command line with the settings file: --grow or
// loading.full_grow waits for the loading screen's tree.
func uiOptions(s *Settings, cfg config.Config) tui.UI {
	ui := s.UI
	ui.FullGrow = ui.FullGrow || cfg.Loading.FullGrow
	return ui
}

// splitAttached turns the attached forms "-DNAME=1" and "-Idir" into
// "-D NAME=1" and "-I dir", which the flag package understands.
func splitAttached(args []string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		if len(a) > 2 && (strings.HasPrefix(a, "-D") || strings.HasPrefix(a, "-I")) && !strings.HasPrefix(a, "--") {
			out = append(out, a[:2], a[2:])
			continue
		}
		out = append(out, a)
	}
	return out
}
