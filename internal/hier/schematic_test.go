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

	// count has always_ff logic, as it adds and has an enable.
	count := cellNamed(s, CellFlop, "count")
	if count == nil || count.Bits != 8 {
		t.Fatalf("count flop = %+v", count)
	}
	in := pinNets(count.In)
	if !slices.Equal(in["D"], []string{"count D"}) || !slices.Equal(in[">"], []string{"clk"}) ||
		!slices.Equal(in["R"], []string{"rst_n"}) || !count.In[1].Clock {
		t.Errorf("count pins = %+v", count.In)
	}
	// It is clocked on posedge clk and reset on negedge rst_n: only the
	// reset has a bubble.
	if count.In[1].Inverted || !count.In[2].Inverted {
		t.Errorf("count's clock and reset inverted: %v, %v", count.In[1].Inverted, count.In[2].Inverted)
	}
	next := cellNamed(s, CellLogic, "always_ff logic")
	if next == nil || !slices.Equal(pinNets(next.In)["en"], []string{"en"}) ||
		!slices.Equal(pinNets(next.In)["count"], []string{"count"}) {
		t.Fatalf("always_ff logic = %+v", next)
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
	// Inside, the same signals are its ports, so they are drawn from the edge.
	ports := map[string]PinDir{}
	for _, p := range g.Node.Schematic().Ports {
		ports[p.Name] = p.Dir
	}
	if d, ok := ports["count"]; !ok || d != In {
		t.Errorf("g[1] port count = %v, %v (ports %v)", d, ok, ports)
	}
	if d, ok := ports["dup"]; !ok || d != Out {
		t.Errorf("g[1] port dup = %v, %v (ports %v)", d, ok, ports)
	}
	// A net from outside is driven where the parent drives it.
	if e, ok := g.Node.Driver("count"); !ok || e.Node != g.Node.Parent {
		t.Errorf("count in g[1]: driver %v, %v", e.Name(), ok)
	}
}

func gateLabels(s *Schematic) []string {
	var out []string
	for _, c := range s.Cells {
		out = append(out, c.Label)
	}
	return out
}

func TestLogic(t *testing.T) {
	s := schTree(t).Roots[0].Schematic()

	// assign hit = (count == limit): one comparator.
	hit := cellNamed(s, CellLogic, "assign")
	g := hit.Logic()
	if !slices.Equal(gateLabels(g), []string{"=="}) {
		t.Errorf("assign gates = %q", gateLabels(g))
	}
	var ports []string
	for _, p := range g.Ports {
		ports = append(ports, p.Name)
	}
	if !slices.Equal(ports, []string{"count", "limit", "hit"}) {
		t.Errorf("assign ports = %q", ports)
	}
	if out := g.Ports[2]; out.NetName() != g.Cells[0].Out[0].Nets[0] {
		t.Errorf("hit is wired to %q, not the comparator", out.NetName())
	}
	if from, to := hit.SourceLines(); from != 16 || to != 16 {
		t.Errorf("assign source lines %d-%d", from, to)
	}

	// count's always_ff logic leaves out the reset branch: count + 1, chosen
	// by en.
	next := cellNamed(s, CellLogic, "always_ff logic")
	labels := gateLabels(next.Logic())
	slices.Sort(labels)
	if !slices.Equal(labels, []string{"+", "1'b1", "mux"}) {
		t.Errorf("always_ff logic gates = %q", labels)
	}
	if from, to := next.SourceLines(); from != 12 || to != 14 {
		t.Errorf("always_ff logic source lines %d-%d", from, to)
	}

	// Only logic has gates.
	if cellNamed(s, CellFlop, "count").Logic() != nil {
		t.Error("a flop has gates")
	}
}

