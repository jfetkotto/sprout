package hier

import (
	"strings"
	"testing"
)

func TestParseQuery(t *testing.T) {
	pins, err := KindsNamed([]string{"pin"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		typed, text, showing, bad string
		exclude                   Kinds
	}{
		{typed: "clk", text: "clk"},
		{typed: "-pin -net clk", text: "clk", showing: "without net, pin"},
		{typed: "+port +net clk", text: "clk", showing: "only port, net"},
		{typed: "+net", showing: "only net"},
		{typed: "-pi -n clk", text: "clk", showing: "without net, pin"},
		{typed: "+ins x y", text: "x y", showing: "only instance"},
		{typed: "+net  -net x", text: "x", showing: "no kinds"},
		// The settings' exclusions, and what overrides them.
		{typed: "clk", exclude: pins, text: "clk", showing: "without pin"},
		{typed: "-net clk", exclude: pins, text: "clk", showing: "without net, pin"},
		{typed: "+pin clk", exclude: pins, text: "clk", showing: "only pin"},
		{typed: "+all clk", exclude: pins, text: "clk"},
		{typed: "+all -net clk", exclude: pins, text: "clk", showing: "without net"},
		// Filters that cannot be read filter nothing.
		{typed: "-p clk", text: "clk", bad: "-p: port or pin?"},
		{typed: "+i", bad: "+i: instance or interface?"},
		{typed: "-", bad: "-: which kind?"},
		// Anything else is searched for as written.
		{typed: "-?x", text: "-?x"},
		{typed: "g[0-9]", text: "g[0-9]"},
		{typed: "u_+alu", text: "u_+alu"},
		{typed: "+nets x", text: "+nets x"},
		{typed: "x -pin", text: "x -pin"},
		{typed: "-n u_+alu", text: "u_+alu", showing: "without net"},
	} {
		q, bad := ParseQuery(c.typed, c.exclude)
		if q.Text != c.text || q.Showing() != c.showing || bad != c.bad {
			t.Errorf("%q: text %q, showing %q, bad %q; want %q, %q, %q",
				c.typed, q.Text, q.Showing(), bad, c.text, c.showing, c.bad)
		}
	}
	if _, err := KindsNamed([]string{"pins"}); err == nil || !strings.Contains(err.Error(), "register") {
		t.Errorf("unknown kind: %v", err)
	}
}

func TestFilteredSearches(t *testing.T) {
	tr := schTree(t)
	x := NewIndex(tr)
	for !x.Step(0) {
	}
	find := func(typed string) map[ItemKind]int {
		q, _ := ParseQuery(typed, 0)
		best, total := Rank(x.Items(), q, len(x.Items()))
		out := map[ItemKind]int{}
		for _, it := range best {
			out[it.Kind]++
		}
		if len(best) != total {
			t.Errorf("%q: %d of %d", typed, len(best), total)
		}
		return out
	}
	if got := find("+net"); len(got) != 1 || got[ItemNet] == 0 {
		t.Errorf("+net: %v", got)
	}
	if got := find("+port +register count"); got[ItemRegister] != 1 || got[ItemNet] != 0 {
		t.Errorf("+port +register count: %v", got)
	}
	// "+" makes a pattern, but not a filter's: this stays fuzzy.
	if got := find("+instance ubf"); got[ItemInstance] != 1 {
		t.Errorf("+instance ubf: %v", got)
	}
	if got := find("-pin -net"); got[ItemPin]+got[ItemNet] != 0 || got[ItemPort] == 0 {
		t.Errorf("-pin -net: %v", got)
	}
	q, _ := ParseQuery("+block", 0)
	for _, i := range tr.Find(q.NodeMatcher()) {
		if tr.All[i].Kind != Block {
			t.Errorf("+block found %s", tr.All[i].Path)
		}
	}
	if q, _ := ParseQuery("+net clk", 0); q.WantsNodes() || len(tr.Find(q.NodeMatcher())) != 0 {
		t.Error("+net found nodes")
	}
}
