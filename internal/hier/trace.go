package hier

// Tracing a net across the hierarchy. Within one node's schematic a net
// runs from its drivers to its loads; at the node's edge it carries on, up
// through a port to the instance's pin in the parent, or down through an
// instance's pin to the port inside. These follow it across as far as it
// goes without ambiguity, so a browser can walk a signal from where it is
// made to everything it reaches, not just to the edge of the module on
// screen.

// End is where a net meets something in a node's schematic: one of the
// node's ports, or a pin of one of its cells.
type End struct {
	Node *Node
	// Port is the port, pointing into Node.Schematic().Ports, or nil.
	Port *SchPort
	// Cell is the cell, when Port is nil, and Pin the index of its pin in
	// Cell.In, or Cell.Out if Out is set.
	Cell *Cell
	Pin  int
	Out  bool
	// Net is the net, by its name in Node.
	Net string
}

// Name names the end within its node: "port clk", or "u_alu.y".
func (e End) Name() string {
	if e.Port != nil {
		return "port " + e.Port.Name
	}
	pins := e.Cell.In
	if e.Out {
		pins = e.Cell.Out
	}
	if e.Pin < len(pins) {
		return PinName(e.Cell, pins[e.Pin])
	}
	return e.Cell.Name
}

// PinName names pin p of cell c in a message: "u_alu.y", or for a flop's
// clock, drawn as a triangle named ">", "count clock"; just the cell's
// name for a pin with none, such as a gate's.
func PinName(c *Cell, p Pin) string {
	switch {
	case p.Clock:
		return c.Name + " clock"
	case p.Name == "":
		return c.Name
	}
	return c.Name + "." + p.Name
}

type nodeNet struct {
	n   *Node
	net string
}

// drivers are the ends that drive net in n: input and inout ports, and
// cells' outputs.
func (n *Node) drivers(net string) []End {
	s := n.Schematic()
	var out []End
	for i := range s.Ports {
		p := &s.Ports[i]
		if p.Dir != Out && p.NetName() == net {
			out = append(out, End{Node: n, Port: p, Net: net})
		}
	}
	for _, c := range s.Cells {
		for k, p := range c.Out {
			for _, pn := range p.Nets {
				if pn == net {
					out = append(out, End{Node: n, Cell: c, Pin: k, Out: true, Net: net})
					break
				}
			}
		}
	}
	return out
}

// loads are the ends that read net in n: cells' inputs, then output ports.
func (n *Node) loads(net string) []End {
	s := n.Schematic()
	var out []End
	for _, c := range s.Cells {
		for k, p := range c.In {
			for _, pn := range p.Nets {
				if pn == net {
					out = append(out, End{Node: n, Cell: c, Pin: k, Net: net})
					break
				}
			}
		}
	}
	for i := range s.Ports {
		p := &s.Ports[i]
		if p.Dir == Out && p.NetName() == net {
			out = append(out, End{Node: n, Port: p, Net: net})
		}
	}
	return out
}

// cellIn is the cell that is n in its parent's schematic.
func (n *Node) cellIn() *Cell {
	if n.Parent == nil {
		return nil
	}
	for _, c := range n.Parent.Schematic().Cells {
		if c.Node == n {
			return c
		}
	}
	return nil
}

// port is n's port named name, or nil.
func (n *Node) port(name string) *SchPort {
	s := n.Schematic()
	for i := range s.Ports {
		if s.Ports[i].Name == name {
			return &s.Ports[i]
		}
	}
	return nil
}

// declares reports whether a generate block declares name itself, rather
// than using its parent's signal.
func (n *Node) declares(name string) bool {
	if n.src == nil || n.src.Scope == nil {
		return true
	}
	sym, ok := n.src.Scope.Own(name)
	return ok && sym != nil
}

