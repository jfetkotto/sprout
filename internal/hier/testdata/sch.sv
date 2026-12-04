// A small design for the schematic tests: a counter with an enable, a
// comparator and a child instance.
module sch_top (
  input  logic       clk,
  input  logic       rst_n,
  input  logic       en,
  input  logic [7:0] limit,
  output logic       hit,
  output logic [7:0] shown
);
  logic [7:0] count, held;
  always_ff @(posedge clk or negedge rst_n)
    if (!rst_n)  count <= '0;
    else if (en) count <= count + 1'b1;
  always_ff @(posedge clk) held <= count;
  assign hit = (count == limit);
  sch_buf u_buf (.a(held), .y(shown));
  logic [7:0] dup [2];
  for (genvar i = 0; i < 2; i++) begin : g
    sch_buf u (.a(count), .y(dup[i]));
  end
endmodule

module sch_buf (
  input  logic [7:0] a,
  output logic [7:0] y
);
  always_comb y = a;
endmodule
