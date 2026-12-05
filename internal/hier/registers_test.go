package hier

import (
	"context"
	"slices"
	"testing"

	"github.com/jfetkotto/sprout/internal/design"
)

func loadRegs(t *testing.T) *Tree {
	t.Helper()
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{"testdata/regs.sv"},
		Tops:  []string{"regs_top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if e, _ := res.Counts(); e != 0 {
		t.Fatalf("test design has errors: %v", res.Diagnostics)
	}
	return Build(res.Design)
}

func find(t *testing.T, tr *Tree, path string) *Node {
	t.Helper()
	for _, n := range tr.All {
		if n.Path == path {
			return n
		}
	}
	t.Fatalf("no node %s", path)
	return nil
}

func TestRegisters(t *testing.T) {
	tr := loadRegs(t)
	wide := find(t, tr, "regs_top.u_wide")
	// q from always_ff (a port; the loop variable i is not state), a and b
	// from a concatenation in always @(posedge), cnt on a negedge clock. The
	// latch, the always_comb variable and the net are left out, and flag
	// belongs to the generate block.
	want := []Register{
		{Name: "q", Type: "logic [7:0]", Bits: 8, Port: true, Clock: "clk", Edge: "posedge", Line: 5},
		{Name: "a", Type: "logic [7:0]", Bits: 8, Clock: "clk", Edge: "posedge", Line: 8},
		{Name: "b", Type: "logic [7:0]", Bits: 8, Clock: "clk", Edge: "posedge", Line: 8},
		{Name: "cnt", Type: "logic [2:0]", Bits: 3, Clock: "clk", Edge: "negedge", Line: 9},
	}
	if got := wide.Registers(); !slices.Equal(got, want) {
		t.Errorf("u_wide registers:\n got %+v\nwant %+v", got, want)
	}
	if b := wide.RegisterBits(); b != 27 {
		t.Errorf("u_wide bits = %d, want 27", b)
	}

	// The same module with W=2: widths follow the instance's parameters, and
	// the generate block is not elaborated.
	narrow := find(t, tr, "regs_top.u_narrow")
	if got := narrow.Registers(); len(got) != 4 || got[0].Type != "logic [1:0]" || got[0].Bits != 2 {
		t.Errorf("u_narrow registers = %+v", got)
	}
	if len(narrow.Children) != 0 {
		t.Errorf("u_narrow has children %v", narrow.Children)
	}

	block := find(t, tr, "regs_top.u_wide.g_extra")
	if got := block.Registers(); len(got) != 1 || got[0].Name != "flag" || got[0].Bits != 1 {
		t.Errorf("g_extra registers = %+v", got)
	}
	if got := find(t, tr, "regs_top").Registers(); got != nil {
		t.Errorf("regs_top has registers %+v", got)
	}
}

func TestRegistersCached(t *testing.T) {
	tr := loadRegs(t)
	n := find(t, tr, "regs_top.u_wide")
	first := n.Registers()
	if &first[0] != &n.Registers()[0] {
		t.Error("registers are worked out again on each call")
	}
}

// TestInheritedPorts reads a port of an ANSI list that inherits its
// direction and type, and an "output var" port, as the variables they are
// (LRM 23.2.2.3): each is a register and is drawn with its direction.
func TestInheritedPorts(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{"testdata/inherit.sv"},
		Tops:  []string{"inherit_top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if e, _ := res.Counts(); e != 0 {
		t.Fatalf("test design has errors: %v", res.Diagnostics)
	}
	top := Build(res.Design).Roots[0]
	var regs []string
	for _, r := range top.Registers() {
		if r.Port {
			regs = append(regs, r.Name)
		}
	}
	if !slices.Equal(regs, []string{"q", "r", "v"}) {
		t.Errorf("port registers = %q, want q r v", regs)
	}
	dirs := map[string]PinDir{}
	for _, p := range top.Schematic().Ports {
		dirs[p.Name] = p.Dir
	}
	want := map[string]PinDir{"clk": In, "rst": In, "q": Out, "r": Out, "v": Out}
	for name, d := range want {
		if dirs[name] != d {
			t.Errorf("port %s: direction %v, want %v", name, dirs[name], d)
		}
	}
}
