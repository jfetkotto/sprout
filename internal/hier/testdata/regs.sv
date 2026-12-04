// Register detection cases; see registers_test.go.
module regs #(parameter int W = 4) (
  input  logic         clk, rst_n, en,
  input  logic [W-1:0] d,
  output logic [W-1:0] q,
  output logic         comb_o
);
  logic [W-1:0] a, b;
  logic [2:0]   cnt;
  logic         lat;
  logic [W-1:0] c;
  wire          w;

  always_ff @(posedge clk or negedge rst_n)
    if (!rst_n) q <= '0;
    else for (int i = 0; i < 1; i++) q <= d;

  always @(posedge clk) {a, b} <= {d, d};

  always_ff @(negedge clk) cnt <= cnt + 1'b1;

  always_latch if (en) lat = d[0];
  always_comb c = d;
  assign comb_o = c[0] ^ lat;
  assign w = 1'b0;

  if (W > 2) begin : g_extra
    logic flag;
    always_ff @(posedge clk) flag <= en;
  end
endmodule

module regs_top;
  logic       clk, rst_n, en, o1, o2;
  logic [7:0] d8, q8;
  logic [1:0] d2, q2;
  regs #(.W(8)) u_wide (.clk(clk), .rst_n(rst_n), .en(en), .d(d8), .q(q8), .comb_o(o1));
  regs #(.W(2)) u_narrow (.clk(clk), .rst_n(rst_n), .en(en), .d(d2), .q(q2), .comb_o(o2));
endmodule
