package hier

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jfetkotto/sprout/internal/design"
)

func schTree(t *testing.T) *Tree {
	t.Helper()
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("testdata", "sch.sv")},
		Tops:  []string{"sch_top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return Build(res.Design)
}

func cellNamed(s *Schematic, kind CellKind, name string) *Cell {
	for _, c := range s.Cells {
		if c.Kind == kind && c.Name == name {
			return c
		}
	}
	return nil
}

func pinNets(pins []Pin) map[string][]string {
	out := map[string][]string{}
	for _, p := range pins {
		out[p.Name] = p.Nets
	}
	return out
}

func TestSchematic(t *testing.T) {
	s := schTree(t).Roots[0].Schematic()
	var ports []string
	for _, p := range s.Ports {
		ports = append(ports, p.Name)
	}
	if !slices.Equal(ports, []string{"clk", "rst_n", "en", "limit", "hit", "shown"}) {
		t.Errorf("ports = %q", ports)
	}
	if s.Ports[3].Bits != 8 || s.Ports[3].Dir != In || s.Ports[4].Dir != Out {
		t.Errorf("limit, hit = %+v, %+v", s.Ports[3], s.Ports[4])
	}

	// count has next-state logic, as it adds and has an enable.
	count := cellNamed(s, CellFlop, "count")
	if count == nil || count.Bits != 8 {
		t.Fatalf("count flop = %+v", count)
	}
	in := pinNets(count.In)
	if !slices.Equal(in["D"], []string{"count next"}) || !slices.Equal(in[">"], []string{"clk"}) ||
		!slices.Equal(in["R"], []string{"rst_n"}) || !count.In[1].Clock {
		t.Errorf("count pins = %+v", count.In)
	}
	next := cellNamed(s, CellLogic, "next state")
	if next == nil || !slices.Equal(pinNets(next.In)["en"], []string{"en"}) ||
		!slices.Equal(pinNets(next.In)["count"], []string{"count"}) {
		t.Fatalf("next state = %+v", next)
	}
	if _, ok := pinNets(next.In)["rst_n"]; ok {
		t.Error("the asynchronous reset should go to R, not the logic")
	}

	// held only copies count: no logic, D is count itself, and no reset.
	held := cellNamed(s, CellFlop, "held")
	if held == nil || !slices.Equal(pinNets(held.In)["D"], []string{"count"}) || len(held.In) != 2 {
		t.Errorf("held = %+v", held)
	}

	hit := cellNamed(s, CellLogic, "assign")
	if hit == nil || !slices.Equal(pinNets(hit.Out)["hit"], []string{"hit"}) ||
		len(hit.In) != 2 {
		t.Errorf("assign = %+v", hit)
	}

	buf := cellNamed(s, CellInstance, "u_buf")
	if buf == nil || buf.Label != "sch_buf" || buf.Node == nil ||
		!slices.Equal(pinNets(buf.In)["a"], []string{"held"}) || !slices.Equal(pinNets(buf.Out)["y"], []string{"shown"}) {
		t.Errorf("u_buf = %+v", buf)
	}

	// Inside the child: its own ports and an always_comb cloud.
	inner := buf.Node.Schematic()
	if len(inner.Ports) != 2 || cellNamed(inner, CellLogic, "always_comb") == nil {
		t.Errorf("u_buf inside = %+v", inner)
	}
}

func TestSchematicBlock(t *testing.T) {
	// A generate block's pins are the signals of the parent it reads and
	// drives.
	s := schTree(t).Roots[0].Schematic()
	g := cellNamed(s, CellBlock, "g[1]")
	if g == nil || g.Node == nil {
		t.Fatalf("no g[1] in %+v", s.Cells)
	}
	if !slices.Equal(pinNets(g.In)["count"], []string{"count"}) || !slices.Equal(pinNets(g.Out)["dup"], []string{"dup"}) {
		t.Errorf("g[1] pins: in %+v, out %+v", g.In, g.Out)
	}
}
