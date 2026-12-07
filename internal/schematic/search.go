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
//
// Only what is of a kind the query wants is found. A + filter for pins finds
// them by name alone too, and any + filter leaves out the cells of no kind.
func Search(objects []Object, nets []Net, path string, q hier.Query) []Match {
	if q.Empty() {
		return nil
	}
	match, byPath := q.Matcher(), q.IsPath()
	named := func(name string) bool {
		return match(name) || byPath && match(path+"."+name)
	}
	var out []Match
	for i, o := range objects {
		var ok bool
		switch kind, has := kindOf(o); {
		case has && !q.Wants(kind) || !has && q.Only:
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
		bare := q.Only && !byPath
		if o.Port != nil || o.Cell.Kind != hier.CellInstance || !q.Wants(hier.ItemPin) ||
			!bare && (!byPath || o.Cell.Node == nil) {
			continue
		}
		// By path, a pin counts when the query reaches into its name, not
		// merely because its instance matches.
		pin := func(number int, name string) {
			var found bool
			switch {
			case name == "":
			case bare:
				found = match(name)
			default:
				at := o.Cell.Node.Path
				found = match(at+"."+name) && !match(at)
			}
			if found {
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
		if q.Wants(hier.ItemNet) && !strings.HasPrefix(n.Name, "·") && named(n.Name) {
			out = append(out, Match{Obj: -1, Net: k})
		}
	}
	return out
}

// kindOf is what sort of item an object of a drawing is; false for cells that
// are none, such as unnamed logic, gates and constants.
func kindOf(o Object) (hier.ItemKind, bool) {
	switch {
	case o.Port != nil:
		return hier.ItemPort, true
	case o.Cell.Node != nil:
		return o.Cell.Node.ItemKind(), true
	case o.Cell.Kind == hier.CellInstance:
		return hier.ItemInstance, true
	case o.Cell.Kind == hier.CellFlop:
		return hier.ItemRegister, true
	}
	return 0, false
}