func TestLogicShapes(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("testdata", "logic.sv")},
		Tops:  []string{"logic_top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := Build(res.Design).Roots[0].Schematic()
	var clouds []*Cell
	for _, c := range s.Cells {
		if c.Kind == CellLogic {
			clouds = append(clouds, c)
		}
	}
	if len(clouds) != 3 {
		t.Fatalf("%d clouds", len(clouds))
	}

	// The case is one multiplexer; a | b | 8'hff is one gate of three.
	g := clouds[0].Logic()
	var mux, or *Cell
	for _, c := range g.Cells {
		switch c.Label {
		case "mux":
			mux = c
		case "|":
			or = c
		}
	}
	if mux == nil || len(mux.In) != 4 || mux.In[0].Name != "S" || mux.In[3].Name != "default" {
		t.Errorf("case mux = %+v", mux)
	}
	if or == nil || len(or.In) != 3 {
		t.Errorf("or = %+v", or)
	}

	// {c, s} = a + b splits the sum.
	labels := gateLabels(clouds[1].Logic())
	if !slices.Equal(labels, []string{"+", "split"}) {
		t.Errorf("concat target gates = %q", labels)
	}
	var outs []string
	for _, p := range clouds[1].Logic().Ports {
		if p.Dir == Out {
			outs = append(outs, p.Name)
		}
	}
	if !slices.Equal(outs, []string{"c", "s"}) {
		t.Errorf("concat outputs = %q", outs)
	}

	// The loop is one box from a (and n) to n.
	if !slices.Contains(gateLabels(clouds[2].Logic()), "for") {
		t.Errorf("loop gates = %q", gateLabels(clouds[2].Logic()))
	}
}

// A flop clocked on a falling edge has its clock pin inverted.
func TestNegedgeClock(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("testdata", "regs.sv")},
		Tops:  []string{"regs"},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := Build(res.Design).Roots[0].Schematic()
	for name, want := range map[string]bool{"cnt": true, "a": false} {
		f := cellNamed(s, CellFlop, name)
		if f == nil || len(f.In) < 2 || !f.In[1].Clock || f.In[1].Inverted != want {
			t.Errorf("%s: %+v, want inverted %v", name, f, want)
		}
	}
}

// A port connected to an element of an interface array is on the element's
// own net, not on a port of the same interface type.
func TestSchematicInterfaceArray(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("testdata", "sch_ifarr.sv")},
		Tops:  []string{"arr_root"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range res.Diagnostics {
		t.Errorf("diagnostic: %v", d)
	}
	var top *Node
	for _, c := range Build(res.Design).Roots[0].Children {
		if c.Name == "t" {
			top = c
		}
	}
	if top == nil {
		t.Fatal("no t")
	}
	s := top.Schematic()
	want := map[string]string{"u1": "bus[1]", "u2": "bus[2]", "us": "single", "up": "p"}
	for name, net := range want {
		c := cellNamed(s, CellInstance, name)
		if c == nil {
			t.Errorf("%s: no cell", name)
			continue
		}
		if got := pinNets(c.In)["b"]; !slices.Equal(got, []string{net}) {
			t.Errorf("%s: pin b on %q, want %q", name, got, net)
		}
	}
	if c := cellNamed(s, CellInstance, "bus[1]"); c == nil || !slices.Equal(pinNets(c.Out)["bus[1]"], []string{"bus[1]"}) {
		t.Errorf("element cell bus[1] = %+v", c)
	}
}

// A generate block shows, as input pins, the interfaces from outside it that
// are used inside, through nested blocks too; one declared inside it is not
// a pin. An interface port used in a block is on the port's net.
func TestSchematicBlockInterfacePins(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("testdata", "sch_ifblock.sv")},
		Tops:  []string{"blk_root"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range res.Diagnostics {
		t.Errorf("diagnostic: %v", d)
	}
	var m *Node
	for _, c := range Build(res.Design).Roots[0].Children {
		if c.Name == "m" {
			m = c
		}
	}
	if m == nil {
		t.Fatal("no m")
	}
	s := m.Schematic()
	pinsOf := func(c *Cell) []string {
		var out []string
		for _, p := range c.In {
			if !p.Interface {
				t.Errorf("%s: pin %s is not marked as an interface", c.Name, p.Name)
			}
			out = append(out, p.Nets...)
		}
		slices.Sort(out)
		return out
	}
	want := map[string][]string{
		"gr[0]": {"grid[0][0]", "grid[0][1]"},
		"gr[1]": {"grid[1][0]", "grid[1][1]"},
		"pass":  {"single", "up"},
		"own":   nil,
	}
	for name, nets := range want {
		c := cellNamed(s, CellBlock, name)
		if c == nil {
			t.Errorf("%s: no block cell", name)
			continue
		}
		if got := pinsOf(c); !slices.Equal(got, nets) {
			t.Errorf("%s: interface pins %q, want %q", name, got, nets)
		}
	}
	// Inside the block the leaf is on the port's net too.
	pass := cellNamed(s, CellBlock, "pass").Node.Schematic()
	if got := pinNets(cellNamed(pass, CellInstance, "p").In)["b"]; !slices.Equal(got, []string{"up"}) {
		t.Errorf("pass.p: pin b on %q, want up", got)
	}
}

