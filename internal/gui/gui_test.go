package gui

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/sprout/internal/config"
	"github.com/jfetkotto/sprout/internal/design"
	"github.com/jfetkotto/sprout/internal/hier"
)

func options(t *testing.T) Options {
	t.Helper()
	res, err := design.Load(context.Background(), design.Options{
		Filelists: []string{filepath.Join("..", "design", "testdata", "lists", "top.f")},
		Tops:      []string{"top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return Options{Tree: hier.Build(res.Design), Result: res, Took: 1500 * time.Millisecond, Theme: config.Default().Theme}
}

// get fetches path from h and decodes its JSON into v, or returns the
// status for a request that fails.
func get(t *testing.T, h http.Handler, path string, v any) int {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	req.Host = "localhost:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || v == nil {
		return rec.Code
	}
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return rec.Code
}

func TestTree(t *testing.T) {
	opts := options(t)
	h := newHandler(opts, true)
	var tr treeJSON
	get(t, h, "/api/tree", &tr)
	want := []string{"top", "g[0]", "u_leaf", "g[1]", "u_leaf", "g[2]", "u_leaf", "u_fast"}
	if !slices.Equal(tr.Name, want) {
		t.Errorf("names = %q, want %q", tr.Name, want)
	}
	if !slices.Equal(tr.Depth, []int{0, 1, 2, 1, 2, 1, 2, 1}) {
		t.Errorf("depths = %v", tr.Depth)
	}
	if !slices.Equal(tr.Descendants, []int{7, 1, 0, 1, 0, 1, 0, 0}) {
		t.Errorf("descendants = %v", tr.Descendants)
	}
	if !tr.Block[1] || tr.Block[2] || tr.Module[2] != "leaf" || tr.Module[1] != "" {
		t.Errorf("kinds and modules = %v %q", tr.Block, tr.Module)
	}
}

func TestNode(t *testing.T) {
	h := newHandler(options(t), true)
	var n nodeJSON
	get(t, h, "/api/node/2", &n)
	if n.Path != "top.g[0].u_leaf" || n.Module != "leaf" || n.DefKind != "module" || n.Block {
		t.Errorf("node 2 = %+v", n)
	}
	if !strings.HasSuffix(n.Instance, "top.sv:5") || !strings.HasSuffix(n.Defined, "leaf.sv:1") {
		t.Errorf("locations = %q, %q", n.Instance, n.Defined)
	}
	if !slices.Equal(n.Params, []paramJSON{{"W", [4]string{"32'h4", "4", "32'b100", "32'o4"}, true}}) ||
		!slices.Equal(n.Localparams, []paramJSON{{"W2", [4]string{"32'h8", "8", "32'b1000", "32'o10"}, false}}) {
		t.Errorf("params = %+v, localparams = %+v", n.Params, n.Localparams)
	}
	for _, bad := range []string{"/api/node/8", "/api/node/-1", "/api/node/x"} {
		if code := get(t, h, bad, nil); code != http.StatusNotFound {
			t.Errorf("%s: status %d", bad, code)
		}
	}
}

func TestSearch(t *testing.T) {
	h := newHandler(options(t), true)
	var found []int
	search := func(url string) {
		var out searchJSON[int]
		get(t, h, url, &out)
		found = out.Matches
	}
	search("/api/search?q=leaf")
	if !slices.Equal(found, []int{2, 4, 6, 7}) {
		// The three u_leaf, and u_fast by its module.
		t.Errorf("leaf = %v", found)
	}
	search("/api/search?q=g%5B1%5D.u")
	if !slices.Equal(found, []int{4}) {
		t.Errorf("g[1].u = %v", found)
	}
	search("/api/search?q=")
	if found == nil || len(found) != 0 {
		t.Errorf("empty query = %v, want []", found)
	}
}

func TestInfo(t *testing.T) {
	h := newHandler(options(t), true)
	var in infoJSON
	get(t, h, "/api/info", &in)
	if !slices.Equal(in.Tops, []string{"top"}) || in.Instances != 8 || in.Files != 2 || in.LoadMS != 1500 {
		t.Errorf("info = %+v", in)
	}
	if in.Theme["match"] != config.Default().Theme.Match || len(in.Theme) != 14 {
		t.Errorf("theme = %v", in.Theme)
	}
}

func TestPage(t *testing.T) {
	h := newHandler(options(t), true)
	req := httptest.NewRequest("GET", "/", nil)
	req.Host = "127.0.0.1:80"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<title>sprout") {
		t.Errorf("/ = %d %q", rec.Code, rec.Body.String())
	}
}

func TestLoopbackOnly(t *testing.T) {
	opts := options(t)
	for _, c := range []struct {
		host     string
		loopback bool
		want     int
	}{
		{"localhost:8080", true, 200},
		{"127.0.0.1:8080", true, 200},
		{"[::1]:8080", true, 200},
		{"evil.example:8080", true, 403},
		{"evil.example:8080", false, 200},
	} {
		req := httptest.NewRequest("GET", "/api/info", nil)
		req.Host = c.host
		rec := httptest.NewRecorder()
		newHandler(opts, c.loopback).ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("Host %s (loopback only %v): %d, want %d", c.host, c.loopback, rec.Code, c.want)
		}
	}
}

