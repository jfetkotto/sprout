package hier

import "testing"

func TestRegisterHeading(t *testing.T) {
	r := func(clock, edge string) Register { return Register{Clock: clock, Edge: edge} }
	up := r("clk", "posedge")
	for _, c := range []struct {
		regs  []Register
		flops int
		want  string
	}{
		{[]Register{up}, 8, "1 register, 8 flip-flops, clocked by ↑clk"},
		{[]Register{up}, 1, "1 register, 1 flip-flop, clocked by ↑clk"},
		{[]Register{r("clk", "negedge")}, 1, "1 register, 1 flip-flop, clocked by ↓clk"},
		{[]Register{r("clk", "edge")}, 1, "1 register, 1 flip-flop, clocked by ↕clk"},
		{[]Register{up, up, up}, 24, "3 registers, 24 flip-flops, all clocked by ↑clk"},
		{[]Register{r("clk_a", "posedge"), r("clk_b", "posedge")}, 9, "2 registers, 9 flip-flops, multi clock"},
		// Both edges of one clock are two clockings.
		{[]Register{up, r("clk", "negedge")}, 2, "2 registers, 2 flip-flops, multi clock"},
		// A clock that is not a plain name is not guessed at.
		{[]Register{up, r("", "posedge")}, 2, "2 registers, 2 flip-flops"},
		{[]Register{r("", "")}, 4, "1 register, 4 flip-flops"},
	} {
		if got := RegisterHeading(c.regs, c.flops); got != c.want {
			t.Errorf("RegisterHeading(%v, %d) = %q, want %q", c.regs, c.flops, got, c.want)
		}
	}
}
