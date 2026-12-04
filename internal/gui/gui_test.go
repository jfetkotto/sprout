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
	if !slices.Equal(n.Params, []paramJSON{{"W", "4", true}}) ||
		!slices.Equal(n.Localparams, []paramJSON{{"W2", "8", false}}) {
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
	get(t, h, "/api/search?q=leaf", &found)
	if !slices.Equal(found, []int{2, 4, 6, 7}) {
		// The three u_leaf, and u_fast by its module.
		t.Errorf("leaf = %v", found)
	}
	get(t, h, "/api/search?q=g%5B1%5D.u", &found)
	if !slices.Equal(found, []int{4}) {
		t.Errorf("g[1].u = %v", found)
	}
	get(t, h, "/api/search?q=", &found)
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
