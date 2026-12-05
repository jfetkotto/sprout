interface prt_if;
  logic v;
  modport mi (input v);
endinterface

module prt_leaf (prt_if.mi b);
endmodule

module prt_many (prt_if.mi b [3:0]);
  prt_leaf l2 (.b(b[2]));
  for (genvar i = 0; i < 4; i++) begin : g
    prt_leaf u (.b(b[i]));
  end
endmodule

module prt_pair (prt_if.mi p [1:0]);
  prt_leaf l (.b(p[0]));
endmodule

module prt_top;
  prt_if bus [3:0] ();
  prt_if grid [1:0][1:0] ();
  prt_many whole (.b(bus));
  prt_pair slice (.p(grid[1]));
endmodule

module prt_copies;
  prt_if bus [3:0] ();
  prt_if grid [1:0][1:0] ();
  prt_leaf u [3:0] (.b(bus));
  prt_pair w [1:0] (.p(grid));
endmodule
