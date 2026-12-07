interface in_Bus;
  logic ck;
  logic req;
endinterface

module leaf;
  logic x;
endmodule

module Slaves (in_Bus up, in_Bus down [1:0]);
  for (genvar i = 0; i < 2; i++) begin : la_s
    assign down[i].ck = up.ck;
  end
endmodule

module Master (in_Bus up, in_Bus down [1:0]);
  in_Bus upInt ();
  in_Bus downInt [1:0] ();
  assign upInt.ck = up.ck;
  Slaves u_Slaves (.up(upInt), .down(downInt));
  for (genvar i = 0; i < 2; i++) begin : la_out
    assign down[i].ck     = downInt[i].ck;
    assign downInt[i].req = down[i].req;
  end
endmodule

module Procs (input logic d, input logic sel, output logic y, output logic q);
  in_Bus bus [1:0] ();
  in_Bus grid [1:0][1:0] ();
  logic held;
  leaf u [1:0] ();

  always_comb bus[1].req = d;
  assign y = bus[0].ck;
  always_ff @(posedge bus[0].ck) held <= d;
  always_ff @(posedge bus[1].ck) bus[0].req <= d;
  always_comb q = bus[sel].req;
  assign u[0].x = d;

  for (genvar i = 0; i < 2; i++) begin : la_i
    for (genvar j = 0; j < 2; j++) begin : la_j
      assign grid[i][j].ck = d;
    end
  end

  if (1) begin : la_own
    in_Bus bus [1:0] ();
    assign bus[0].req = d;
  end
endmodule

module Dirs (input logic d, output logic y);
  in_Bus both ();
  in_Bus wr ();
  in_Bus rd ();
  assign both.req = both.ck;
  if (1) begin : la_both
    assign both.ck = d;
    assign y = both.req;
  end
  if (1) begin : la_write
    assign wr.req = d;
  end
  if (1) begin : la_read
    wire w = rd.ck;
  end
endmodule

module ifelem_root (input logic ck, input logic d, input logic sel);
  in_Bus up ();
  in_Bus down [1:0] ();
  assign up.ck = ck;
  Master u_Master (.up(up), .down(down));
  Procs u_Procs (.d(d), .sel(sel), .y(), .q());
  Dirs u_Dirs (.d(d), .y());
endmodule
