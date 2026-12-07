package vhdl

import (
	"strings"
	"testing"
)

func stubOf(src string) Stub {
	f := Parse("a.vhd", []byte(src))
	used := map[string]Spelling{}
	for _, e := range f.Entities {
		used[strings.ToLower(e.Name)] = Spelling{Name: e.Name}
	}
	return Stubs(f, Options{Packages: f.Packages, Used: used})
}

func TestIsFile(t *testing.T) {
	for path, want := range map[string]bool{"a.vhd": true, "x/y.VHDL": true, ".vhd": true, "a.sv": false, "vhd": false} {
		if IsFile(path) != want {
			t.Errorf("IsFile(%q) = %v", path, !want)
		}
	}
}

func TestStubText(t *testing.T) {
	got := stubOf(`/* a comment
   over lines */
entity e is
  generic (type t; N : natural := 1E1; S : string := "ab");
  port (\my port\ : in bit; logic : out bit_vector(N-1 downto 0));
end;
`)
	for _, part := range []string{
		"module e", "parameter int N = 10", `parameter string S = "ab"`,
		`input logic \my_port `, `output logic [N - 1:0] \logic `, "endmodule",
	} {
		if !strings.Contains(got.Text, part) {
			t.Errorf("no %q in %q", part, got.Text)
		}
	}
	if line := strings.Count(got.Text[:strings.Index(got.Text, "module")], "\n"); line != 2 {
		t.Errorf("module on line %d", line)
	}
	if len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0].Message, "generic t") {
		t.Errorf("warnings %v", got.Warnings)
	}
}

// Declarations that lead round in circles, or are cut short, end in a warning
// and not in a hang or a crash.
func TestHostile(t *testing.T) {
	for _, src := range []string{
		`package p is subtype a is b; subtype b is a; end;
		 use work.p.all; entity e is port (x : in a); end;`,
		`package p is constant a : integer := b + b; constant b : integer := a + a; end;
		 use work.p.all; entity e is port (x : in bit_vector(a downto 0)); end;`,
		`package p is type r is record f : r; end record; end;
		 use work.p.all; entity e is port (x : in r); end;`,
		"entity e is port (x : in bit_vector(" + strings.Repeat("(", 5000) + "1" + strings.Repeat(")", 5000) + " downto 0)); end;",
	} {
		got := stubOf(src)
		if len(got.Warnings) == 0 || len(got.Unsized["e"]) != 1 {
			t.Errorf("%.60s: %v, unsized %v", src, got.Warnings, got.Unsized)
		}
	}
}

func FuzzStubs(f *testing.F) {
	f.Add(`package p is type r is record a, b : bit_vector(1 downto 0); end record; constant c : integer := 2#101#; end;
use work.p.all; entity e is generic (g : integer := c); port (x : in r; y : out bit_vector(g downto 0) := x"F"); end;`)
	f.Add("entity e is port (")
	f.Add("package p is type t is array (natural range <>) of")
	f.Add(`entity \a is port (b : in std_logic_vector(7 downto`)
	f.Fuzz(func(t *testing.T, src string) {
		stubOf(src)
	})
}
