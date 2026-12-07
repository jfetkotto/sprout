package hier

import (
	"slices"
	"testing"
)

func nodeAt(t *testing.T, tr *Tree, path string) *Node {
	t.Helper()
	for _, n := range tr.All {
		if n.Path == path {
			return n
		}
	}
	t.Fatalf("no node %s", path)
	return nil
}

func endNames(es []End) []string {
	var out []string
	for _, e := range es {
		out = append(out, e.Node.Path+": "+e.Name())
	}
	return out
}

func TestDriver(t *testing.T) {
	tr := schTree(t)
	top := tr.Roots[0]
	// Within the node: count is driven by its flop.
	if e, ok := top.Driver("count"); !ok || e.Node != top || e.Name() != "count.Q" {
		t.Errorf("count: %v %s", ok, e.Name())
	}
	// Up: a in u_buf comes from held, through u_buf's pin a in the top.
	buf := nodeAt(t, tr, "sch_top.u_buf")
	if e, ok := buf.Driver("a"); !ok || e.Node != top || e.Name() != "held.Q" {
		t.Errorf("a in u_buf: %v %s: %s", ok, e.Node.Path, e.Name())
	}
	// Down: shown comes out of u_buf, from the logic inside it.
	if e, ok := top.Driver("shown"); !ok || e.Node != buf || e.Cell == nil || e.Cell.Kind != CellLogic {
		t.Errorf("shown: %v %s: %s", ok, e.Node.Path, e.Name())
	}
	// A port of the top is as far as it goes.
	if e, ok := top.Driver("clk"); !ok || e.Name() != "port clk" {
		t.Errorf("clk: %v %s", ok, e.Name())
	}
	// Nothing drives an unknown net.
	if _, ok := top.Driver("nothing"); ok {
		t.Error("nothing has a driver")
	}
}

func TestLoads(t *testing.T) {
	tr := schTree(t)
	top := tr.Roots[0]
	ends, complete := top.Loads("count", 100)
	names := endNames(ends)
	if !complete {
		t.Error("incomplete")
	}
	// It stops at the generate blocks' pins rather than going in.
	want := []string{"sch_top: held.D", "sch_top: always_ff logic, line 12", "sch_top: assign, line 16", "sch_top: g[0].count", "sch_top: g[1].count"}
	if !slices.Equal(names, want) {
		t.Errorf("count reaches %v", names)
	}
	// From inside a block, the signal of the parent's it reads goes on
	// to the parent's loads.
	g0 := nodeAt(t, tr, "sch_top.g[0]")
	ends, _ = g0.Loads("count", 100)
	if got := endNames(ends); !slices.Contains(got, "sch_top.g[0]: u.a") || !slices.Contains(got, "sch_top: held.D") {
		t.Errorf("count in g[0]: %v", got)
	}
	// Up: y in u_buf goes out to shown, an output of the top.
	buf := nodeAt(t, tr, "sch_top.u_buf")
	ends, _ = buf.Loads("y", 100)
	if got := endNames(ends); !slices.Equal(got, []string{"sch_top: port shown"}) {
		t.Errorf("y in u_buf: %v", got)
	}
	// The limit stops it.
	if ends, complete := top.Loads("count", 2); len(ends) != 2 || complete {
		t.Errorf("limit 2: %d ends, complete %v", len(ends), complete)
	}
}
