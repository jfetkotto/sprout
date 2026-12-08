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

	"github.com/jfetkotto/sprout/internal/vhdl"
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
	// Libs are library lists (ReadLibList): models of cells the design uses.
	// A file they name that does not exist is a warning, not an error.
	Libs []string
	// LibDirs are library directories ("-y"), searched with those the lists
	// name for a file named after each module that is not defined.
	LibDirs []string
	// Tops names the modules to elaborate; empty means every module nothing
	// instantiates.
	Tops []string
	// MaxSteps is the constant-evaluation step budget of one parameter,
	// override or generate condition. Zero means svparse's default.
	MaxSteps int
	// SingleUnit compiles every file as one compilation unit, as a
	// simulator's -mfcu does (LRM 3.12.1): a declaration or import outside
	// any module is seen by the files after it. A file list's "-mfcu" sets
	// it too.
	SingleUnit bool
}

// Result is a loaded, elaborated design.
type Result struct {
	Design *elab.Design
	// Files are the source files read, in compilation order.
	Files []string
	// LibFiles are the library files among Files: from "-v", library lists
	// and library directories. The modules they define are library cells.
	LibFiles []string
	// Unsized are the ports, by module, of VHDL entities whose size could not
	// be worked out; whatever size elaboration gave them means nothing.
	Unsized map[string][]string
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
// A library list must exist, but the files it names may not: those are
// warnings when the design loads. It does not parse anything.
func Check(opts Options) error {
	files := slices.Clone(opts.Files)
	n := len(files)
	for _, fl := range opts.Filelists {
		l, err := ReadFilelist(fl)
		if err != nil {
			return err
		}
		n += len(l.Files) + len(l.Libs)
		files = append(files, l.Files...)
		for _, s := range l.Libs {
			files = append(files, s.Path)
		}
	}
	for _, fl := range opts.Libs {
		if _, err := ReadLibList(fl); err != nil {
			return err
		}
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

// CodeMissingLibrary is the code of the warning for a library file, list or
// directory that does not exist.
const CodeMissingLibrary = "missing-library-file"

// Load reads the file lists and files, parses them in parallel and
// elaborates the result. It returns an error only when there is nothing to
// show: a design file that cannot be read, no source files, or a top that
// elaborated to nothing. Problems in the source, and library files that are
// missing, are diagnostics in the Result. An instance of a module defined
// nowhere is kept as a black box.
func Load(ctx context.Context, opts Options) (*Result, error) {
	var (
		files, incdirs, defines, exts []string
		strict, loose, dirs           []Source
		singleUnit                    = opts.SingleUnit
		set                           diag.Set
	)
	incdirs = append(incdirs, opts.IncludeDirs...)
	add := func(l Filelist) {
		files = append(files, l.Files...)
		dirs = append(dirs, l.LibDirs...)
		exts = append(exts, l.LibExts...)
		incdirs = append(incdirs, l.IncludeDirs...)
		defines = append(defines, l.Defines...)
		for _, m := range l.Missing {
			set.Add(missingLibrary(m, "file list"))
		}
	}
	for _, fl := range opts.Filelists {
		l, err := ReadFilelist(fl)
		if err != nil {
			return nil, err
		}
		add(l)
		strict = append(strict, l.Libs...)
		singleUnit = singleUnit || l.SingleUnit
	}
	files = append(files, opts.Files...)
	for _, fl := range opts.Libs {
		l, err := ReadLibList(fl)
		if err != nil {
			return nil, err
		}
		add(l)
		loose = append(loose, l.Libs...)
	}
	for _, d := range opts.LibDirs {
		dirs = append(dirs, Source{Path: d})
	}
	if len(files)+len(strict)+len(loose) == 0 {
		return nil, fmt.Errorf("no source files: give a file list with -f or source files")
	}
	defines = append(defines, opts.Defines...)
	macros := DefineMap(defines)
	inc := includeResolver{dirs: incdirs}

	seen := map[string]bool{}
	fresh := func(p string) bool {
		k := filepath.Clean(p)
		if seen[k] {
			return false
		}
		seen[k] = true
		return true
	}
	files = slices.DeleteFunc(files, func(f string) bool { return !fresh(f) })
	var libFiles []string
	for _, s := range strict {
		if fresh(s.Path) {
			libFiles = append(libFiles, s.Path)
		}
	}
	for _, s := range loose {
		if _, err := os.Stat(s.Path); err != nil {
			set.Add(missingLibrary(s, "library file"))
			continue
		}
		if fresh(s.Path) {
			libFiles = append(libFiles, s.Path)
		}
	}
	var liveDirs []string
	for _, d := range dirs {
		if st, err := os.Stat(d.Path); err != nil || !st.IsDir() {
			set.Add(missingLibrary(d, "library directory"))
			continue
		}
		liveDirs = append(liveDirs, d.Path)
	}

	var entities vhdlSources
	var vhdlErr error
	// takeVHDL reads the VHDL files among paths and returns the rest.
	takeVHDL := func(paths []string) []string {
		var rest []string
		for _, p := range paths {
			if !vhdl.IsFile(p) {
				rest = append(rest, p)
			} else if err := entities.read(p); err != nil && vhdlErr == nil {
				vhdlErr = err
			}
		}
		return rest
	}
	all := files
	files = takeVHDL(files)
	libFiles = takeVHDL(libFiles)

	parsed := append(parseUnit(files, inc, macros), parseFiles(libFiles, inc, macros)...)
	if len(liveDirs) > 0 {
		found := searchLibDirs(parsed, liveDirs, libExts(exts), entities.has, fresh, func(paths []string) []parsedFile {
			return parseFiles(takeVHDL(paths), inc, macros)
		})
		for _, p := range found {
			parsed = append(parsed, p)
			libFiles = append(libFiles, p.path)
		}
	}

	if vhdlErr != nil {
		return nil, vhdlErr
	}
	vhd := entities.stubs(parsed)
	parsed = append(parsed, vhd.parsed...)
	libFiles = append(libFiles, vhd.paths...)
	for _, d := range vhd.diags {
		set.Add(d)
	}
	for _, t := range opts.Tops {
		if vhd.modules[t] {
			return nil, fmt.Errorf("top %q is a VHDL entity, and only its ports are read", t)
		}
	}

	comp := sema.NewCompilation(sema.Options{SingleUnit: singleUnit})
	for _, p := range parsed {
		if p.err != nil {
			return nil, p.err
		}
		set.AddAll(p.diags)
		comp.AddFile(p.file)
	}
	set.AddAll(comp.Diagnostics())
	set.AddAll(comp.Model().Diagnostics())

	tops := opts.Tops
	if len(tops) == 0 && len(libFiles) > 0 {
		tops = designTops(comp, files)
		// With no top of its own, elaboration would pick an entity.
		if len(tops) == 0 && len(vhd.paths) > 0 {
			return nil, fmt.Errorf("the design has no top-level modules")
		}
	}
	design, ds := elab.Elaborate(ctx, comp, elab.Options{Tops: tops, KeepUnresolved: true, MaxSteps: opts.MaxSteps})
	set.AddAll(ds)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Every file once: those of the design, VHDL among them, then libraries.
	for _, f := range libFiles {
		if !slices.Contains(all, f) {
			all = append(all, f)
		}
	}
	res := &Result{Design: design, Files: all, LibFiles: libFiles, Unsized: vhd.unsized, Diagnostics: set.Sorted()}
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

func missingLibrary(s Source, what string) diag.Diagnostic {
	d := diag.Diagnostic{Code: CodeMissingLibrary, Severity: diag.Warning,
		Message: fmt.Sprintf("%s %s does not exist; its cells are black boxes", what, s.Path)}
	if s.List != "" {
		d.Range = ast.Position{File: s.List, Line: s.Line - 1, EndLine: s.Line - 1}
	}
	return d
}

// designTops are the modules nothing instantiates, among those defined in the
// design's own files: a library supplies cells, never a top.
func designTops(comp *sema.Compilation, files []string) []string {
	own := map[string]bool{}
	for _, f := range files {
		own[filepath.Clean(f)] = true
	}
	var out []string
	for _, d := range comp.Tops() {
		if own[filepath.Clean(d.File)] {
			out = append(out, d.Name)
		}
	}
	return out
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
	path  string
	file  *ast.File
	diags []diag.Diagnostic
	err   error
}

// parseUnit reads, preprocesses and parses the design's own files as one
// compilation unit for macros, as compilers do with the files of one command
// line: each file starts from the definitions the one before it left (LRM
// 3.12.1), so preprocessing is in order. Each file is parsed as soon as it is
// preprocessed, in parallel with the rest.
func parseUnit(files []string, res includeResolver, macros map[string]string) []parsedFile {
	out := make([]parsedFile, len(files))
	type job struct {
		i   int
		pre preprocessor.Result
	}
	workers := min(runtime.GOMAXPROCS(0), len(files))
	jobs := make(chan job, workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for j := range jobs {
				out[j.i] = parseTokens(files[j.i], j.pre)
			}
		})
	}
	var carried *preprocessor.Macros // nil until the first file: -D applies
	i := 0
	for next := range readAhead(files, 4*workers) {
		path, src := files[i], <-next
		if src.err != nil {
			out[i] = parsedFile{path: path, err: src.err}
			i++
			continue
		}
		pre := preprocessor.PreprocessDetailed(path, string(src.data), res,
			preprocessor.Options{InitialMacros: macros, Macros: carried})
		carried = pre.Macros
		jobs <- job{i, pre}
		i++
	}
	close(jobs)
	wg.Wait()
	return out
}

type source struct {
	data []byte
	err  error
}

// readAhead reads files concurrently, about n at a time, and delivers them in
// order: preprocessing a unit cannot be parallel, but reading its files can,
// and for a design of many small files that is much of the time.
func readAhead(files []string, n int) <-chan chan source {
	out := make(chan chan source, n)
	go func() {
		defer close(out)
		for _, path := range files {
			next := make(chan source, 1)
			out <- next // blocks while n files are waiting to be used
			go func() {
				data, err := os.ReadFile(path)
				next <- source{data, err}
			}()
		}
	}()
	return out
}

// parseFiles reads, preprocesses and parses library files in parallel,
// returning one result per file in the same order. Each is preprocessed on its
// own: a library's macros and the design's do not reach each other.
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
		return parsedFile{path: path, err: err}
	}
	pre := preprocessor.PreprocessDetailed(path, string(data), res,
		preprocessor.Options{InitialMacros: macros})
	return parseTokens(path, pre)
}

// parseTokens parses one preprocessed file.
func parseTokens(path string, pre preprocessor.Result) parsedFile {
	file, perrs := parser.Parse(path, pre.Tokens)
	var set diag.Set
	set.AddAll(diag.FromPreprocessor(pre.Errors))
	set.AddAll(diag.FromParser(perrs))
	return parsedFile{path: path, file: file, diags: set.Sorted()}
}
