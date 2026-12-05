// Ports that take their direction and type from the port before them, and a
// variable port with an implicit type (LRM 23.2.2.3).
module inherit_top (input logic clk, rst, output logic [3:0] q, r, output var v);
  always_ff @(posedge clk) begin
    q <= 4'd1;
    r <= 4'd2;
    v <= rst;
  end
endmodule
