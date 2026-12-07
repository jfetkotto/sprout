package hier

import "testing"

func TestTextMatcher(t *testing.T) {
	for _, c := range []struct {
		query, text string
		want        bool
	}{
		{"alu", "u_ALU0", true},
		{"Alu", "u_alu", false},
		{"^u_.*alu$", "u_int_alu", true},
		{"^u_.*alu$", "u_alu_ctl", false},
		{"a|dec", "u_decode", true},
		// Names with brackets find themselves, and patterns still work.
		{"g[0]", "g[0]", true},
		{"ck[1]", "ck[1]", true},
		{"g[0-9]$", "g7", true},
		// A half-typed pattern is text.
		{"g[", "g[3]", true},
		{"g[", "gx", false},
		{"(", "f(x)", true},
		// The capital of an escape does not make the search case-sensitive.
		{`u_\S+alu`, "U_int_ALU", true},
		{`\.Alu`, "top.alu", false},
		{"", "anything", false},
	} {
		if got := TextMatcher(c.query)(c.text); got != c.want {
			t.Errorf("%q on %q = %v", c.query, c.text, got)
		}
	}
	if LiteralMatcher("g[0-9]")("g7") {
		t.Error("a literal search used its text as a pattern")
	}
}

func TestQueryIsPath(t *testing.T) {
	for query, want := range map[string]bool{
		"u_a.u_b": true, `top\.u_a`: true, "top.": true,
		"u_.*": false, "a.+b": false, "a.?b": false, "a.{2}": false, "clk": false,
	} {
		if got := (Query{Text: query}).IsPath(); got != want {
			t.Errorf("%q: path %v", query, got)
		}
	}
	if !(Query{Text: "a.*", Literal: true}).IsPath() {
		t.Error("a literal dot is a path")
	}
}
