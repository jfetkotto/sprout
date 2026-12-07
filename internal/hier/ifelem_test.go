package hier

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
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
		check(net+" drivers", drivers[net], net)
		check(net+" loads", loads[net], "la_out["+k+"]", "u_Slaves")
	}
	check("downInt drivers", drivers["downInt"])
	check("downInt loads", loads["downInt"])
	// The elements of an array port are on the port's net.
	check("down loads", loads["down"], "la_out[0]", "la_out[1]")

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

// An interface carries signals both ways, so what both reads and drives one is
// not drawn as its driver: it is with the instances on it, its pin two-way.
// What only reads or only drives it keeps its side.
func TestSchematicInterfaceDirections(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("testdata", "sch_ifelem.sv")},
		Tops:  []string{"ifelem_root"},
	})
	if err != nil {
		t.Fatal(err)
	}
	nodes := map[string]*Node{}
	for _, c := range Build(res.Design).Roots[0].Children {
		nodes[c.Name] = c
	}
	// side is where a cell has a net: "in", "two-way" or "out".
	side := func(s *Schematic, cell, net string) string {
		t.Helper()
		var got []string
		for _, c := range s.Cells {
			if c.Name != cell {
				continue
			}
			for _, p := range c.In {
				if slices.Contains(p.Nets, net) {
					if p.Interface {
						got = append(got, "two-way")
					} else {
						got = append(got, "in")
					}
				}
			}
			for _, p := range c.Out {
				if slices.Contains(p.Nets, net) {
					got = append(got, "out")
				}
			}
		}
		return strings.Join(got, "+")
	}
	check := func(s *Schematic, cell, net, want string) {
		t.Helper()
		if got := side(s, cell, net); got != want {
			t.Errorf("%s on %s: %q, want %q", cell, net, got, want)
		}
	}

	m := nodes["u_Master"].Schematic()
	for _, k := range []string{"0", "1"} {
		check(m, "la_out["+k+"]", "downInt["+k+"]", "two-way")
		check(m, "la_out["+k+"]", "down", "two-way")
		check(m, "u_Slaves", "downInt["+k+"]", "two-way")
	}

	d := nodes["u_Dirs"].Schematic()
	check(d, "assign", "both", "two-way")
	check(d, "la_both", "both", "two-way")
	check(d, "la_write", "wr", "out")
	check(d, "la_read", "rd", "in")
	for _, c := range d.Cells {
		if c.Name != "la_both" {
			continue
		}
		// Inside, each assign has one direction and the block's port both.
		in := c.Node.Schematic()
		if p := c.Node.port("both"); p == nil || p.Dir != InOut {
			t.Errorf("la_both's port: %+v", p)
		}
		var sides []string
		for _, x := range in.Cells {
			sides = append(sides, side(in, x.Name, "both"))
		}
		if len(in.Cells) != 2 || !strings.Contains(strings.Join(sides, " "), "out") {
			t.Errorf("inside la_both: %q", sides)
		}
	}
	// A vector that logic both reads and drives is still its output.
	p := nodes["u_Procs"].Schematic()
	for _, c := range p.Cells {
		for _, pin := range c.In {
			if pin.Interface && c.Kind != CellInstance && c.Kind != CellBlock {
				t.Errorf("%s: unexpected two-way pin %s", c.Name, pin.Name)
			}
		}
	}
}
