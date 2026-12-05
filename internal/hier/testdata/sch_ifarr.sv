interface arr_if;
  logic v;
  modport mi (input v);
endinterface

module arr_leaf (arr_if.mi b);
endmodule

module arr_top (arr_if.mi p);
  arr_if bus [3:0] ();
  arr_if single ();
  arr_leaf u1 (.b(bus[1]));
  arr_leaf u2 (.b(bus[2].mi));
  arr_leaf us (.b(single));
  arr_leaf up (.b(p));
endmodule

module arr_root;
  arr_if outer ();
  arr_top t (.p(outer));
endmodule
