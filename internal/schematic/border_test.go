package schematic

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jfetkotto/sprout/internal/design"
	"github.com/jfetkotto/sprout/internal/hier"
)

// glyphsOf returns the Box glyphs drawn for the cell named name.
func glyphsOf(t *testing.T, d *Drawing, name string) string {
	t.Helper()
	for i, o := range d.Objects {
		if o.Cell == nil || o.Cell.Name != name {
			continue
		}
		var b strings.Builder
		for y := o.Y; y < o.Y+o.H; y++ {
			for x := o.X; x < o.X+o.W; x++ {
				if g := d.At(x, y); g.Obj == i+1 && g.Class == Box {
					b.WriteRune(g.R)
				}
			}
		}
		return b.String()
	}
	t.Fatalf("no cell %s", name)
	return ""
}

// A library cell has a double border and a black box a dashed one; the
// design's own instances keep the plain one. No colour is involved.
func TestBorders(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Files:   []string{filepath.Join("..", "hier", "testdata", "sch_blackbox.sv")},
		LibDirs: []string{filepath.Join("..", "hier", "testdata", "lib")},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := hier.Build(res.Design, res.LibFiles...).Roots[0].Schematic()
	d := Layout(s)
	for _, c := range []struct {
		name      string
		want, not string
	}{
		{"u_pad", "╔╗╚╝═║╢", "┌╌"},
		{"u_cell", "┌╌╎┤", "═║"},
		{"u_plain", "┌─│┤├", "═╌"},
	} {
		got := glyphsOf(t, d, c.name)
		for _, r := range c.want {
			if !strings.ContainsRune(got, r) {
				t.Errorf("%s: no %q in %q", c.name, r, got)
			}
		}
		for _, r := range c.not {
			if strings.ContainsRune(got, r) {
				t.Errorf("%s: unexpected %q in %q", c.name, r, got)
			}
		}
	}
	if svg := LayoutSVG(s).SVG; strings.Count(svg, `class="box inner"`) != 1 {
		t.Errorf("want one doubled SVG border, for u_pad")
	}
}
