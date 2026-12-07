package hier

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/sprout/internal/design"
)

func TestClockOnSelect(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("testdata", "clock_select.sv")},
		Tops:  []string{"cs_top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	top := Build(res.Design).Roots[0]
	s := top.Schematic()
	// pins writes a flop's clock and reset as "net text", "!" for inverted.
	pins := func(c *Cell) (clock, reset string) {
		for _, p := range c.In {
			v := strings.Join(p.Nets, ",") + " " + p.Text
			if p.Inverted {
				v = "!" + v
			}
			switch {
			case p.Clock:
				clock = v
			case p.Name == "R":
				reset = v
			}
		}
		return clock, reset
	}
	for _, w := range []struct{ flop, clock, reset, label string }{
		{"q_plain", "ck ", "arst ", "↑ck"},
		{"q_index", "ck ck[1]", "arst arst[1]", "↑ck[1]"},
		{"q_member", "st_Clock st_Clock.ck", "st_Clock st_Clock.rst", "↑st_Clock.ck"},
		{"q_iface", "bus bus.ck", "!bus bus.arst", "↑bus.ck"},
		{"q_neg", "ck ck[2]", "!rst_n rst_n[2]", "↑ck[2]"},
		{"q_var", "ck ck[?]", "", "↑ck[?]"},
		{"q_data", "bus bus.ck", "bus bus.arst", "↑bus.ck"},
		{"q_sync", "bus bus.ck", "bus bus.arst", "↑bus.ck"},
		{"q_vec", "ck ck[0]", "arst arst[0]", "↑ck[0]"},
		{"q_paren", "ck ", "arst ", "↑ck"},
	} {
		c := cellNamed(s, CellFlop, w.flop)
		if c == nil {
			t.Errorf("no flop %s", w.flop)
			continue
		}
		if clock, reset := pins(c); clock != w.clock || reset != w.reset {
			t.Errorf("%s: clock %q, reset %q; want %q, %q", w.flop, clock, reset, w.clock, w.reset)
		}
		i := slices.IndexFunc(top.Registers(), func(r Register) bool { return r.Name == w.flop })
		if i < 0 || top.Registers()[i].ClockLabel() != w.label {
			t.Errorf("%s: no register labelled %s", w.flop, w.label)
		}
	}
	// reads are the inputs of the logic computing a register's D.
	reads := func(flop string) []string {
		for _, c := range s.Cells {
			if c.Kind != CellLogic || !slices.ContainsFunc(c.Out, func(p Pin) bool { return p.Name == flop }) {
				continue
			}
			var in []string
			for _, p := range c.In {
				in = append(in, p.Name)
			}
			slices.Sort(in)
			return in
		}
		return nil
	}
	// A process that only copies has no logic: the reset is not data.
	for _, flop := range []string{"q_plain", "q_index", "q_member", "q_iface", "q_neg", "q_var", "q_paren"} {
		if got := reads(flop); got != nil {
			t.Errorf("%s has logic reading %v", flop, got)
		}
	}
	for flop, want := range map[string][]string{"q_data": {"bus"}, "q_sync": {"bus", "d"}, "q_vec": {"arst"}} {
		if got := reads(flop); !slices.Equal(got, want) {
			t.Errorf("%s logic reads %v, want %v", flop, got, want)
		}
	}
	// The synchronous clear is still in q_sync's gates.
	for _, c := range s.Cells {
		if c.Kind == CellLogic && slices.ContainsFunc(c.Out, func(p Pin) bool { return p.Name == "q_sync" }) {
			if !slices.ContainsFunc(c.Logic().Ports, func(p SchPort) bool { return p.Name == "bus.clr" }) {
				t.Errorf("q_sync gates lack bus.clr: %+v", c.Logic().Ports)
			}
		}
	}
	if cellNamed(s, CellFlop, "bus") == nil {
		t.Error("no flop for the register in the clock's interface")
	}
}
