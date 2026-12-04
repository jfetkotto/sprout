package design

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"

	"github.com/jfetkotto/svparse/v2/ast"
	"github.com/jfetkotto/svparse/v2/diag"
	"github.com/jfetkotto/svparse/v2/elab"
	"github.com/jfetkotto/svparse/v2/parser"
	"github.com/jfetkotto/svparse/v2/preprocessor"
	"github.com/jfetkotto/svparse/v2/sema"
)

// Options say what to load.
type Options struct {
	// Filelists are read in order; their files come before Files.
	Filelists []string
	// Files are source files given directly.
	Files []string
	// IncludeDirs are searched, after the including file's own directory and
	// before the file lists' +incdir+ directories, for `include files.
	IncludeDirs []string
	// Defines are "NAME" or "NAME=VALUE"; they override +define+ in lists.
	Defines []string
	// Tops names the modules to elaborate; empty means every module nothing
	// instantiates.
	Tops []string
}

// Result is a loaded, elaborated design.
type Result struct {
	Design *elab.Design
	// Files are the source files read, in compilation order.
	Files []string
	// Diagnostics are the problems svparse found while parsing and
	// elaborating, sorted. The hierarchy is still usable when there are
	// errors: elaboration keeps whatever it could build.
	Diagnostics []diag.Diagnostic
}

// Counts returns the number of error and warning diagnostics.
func (r *Result) Counts() (errors, warnings int) {
	for _, d := range r.Diagnostics {
		switch d.Severity {
		case diag.Error:
			errors++
		case diag.Warning:
			warnings++
		}
	}
	return
}

// Check reads the file lists and checks that every source file exists, so
// a mistyped path is reported before the terminal browser takes the screen.
// It does not parse anything.
func Check(opts Options) error {
	n := len(opts.Files)
	files := slices.Clone(opts.Files)
	for _, fl := range opts.Filelists {
		l, err := ReadFilelist(fl)
		if err != nil {
			return err
		}
		n += len(l.Files)
		files = append(files, l.Files...)
	}
	if n == 0 {
		return fmt.Errorf("no source files: give a file list with -f or source files")
	}
	for _, f := range files {
		if _, err := os.Stat(f); err != nil {
			return err
		}
	}
	return nil
}

// Load reads the file lists and files, parses them in parallel and
// elaborates the result. It returns an error only when there is nothing to
// show: a file that cannot be read, no source files, or a top that elaborated
// to nothing. Problems in the source are diagnostics in the Result.
func Load(ctx context.Context, opts Options) (*Result, error) {
	var files, incdirs, defines []string
	incdirs = append(incdirs, opts.IncludeDirs...)
	for _, fl := range opts.Filelists {
		l, err := ReadFilelist(fl)
		if err != nil {
			return nil, err
		}
		files = append(files, l.Files...)
		incdirs = append(incdirs, l.IncludeDirs...)
		defines = append(defines, l.Defines...)
	}
	files = append(files, opts.Files...)
	defines = append(defines, opts.Defines...)
	if len(files) == 0 {
		return nil, fmt.Errorf("no source files: give a file list with -f or source files")
	}
	macros := DefineMap(defines)

	parsed := parseFiles(files, includeResolver{dirs: incdirs}, macros)
	var set diag.Set
	comp := sema.NewCompilation(sema.Options{})
	for _, p := range parsed {
		if p.err != nil {
			return nil, p.err
		}
		set.AddAll(p.diags)
		comp.AddFile(p.file)
	}
	set.AddAll(comp.Diagnostics())
	set.AddAll(comp.Model().Diagnostics())

	design, ds := elab.Elaborate(ctx, comp, elab.Options{Tops: opts.Tops})
	set.AddAll(ds)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	res := &Result{Design: design, Files: files, Diagnostics: set.Sorted()}
	if design == nil || len(design.Tops) == 0 {
		if len(opts.Tops) > 0 {
			return nil, fmt.Errorf("top %s not found in the design", quoteList(opts.Tops))
		}
		return nil, fmt.Errorf("the design has no top-level modules")
	}
	for _, t := range opts.Tops {
		if !slices.ContainsFunc(design.Tops, func(n *elab.Node) bool { return n.Name == t }) {
			return nil, fmt.Errorf("top %q not found in the design", t)
		}
	}
	return res, nil
}

func quoteList(names []string) string {
	if len(names) == 1 {
		return fmt.Sprintf("%q", names[0])
	}
	return fmt.Sprintf("%q", names)
}

// includeResolver finds `include files on disk: next to the including file,
// then in each include directory.
type includeResolver struct{ dirs []string }

func (r includeResolver) Resolve(includedPath, fromFile string) (text, resolvedPath string, err error) {
	candidates := []string{filepath.Join(filepath.Dir(fromFile), includedPath)}
	if filepath.IsAbs(includedPath) {
		candidates = []string{includedPath}
	}
	for _, d := range r.dirs {
		candidates = append(candidates, filepath.Join(d, includedPath))
	}
	var first error
	for _, c := range candidates {
		data, err := os.ReadFile(c)
		if err == nil {
			return string(data), filepath.Clean(c), nil
		}
		if first == nil {
			first = err
		}
	}
	if first == nil {
		first = fmt.Errorf("no candidates for %q", includedPath)
	}
	return "", "", first
}

type parsedFile struct {
	file  *ast.File
	diags []diag.Diagnostic
	err   error
}

// parseFiles reads, preprocesses and parses files in parallel, returning one
// result per file in the same order. Each file is preprocessed on its own
// (macros do not carry from one file to the next), as svparse does.
func parseFiles(files []string, res includeResolver, macros map[string]string) []parsedFile {
	out := make([]parsedFile, len(files))
	var wg sync.WaitGroup
	next := make(chan int)
	for range min(runtime.GOMAXPROCS(0), len(files)) {
		wg.Go(func() {
			for i := range next {
				out[i] = parseFile(files[i], res, macros)
			}
		})
	}
	for i := range files {
		next <- i
	}
	close(next)
	wg.Wait()
	return out
}

func parseFile(path string, res includeResolver, macros map[string]string) parsedFile {
	data, err := os.ReadFile(path)
	if err != nil {
		return parsedFile{err: err}
	}
	pre := preprocessor.PreprocessDetailed(path, string(data), res,
		preprocessor.Options{InitialMacros: macros})
	file, perrs := parser.Parse(path, pre.Tokens)
	var set diag.Set
	set.AddAll(diag.FromPreprocessor(pre.Errors))
	set.AddAll(diag.FromParser(perrs))
	return parsedFile{file: file, diags: set.Sorted()}
}
