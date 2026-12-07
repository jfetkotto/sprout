// Clocks and resets that are a bit-select or a member of a signal.
package cs_cfg;
  localparam int CPU = 1;
endpackage

interface cs_if;
  logic ck, arst, data, clr, q;
endinterface

module cs_top (
  input  logic [3:0] ck,
  input  logic [3:0] arst,
  input  logic [2:0] rst_n,
  input  logic [1:0] sel,
  input  logic       d,
  cs_if              bus,
  output logic       q_plain,
  output logic       q_index,
  output logic       q_member,
  output logic       q_iface,
  output logic       q_neg,
  output logic       q_var,
  output logic       q_data,
  output logic       q_sync,
  output logic       q_vec,
  output logic       q_paren
);
  typedef struct packed { logic ck; logic rst; } clk_t;
  clk_t st_Clock;
  assign st_Clock = '{ck: ck[0], rst: arst[0]};

  always_ff @(posedge ck or posedge arst)
    if (arst) q_plain <= 1'b0; else q_plain <= d;

  always_ff @(posedge ck[cs_cfg::CPU] or posedge arst[cs_cfg::CPU])
    if (arst[cs_cfg::CPU]) q_index <= 1'b0; else q_index <= d;

  always_ff @(posedge st_Clock.ck or posedge st_Clock.rst)
    if (st_Clock.rst) q_member <= 1'b0; else q_member <= d;

  always_ff @(posedge bus.ck or negedge bus.arst)
    if (!bus.arst) q_iface <= 1'b0; else q_iface <= d;

  always_ff @(posedge ck[2] or negedge rst_n[2])
    if (!rst_n[2]) q_neg <= 1'b0; else q_neg <= d;

  always_ff @(posedge ck[sel])
    q_var <= d;

  // Other members of the clock's interface are still data.
  always_ff @(posedge bus.ck or posedge bus.arst)
    if (bus.arst) q_data <= 1'b0; else q_data <= bus.data;

  // A synchronous clear from the reset's interface is not the reset.
  always_ff @(posedge bus.ck or posedge bus.arst)
    if (bus.arst) q_sync <= 1'b0;
    else if (bus.clr) q_sync <= 1'b0;
    else q_sync <= d;

  // Another bit of the reset's vector is data.
  always_ff @(posedge ck[0] or posedge arst[0])
    if (arst[0]) q_vec <= 1'b0; else q_vec <= arst[1];

  // Parentheses, as flip-flop macros write them, change nothing.
  always_ff @(posedge (ck) or posedge (arst))
    if (arst) q_paren <= 1'b0; else q_paren <= d;

  // A register held in the clock's own interface.
  always_ff @(posedge bus.ck)
    bus.q <= d;
endmodule
