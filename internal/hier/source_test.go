package hier

import (
	"strings"
	"testing"
)

func TestBlockEnd(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      int
	}{
		{"assign", "assign a = b;\nassign c = d;", 1},
		{"assign over lines", "assign a = b\n  & c;\nend", 2},
		{"begin end, then a generate's end", "always_comb begin\n  a = b;\n  for (int i = 0; i < N; i++) begin\n    a = c;\n  end\nend\nend", 6},
		{"no begin", "always_comb y = a;\nend", 1},
		{"if else", "always_ff @(posedge clk)\n  if (r) begin\n    q <= 0;\n  end else begin\n    q <= d;\n  end\nend", 6},
		{"if else without begin", "always_ff @(posedge clk)\n  if (r) q <= 0;\n  else q <= d;\nassign x = y;", 3},
		{"case", "always_comb\n  case (s)\n    0: y = a;\n    default: y = b;\n  endcase\nend", 5},
		{"a for without begin", "always_comb for (int i = 0; i < 4; i++) y[i] = a[i];\nend", 1},
		{"words in comments and strings", "always_comb begin // end\n  /* end\n  end */ a = \"end\";\nend\nend", 4},
		{"end with a label", "always_comb begin : blk\n  a = b;\nend : blk\nend", 3},
	} {
		if got := BlockEnd(strings.Split(tc.src, "\n"), 1); got != tc.want {
			t.Errorf("%s: ends on line %d, want %d", tc.name, got, tc.want)
		}
	}
}
