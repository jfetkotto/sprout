package gui

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/jfetkotto/sprout/internal/hier"
	"github.com/jfetkotto/sprout/internal/schematic"
)

// schematicJSON is a node's schematic, or the gates of one of its logic
// clouds, for the page's schematic window: the drawing as SVG, and what it
// shows, for the page to describe and follow.
type schematicJSON struct {
	Node int `json:"node"`
	// Cloud is the cloud whose gates these are, an index into the node's
	// cells, or -1 for the node's own schematic.
	Cloud     int    `json:"cloud"`
	CloudName string `json:"cloudName,omitempty"`
	CloudLine int    `json:"cloudLine,omitempty"`
	// Source is the cloud's source, when Cloud is set.
	Source *sourceJSON `json:"source,omitempty"`

	SVG string `json:"svg"`
	// Margin is how far the SVG's origin is from its top left, in pixels.
	Margin  int          `json:"margin"`
	Width   int          `json:"width"`
	Height  int          `json:"height"`
	Objects []objectJSON `json:"objects"`
	Nets    []netJSON    `json:"nets"`
}

// objectJSON is a port or cell of a drawing.
type objectJSON struct {
	// Kind is port, instance, block, flop, logic, gate or const.
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Label string `json:"label,omitempty"`
	// Line is where logic is written, which names it in messages.
	Line int `json:"line,omitempty"`
	// Dir is a port's direction: in, out or inout.
	Dir string `json:"dir,omitempty"`
	// Node is the hierarchy node an instance or block is, or -1.
	Node int `json:"node"`
	// Cell is the index of the cell in the node's schematic, for a logic
	// cloud to be opened by and a trace's ends to be found by; -1 for a
	// port, and for everything in a cloud's gates.
	Cell int `json:"cell"`
	// Port is the index of a port in the node's schematic, else -1.
	Port int `json:"port"`
	// Box is its x, y, width and height in the SVG's pixels.
	Box [4]int    `json:"box"`
	In  []pinJSON `json:"in"`
	Out []pinJSON `json:"out"`
	// Info is what the info pane lists for it, as key and value pairs.
	Info   [][2]string `json:"info"`
	Source *sourceJSON `json:"source,omitempty"`
}

type pinJSON struct {
	Name string `json:"name"`
	// Net is the net it is wired to, an index into the drawing's nets, or
	// -1 for a pin left open.
	Net int `json:"net"`
}

type netJSON struct {
	Name    string    `json:"name"`
	Drivers []endJSON `json:"drivers"`
	Loads   []endJSON `json:"loads"`
}

type endJSON struct {
	Obj int  `json:"obj"`
	Pin int  `json:"pin"`
	Out bool `json:"out,omitempty"`
}

// sourceJSON is lines From to To of a file.
type sourceJSON struct {
	File  string   `json:"file"`
	From  int      `json:"from"`
	To    int      `json:"to"`
	Lines []string `json:"lines"`
}

// schematics builds and keeps schematics. The tree builds a node's
// schematic, and a cloud's gates, once and caches them, which is not safe
// from several requests at once, so one lock covers it all; a drawing is
// kept, as laying out a large module takes a while.
type schematics struct {
	mu    sync.Mutex
	done  map[[2]int]*schematicJSON
	files map[string][]string
}

func newSchematics() *schematics {
	return &schematics{done: map[[2]int]*schematicJSON{}, files: map[string][]string{}}
}