func TestGzip(t *testing.T) {
	opts := options(t)
	req := httptest.NewRequest("GET", "/api/tree", nil)
	req.Host = "localhost"
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	// Make the tree big enough to be worth compressing.
	for range 6 {
		opts.Tree.All = append(opts.Tree.All, opts.Tree.All...)
	}
	newHandler(opts, true).ServeHTTP(rec, req)
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("not compressed: %v", rec.Header())
	}
	zr, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	var tr treeJSON
	if err := json.NewDecoder(zr).Decode(&tr); err != nil || len(tr.Name) != 8*64 {
		t.Errorf("decoded %d names, %v", len(tr.Name), err)
	}
}

func TestServe(t *testing.T) {
	opts := options(t)
	urls := make(chan string, 1)
	opts.Open = func(url string) error { urls <- url; return nil }
	ctx, cancel := context.WithCancel(context.Background())
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, opts, &out) }()
	var opened string
	select {
	case opened = <-urls:
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not open a browser")
	}
	if !strings.HasPrefix(opened, "http://localhost:") {
		t.Fatalf("opened %q", opened)
	}
	resp, err := http.Get(opened + "/api/info")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), `"tops":["top"]`) {
		t.Errorf("/api/info = %d %s", resp.StatusCode, body)
	}
	cancel()
	if err := <-done; err != nil {
		t.Errorf("Serve = %v", err)
	}
	if !strings.Contains(out.String(), "Serving "+opened) {
		t.Errorf("output = %q", out.String())
	}
}

func schOptions(t *testing.T) Options {
	t.Helper()
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("..", "hier", "testdata", "sch.sv")},
		Tops:  []string{"sch_top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return Options{Tree: hier.Build(res.Design), Result: res, Theme: config.Default().Theme}
}

func objectNamed(s schematicJSON, name string) *objectJSON {
	for i := range s.Objects {
		if s.Objects[i].Name == name {
			return &s.Objects[i]
		}
	}
	return nil
}

func TestSchematic(t *testing.T) {
	opts := schOptions(t)
	h := newHandler(opts, true)
	var s schematicJSON
	if code := get(t, h, "/api/schematic/0", &s); code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if !strings.HasPrefix(s.SVG, "<svg") || s.Width <= 0 || s.Cloud != -1 {
		t.Errorf("svg %.40q, width %d, cloud %d", s.SVG, s.Width, s.Cloud)
	}
	// An instance knows its node, and its pins their nets.
	buf := objectNamed(s, "u_buf")
	if buf == nil || buf.Kind != "instance" || buf.Node < 0 || opts.Tree.All[buf.Node].Name != "u_buf" {
		t.Fatalf("u_buf = %+v", buf)
	}
	if len(buf.In) != 1 || buf.In[0].Name != "a" || s.Nets[buf.In[0].Net].Name != "held" {
		t.Errorf("u_buf's pins = %+v", buf.In)
	}
	// The net held is driven by the flop held and goes to u_buf.
	held := s.Nets[buf.In[0].Net]
	if len(held.Drivers) != 1 || s.Objects[held.Drivers[0].Obj].Name != "held" || !held.Drivers[0].Out {
		t.Errorf("held's drivers = %+v", held.Drivers)
	}
	// A port has its direction and its info.
	limit := objectNamed(s, "limit")
	if limit == nil || limit.Kind != "port" || limit.Dir != "in" || len(limit.Out) != 1 {
		t.Errorf("limit = %+v", limit)
	}
	if !slices.Contains(limit.Info, [2]string{"width", "8 bits"}) {
		t.Errorf("limit's info = %q", limit.Info)
	}
	// Logic can be opened, and has its source.
	assign := objectNamed(s, "assign")
	if assign == nil || assign.Cell < 0 || assign.Source == nil || assign.Source.From != 16 ||
		!strings.Contains(assign.Source.Lines[0], "assign hit") {
		t.Fatalf("assign = %+v", assign)
	}
	var g schematicJSON
	if code := get(t, h, "/api/schematic/0?cloud="+strconv.Itoa(assign.Cell), &g); code != http.StatusOK {
		t.Fatalf("cloud: status %d", code)
	}
	if g.CloudName != "assign" || g.Source == nil || objectNamed(g, "==") == nil || objectNamed(g, "hit") == nil {
		t.Errorf("gates = %+v", g.Objects)
	}
	// Only logic opens.
	flop := slices.IndexFunc(opts.Tree.All[0].Schematic().Cells, func(c *hier.Cell) bool { return c.Kind == hier.CellFlop })
	if code := get(t, h, "/api/schematic/0?cloud="+strconv.Itoa(flop), nil); flop < 0 || code != http.StatusNotFound {
		t.Errorf("a flop's gates: status %d", code)
	}
	for _, path := range []string{"/api/schematic/99", "/api/schematic/x", "/api/schematic/0?cloud=-2", "/api/schematic/0?cloud=99"} {
		if code := get(t, h, path, nil); code == http.StatusOK {
			t.Errorf("%s: status %d", path, code)
		}
	}
}

