interface blk_if;
  logic v;
  modport mo (output v);
  modport mi (input v);
endinterface

module blk_leaf (blk_if.mi b);
endmodule

module blk_mod (blk_if.mi up);
  blk_if grid [1:0][1:0] ();
  blk_if single ();
  for (genvar i = 0; i < 2; i++) begin : gr
    for (genvar j = 0; j < 2; j++) begin : gc
      blk_leaf u (.b(grid[i][j]));
    end
  end
  begin : pass
    blk_leaf p (.b(up));
    blk_leaf s (.b(single));
  end
  begin : own
    blk_if inner ();
    blk_leaf q (.b(inner));
  end
endmodule

module blk_root;
  blk_if outer ();
  blk_mod m (.up(outer));
endmodule
