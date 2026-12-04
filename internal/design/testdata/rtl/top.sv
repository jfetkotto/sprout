`include "defs.svh"

module top;
  for (genvar i = 0; i < `LEAF_COUNT; i++) begin : g
    leaf #(.W(`WIDTH)) u_leaf ();
  end
`ifdef FAST
  leaf u_fast ();
`endif
endmodule
