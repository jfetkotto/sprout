package schematic

import (
	"strings"

	"github.com/jfetkotto/sprout/internal/hier"
)

// Match is something a search found in a drawing: object Obj, its pin Pin
// (numbered as Glyph.Pin numbers them, 0 for the object itself), or with Obj
// -1, net Net.
type Match struct {
	Obj, Pin, Net int
}

// pinStride is more pins than any object has, so that an object and its pins
// have places of their own in the order of a search.
const pinStride = 1 << 16

// Place orders what a search can stop at: each object followed by its inputs
// and outputs, then the nets. inputs is how many input pins the object has.
func Place(objects, obj, pin, inputs, net int) int {
	switch {
	case obj < 0:
		return objects*pinStride + net
	case pin < 0:
		return obj*pinStride + inputs - pin
	}
	return obj*pinStride + pin
}

// Search finds a query in the drawing of the node at path, in Place order:
// ports, instances (by name or module), other cells and nets, by name, and for
// a query that names a place, by full path too. Only such a query finds the
// pins of instances, or a plain name would stop at every pin it is wired to.
// Nets the gates of logic made up, whose names start with "·", are left out.
func Search(objects []Object, nets []Net, path string, q hier.Query) []Match {
	if q.Text == "" {
		return nil
	}
	match, byPath := q.Matcher(), q.IsPath()
	named := func(name string) bool {
		return match(name) || byPath && match(path+"."+name)
	}
	var out []Match
	for i, o := range objects {
		var ok bool
		switch {
		case o.Port != nil:
			ok = named(o.Port.Name)
		case o.Cell.Node != nil && byPath:
			ok = match(o.Cell.Node.Path)
		case o.Cell.Kind == hier.CellInstance:
			ok = match(o.Cell.Name) || match(o.Cell.Label)
		default:
			ok = named(o.Cell.Name)
		}
		if ok {
			out = append(out, Match{Obj: i, Net: -1})
		}
		if !byPath || o.Port != nil || o.Cell.Kind != hier.CellInstance || o.Cell.Node == nil {
			continue
		}
		// A pin counts when the query reaches into its name, not merely
		// because its instance matches.
		at := o.Cell.Node.Path
		pin := func(number int, name string) {
			full := at + "." + name
			if name != "" && match(full) && !match(at) {
				out = append(out, Match{Obj: i, Pin: number, Net: -1})
			}
		}
		for k, p := range o.Cell.In {
			pin(k+1, p.Name)
		}
		for k, p := range o.Cell.Out {
			pin(-k-1, p.Name)
		}
	}
	for k, n := range nets {
		if !strings.HasPrefix(n.Name, "·") && named(n.Name) {
			out = append(out, Match{Obj: -1, Net: k})
		}
	}
	return out
}
