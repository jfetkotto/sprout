package hier

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jfetkotto/sprout/internal/design"
)

// netUsers are the cells driving and reading each net of a schematic.
func netUsers(s *Schematic) (drivers, loads map[string][]string) {
	drivers, loads = map[string][]string{}, map[string][]string{}
	for _, c := range s.Cells {
		for _, p := range c.Out {
			for _, n := range p.Nets {
				drivers[n] = addAll(drivers[n], []string{c.Name})
			}
		}
		for _, p := range c.In {
			for _, n := range p.Nets {
				loads[n] = addAll(loads[n], []string{c.Name})
			}
		}
	}
	return drivers, loads
}

// A select of an element of an array of interfaces with a constant index is on
// the element's own net, beside the element instance and its other users.
func TestSchematicInterfaceElementSelects(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("testdata", "sch_ifelem.sv")},
		Tops:  []string{"ifelem_root"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range res.Diagnostics {
		t.Errorf("diagnostic: %v", d)
	}
	nodes := map[string]*Node{}
	for _, c := range Build(res.Design).Roots[0].Children {
		nodes[c.Name] = c
	}
	check := func(what string, got []string, want ...string) {
		t.Helper()
		g := slices.Clone(got)
		slices.Sort(g)
		slices.Sort(want)
		if !slices.Equal(g, want) {
			t.Errorf("%s: %q, want %q", what, g, want)
		}
	}

	drivers, loads := netUsers(nodes["u_Master"].Schematic())
	for _, k := range []string{"0", "1"} {
		net := "downInt[" + k + "]"
		check(net+" drivers", drivers[net], net, "la_out["+k+"]")
		check(net+" loads", loads[net], "u_Slaves")
	}
	check("downInt drivers", drivers["downInt"])
	check("downInt loads", loads["downInt"])
	// The elements of an array port are on the port's net.
	check("down drivers", drivers["down"], "la_out[0]", "la_out[1]")

	s := nodes["u_Procs"].Schematic()
	drivers, loads = netUsers(s)
	check("bus[1] drivers", drivers["bus[1]"], "bus[1]", "always_comb")
	// The flop of bus[0].req is on the element it is part of.
	check("bus[0] drivers", drivers["bus[0]"], "bus[0]")
	check("bus[0] loads", loads["bus[0]"], "assign", "held")
	// An index that is not constant stays on the array.
	check("bus loads", loads["bus"], "always_comb")
	check("bus drivers", drivers["bus"])
	// A module's instance array is not an interface's.
	check("u drivers", drivers["u"], "assign")
	check("u[0] drivers", drivers["u[0]"])
	for _, net := range []string{"grid[0][0]", "grid[0][1]", "grid[1][0]", "grid[1][1]"} {
		check(net+" drivers", drivers[net], net, "la_i["+net[5:6]+"]")
	}
	flops := map[string]*Cell{}
	for _, c := range s.Cells {
		if c.Kind == CellFlop {
			flops[c.Name] = c
		}
	}
	for name, want := range map[string]string{"held": "bus[0]", "bus[0]": "bus[1]"} {
		f := flops[name]
		if f == nil {
			t.Errorf("no flop %s among %v", name, flops)
			continue
		}
		check(name+" clock", pinNets(f.In)[">"], want)
	}
	// A block's own array is not a pin of the block, though its name is also
	// one outside.
	own := cellNamed(s, CellBlock, "la_own")
	if own == nil {
		t.Fatal("no la_own")
	}
	for _, p := range own.Out {
		t.Errorf("la_own: unexpected output pin %s", p.Name)
	}
}
