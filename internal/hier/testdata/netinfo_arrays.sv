// Arrays of interfaces and unpacked structs in a net's info pane.
interface na_if;
  logic req;
  logic ack;
endinterface

module na_end (na_if b);
  assign b.ack = b.req;
endmodule

module na_many (na_if b [2]);
  assign b[0].ack = b[1].req;
endmodule

module na_top (input logic x, output logic y);
  typedef struct { logic [3:0] hi; logic lo [2]; } pair_t;
  pair_t pairs [2];
  na_if  bus [2] ();

  assign pairs[1].hi = {4{x}};
  assign pairs[0].lo[1] = x;
  assign y = pairs[1].hi[2];

  assign bus[0].req = x;
  na_end  u_one (.b(bus[1]));
  na_many u_all (.b(bus));
endmodule
