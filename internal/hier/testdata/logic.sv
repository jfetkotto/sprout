// Logic for the gate tests: a case, a concatenation target, a part
// select target and a loop.
module logic_top (
  input  logic [1:0] op,
  input  logic [7:0] a, b,
  output logic [7:0] y,
  output logic       c,
  output logic [7:0] s,
  output logic [3:0] n
);
  always_comb begin
    case (op)
      2'd0: y = a & b;
      2'd1: y = a | b | 8'hff;
      default: y = '0;
    endcase
  end
  assign {c, s} = a + b;
  always_comb begin
    n = '0;
    for (int i = 0; i < 8; i++) n = n + a[i];
  end
endmodule
