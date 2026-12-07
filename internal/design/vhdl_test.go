package design

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/sprout/internal/hier"
)

// load writes the files into a directory and loads those listed.
func loadVHDL(t *testing.T, files map[string]string, opts Options, names ...string) (*Result, *hier.Tree, error) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range names {
		opts.Files = append(opts.Files, filepath.Join(dir, n))
	}
	for i, d := range opts.LibDirs {
		opts.LibDirs[i] = filepath.Join(dir, d)
	}
	res, err := Load(context.Background(), opts)
	if err != nil {
		return nil, nil, err
	}
	tree := hier.Build(res.Design, res.LibFiles...)
	tree.Unsized = res.Unsized
	return res, tree, nil
}

func find(t *testing.T, tree *hier.Tree, path string) *hier.Node {
	t.Helper()
	for _, n := range tree.All {
		if n.Path == path {
			return n
		}
	}
	t.Fatalf("no node %s", path)
	return nil
}

// ports describes a node's ports as "dir name bits line".
func ports(n *hier.Node) []string {
	var out []string
	for _, p := range n.Schematic().Ports {
		dir := map[hier.PinDir]string{hier.In: "in", hier.Out: "out", hier.InOut: "inout"}[p.Dir]
		out = append(out, strings.Join([]string{dir, p.Name, hier.Plural(p.Bits, "bit"), hier.Plural(p.Line, "line")}, " "))
	}
	return out
}

func messages(res *Result) string {
	var out []string
	for _, d := range res.Diagnostics {
		out = append(out, d.String())
	}
	return strings.Join(out, "\n")
}

const busPkg = `library ieee;
use ieee.std_logic_1164.all;

package bus_pkg is
  constant DW : integer := 32;
  constant BYTES, LANES : natural := DW / 8;
  subtype word_t is std_logic_vector(DW-1 downto 0);
  type words_t is array (0 to 3) of word_t;
  type vec_t is array (natural range <>) of std_logic_vector(7 downto 0);
  type req_t is record
    addr  : word_t;
    strb  : std_logic_vector(BYTES-1 downto 0);
    valid : std_logic;
  end record;
  component other is port (a : in std_logic); end component;
  function log2(n : natural) return natural;
end package bus_pkg;
`

const fifoVHD = `library ieee, work;
use ieee.std_logic_1164.all;
use ieee.numeric_std.all;
use work.bus_pkg.all;

entity Fifo is
  generic (
    WIDTH : positive := 8;
    DEPTH : integer range 1 to 64 := 16#10#;
    RST   : std_logic_vector(7 downto 0) := x"A5"
  );
  port (
    CLK, rst_n : in  std_logic;               -- two on a line
    d          : in  std_logic_vector(WIDTH - 1 downto 0) := (others => '0');
    q          : out std_logic_vector(0 to 2**3 - 1);
    word       : in  word_t;
    many       : out words_t;
    vec        : in  vec_t(0 to WIDTH/4 - 1);
    req        : in  req_t;
    n          : buffer unsigned((WIDTH mod 5) downto 0);
    s          : out signed(abs(0 - 3) downto 0);
    io         : inout std_logic;
    reg        : in  integer;
    flag       : in  boolean;
    odd        : in  std_logic_vector(log2(DEPTH) - 1 downto 0);
    open_v     : in  std_logic_vector
  );
end entity Fifo;

architecture rtl of Fifo is
  type state_t is (idle, busy);
begin
  u : entity work.fifo port map (clk => CLK);
end architecture;
`

const topSV = `module top(input logic clk);
  fifo #(.width(12)) u_fifo (.clk(clk), .Rst_n(), .d(), .q(), .word(), .many(),
    .vec(), .req(), .n(), .s(), .io(), .\reg (), .flag(), .odd(), .open_v());
endmodule
`

