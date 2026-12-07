package gui

import (
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/jfetkotto/sprout/internal/config"
	"github.com/jfetkotto/sprout/internal/hier"
)

//go:embed web
var webFiles embed.FS

// treeJSON is the whole hierarchy in preorder, as parallel arrays so a large
// design stays small. A node's parent is the nearest node before it with a
// smaller depth.
type treeJSON struct {
	Name        []string `json:"name"`
	Module      []string `json:"module"`
	Block       []bool   `json:"block"`
	Depth       []int    `json:"depth"`
	Descendants []int    `json:"descendants"`
	// Tone marks the instances that are not the design's own RTL, by index:
	// "macro" for a library cell, "vhdl" for a VHDL entity, "unresolved"
	// for a black box.
	Tone map[int]string `json:"tone,omitempty"`
}

type infoJSON struct {
	Tops      []string `json:"tops"`
	Instances int      `json:"instances"`
	Files     int      `json:"files"`
	Errors    int      `json:"errors"`
	Warnings  int      `json:"warnings"`
	// Unresolved counts the black boxes.
	Unresolved int               `json:"unresolved"`
	LoadMS     int64             `json:"loadMs"`
	Theme      map[string]string `json:"theme"`
}

type paramJSON struct {
	Name string `json:"name"`
	// Values is the value in each of hier.Radixes, so the page can change
	// radix without asking again.
	Values     [4]string `json:"values"`
	Overridden bool      `json:"overridden,omitempty"`
}

type registerJSON struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Bits int    `json:"bits"`
	Port bool   `json:"port,omitempty"`
	// Clock is the register's clock with its edge arrow, such as "↑clk".
	Clock string `json:"clock,omitempty"`
}

// nodeJSON is what the info pane shows for one node.
type nodeJSON struct {
	Index       int            `json:"index"`
	Name        string         `json:"name"`
	Path        string         `json:"path"`
	Block       bool           `json:"block"`
	Tone        string         `json:"tone,omitempty"`
	DefKind     string         `json:"defKind,omitempty"`
	Module      string         `json:"module,omitempty"`
	Instance    string         `json:"instance,omitempty"`
	Defined     string         `json:"defined,omitempty"`
	Children    int            `json:"children"`
	Below       int            `json:"below"`
	Params      []paramJSON    `json:"params"`
	Localparams []paramJSON    `json:"localparams"`
	RegHeading  string         `json:"regHeading,omitempty"`
	Registers   []registerJSON `json:"registers"`
}