// A port that is an array of interfaces has one net per element on its pin;
// inside the module, anything reached through it is on the port's own net.
func TestSchematicInterfaceArrayPorts(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("testdata", "sch_ifports.sv")},
		Tops:  []string{"prt_top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range res.Diagnostics {
		t.Errorf("diagnostic: %v", d)
	}
	root := Build(res.Design).Roots[0]
	s := root.Schematic()
	whole := cellNamed(s, CellInstance, "whole")
	if got := pinNets(whole.In)["b"]; !slices.Equal(got, []string{"bus[3]", "bus[2]", "bus[1]", "bus[0]"}) || !whole.In[0].Interface {
		t.Errorf("whole: pin b on %q", got)
	}
	slice := cellNamed(s, CellInstance, "slice")
	if got := pinNets(slice.In)["p"]; !slices.Equal(got, []string{"grid[1][1]", "grid[1][0]"}) {
		t.Errorf("slice: pin p on %q", got)
	}

	inner := whole.Node.Schematic()
	if got := pinNets(cellNamed(inner, CellInstance, "l2").In)["b"]; !slices.Equal(got, []string{"b"}) {
		t.Errorf("whole.l2: pin b on %q, want the port b", got)
	}
	g1 := cellNamed(inner, CellBlock, "g[1]")
	if g1 == nil || !slices.Equal(pinNets(g1.In)["b"], []string{"b"}) {
		t.Errorf("whole.g[1] = %+v, want an interface pin on b", g1)
	}
	if got := pinNets(cellNamed(slice.Node.Schematic(), CellInstance, "l").In)["b"]; !slices.Equal(got, []string{"p"}) {
		t.Errorf("slice.l: pin b on %q, want the port p", got)
	}
}

// An interface array connected to an instance array gives each instance its
// own element, or its own part for an array port.
func TestSchematicInterfaceArraysAcrossInstanceArrays(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("testdata", "sch_ifports.sv")},
		Tops:  []string{"prt_copies"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range res.Diagnostics {
		t.Errorf("diagnostic: %v", d)
	}
	s := Build(res.Design).Roots[0].Schematic()
	want := map[string][]string{
		"u[3]": {"bus[3]"}, "u[0]": {"bus[0]"},
		"w[1]": {"grid[1][1]", "grid[1][0]"}, "w[0]": {"grid[0][1]", "grid[0][0]"},
	}
	for name, nets := range want {
		c := cellNamed(s, CellInstance, name)
		if c == nil || len(c.In) != 1 || !slices.Equal(c.In[0].Nets, nets) {
			t.Errorf("%s = %+v, want one pin on %q", name, c, nets)
		}
	}
}

func TestNetDeclaredWithValue(t *testing.T) {
	// "wire sum = a & b;" is a continuous assignment, so sum has a driver; a
	// variable's value is only its initial value.
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("testdata", "net_init.sv")},
		Tops:  []string{"ni_top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tr := Build(res.Design)
	top := tr.Roots[0]
	s := top.Schematic()
	assigns := 0
	for _, c := range s.Cells {
		if c.Kind == CellLogic && c.Name == "assign" {
			assigns++
			if g := c.Logic(); len(g.Ports) == 0 {
				t.Errorf("assign has no gates or ports: %+v", g)
			}
		}
	}
	if assigns != 1 {
		t.Errorf("assign cells = %d, want 1 (sum; seed is a variable)", assigns)
	}
	if e, ok := top.Driver("sum"); !ok || e.Cell == nil || e.Cell.Name != "assign" {
		t.Errorf("sum: driver %v, %v", e.Name(), ok)
	}
	// Inside the block, inner is driven by its own declaration and reads sum.
	var blk *Node
	for _, n := range tr.All {
		if n.Kind == Block {
			blk = n
		}
	}
	if e, ok := blk.Driver("inner"); !ok || e.Cell == nil || e.Cell.Name != "assign" {
		t.Errorf("inner: driver %v, %v", e.Name(), ok)
	}
}

