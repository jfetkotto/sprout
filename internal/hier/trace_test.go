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
	// It reaches the logic inside both copies of sch_buf in the generate
	// loop, not the blocks or the instances' pins.
	inside := 0
	for _, e := range ends {
		if e.Node.Path != "sch_top" && e.Cell != nil && e.Cell.Kind == CellLogic {
			inside++
		}
		if e.Cell != nil && (e.Cell.Kind == CellBlock || e.Cell.Kind == CellInstance) {
			t.Errorf("stopped at %s", e.Name())
		}
	}
	if inside != 2 {
		t.Errorf("count reaches %v", names)
	}
	if !slices.Contains(names, "sch_top: held.D") {
		t.Errorf("count misses held: %v", names)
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
