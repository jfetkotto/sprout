// A design whose cells come from libraries: cella from a -y directory
// (which needs cellb from the same directory), cellc from a .sv-only
// directory, celld from a library list, celle from nowhere.
module chip (input a, output y);
  wire n1, n2, n3, n4;
  cella u_a (.I(a), .O(n1));
  cellc u_c (.I(n1), .O(n2));
  celld u_d (.I(n2), .O(n3));
  celle u_e (.I(n3), .O(n4));
  assign y = n4;
endmodule