func TestEveryWayOfDrivingANet(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("testdata", "drivers.sv")},
		Tops:  []string{"dr_top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	top := Build(res.Design).Roots[0]
	for net, want := range map[string]string{
		"g_and":    "and g1",      // a gate primitive (LRM 28.4)
		"g_buf":    "buf g2",      // its output is not its last terminal
		"tsk":      "always_comb", // a task's output argument (LRM 13.5)
		"plain":    "always_comb",
		"via_leaf": "u",
		"t_out":    "assign",
	} {
		ds := top.drivers(net)
		if len(ds) != 1 || ds[0].Cell == nil || ds[0].Cell.Name != want {
			t.Errorf("%s: drivers %v, want one from %s", net, endNames(ds), want)
		}
	}
	// A value at declaration is the initial value of a variable, not a driver.
	for _, net := range []string{"ini", "v_port"} {
		if ds := top.drivers(net); len(ds) != 0 {
			t.Errorf("%s: drivers %v, want none", net, endNames(ds))
		}
	}
	// Each cloud is drawn with the outputs it drives: the gate's, and the
	// call's argument.
	outs := map[string]bool{}
	for _, c := range top.Schematic().Cells {
		if c.Kind != CellLogic {
			continue
		}
		g := c.Logic()
		if c.Name == "and g1" && len(g.Cells) == 0 {
			t.Errorf("and g1 has no gate drawn: %+v", g)
		}
		for _, p := range g.Ports {
			if p.Dir == Out {
				outs[p.Name] = true
			}
		}
	}
	for _, n := range []string{"g_and", "g_buf", "tsk", "plain"} {
		if !outs[n] {
			t.Errorf("no cloud draws an output %s (have %v)", n, outs)
		}
	}
}

func TestValuesAtDeclaration(t *testing.T) {
	// A net's value is a driver; a variable's is only where it starts, so it
	// adds no driver of its own, nor does a local one inside a process.
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("testdata", "initial.sv")},
		Tops:  []string{"in_top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tr := Build(res.Design)
	top := tr.Roots[0]
	for net, want := range map[string]string{
		"w_net": "assign", "w_tri1": "assign", "w_uwire": "assign",
		"r_flop": "r_flop", "c_comb": "always_comb",
	} {
		ds := top.drivers(net)
		if len(ds) != 1 || ds[0].Cell == nil || ds[0].Cell.Name != want {
			t.Errorf("%s: drivers %v, want one from %s", net, endNames(ds), want)
		}
	}
	for _, net := range []string{"v_init", "t"} {
		if ds := top.drivers(net); len(ds) != 0 {
			t.Errorf("%s: drivers %v, want none", net, endNames(ds))
		}
	}
	for _, n := range tr.All {
		if n.Kind == Block {
			if ds := n.drivers("g_net"); len(ds) != 1 || ds[0].Cell.Name != "assign" {
				t.Errorf("g_net in %s: drivers %v", n.Path, endNames(ds))
			}
		}
	}
}

func TestGenerateRegionItems(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("testdata", "gen_region.sv")},
		Tops:  []string{"gr_top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tr := Build(res.Design)
	top := tr.Roots[0]
	s := top.Schematic()
	assigns := 0
	for _, c := range s.Cells {
		if c.Kind == CellLogic && c.Name == "assign" {
			assigns++
		}
	}
	if assigns != 3 {
		t.Errorf("assign cells = %d, want 3 (both, data_a[0], y)", assigns)
	}
	if cellNamed(s, CellFlop, "q") == nil {
		t.Error("no flop for q")
	}
	for _, net := range []string{"data_a", "both", "y"} {
		if e, ok := top.Driver(net); !ok || e.Cell == nil || e.Cell.Name != "assign" {
			t.Errorf("%s has no assign driving it (found a driver: %v)", net, ok)
		}
	}
	// From inside a block of the region, data_a is driven by the parent's assign.
	blk := nodeAt(t, tr, "gr_top.la_Sync[0]")
	if e, ok := blk.Driver("data_a"); !ok || e.Node != top || e.Cell == nil || e.Cell.Name != "assign" {
		t.Errorf("data_a in la_Sync[0]: %v", ok)
	}
}
