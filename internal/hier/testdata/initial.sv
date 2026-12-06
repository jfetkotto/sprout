module in_top (input logic clk, input logic [3:0] a, output logic [3:0] y);
  wire  [3:0] w_net   = a;
  tri1  [3:0] w_tri1  = a;
  uwire [3:0] w_uwire = a;
  logic [3:0] v_init  = 4'h5;
  reg   [3:0] r_flop  = 4'h3;
  logic [3:0] c_comb  = 4'h1;
  always_ff @(posedge clk) r_flop <= a;
  always_comb begin
    logic [3:0] t = a;
    c_comb = t;
  end
  if (1) begin : g
    wire [3:0] g_net = a;
  end
  assign y = w_net ^ w_tri1 ^ w_uwire ^ v_init ^ r_flop ^ c_comb ^ g.g_net;
endmodule
