package hier

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jfetkotto/sprout/internal/design"
)

// netInfoText is a description as one line a row, indented by its depth.
func netInfoText(t *testing.T, n *Node, net string) string {
	t.Helper()
	rows, ok := n.NetInfo(net)
	if !ok {
		t.Fatalf("%s: no description of %s", n.Path, net)
	}
	var b strings.Builder
	for _, r := range rows {
		line := strings.Repeat("  ", r.Depth) + r.Key
		if r.Value != "" {
			line += " | " + r.Value
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func TestNetInfo(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("testdata", "netinfo.sv")},
		Tops:  []string{"ni_top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tr := Build(res.Design)
	for _, c := range []struct{ node, net, want string }{
		{"ni_top", "data_a", `kind | variable
type | logic [3:0]
width | 4 bits
declared | testdata/netinfo.sv:57
drivers | 3
  [0] | assign, line 66
  [1] | assign, line 67
  [3:2] | assign, line 68 (written [HI:2])
loads | 3
  [0] | la_Sync[0].data_a (written [i])
  [1] | la_Sync[1].data_a (written [i])
  [3:2] | u_w.d (written [HI-:2])
`},
		{"ni_top", "data", `drivers | 3
  [0] | la_Sync[0].data (written [i])
  [1] | la_Sync[1].data (written [i])
  [3:2] | u_w.q (written [2+:2])
loads | 4
  [0] | assign, line 69
  [sel] | assign, line 70
  all | assign, line 75
  [3:1] | always_ff logic, line 88
`},
		{"ni_top", "req", `type | req_t
width | 13 bits
declared | testdata/netinfo.sv:58
made of
  .addr | logic [7:0], bits [12:5]
  .data | logic [3:0], bits [4:1]
  .valid | logic, bit 0
drivers | 3
  .addr | assign, line 77 (bits [12:5])
  .data | assign, line 78 (bits [4:1])
  .valid | assign, line 79 (bit 0)
loads | 2
  all | assign, line 80
  [12:5] | assign, line 81 (covers .addr)
`},
		{"ni_top", "lanes", `type | logic [1:0][7:0]
width | 16 bits
declared | testdata/netinfo.sv:59
made of
  [1:0] | 2 of logic [7:0]
drivers | 2
  [1] | assign, line 83 (written [DMA], bits [15:8])
  [0] | assign, line 84 (written [CPU], bits [7:0])
`},
		{"ni_top", "mem", `type | logic [7:0], unpacked [0:2]
`},
		{"ni_top", "regs", `drivers | 1
  [0] | regs.Q
  [3:1] | regs.Q
`},
		{"ni_top", "u_bus", `kind | interface
type | ni_bus
declared | testdata/netinfo.sv:64
made of
  .sel | logic
  .wdata | logic [7:0]
  .rdata | logic [7:0]
  .spare | logic
drivers | 1
  all | u_bus (the interface itself)
loads | 2
  .sel | u_m.bus (modport master, writes)
  .wdata | u_m.bus (modport master, writes)
  .rdata | u_m.bus (modport master, reads)
  .rdata | u_sl.bus (modport slave, writes)
  .sel | u_sl.bus (modport slave, reads)
  .wdata | u_sl.bus (modport slave, reads)
`},
		{"ni_top.la_Sync[1]", "data_a", `loads | 1
  [1] | u_s.data_a (written [i])
`},
		{"ni_top.u_m", "bus", `kind | interface port
type | ni_bus.master
declared | testdata/netinfo.sv:24
made of
  .sel | output logic
  .wdata | output logic [7:0]
  .rdata | input logic [7:0]
`},
		{"ni_top.u_sl", "bus", `  .rdata | assign, line 31 (writes)
  .sel | assign, line 31 (reads)
  .wdata | assign, line 31 (reads)
`},
		{"ni_top", "owner", `made of
  0 | CPU
  1 | DMA
  2 | DBG
`},
		// A field's enum values are not listed.
		{"ni_top", "grant", `made of
  .from | master_e, bits [2:1]
  .go | logic, bit 0
drivers | 1
`},
	} {
		if got := netInfoText(t, nodeAt(t, tr, c.node), c.net); !strings.Contains(got, c.want) {
			t.Errorf("%s %s:\n%s\nlacks:\n%s", c.node, c.net, got, c.want)
		}
	}
	// A flop's D input is not a signal, and neither is an unknown name.
	for _, net := range []string{"regs D", "nothing"} {
		if _, ok := tr.Roots[0].NetInfo(net); ok {
			t.Errorf("%q has a description", net)
		}
	}
}

func TestNetInfoArrays(t *testing.T) {
	res, err := design.Load(context.Background(), design.Options{
		Files: []string{filepath.Join("testdata", "netinfo_arrays.sv")},
		Tops:  []string{"na_top"},
	})
	if err != nil {
		t.Fatal(err)
	}
	top := Build(res.Design).Roots[0]
	for net, want := range map[string]string{
		// u_all takes the whole array: only what it does with element 0.
		"bus[0]": `loads | 1
  .ack | u_all.b (writes)
`,
		"bus[1]": `loads | 2
  .ack | u_one.b (writes)
  .req | u_one.b (reads)
  .req | u_all.b (reads)
`,
		// An unpacked struct has fields but no bit positions.
		"pairs": `made of
  [0:1] | 2 of pair_t
    .hi | logic [3:0]
    .lo | logic, unpacked [0:1]
      [0:1] | 2 of logic
drivers | 2
  [1].hi | assign, line 20
  [0].lo[1] | assign, line 21
loads | 1
  [1].hi[2] | assign, line 22
`,
	} {
		if got := netInfoText(t, top, net); !strings.Contains(got, want) {
			t.Errorf("%s:\n%s\nlacks:\n%s", net, got, want)
		}
	}
}
