package schematic

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jfetkotto/sprout/internal/design"
	"github.com/jfetkotto/sprout/internal/hier"
)

// schematics returns the test designs' schematics, and their logic's
// gates, by name.
func schematics(t *testing.T) map[string]*hier.Schematic {
	t.Helper()
	out := map[string]*hier.Schematic{}
	for _, c := range []struct{ file, top string }{{"sch.sv", "sch_top"}, {"logic.sv", "logic_top"}} {
		res, err := design.Load(context.Background(), design.Options{
			Files: []string{filepath.Join("..", "hier", "testdata", c.file)},
			Tops:  []string{c.top},
		})
		if err != nil {
			t.Fatal(err)
		}
		s := hier.Build(res.Design).Roots[0].Schematic()
		out[c.top] = s
		for i, cl := range s.Cells {
			if cl.Kind == hier.CellLogic {
				out[fmt.Sprintf("%s logic %d", c.top, i)] = cl.Logic()
			}
		}
	}
	return out
}

func TestDiagramObjects(t *testing.T) {
	for name, s := range schematics(t) {
		d := LayoutSVG(s)
		if len(d.Objects) != len(s.Ports)+len(s.Cells) {
			t.Errorf("%s: %d objects for %d ports and %d cells", name, len(d.Objects), len(s.Ports), len(s.Cells))
		}
		// No two objects overlap.
		for i, a := range d.Objects {
			for _, b := range d.Objects[i+1:] {
				if a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H {
					t.Errorf("%s: %+v overlaps %+v", name, a, b)
				}
			}
		}
		if d.W <= 0 || d.H <= 0 {
			t.Errorf("%s: size %dx%d", name, d.W, d.H)
		}
	}
}

// TestDiagramSVG checks the SVG is well formed and marks what a page needs:
// a group for each object and each net, and a target for each pin.
func TestDiagramSVG(t *testing.T) {
	for name, s := range schematics(t) {
		d := LayoutSVG(s)
		objs, nets, pins := map[string]bool{}, map[string]bool{}, map[string]bool{}
		dec := xml.NewDecoder(strings.NewReader(d.SVG))
		for {
			tok, err := dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			el, ok := tok.(xml.StartElement)
			if !ok {
				continue
			}
			attr := map[string]string{}
			for _, a := range el.Attr {
				attr[a.Name.Local] = a.Value
			}
			switch {
			case attr["data-pin"] != "":
				pins[attr["data-obj"]+"/"+attr["data-pin"]] = true
			case el.Name.Local == "g" && attr["data-obj"] != "":
				objs[attr["data-obj"]] = true
			case el.Name.Local == "g" && attr["data-net"] != "":
				nets[attr["data-net"]] = true
			}
		}
		if len(objs) != len(d.Objects) {
			t.Errorf("%s: %d object groups for %d objects", name, len(objs), len(d.Objects))
		}
		for i, o := range d.Objects {
			if o.Cell == nil {
				continue
			}
			for k := range o.Cell.In {
				if !pins[fmt.Sprintf("%d/%d", i, k+1)] {
					t.Errorf("%s: %s has no target for input %d", name, o.Cell.Name, k)
				}
			}
			for k := range o.Cell.Out {
				if !pins[fmt.Sprintf("%d/%d", i, -(k+1))] {
					t.Errorf("%s: %s has no target for output %d", name, o.Cell.Name, k)
				}
			}
		}
		for i, n := range d.Nets {
			if len(n.Drivers)+len(n.Loads) > 0 && !nets[fmt.Sprint(i)] {
				t.Errorf("%s: net %s is not drawn", name, n.Name)
			}
		}
	}
}

// TestDiagramWiresJoin checks that each wire is continuous: a cell wired
// to its right meets one wired to its left, and so on. A net with nothing
// at one end has a stub that goes nowhere, and is left out.
func TestDiagramWiresJoin(t *testing.T) {
	for name, s := range schematics(t) {
		l := newLayout(s, vectorShapes)
		cv := l.vectorWires()
		for i, arms := range cv.arms {
			x, y := i%cv.w, i/cv.w
			for id, a := range arms {
				if l.routes[l.names[id]] == nil {
					continue
				}
				for _, c := range []struct {
					arm, back uint8
					dx, dy    int
				}{{armR, armL, 1, 0}, {armL, armR, -1, 0}, {armD, armU, 0, 1}, {armU, armD, 0, -1}} {
					if a&c.arm != 0 && cv.arms[(y+c.dy)*cv.w+x+c.dx][id]&c.back == 0 {
						t.Errorf("%s: net %s breaks at (%d,%d)", name, l.names[id], x, y)
					}
				}
			}
		}
	}
}

func TestGateOf(t *testing.T) {
	for _, c := range []struct {
		label string
		kind  gateKind
		inv   bool
	}{
		{"&", gateAnd, false}, {"&&", gateAnd, false}, {"reduce ~&", gateAnd, true},
		{"|", gateOr, false}, {"reduce ~|", gateOr, true},
		{"^", gateXor, false}, {"~^", gateXor, true}, {"reduce ^~", gateXor, true},
		{"!", gateNot, true}, {"~", gateNot, true},
		{"mux", gateMux, false}, {"+", gateBox, false}, {"==", gateBox, false}, {"[3]", gateBox, false},
	} {
		if k, inv := gateOf(c.label); k != c.kind || inv != c.inv {
			t.Errorf("gateOf(%q) = %v, %v", c.label, k, inv)
		}
	}
}

func TestCloudPath(t *testing.T) {
	p := cloudPath(0, 0, 100, 40)
	if !strings.HasPrefix(p, "M0 0A") || !strings.HasSuffix(p, "Z") || strings.Count(p, "A") < 4 {
		t.Errorf("cloud path %q", p)
	}
}

// A flop with a negedge reset has one bubble, on its R pin's row.
func TestFlopBubble(t *testing.T) {
	s := schematics(t)["sch_top"]
	var count *hier.Cell
	for _, c := range s.Cells {
		if c.Kind == hier.CellFlop && c.Name == "count" {
			count = c
		}
	}
	n := vecFlop(count)
	var b svgWriter
	n.svg(&b, 0, 0, 0)
	out := b.sb.String()
	if strings.Count(out, `class="flop-shape bubble"`) != 1 {
		t.Fatalf("bubbles in %s", out)
	}
	// The R pin is the third input.
	cy := fmt.Sprintf(`cy="%s"`, num(mid(n.in[2].dy)))
	if !strings.Contains(out, `<circle class="flop-shape bubble" cx="`+num(mid(0)-3)+`" `+cy) {
		t.Errorf("bubble not on R: %s", out)
	}
}
