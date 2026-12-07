package hier

import (
	"strconv"
	"strings"

	"github.com/jfetkotto/svparse/v2/sema"
	"github.com/jfetkotto/svparse/v2/svint"
)

// Radix is the base parameter values are written in. One applies to them all,
// so values can be compared at a glance however each was declared.
type Radix int

// The radixes. Hex, the zero value, is the default.
const (
	Hex Radix = iota
	Decimal
	Binary
	Octal
)

// Radixes lists every radix, in the order menus offer them.
var Radixes = []Radix{Hex, Decimal, Binary, Octal}

func (r Radix) String() string {
	return [...]string{"hex", "decimal", "binary", "octal"}[r]
}

// Show is the parameter's value in radix r. A value with no radix, such as a
// string, a type or a black box's override, is Value whatever r is.
func (p Param) Show(r Radix) string {
	if p.value == nil {
		return p.Value
	}
	return formatConst(*p.value, r)
}

// formatConst writes a constant, its integers in radix r.
func formatConst(c sema.Const, r Radix) string {
	switch c.Kind {
	case sema.ConstInt:
		return formatInt(c.Int, r)
	case sema.ConstArray:
		parts := make([]string, len(c.Elems))
		for i, e := range c.Elems {
			parts[i] = formatConst(e, r)
		}
		return "'{" + strings.Join(parts, ", ") + "}"
	}
	return c.String()
}

// formatInt writes an integer as a plain number in decimal, and otherwise as a
// literal with its width and no padding, such as 32'ha. There is no "s": a
// negative number shows its bits. A value with unknown bits that the radix
// cannot show bit for bit is written in binary.
func formatInt(v svint.Value, r Radix) string {
	if !v.Valid() {
		return "?"
	}
	if r == Decimal && v.IsKnown() {
		return v.Decimal()
	}
	base, digits := "b", ""
	switch r {
	case Hex:
		base, digits = "h", v.Hex()
	case Octal:
		base, digits = "o", v.Octal()
	}
	// X and Z stand for a digit only some of whose bits are unknown.
	if digits == "" || strings.ContainsAny(digits, "XZ") {
		base, digits = "b", v.Binary()
	}
	short := strings.TrimLeft(digits, "0")
	switch {
	case short == "":
		short = "0"
	case len(short) < len(digits) && (short[0] == 'x' || short[0] == 'z'):
		// A literal is extended with its leftmost x or z (LRM 5.7.1), so a
		// zero must stay in front of it.
		short = "0" + short
	}
	return strconv.Itoa(v.Width()) + "'" + base + short
}