func newHandler(opts Options, loopbackOnly bool) http.Handler {
	mux := http.NewServeMux()
	t := opts.Tree
	mux.HandleFunc("GET /api/info", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, r, info(opts))
	})
	mux.HandleFunc("GET /api/tree", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, r, tree(t))
	})
	mux.HandleFunc("GET /api/node/{index}", func(w http.ResponseWriter, r *http.Request) {
		i, err := strconv.Atoi(r.PathValue("index"))
		if err != nil || i < 0 || i >= len(t.All) {
			http.Error(w, "no such node", http.StatusNotFound)
			return
		}
		writeJSON(w, r, node(t.All[i]))
	})
	schs := newSchematics()
	mux.HandleFunc("GET /api/schematic/{index}", func(w http.ResponseWriter, r *http.Request) {
		i, err := strconv.Atoi(r.PathValue("index"))
		if err != nil || i < 0 || i >= len(t.All) {
			http.Error(w, "no such node", http.StatusNotFound)
			return
		}
		cloud := -1
		if c := r.URL.Query().Get("cloud"); c != "" {
			if cloud, err = strconv.Atoi(c); err != nil || cloud < 0 {
				http.Error(w, "bad cloud", http.StatusBadRequest)
				return
			}
		}
		s := schs.get(t.All[i], cloud)
		if s == nil {
			http.Error(w, "no such logic", http.StatusNotFound)
			return
		}
		writeJSON(w, r, s)
	})
	mux.HandleFunc("GET /api/trace/{index}", func(w http.ResponseWriter, r *http.Request) {
		i, err := strconv.Atoi(r.PathValue("index"))
		if err != nil || i < 0 || i >= len(t.All) {
			http.Error(w, "no such node", http.StatusNotFound)
			return
		}
		q := r.URL.Query()
		var loads bool
		switch q.Get("to") {
		case "driver":
		case "loads":
			loads = true
		default:
			http.Error(w, "to must be driver or loads", http.StatusBadRequest)
			return
		}
		writeJSON(w, r, schs.trace(t.All[i], q.Get("net"), loads))
	})
	// A search looks through the tree, or with node (and cloud), only the
	// drawing of that node's schematic.
	mux.HandleFunc("GET /api/search", func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query()
		// A literal query is a name, as * and # search for, with no filters.
		q, bad := hier.Query{Text: v.Get("q"), Literal: true}, ""
		if v.Get("literal") != "1" {
			q, bad = hier.ParseQuery(v.Get("q"), opts.Exclude)
		}
		if bad != "" {
			q = hier.Query{} // matches nothing
		}
		if !v.Has("node") {
			out := searchJSON[int]{Matches: t.Find(q.NodeMatcher()), Problem: bad}
			if out.Matches == nil {
				out.Matches = []int{}
			}
			if bad == "" && !q.WantsNodes() {
				out.Problem = "Not found: " + hier.NoNodes
			}
			writeJSON(w, r, out)
			return
		}
		i, err := strconv.Atoi(v.Get("node"))
		if err != nil || i < 0 || i >= len(t.All) {
			http.Error(w, "no such node", http.StatusNotFound)
			return
		}
		cloud := -1
		if c := v.Get("cloud"); c != "" {
			if cloud, err = strconv.Atoi(c); err != nil {
				http.Error(w, "bad cloud", http.StatusBadRequest)
				return
			}
		}
		found, ok := schs.search(t.All[i], cloud, q)
		if !ok {
			http.Error(w, "no such logic", http.StatusNotFound)
			return
		}
		writeJSON(w, r, searchJSON[matchJSON]{Matches: found, Problem: bad})
	})
	// A picker's query: across the design, or with node (and cloud), among
	// what that node's schematic shows.
	mux.HandleFunc("GET /api/find", func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query()
		if !v.Has("node") {
			writeJSON(w, r, schs.findAll(t, v.Get("q"), opts.Exclude))
			return
		}
		i, err := strconv.Atoi(v.Get("node"))
		if err != nil || i < 0 || i >= len(t.All) {
			http.Error(w, "no such node", http.StatusNotFound)
			return
		}
		cloud := -1
		if c := v.Get("cloud"); c != "" {
			if cloud, err = strconv.Atoi(c); err != nil {
				http.Error(w, "bad cloud", http.StatusBadRequest)
				return
			}
		}
		found, ok := schs.find(t.All[i], cloud, v.Get("q"), opts.Exclude)
		if !ok {
			http.Error(w, "no such logic", http.StatusNotFound)
			return
		}
		writeJSON(w, r, found)
	})
	web, _ := fs.Sub(webFiles, "web")
	mux.Handle("GET /", http.FileServerFS(web))
	if !loopbackOnly {
		return mux
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !loopbackHost(r.Host) {
			// Only pages from this machine may read the design, which stops
			// another site reaching it by pointing its name at 127.0.0.1.
			http.Error(w, "sprout serves only localhost", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func loopbackHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func info(opts Options) infoJSON {
	out := infoJSON{Instances: len(opts.Tree.All), LoadMS: opts.Took.Milliseconds(), Theme: theme(opts.Theme), Unresolved: opts.Tree.Unresolved}
	for _, r := range opts.Tree.Roots {
		out.Tops = append(out.Tops, r.Name)
	}
	if res := opts.Result; res != nil {
		out.Files = len(res.Files)
		out.Errors, out.Warnings = res.Counts()
	}
	return out
}

// theme maps each theme colour's settings key to a CSS colour.
func theme(th config.Theme) map[string]string {
	out := map[string]string{}
	v, ty := reflect.ValueOf(th), reflect.TypeOf(th)
	for i := range ty.NumField() {
		key := ty.Field(i).Tag.Get("yaml")
		out[key] = config.HexColour(v.Field(i).String())
	}
	return out
}

func tree(t *hier.Tree) treeJSON {
	n := len(t.All)
	out := treeJSON{
		Name: make([]string, n), Module: make([]string, n), Block: make([]bool, n),
		Depth: make([]int, n), Descendants: make([]int, n),
	}
	for i, nd := range t.All {
		out.Name[i], out.Module[i], out.Block[i] = nd.Name, nd.Module, nd.Kind == hier.Block
		out.Depth[i], out.Descendants[i] = nd.Depth, nd.Descendants
		if t := tone(nd); t != "" {
			if out.Tone == nil {
				out.Tone = map[int]string{}
			}
			out.Tone[i] = t
		}
	}
	return out
}

// tone is the class of a node that is not the design's own RTL.
func tone(n *hier.Node) string {
	switch {
	case n.Unresolved:
		return "unresolved"
	case n.VHDL:
		return "vhdl"
	case n.Library:
		return "macro"
	}
	return ""
}

func node(n *hier.Node) nodeJSON {
	out := nodeJSON{
		Index: n.Index, Name: n.Name, Path: n.Path, Block: n.Kind == hier.Block, Tone: tone(n),
		DefKind: n.DefKind, Module: n.Module, Children: len(n.Children), Below: n.Descendants,
		Params: []paramJSON{}, Localparams: []paramJSON{}, Registers: []registerJSON{},
	}
	if n.File != "" {
		out.Instance = fmt.Sprintf("%s:%d", hier.RelPath(n.File), n.Line)
	}
	if n.DefFile != "" {
		out.Defined = fmt.Sprintf("%s:%d", hier.RelPath(n.DefFile), n.DefLine)
	}
	for _, p := range n.Params {
		j := paramJSON{Name: p.Name, Overridden: p.Overridden}
		for i, r := range hier.Radixes {
			j.Values[i] = p.Show(r)
		}
		if p.Local {
			out.Localparams = append(out.Localparams, j)
		} else {
			out.Params = append(out.Params, j)
		}
	}
	if regs := n.Registers(); len(regs) > 0 {
		out.RegHeading = hier.RegisterHeading(regs, n.RegisterBits())
		for _, r := range regs {
			out.Registers = append(out.Registers, registerJSON{
				Name: r.Name, Type: r.Type, Bits: r.Bits, Port: r.Port, Clock: r.ClockLabel(),
			})
		}
	}
	return out
}

// writeJSON sends v, compressed when the browser accepts it: the tree of a
// large design is several megabytes of repetitive text.
func writeJSON(w http.ResponseWriter, r *http.Request, v any) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(v); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-store")
	h.Add("Vary", "Accept-Encoding")
	if buf.Len() < 1024 || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		_, _ = w.Write(buf.Bytes())
		return
	}
	h.Set("Content-Encoding", "gzip")
	gz := gzip.NewWriter(w)
	_, _ = gz.Write(buf.Bytes())
	_ = gz.Close()
}
