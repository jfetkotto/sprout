// A "generate ... endgenerate" region only brackets module items (LRM 27.3),
// so what it holds is the module's own.
module gr_sync (input logic data_a, output logic data);
  assign data = data_a;
endmodule

module gr_top (input logic a, input logic clk, output logic y, output logic q);
  generate
    localparam int N = 2;
    logic [N-1:0] data_a, data;
    wire both = &data;
    assign data_a[0] = a;
    assign y = data[0];
    always_ff @(posedge clk) q <= both;
    for (genvar i = 0; i < N; i++) begin : la_Sync
      gr_sync u_s (.data_a(data_a[i]), .data(data[i]));
    end
  endgenerate
endmodule
