module ni_leaf (input logic [3:0] d, output logic [3:0] q);
  assign q = d;
endmodule

module ni_top (input logic [3:0] a, input logic [3:0] b, output logic [3:0] y);
  wire [3:0] sum = a & b;
  logic [3:0] seed = 4'h3;
  if (1) begin : blk
    wire [3:0] inner = sum;
    ni_leaf u (.d(inner), .q(y));
  end
endmodule