// Driver is what drives net in n, followed across the hierarchy: up
// through an input port to what drives the instance's pin in the parent,
// and down through an instance's output to what drives its port inside,
// until it reaches a register, logic, a constant or a port of the top. It
// stops at the last edge crossed where the way on is not clear: a net with
// no driver or several, or a pin wired to an expression of several
// signals. ok is false if net has no single driver in n itself.
func (n *Node) Driver(net string) (e End, ok bool) {
	seen := map[nodeNet]bool{}
	for !seen[nodeNet{n, net}] {
		seen[nodeNet{n, net}] = true
		ds := n.drivers(net)
		if len(ds) == 0 && n.Kind == Block && n.Parent != nil && !n.declares(net) {
			// A block's signal from outside is driven in the parent.
			n = n.Parent
			continue
		}
		if len(ds) != 1 {
			return e, ok
		}
		e, ok = ds[0], true
		switch {
		case e.Port != nil && e.Port.Dir == In:
			c := n.cellIn()
			if c == nil {
				return e, ok
			}
			pin := pinNamed(c.In, e.Port.Name)
			if pin == nil || len(pin.Nets) != 1 {
				return e, ok
			}
			n, net = n.Parent, pin.Nets[0]
		case e.Cell != nil && e.Cell.Kind == CellInstance && e.Cell.Node != nil:
			p := e.Cell.Node.port(e.Cell.Out[e.Pin].Name)
			if p == nil || p.Dir != Out {
				return e, ok
			}
			n, net = e.Cell.Node, p.NetName()
		case e.Cell != nil && e.Cell.Kind == CellBlock && e.Cell.Node != nil:
			n = e.Cell.Node // a block drives the parent's signal by name
		default:
			return e, ok
		}
	}
	return e, ok
}

func pinNamed(ps []Pin, name string) *Pin {
	for i := range ps {
		if ps[i].Name == name {
			return &ps[i]
		}
	}
	return nil
}

// Loads are what net in n reaches, followed across the hierarchy: down
// through an instance's input to the loads of its port inside, and up
// through an output port to the loads of the instance's pin in the parent.
// The ends are the registers, logic and other cells it reaches, and the
// ports and pins where it goes no further (an input nothing inside reads,
// an output of the top), depth first, in the order of each schematic. It
// stops at limit ends; complete is false if there were more.
func (n *Node) Loads(net string, limit int) (ends []End, complete bool) {
	seen := map[nodeNet]bool{}
	full := false
	var walk func(n *Node, net string)
	// through walks on from boundary end b into (m, mnet), keeping b as
	// the end if the net goes nowhere there.
	through := func(b End, m *Node, mnet string) {
		before := len(ends)
		walk(m, mnet)
		if len(ends) == before && !full {
			ends = append(ends, b)
		}
	}
	walk = func(n *Node, net string) {
		if seen[nodeNet{n, net}] {
			return
		}
		seen[nodeNet{n, net}] = true
		for _, e := range n.loads(net) {
			if len(ends) >= limit {
				full = true
				return
			}
			switch {
			case e.Port != nil:
				c := n.cellIn()
				var pin *Pin
				if c != nil {
					pin = pinNamed(c.Out, e.Port.Name)
				}
				if pin == nil || len(pin.Nets) == 0 {
					ends = append(ends, e)
					continue
				}
				before := len(ends)
				for _, pn := range pin.Nets {
					walk(n.Parent, pn)
				}
				if len(ends) == before && !full {
					ends = append(ends, e)
				}
			case e.Cell.Kind == CellInstance && e.Cell.Node != nil:
				p := e.Cell.Node.port(e.Cell.In[e.Pin].Name)
				if p == nil || p.Dir != In {
					ends = append(ends, e)
					continue
				}
				through(e, e.Cell.Node, p.NetName())
			case e.Cell.Kind == CellBlock && e.Cell.Node != nil:
				through(e, e.Cell.Node, net)
			default:
				ends = append(ends, e)
			}
		}
		if n.Kind == Block && n.Parent != nil && !n.declares(net) {
			// A block's signal from outside is read in the parent too.
			walk(n.Parent, net)
		}
	}
	walk(n, net)
	return ends, !full
}