func TestVHDLEntity(t *testing.T) {
	res, tree, err := loadVHDL(t, map[string]string{"top.sv": topSV, "bus_pkg.vhd": busPkg, "fifo.VHD": fifoVHD},
		Options{}, "top.sv", "fifo.VHD", "bus_pkg.vhd") // the package after its user
	if err != nil {
		t.Fatal(err)
	}
	n := find(t, tree, "top.u_fifo")
	if !n.VHDL || n.Library || n.Unresolved || hier.Tag(n) != " [vhdl]" {
		t.Fatalf("marked %+q: %s", hier.Tag(n), messages(res))
	}
	if n.DefLine != 6 || !strings.HasSuffix(n.DefFile, "fifo.VHD") {
		t.Errorf("defined at %s:%d", n.DefFile, n.DefLine)
	}
	// The SystemVerilog's spelling of what it names, VHDL's for the rest.
	want := []string{
		"in clk 1 bit 13 lines", "in Rst_n 1 bit 13 lines", "in d 12 bits 14 lines",
		"out q 8 bits 15 lines", "in word 32 bits 16 lines", "out many 128 bits 17 lines",
		"in vec 24 bits 18 lines", "in req 37 bits 19 lines", "out n 3 bits 20 lines",
		"out s 4 bits 21 lines", "inout io 1 bit 22 lines", `in \reg 32 bits 23 lines`,
		"in flag 1 bit 24 lines", "in odd 0 bits 25 lines", "in open_v 0 bits 26 lines",
	}
	if got := ports(n); !slices.Equal(got, want) {
		t.Errorf("ports:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	var params []string
	for _, p := range n.Params {
		params = append(params, p.Name+"="+p.Show(hier.Decimal))
	}
	if got := strings.Join(params, " "); got != "width=12 DEPTH=16 RST=165" {
		t.Errorf("generics: %s", got)
	}
	msgs := messages(res)
	for _, w := range []string{"width of port odd is unknown: log2", "width of port open_v is unknown"} {
		if !strings.Contains(msgs, w) {
			t.Errorf("no warning %q in:\n%s", w, msgs)
		}
	}
	if e, _ := res.Counts(); e != 0 {
		t.Errorf("errors:\n%s", msgs)
	}
}

const leafVHD = `entity leaf is port (a : in bit; y : out bit); end;
entity spare is port (a : in nothing_t); end spare;
`

func TestVHDLTopsAndPrecedence(t *testing.T) {
	// Entities are never tops, and one nothing uses is not warned about.
	top := "module top; logic a, y; leaf u (.a(a), .y(y)); endmodule\n"
	res, tree, err := loadVHDL(t, map[string]string{"top.sv": top, "leaf.vhd": leafVHD},
		Options{}, "top.sv", "leaf.vhd")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Design.Tops) != 1 || len(tree.All) != 2 || len(res.Diagnostics) != 0 {
		t.Errorf("%d tops, %d nodes: %s", len(res.Design.Tops), len(tree.All), messages(res))
	}
	if len(res.Files) != 2 {
		t.Errorf("files %v", res.Files)
	}
	_, _, err = loadVHDL(t, map[string]string{"leaf.vhd": leafVHD}, Options{Tops: []string{"leaf"}}, "leaf.vhd")
	if err == nil || !strings.Contains(err.Error(), "VHDL entity") {
		t.Errorf("--top leaf: %v", err)
	}
	if _, _, err = loadVHDL(t, map[string]string{"leaf.vhd": leafVHD}, Options{}, "leaf.vhd"); err == nil {
		t.Error("VHDL alone loaded")
	}
	// A SystemVerilog module of the name wins.
	stub := "module leaf(input a, output y); endmodule\n"
	_, tree, err = loadVHDL(t, map[string]string{"top.sv": top, "stub.sv": stub, "leaf.vhd": leafVHD},
		Options{}, "top.sv", "stub.sv", "leaf.vhd")
	if err != nil {
		t.Fatal(err)
	}
	if n := find(t, tree, "top.u"); n.VHDL || !strings.HasSuffix(n.DefFile, "stub.sv") {
		t.Errorf("u is from %s", n.DefFile)
	}
}

func TestVHDLCaseAndLibDirs(t *testing.T) {
	top := "module top; LEAF u0 (); Leaf u1 (); endmodule\n"
	res, tree, err := loadVHDL(t, map[string]string{"top.sv": top, "lib/leaf.vhd": leafVHD},
		Options{LibDirs: []string{"lib"}, Tops: []string{"top"}}, "top.sv")
	if err != nil {
		t.Fatal(err)
	}
	if n := find(t, tree, "top.u0"); !n.VHDL || n.Module != "LEAF" {
		t.Errorf("u0: %q %s", hier.Tag(n), messages(res))
	}
	if n := find(t, tree, "top.u1"); !n.Unresolved {
		t.Errorf("u1 is not a black box")
	}
	if !strings.Contains(messages(res), "also as Leaf") {
		t.Errorf("no warning of the spellings:\n%s", messages(res))
	}
}
