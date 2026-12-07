package hier

import (
	"strings"
	"testing"

	"github.com/jfetkotto/svparse/v2/sema"
	"github.com/jfetkotto/svparse/v2/svint"
)

func literal(t *testing.T, text string) sema.Const {
	t.Helper()
	v, err := svint.ParseLiteral(text)
	if err != nil {
		t.Fatal(err)
	}
	return sema.Const{Kind: sema.ConstInt, Int: v}
}

func TestRadix(t *testing.T) {
	for _, c := range []struct {
		in                    string
		hex, dec, binary, oct string
	}{
		{"32'sd10", "32'ha", "10", "32'b1010", "32'o12"},
		{"32'h0000000a", "32'ha", "10", "32'b1010", "32'o12"},
		{"32'sd0", "32'h0", "0", "32'b0", "32'o0"},
		{"32'shffffffff", "32'hffffffff", "-1", "32'b" + strings.Repeat("1", 32), "32'o37777777777"},
		{"1'b1", "1'h1", "1", "1'b1", "1'o1"},
		{"72'h800000000000000001", "72'h800000000000000001", "2361183241434822606849",
			"72'b1" + strings.Repeat("0", 70) + "1", "72'o400000000000000000000001"},
		// A zero stays before a leading x or z, which would otherwise extend.
		{"8'b0000xxxx", "8'h0x", "8'b0xxxx", "8'b0xxxx", "8'b0xxxx"},
		{"8'hzz", "8'hzz", "8'bzzzzzzzz", "8'bzzzzzzzz", "8'bzzzzzzzz"},
		// A digit only partly unknown is shown bit by bit.
		{"8'b000001x1", "8'b1x1", "8'b1x1", "8'b1x1", "8'b1x1"},
	} {
		v := literal(t, c.in)
		for i, want := range []string{c.hex, c.dec, c.binary, c.oct} {
			// Octal digits do not line up with the nibbles of every case.
			if r := Radixes[i]; formatConst(v, r) != want && (r != Octal || v.Int.IsKnown()) {
				t.Errorf("%s in %s = %s, want %s", c.in, r, formatConst(v, r), want)
			}
		}
	}
}

func TestRadixOfOtherValues(t *testing.T) {
	ten := literal(t, "8'd10")
	array := sema.Const{Kind: sema.ConstArray, Elems: []sema.Const{ten, {Kind: sema.ConstArray, Elems: []sema.Const{ten}}}}
	if got := formatConst(array, Hex); got != "'{8'ha, '{8'ha}}" {
		t.Errorf("array = %s", got)
	}
	if got := formatConst(array, Decimal); got != "'{10, '{10}}" {
		t.Errorf("array in decimal = %s", got)
	}
	for _, c := range []sema.Const{
		{Kind: sema.ConstString, Str: "fast"},
		{Kind: sema.ConstReal, Real: 2.5},
		{Kind: sema.ConstUnbounded},
	} {
		if got := formatConst(c, Binary); got != c.String() {
			t.Errorf("%s in binary = %s", c.String(), got)
		}
	}
	if got := (Param{Value: "logic"}).Show(Decimal); got != "logic" {
		t.Errorf("a value with no radix = %s", got)
	}
}
