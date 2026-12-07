package schematic

import (
	"strings"
	"testing"

	"github.com/jfetkotto/sprout/internal/hier"
)

// A two-way pin, on an interface, is marked with a diamond where its wire
// arrives, as an inout port is.
func TestTwoWayPins(t *testing.T) {
	pins := []hier.Pin{{Name: "bus", Nets: []string{"bus"}, Interface: true}, {Name: "d", Nets: []string{"d"}}}
	for _, c := range []*hier.Cell{
		{Kind: hier.CellInstance, Name: "u", Label: "m", In: pins},
		{Kind: hier.CellBlock, Name: "g", In: pins},
		{Kind: hier.CellLogic, Name: "assign", In: pins},
	} {
		s := &hier.Schematic{Cells: []*hier.Cell{c}}
		if got := strings.Count(text(Layout(s)), "◆"); got != 1 {
			t.Errorf("%s: %d diamonds in the text drawing, want 1", c.Name, got)
		}
		if got := strings.Count(string(LayoutSVG(s).SVG), `class="port-shape two-way"`); got != 1 {
			t.Errorf("%s: %d diamonds in the drawing, want 1", c.Name, got)
		}
	}
}
