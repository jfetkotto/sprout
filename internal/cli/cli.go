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

const usage = `sprout: Structural Peek at RTL Organisation and UPF Topology

Usage:
  sprout [flags] [files...]   browse the elaborated hierarchy in the terminal
  sprout init                 write the default settings file to edit
  sprout gui [flags]          browse it in a web browser
  sprout version              print the version

Flags:
  -f, --filelist list  read a file list: sources, -f lists, +incdir+,
                       +define+; paths are relative to the list (repeatable)
  -l, --lib list       read a library list: models of the cells the design
                       uses; files it names that are missing are warnings
                       (repeatable)
  --lib-dir dir        a library directory: a module the design uses but does
                       not define is read from dir/<module>.v, .sv or .vhd
                       (repeatable; "-y dir" in a file list)
  --top module         elaborate this module as a root (repeatable); by
                       default every module nothing instantiates
  --max-steps n        constant-evaluation step budget of one parameter
                       (default: svparse's, ten million); raise it for a
                       design with heavy constant functions
  --mfcu               compile the files as one compilation unit, as a
                       simulator's -mfcu does; a file list's -mfcu sets it
  -I dir               add an include directory (repeatable)
  -D name[=value]      define a macro (repeatable)
  --config file        settings file (default: ~/.config/sprout/config.yaml)

Flags of sprout gui only:
  --addr host:port     listen here (default: a free port on localhost)
  --no-open            print the address without opening a browser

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
	// Addr and NoOpen are sprout gui's: where to listen, and whether to
	// leave opening a browser to the user.
	Addr   string
	NoOpen bool
}

// Parse reads the flags of the terminal browser. It returns flag.ErrHelp for
// -h, after printing the usage.
func Parse(args []string, stderr io.Writer) (*Settings, error) {
	return parse("sprout", args, stderr, false)
}

// parse reads the flags of the terminal browser, and with gui set those of
// sprout gui too.
func parse(name string, args []string, stderr io.Writer, gui bool) (*Settings, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	var lists, libs, libDirs, tops, incs, defs listFlag
	// Each source flag has a short and a descriptive name. Library
	// directories have only the long one: "-y" is how a file list says it.
	fs.Var(&lists, "f", "")
	fs.Var(&lists, "filelist", "")
	fs.Var(&libs, "l", "")
	fs.Var(&libs, "lib", "")
	fs.Var(&libDirs, "lib-dir", "")
	fs.Var(&tops, "top", "")
	fs.Var(&incs, "I", "")
	fs.Var(&defs, "D", "")
	cfgPath := fs.String("config", "", "")
	maxSteps := fs.Int("max-steps", 0, "")
	mfcu := fs.Bool("mfcu", false, "")
	var addr string
	var noOpen bool
	if gui {
		fs.StringVar(&addr, "addr", "", "")
		fs.BoolVar(&noOpen, "no-open", false, "")
	}
	if err := fs.Parse(splitAttached(args)); err != nil {
		return nil, err
	}
	s := &Settings{
		Design: design.Options{
			Filelists:   lists,
			Libs:        libs,
			LibDirs:     libDirs,
			Files:       fs.Args(),
			IncludeDirs: incs,
			Defines:     defs,
			Tops:        tops,
			MaxSteps:    *maxSteps,
			SingleUnit:  *mfcu,
		},
		ConfigPath: *cfgPath,
		Addr:       addr,
		NoOpen:     noOpen,
	}
	if *maxSteps < 0 {
		return nil, errors.New("--max-steps must not be negative")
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
	cfg, err := loadConfig(s)
	if err != nil {
		fmt.Fprintf(stderr, "sprout: %v\n", err)
		return 2
	}
	if err := design.Check(s.Design); err != nil {
		fmt.Fprintf(stderr, "sprout: %v\n", err)
		return 1
	}
	if err := tui.Run(s.Design, cfg); err != nil {
		fmt.Fprintf(stderr, "sprout: %v\n", err)
		return 1
	}
	return 0
}

// loadConfig reads the settings file given with --config, which must
// exist, or else the default one, if there is one.
func loadConfig(s *Settings) (config.Config, error) {
	if s.ConfigPath != "" {
		return config.Load(s.ConfigPath, true)
	}
	path, err := config.DefaultPath()
	if err != nil {
		return config.Config{}, err
	}
	return config.Load(path, false)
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