func TestTrace(t *testing.T) {
	opts := schOptions(t)
	h := newHandler(opts, true)
	// shown is driven from inside u_buf, by its logic's output.
	var tr traceJSON
	if code := get(t, h, "/api/trace/0?to=driver&net=shown", &tr); code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if len(tr.Ends) != 1 {
		t.Fatalf("driver of shown: %+v", tr.Ends)
	}
	e := tr.Ends[0]
	if opts.Tree.All[e.Node].Path != "sch_top.u_buf" || e.Pin != -1 || e.Net != "y" || e.Name != "always_comb.y" {
		t.Errorf("driver of shown: %+v", e)
	}
	// The end finds its object in that node's schematic.
	var s schematicJSON
	get(t, h, "/api/schematic/"+strconv.Itoa(e.Node), &s)
	found := false
	for _, o := range s.Objects {
		if o.Cell == e.Cell && o.Kind == "logic" {
			found = true
		}
	}
	if !found {
		t.Errorf("no object for cell %d", e.Cell)
	}
	// count reaches the logic in both copies of the generate loop.
	if code := get(t, h, "/api/trace/0?to=loads&net=count", &tr); code != http.StatusOK || !tr.Complete || len(tr.Ends) != 5 {
		t.Errorf("loads of count: %d %+v", code, tr)
	}
	// A port end has its port index, which a port object carries too.
	get(t, h, "/api/trace/0?to=driver&net=clk", &tr)
	get(t, h, "/api/schematic/0", &s)
	if p := objectNamed(s, "clk"); len(tr.Ends) != 1 || p == nil || tr.Ends[0].Port != p.Port || p.Port < 0 {
		t.Errorf("clk: %+v, port object %+v", tr.Ends, p)
	}
	if code := get(t, h, "/api/trace/0?to=up&net=clk", &tr); code != http.StatusBadRequest {
		t.Errorf("bad to: status %d", code)
	}
}

func TestBlackBoxes(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Files:   []string{filepath.Join("..", "hier", "testdata", "sch_blackbox.sv")},
		LibDirs: []string{filepath.Join("..", "hier", "testdata", "lib")},
	})
	if err != nil {
		t.Fatal(err)
	}
	tr := hier.Build(res.Design, res.LibFiles...)
	h := newHandler(Options{Tree: tr, Result: res, Theme: config.Default().Theme}, true)
	var in infoJSON
	get(t, h, "/api/info", &in)
	if in.Unresolved != 5 || in.Theme["macro"] != "" || in.Theme["unresolved"] != "" {
		t.Errorf("info = %+v", in)
	}
	var tj treeJSON
	get(t, h, "/api/tree", &tj)
	var macros, boxes int
	for _, v := range tj.Tone {
		switch v {
		case "macro":
			macros++
		case "unresolved":
			boxes++
		}
	}
	if macros != 1 || boxes != 5 {
		t.Errorf("tones = %v", tj.Tone)
	}
	var n nodeJSON
	get(t, h, "/api/node/1", &n)
	if n.Name != "u_cell" || n.Tone != "unresolved" || n.Module != "cellx" {
		t.Errorf("node 1 = %+v", n)
	}
	var s schematicJSON
	get(t, h, "/api/schematic/0", &s)
	if !strings.Contains(s.SVG, "inst unresolved") || !strings.Contains(s.SVG, "inst macro") {
		t.Errorf("svg lacks the tone classes")
	}
	if strings.Count(s.SVG, `class="box inner"`) != 1 {
		t.Errorf("want one doubled border, for the library cell")
	}
}