// get returns node n's schematic, or with cloud >= 0 the gates of that
// cell, which must be logic; nil if there is no such cloud.
func (s *schematics) get(n *hier.Node, cloud int) *schematicJSON {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := [2]int{n.Index, cloud}
	if j := s.done[key]; j != nil {
		return j
	}
	sch := n.Schematic()
	out := &schematicJSON{Node: n.Index, Cloud: cloud}
	if cloud >= 0 {
		if cloud >= len(sch.Cells) || sch.Cells[cloud].Kind != hier.CellLogic {
			return nil
		}
		c := sch.Cells[cloud]
		out.CloudName, out.CloudLine = c.Name, c.Line
		out.Source = s.source(n, c)
		sch = c.Logic()
	}
	d := schematic.LayoutSVG(sch)
	out.SVG, out.Width, out.Height, out.Margin = d.SVG, d.W, d.H, schematic.Margin
	cellOf := map[*hier.Cell]int{}
	if cloud < 0 {
		for i, c := range sch.Cells {
			cellOf[c] = i
		}
	}
	netOf := map[string]int{}
	for i, nt := range d.Nets {
		netOf[nt.Name] = i
		j := netJSON{Name: nt.Name, Drivers: []endJSON{}, Loads: []endJSON{}}
		for _, e := range nt.Drivers {
			j.Drivers = append(j.Drivers, endJSON{e.Obj, e.Pin, e.Out})
		}
		for _, e := range nt.Loads {
			j.Loads = append(j.Loads, endJSON{e.Obj, e.Pin, e.Out})
		}
		out.Nets = append(out.Nets, j)
	}
	pins := func(ps []hier.Pin) []pinJSON {
		out := []pinJSON{}
		for _, p := range ps {
			net := -1
			if len(p.Nets) > 0 {
				if i, ok := netOf[p.Nets[0]]; ok {
					net = i
				}
			}
			out = append(out, pinJSON{Name: p.Name, Net: net})
		}
		return out
	}
	file := hier.RelPath(n.SourceFile())
	at := func(line int) [][2]string {
		if file == "" || line <= 0 {
			return nil
		}
		return [][2]string{{"at", fmt.Sprintf("%s:%d", file, line)}}
	}
	for _, o := range d.Objects {
		j := objectJSON{Node: -1, Cell: -1, Port: -1,
			Box: [4]int{o.X*schematic.Unit + schematic.Margin, o.Y*schematic.Unit + schematic.Margin, o.W * schematic.Unit, o.H * schematic.Unit}}
		if p := o.Port; p != nil {
			j.Kind, j.Name = "port", p.Name
			if cloud < 0 {
				for k := range sch.Ports {
					if &sch.Ports[k] == p {
						j.Port = k
					}
				}
			}
			j.Dir = map[hier.PinDir]string{hier.In: "in", hier.Out: "out", hier.InOut: "inout"}[p.Dir]
			j.In, j.Out = []pinJSON{}, []pinJSON{}
			net := pinJSON{Name: p.Name, Net: -1}
			if i, ok := netOf[p.NetName()]; ok {
				net.Net = i
			}
			if p.Dir == hier.Out {
				j.In = append(j.In, net)
			} else {
				j.Out = append(j.Out, net)
			}
			j.Info = append(j.Info, [2]string{"port", map[hier.PinDir]string{hier.In: "input", hier.Out: "output", hier.InOut: "inout"}[p.Dir]})
			if p.Bits > 0 {
				j.Info = append(j.Info, [2]string{"width", hier.Plural(p.Bits, "bit")})
			}
			j.Info = append(j.Info, at(p.Line)...)
			out.Objects = append(out.Objects, j)
			continue
		}
		c := o.Cell
		j.Name, j.Label, j.In, j.Out = c.Name, c.Label, pins(c.In), pins(c.Out)
		if c.Node != nil {
			j.Node = c.Node.Index
		}
		if i, ok := cellOf[c]; ok {
			j.Cell = i
		}
		names := func(ps []hier.Pin) string {
			var s []string
			for _, p := range ps {
				s = append(s, p.Nets...)
			}
			return strings.Join(s, ", ")
		}
		add := func(k, v string) {
			if v != "" {
				j.Info = append(j.Info, [2]string{k, v})
			}
		}
		switch c.Kind {
		case hier.CellInstance:
			j.Kind = "instance"
		case hier.CellBlock:
			j.Kind = "block"
		case hier.CellFlop:
			j.Kind = "flop"
			add("kind", "register")
			add("type", c.Label)
			if c.Bits > 0 {
				add("flops", fmt.Sprint(c.Bits))
			}
			for _, p := range c.In {
				switch {
				case p.Clock:
					add("clock", strings.Join(p.Nets, ", "))
				case p.Name == "R":
					add("reset", strings.Join(p.Nets, ", "))
				case p.Name == "D":
					add("D", strings.Join(p.Nets, ", "))
				}
			}
			j.Info = append(j.Info, at(c.Line)...)
		case hier.CellLogic:
			j.Kind, j.Line = "logic", c.Line
			add("kind", "logic")
			add("reads", names(c.In))
			add("drives", names(c.Out))
			j.Info = append(j.Info, at(c.Line)...)
			j.Source = s.source(n, c)
		case hier.CellGate:
			j.Kind = "gate"
			add("kind", "operator")
		case hier.CellConst:
			j.Kind = "const"
			add("kind", "constant")
		}
		out.Objects = append(out.Objects, j)
	}
	if out.Objects == nil {
		out.Objects = []objectJSON{}
	}
	if out.Nets == nil {
		out.Nets = []netJSON{}
	}
	s.done[key] = out
	return out
}

