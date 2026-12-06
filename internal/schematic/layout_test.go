package schematic

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jfetkotto/sprout/internal/design"
	"github.com/jfetkotto/sprout/internal/hier"
)

func drawing(t *testing.T) (*Drawing, *hier.Schematic) {
	t.Helper()
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("..", "hier", "testdata", "sch.sv")},
		Tops:  []string{"sch_top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := hier.Build(res.Design).Roots[0].Schematic()
	return Layout(s), s
}

func text(d *Drawing) string {
	var b strings.Builder
	for y := range d.H {
		for x := range d.W {
			b.WriteRune(d.At(x, y).R)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func TestLayoutObjects(t *testing.T) {
	d, s := drawing(t)
	if len(d.Objects) != len(s.Ports)+len(s.Cells) {
		t.Fatalf("%d objects for %d ports and %d cells", len(d.Objects), len(s.Ports), len(s.Cells))
	}
	for i, a := range d.Objects {
		if a.X < 0 || a.Y < 0 || a.X+a.W > d.W || a.Y+a.H > d.H {
			t.Errorf("object %d off the drawing: %+v", i, a)
		}
		for j, b := range d.Objects[i+1:] {
			if a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H {
				t.Errorf("objects %d and %d overlap", i, i+1+j)
			}
		}
		// Each object owns its own glyphs.
		if got := d.ObjectAt(a.X, a.Y+a.H-1); got != i {
			t.Errorf("object %d: ObjectAt its corner = %d", i, got)
		}
	}
	if d.ObjectAt(-1, -1) != -1 || d.At(d.W, d.H).R != ' ' {
		t.Error("off the drawing should be blank")
	}
}

func TestLayoutFlowsLeftToRight(t *testing.T) {
	d, _ := drawing(t)
	x := map[string]int{}
	for _, o := range d.Objects {
		switch {
		case o.Port != nil:
			x["port "+o.Port.Name] = o.X
		default:
			x[o.Cell.Name] = o.X
		}
	}
	// Inputs, then the count logic, the count flop, held, the buffer, and
	// the outputs last.
	for _, c := range [][2]string{
		{"port clk", "always_ff logic"}, {"always_ff logic", "count"}, {"count", "held"},
		{"held", "u_buf"}, {"u_buf", "port shown"}, {"count", "assign"},
	} {
		if x[c[0]] >= x[c[1]] {
			t.Errorf("%s (x %d) should be left of %s (x %d)", c[0], x[c[0]], c[1], x[c[1]])
		}
	}
	if x["port hit"] != x["port shown"] {
		t.Error("outputs should share the last column")
	}
}

func TestLayoutWiresReachPins(t *testing.T) {
	d, _ := drawing(t)
	for _, o := range d.Objects {
		if o.Cell == nil || o.Cell.Kind == hier.CellBlock {
			continue
		}
		// Every connected input has a wire arriving at it.
		for i, p := range o.Cell.In {
			if len(p.Nets) == 0 {
				continue
			}
			dy := 2 + i
			if g := d.At(o.X-1, o.Y+dy); g.Class != Wire {
				t.Errorf("%s.%s: no wire at its pin, %q", o.Cell.Name, p.Name, g.R)
			}
		}
	}
	if t.Failed() {
		t.Log("\n" + text(d))
	}
}

func TestShapes(t *testing.T) {
	d, _ := drawing(t)
	out := text(d)
	for _, want := range []string{
		"count[7:0]", "┤D   Q├", "┤>    │", "○R    │", // a flop with a reset on negedge
		"always_ff logic", ".-~~-", "'-..-", // a cloud
		"┌─ u_buf ", "│ sch_buf", "┤a", "y├", // an instance
		"clk ▸", "▸ hit", // ports
		"generate block",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("drawing lacks %q:\n%s", want, out)
		}
	}
}

func TestBumps(t *testing.T) {
	for n, want := range map[int]string{1: ".", 5: ".-~~.", 6: ".-~~-.", 7: ".-~~-.", 12: ".-~~-.-~~-.", 0: ""} {
		got := bumps(".-~~-", n, '.')
		if n == 12 {
			want = ".-~~-.-~~--."
		}
		if n == 7 {
			want = ".-~~--."
		}
		if got != want {
			t.Errorf("bumps(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestLayoutEmpty(t *testing.T) {
	d := Layout(&hier.Schematic{})
	if len(d.Objects) != 0 || d.W < 1 || d.H < 1 {
		t.Errorf("empty = %+v", d)
	}
}

func TestTrackOrder(t *testing.T) {
	// b leaves on row 3, which a arrives on, so a must be left of b.
	a := &chanEntry{net: "a", left: []leftEnd{{y: 3}}, right: []leftEnd{{y: 8}}}
	b := &chanEntry{net: "b", left: []leftEnd{{y: 1}}, right: []leftEnd{{y: 3}}}
	if got := trackOrder([]*chanEntry{b, a}); got[0] != a {
		t.Errorf("order = %s, %s", got[0].net, got[1].net)
	}
}

// TestBlockNetsAreDrawnFromItsPorts checks that a signal a generate block
// takes from its parent has a driver, its port, in the block's own drawing.
func TestBlockNetsAreDrawnFromItsPorts(t *testing.T) {
	_, s := drawing(t)
	var g *hier.Cell
	for _, c := range s.Cells {
		if c.Kind == hier.CellBlock && c.Name == "g[1]" {
			g = c
		}
	}
	if g == nil {
		t.Fatal("no g[1]")
	}
	d := Layout(g.Node.Schematic())
	i := d.NetNamed("count")
	if i < 0 || len(d.Nets[i].Drivers) != 1 || len(d.Nets[i].Loads) == 0 {
		t.Fatalf("count in g[1]: %+v", d.Nets)
	}
}
