// Package design reads a SystemVerilog design from file lists and source
// files and elaborates it with svparse v2.
//
// svparse keeps its own file list reader and analysis pipeline in internal
// packages, so this package carries a copy built on svparse's public
// packages only (preprocessor, parser, sema, elab).
package design

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Filelist is what a file list contributes: source files, include
// directories and macro definitions, from the list and from the lists it
// names.
type Filelist struct {
	Files       []string
	IncludeDirs []string
	// Defines are "NAME" or "NAME=VALUE", in the order they were read.
	Defines []string
}

// maxListDepth bounds nesting of "-f" lists, so a list that names itself
// ends in an error rather than a stack overflow.
const maxListDepth = 32

// ReadFilelist reads a simulator-style file list:
//
//	// comment            (also # at the start of a line, and " //" after text)
//	+incdir+a/inc+b/inc   include directories
//	+define+W=8+DEBUG     macro definitions
//	-f other.f            another list, read in place (-F too)
//	-v lib.v              a library source file
//	rtl/top.sv            a source file
//
// Relative paths are relative to the directory of the list that names them,
// so a list works from wherever sprout is run. Other "+" and "-" options are
// ignored: a list written for a simulator carries flags that mean nothing
// here.
func ReadFilelist(path string) (Filelist, error) {
	var out Filelist
	err := readListInto(path, &out, map[string]bool{}, 0)
	return out, err
}

func readListInto(path string, out *Filelist, active map[string]bool, depth int) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if depth > maxListDepth || active[abs] {
		return fmt.Errorf("file list %s includes itself", path)
	}
	active[abs] = true
	defer delete(active, abs)

	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	dir := filepath.Dir(path)
	relTo := func(p string) string {
		p = os.ExpandEnv(p)
		if filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(dir, p)
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if i := strings.Index(line, " //"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		switch {
		case strings.HasPrefix(line, "+incdir+"):
			for _, d := range strings.Split(strings.TrimPrefix(line, "+incdir+"), "+") {
				if d != "" {
					out.IncludeDirs = append(out.IncludeDirs, relTo(d))
				}
			}
		case strings.HasPrefix(line, "+define+"):
			for _, d := range strings.Split(strings.TrimPrefix(line, "+define+"), "+") {
				if d != "" {
					out.Defines = append(out.Defines, d)
				}
			}
		case strings.HasPrefix(line, "-f ") || strings.HasPrefix(line, "-F "):
			if err := readListInto(relTo(strings.TrimSpace(line[3:])), out, active, depth+1); err != nil {
				return err
			}
		case strings.HasPrefix(line, "-v "):
			out.Files = append(out.Files, relTo(strings.TrimSpace(line[3:])))
		case strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-"):
			// A simulator option with no meaning here.
		default:
			out.Files = append(out.Files, relTo(line))
		}
	}
	return sc.Err()
}

// DefineMap turns "NAME" and "NAME=VALUE" entries into a macro table. A
// later definition of a name wins, as it would on a simulator command line.
func DefineMap(defs []string) map[string]string {
	m := make(map[string]string, len(defs))
	for _, d := range defs {
		name, val, _ := strings.Cut(d, "=")
		m[name] = val
	}
	return m
}
