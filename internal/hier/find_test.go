package hier

import (
	"slices"
	"testing"
	"time"
)

func describe(items []Item) []string {
	var out []string
	for _, i := range items {
		out = append(out, i.Kind.String()+" "+i.Path())
	}
	return out
}

func TestIndex(t *testing.T) {
	tr := schTree(t)
	x := NewIndex(tr)
	steps := 1
	for !x.Step(0) { // a node at a time
		steps++
	}
	done, total := x.Progress()
	if steps != len(tr.All) || done != total {
		t.Errorf("%d steps, %d of %d", steps, done, total)
	}
	all := describe(x.Items())
	for _, want := range []string{
		"instance sch_top", "instance sch_top.u_buf", "block sch_top.g[0]", "instance sch_top.g[0].u",
		"port sch_top.clk", "net sch_top.count", "register sch_top.count",
		"pin sch_top.u_buf.a", "port sch_top.u_buf.a",
	} {
		if !slices.Contains(all, want) {
			t.Errorf("index lacks %q: %v", want, all)
		}
	}
	// Reading the design keeps no schematics of instances. (A block's is
	// built, and kept, to find the pins of the box its parent draws.)
	for _, n := range tr.All {
		if n.sch != nil && n.Kind != Block {
			t.Errorf("%s kept its schematic", n.Path)
		}
	}
	// One schematic's items are what it shows, and nothing below.
	here := describe(Items(tr.Roots[0], tr.Roots[0].Schematic()))
	if !slices.Contains(here, "instance sch_top.u_buf") || slices.Contains(here, "port sch_top.u_buf.a") {
		t.Errorf("items of sch_top: %v", here)
	}
}

func TestRank(t *testing.T) {
	tr := schTree(t)
	x := NewIndex(tr)
	x.Step(time.Minute)
	first := func(q string) string {
		best, _ := Rank(x.Items(), Query{Text: q}, 10)
		if len(best) == 0 {
			return ""
		}
		return describe(best[:1])[0]
	}
	for query, want := range map[string]string{
		"ubuf":            "instance sch_top.u_buf", // letters apart
		"schbuf":          "instance sch_top.u_buf", // by module
		"cnt":             "register sch_top.count", // and the net after it
		"toplim":          "port sch_top.limit",     // across the path
		"^lim":            "port sch_top.limit",
		"nothing_like_it": "",
	} {
		if got := first(query); got != want {
			t.Errorf("%q first = %q, want %q", query, got, want)
		}
	}
	// Patterns, one with a path and one that is also a literal name.
	for query, want := range map[string]string{
		`u_buf\.a$`: "port sch_top.u_buf.a",
		"g[0].u":    "instance sch_top.g[0].u",
	} {
		best, _ := Rank(x.Items(), Query{Text: query}, 100)
		if !slices.Contains(describe(best), want) {
			t.Errorf("%q found %v, want %q among them", query, describe(best), want)
		}
	}
	best, total := Rank(x.Items(), Query{Text: ""}, 3)
	if len(best) != 3 || total != len(x.Items()) {
		t.Errorf("empty query: %d of %d", len(best), total)
	}
	// Splitting the work gives what one pass does.
	var many []Item
	for len(many) < 25000 {
		many = append(many, x.Items()...)
	}
	small, n := Rank(x.Items(), Query{Text: "count"}, 5)
	big, m := Rank(many, Query{Text: "count"}, 5)
	if describe(big[:1])[0] != describe(small[:1])[0] || m != n*len(many)/len(x.Items()) {
		t.Errorf("split: %v (%d), whole: %v (%d)", describe(big), m, describe(small), n)
	}
}
