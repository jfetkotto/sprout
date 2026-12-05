// Black boxes: cellx and celly are defined nowhere; padcell comes from a
// library file.
module bb_top (input a, output y, inout p);
  wire n;
  wire [2:0] v;
  cellx #(.W(3)) u_cell (.A(a), .Z(n), .PAD(p));
  celly u [2:0] (.I(v));
  cellx u_pos (a, n, p);
  padcell u_pad (.PAD(p), .C(ext));
  plain u_plain (.i(a), .o(floating));
  assign y = n;
endmodule

module plain (input i, output o);
  assign o = i;
endmodule
