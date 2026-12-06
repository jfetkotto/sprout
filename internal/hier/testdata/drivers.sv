module dr_leaf (input logic i, output logic o);
  assign o = i;
endmodule

// Each signal is driven a different way; ini and v_port only have a value
// from the start, which is not a driver (LRM 6.8).
module dr_top (
  input  logic a, b,
  output logic v_port = 1'b0,
  output logic t_out
);
  wire  g_and, g_buf;
  logic ini, tsk, fn_arg, forced, via_leaf, plain;
  and  g1 (g_and, a, b);
  buf  g2 (g_buf, a);
  initial ini = 1'b1;
  task automatic split(input logic x, output logic y); y = x; endtask
  always_comb split(a, tsk);
  always_comb begin
    automatic logic tmp;
    tmp = a;
    plain = tmp;
  end
  dr_leaf u (.i(a), .o(via_leaf));
  assign t_out = g_and ^ g_buf ^ ini ^ tsk ^ via_leaf ^ plain ^ v_port;
endmodule
