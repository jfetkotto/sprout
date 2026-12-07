// What a net's info pane has to tell apart.
package ni_pkg;
  typedef enum logic [1:0] {CPU = 0, DMA = 1, DBG = 2} master_e;
  typedef struct packed {
    logic [7:0] addr;
    logic [3:0] data;
    logic       valid;
  } req_t;
  typedef struct packed {
    master_e from;
    logic    go;
  } grant_t;
endpackage

interface ni_bus;
  logic       sel;
  logic [7:0] wdata;
  logic [7:0] rdata;
  logic       spare;
  modport master (output sel, output wdata, input rdata);
  modport slave (input sel, input wdata, output rdata);
endinterface

module ni_master (input logic [7:0] d, output logic [7:0] q, ni_bus.master bus);
  assign bus.sel = d[0];
  assign bus.wdata = d;
  assign q = bus.rdata;
endmodule

module ni_slave (ni_bus.slave bus);
  assign bus.rdata = bus.sel ? bus.wdata : '0;
endmodule

module ni_sync (input logic data_a, output logic data);
  assign data = data_a;
endmodule

module ni_wide (input logic [1:0] d, output logic [1:0] q);
  assign q = d;
endmodule

module ni_top
  import ni_pkg::*;
(
  input  logic       clk,
  input  logic [3:0] a,
  input  logic [1:0] sel,
  input  logic [7:0] din,
  output logic       y,
  output logic [3:0] z,
  output logic       w,
  output logic [7:0] dout,
  output logic [12:0] raw,
  output logic [7:0] lane
);
  localparam int HI = 3;
  logic [3:0]      data_a, data;
  req_t            req;
  logic [1:0][7:0] lanes;
  logic [7:0]      mem [0:2];
  logic [3:0]      regs;
  master_e         owner;
  grant_t          grant;
  ni_bus           u_bus ();

  assign data_a[0] = a[0];
  assign data_a[1] = a[1];
  assign data_a[HI:2] = a[3:2];
  assign y = data[0];
  assign w = data[sel];
  for (genvar i = 0; i < 2; i++) begin : la_Sync
    ni_sync u_s (.data_a(data_a[i]), .data(data[i]));
  end
  ni_wide u_w (.d(data_a[HI-:2]), .q(data[2+:2]));
  assign z = data;

  assign req.addr = din;
  assign req.data = din[3:0];
  assign req.valid = a[0];
  assign raw = req;
  assign dout = req[12:5];

  assign lanes[DMA] = din;
  assign lanes[CPU] = ~din;
  assign lane = lanes[DMA];
  assign mem[CPU] = lanes[0];

  always_ff @(posedge clk) begin
    regs[0] <= a[0];
    regs[3:1] <= data[3:1];
  end

  ni_master u_m (.d(din), .q(), .bus(u_bus.master));
  ni_slave  u_sl (.bus(u_bus));

  assign owner = grant.from;
  assign grant = '{from: DMA, go: a[0]};
endmodule
