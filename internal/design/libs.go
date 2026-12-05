package design

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/jfetkotto/svparse/v2/ast"
)

// defaultLibExts are tried in a library directory when no list gives
// "+libext+".
var defaultLibExts = []string{".v", ".sv", ""}

func libExts(exts []string) []string {
	if len(exts) == 0 {
		return defaultLibExts
	}
	return slices.Compact(exts)
}

// searchLibDirs finds the modules the parsed files instantiate but do not
// define in the library directories, as "<dir>/<name><ext>", trying the
// directories in order and each extension in turn. A file found may use more
// modules, so the search repeats until a round finds nothing new. fresh
// reports whether a path has not been read yet (and marks it read). It returns
// the files it parsed.
func searchLibDirs(parsed []parsedFile, dirs, exts []string, fresh func(string) bool, parse func([]string) []parsedFile) []parsedFile {
	defined, wanted := map[string]bool{}, map[string]bool{}
	note := func(files []parsedFile) {
		for _, p := range files {
			if p.file != nil {
				names(p.file, defined, wanted)
			}
		}
	}
	note(parsed)
	tried := map[string]bool{}
	var out []parsedFile
	for {
		var missing []string
		for name := range wanted {
			if !defined[name] && !tried[name] {
				missing = append(missing, name)
			}
		}
		slices.Sort(missing)
		var paths []string
		for _, name := range missing {
			tried[name] = true
			if p, ok := findLib(dirs, exts, name); ok && fresh(p) {
				paths = append(paths, p)
			}
		}
		if len(paths) == 0 {
			return out
		}
		more := parse(paths)
		note(more)
		out = append(out, more...)
	}
}

func findLib(dirs, exts []string, name string) (string, bool) {
	for _, d := range dirs {
		for _, x := range exts {
			p := filepath.Join(d, name+x)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, true
			}
		}
	}
	return "", false
}

// names adds the modules, interfaces, programs and primitives a file defines
// to defined, and the ones it instantiates to wanted.
func names(f *ast.File, defined, wanted map[string]bool) {
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.Container:
			defined[d.Name] = true
		case *ast.UDP:
			defined[d.Name] = true
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if in, ok := n.(*ast.Instantiation); ok {
			wanted[in.ModuleType] = true
		}
		return true
	})
}