// source is a logic cell's source, or nil if its file cannot be read.
func (s *schematics) source(n *hier.Node, c *hier.Cell) *sourceJSON {
	file := n.SourceFile()
	lines, ok := s.files[file]
	if !ok {
		if data, err := os.ReadFile(file); err == nil {
			lines = strings.Split(strings.TrimRight(string(data), "\n"), "\n")
		}
		s.files[file] = lines
	}
	from, to := c.SourceRange(lines)
	if from == 0 {
		return nil
	}
	return &sourceJSON{File: hier.RelPath(file), From: from, To: to, Lines: lines[from-1 : to]}
}

// netInfoJSON describes a signal for the info pane (hier.Node.NetInfo). Rows
// is empty for a net that is not a signal.
type netInfoJSON struct {
	Rows []infoRowJSON `json:"rows"`
}

type infoRowJSON struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Depth int    `json:"depth,omitempty"`
}

// net describes the signal name of node n. It is asked for one net at a time,
// as working out every net's uses with the schematic would be slow.
func (s *schematics) net(n *hier.Node, name string) netInfoJSON {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, _ := n.NetInfo(name)
	out := netInfoJSON{Rows: []infoRowJSON{}}
	for _, r := range rows {
		out.Rows = append(out.Rows, infoRowJSON(r))
	}
	return out
}

// traceJSON is where a net goes across the hierarchy: its driver, or its
// loads (hier.Node.Driver and Loads).
type traceJSON struct {
	Ends     []traceEndJSON `json:"ends"`
	Complete bool           `json:"complete"`
}

// traceEndJSON is a hier.End: Cell or Port index into the node's schematic, as
// objectJSON's do, and Pin is numbered as the page numbers pins (k+1 for
// input k, -(k+1) for output k, 0 for a port).
type traceEndJSON struct {
	Node int    `json:"node"`
	Cell int    `json:"cell"`
	Port int    `json:"port"`
	Pin  int    `json:"pin"`
	Net  string `json:"net"`
	Name string `json:"name"`
}

// traceLimit is the most loads a trace lists, so a clock across a large
// design does not visit every module before the page can step to one.
const traceLimit = 2000

// trace is net's driver in n (loads false) or its loads, across the
// hierarchy.
func (s *schematics) trace(n *hier.Node, net string, loads bool) traceJSON {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ends []hier.End
	out := traceJSON{Ends: []traceEndJSON{}, Complete: true}
	if loads {
		ends, out.Complete = n.Loads(net, traceLimit)
	} else if e, ok := n.Driver(net); ok {
		ends = []hier.End{e}
	}
	for _, e := range ends {
		j := traceEndJSON{Node: e.Node.Index, Cell: -1, Port: -1, Net: e.Net, Name: e.Name()}
		sch := e.Node.Schematic()
		if e.Port != nil {
			for k := range sch.Ports {
				if &sch.Ports[k] == e.Port {
					j.Port = k
				}
			}
		} else {
			for k, c := range sch.Cells {
				if c == e.Cell {
					j.Cell = k
				}
			}
			j.Pin = e.Pin + 1
			if e.Out {
				j.Pin = -j.Pin
			}
		}
		out.Ends = append(out.Ends, j)
	}
	return out
}