func TestSearchPatternAndDrawing(t *testing.T) {
	h := newHandler(options(t), true)
	var nodes searchJSON[int]
	get(t, h, "/api/search?q=%5Eu_f.*t%24", &nodes) // ^u_f.*t$
	if len(nodes.Matches) != 1 {
		t.Errorf("pattern found %v", nodes.Matches)
	}
	get(t, h, "/api/search?q=%5Eu_f.*t%24&literal=1", &nodes)
	if len(nodes.Matches) != 0 {
		t.Errorf("literal found %v", nodes.Matches)
	}
	var found []matchJSON
	search := func(url string) {
		var out searchJSON[matchJSON]
		get(t, h, url, &out)
		found = out.Matches
	}
	search("/api/search?q=u_fast&node=0&cloud=-1")
	if len(found) != 1 || found[0].Obj < 0 || found[0].Net != -1 {
		t.Errorf("drawing search found %+v", found)
	}
	search("/api/search?q=u_fast&node=1&cloud=-1")
	if len(found) != 0 {
		t.Errorf("another drawing found %+v", found)
	}
	for _, bad := range []string{"/api/search?q=a&node=999", "/api/search?q=a&node=0&cloud=999"} {
		if code := get(t, h, bad, nil); code != http.StatusNotFound {
			t.Errorf("%s: status %d", bad, code)
		}
	}
}

func TestFind(t *testing.T) {
	h := newHandler(options(t), true)
	var f foundJSON
	// The design, asking until it has all been read.
	for range 100 {
		get(t, h, "/api/find?q=ufast", &f)
		if f.Indexed == f.Nodes {
			break
		}
	}
	if f.Indexed != f.Nodes || len(f.Items) == 0 || f.Items[0].Label != "u_fast" || f.Items[0].Kind != "instance" {
		t.Errorf("design: %+v", f)
	}
	// One schematic lists only what it shows.
	get(t, h, "/api/find?q=&node=0&cloud=-1", &f)
	if f.Total == 0 || f.Total != f.Of {
		t.Errorf("schematic: %+v", f)
	}
	for _, it := range f.Items {
		if it.Where != "top" && !strings.HasPrefix(it.Where, "top.g[") {
			t.Errorf("from elsewhere: %+v", it)
		}
	}
	for _, bad := range []string{"/api/find?node=999", "/api/find?node=0&cloud=999"} {
		if code := get(t, h, bad, nil); code != http.StatusNotFound {
			t.Errorf("%s: status %d", bad, code)
		}
	}
}

func TestSearchFilters(t *testing.T) {
	opts := options(t)
	opts.Exclude, _ = hier.KindsNamed([]string{"instance"})
	h := newHandler(opts, true)
	var nodes searchJSON[int]
	// %2B is "+".
	get(t, h, "/api/search?q=u_fast", &nodes)
	if len(nodes.Matches) != 0 {
		t.Errorf("excluded instances found: %v", nodes.Matches)
	}
	get(t, h, "/api/search?q=%2Binstance+u_fast", &nodes)
	if len(nodes.Matches) != 1 {
		t.Errorf("+instance: %+v", nodes)
	}
	get(t, h, "/api/search?q=%2Bnet+u_fast", &nodes)
	if len(nodes.Matches) != 0 || nodes.Problem != "Not found: "+hier.NoNodes {
		t.Errorf("+net: %+v", nodes)
	}
	var drawn searchJSON[matchJSON]
	get(t, h, "/api/search?q=-p+u_fast&node=0&cloud=-1", &drawn)
	if len(drawn.Matches) != 0 || drawn.Problem != "-p: port or pin?" {
		t.Errorf("-p: %+v", drawn)
	}
	var f foundJSON
	for range 100 { // until the design has all been read
		get(t, h, "/api/find?q=%2Binstance", &f)
		if f.Indexed == f.Nodes {
			break
		}
	}
	if f.Note != "only instance" || f.Total == 0 || f.Total >= f.Of {
		t.Errorf("picker +instance: %+v", f)
	}
	for _, it := range f.Items {
		if it.Kind != "instance" {
			t.Errorf("+instance listed %+v", it)
		}
	}
}

func TestVHDLTone(t *testing.T) {
	dir := filepath.Join("..", "design", "testdata", "vhdl")
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join(dir, "mixed.sv"), filepath.Join(dir, "inv.vhd")},
	})
	if err != nil {
		t.Fatal(err)
	}
	h := newHandler(Options{Tree: hier.Build(res.Design, res.LibFiles...), Result: res}, true)
	var n struct {
		Tone string `json:"tone"`
	}
	get(t, h, "/api/node/1", &n)
	if n.Tone != "vhdl" {
		t.Errorf("tone %q", n.Tone)
	}
}
