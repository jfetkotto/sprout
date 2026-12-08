# sprout

<p align="center"><img src="docs/scene.svg" alt="The loading screen: a pixel-art tree with the sun, clouds and birds" width="512"></p>

**S**tructural **P**eek at **R**TL **O**rganisation and **U**PF **T**opology.

sprout browses the elaborated instance hierarchy of a SystemVerilog design
in the terminal, with vim keys, or in a web browser. It uses [svparse v2](https://github.com/jfetkotto/svparse)
for full elaboration: parameters are resolved, generate loops and ifs are
unrolled, and interfaces show up as instances. Power intent from UPF is
planned.

## Usage

```sh
sprout -f filelists/soc.f --top soc_top
```

| Flag | Meaning |
|---|---|
| `-f`, `--filelist list` | read a file list: sources, nested `-f` lists, `+incdir+` and `+define+`; paths are relative to the list (repeatable) |
| `--top module` | elaborate this module as a root (repeatable); by default every module nothing instantiates |
| `-l`, `--lib list` | read a library list: models of the cells the design uses; a file it names that is missing is a warning, not an error (repeatable) |
| `--mfcu` | compile the files as one compilation unit, so a declaration or `import` outside any module is seen by the files after it; `-mfcu` in a file list does the same |
| `--max-steps n` | the constant-evaluation step budget of one parameter, override or generate condition (default: svparse's, ten million); raise it for a design whose constant functions are heavy |
| `--lib-dir dir` | a library directory: a module the design uses but does not define is read from `dir/<module>.v` (or `.sv`, `.vhd`, `.vhdl`) (repeatable); `-y dir` in a file list |
| `-I dir` | add an include directory (repeatable) |
| `-D name[=value]` | define a macro (repeatable); overrides `+define+` in lists |
| `--config file` | settings file (default `~/.config/sprout/config.yaml`) |

Source files can also be named directly after the flags. `sprout version`
prints the version, and `sprout init` writes the default settings file (see
Configuration).

The design loads in the background (about a second for 16,000 files) behind
a line of progress text; `q`, `esc` or `ctrl-c` quits. When it is ready the
browser opens.

For something livelier, set `loading.whimsical_loading: true` (below). A tree
then grows from a seed on the loading screen: the trunk rises, branches spread
and the canopy fills in, and if elaboration is still going once it is grown,
its leaves rustle. Behind it the sun rises, its rays twinkling, and clouds
drift slowly by, the higher ones smaller and slower, as if further off.
Birds flap across the sky, some in front of the tree and some behind it. On a narrower terminal the sun is left out, and
one too small for the tree shows the text alone. Once the design has loaded
the scene stays up and says what was elaborated (`✓ Elaborated soc_top: 128
instances from 40 files`); press any key but `q` and `esc` to go on to the
browser. A key pressed while it is still loading goes on as soon as it is
ready.

svparse is error-tolerant, so a design with errors still shows whatever
elaborated; the status bar counts errors (`E`) and warnings (`W`).

### File lists

| Line | Meaning |
|---|---|
| `rtl/top.sv` | a source file of the design |
| `-f other.f` (or `-F`) | another list, read in place |
| `-v lib.v` | a library file: read, but its modules are cells, never tops |
| `-y dir` | a library directory, searched by module name (`--lib-dir` on the command line) |
| `+libext+.v+.sv` | the extensions tried in library directories (default `.v`, `.sv`, none, `.vhd`, then `.vhdl`) |
| `+incdir+dir`, `+define+NAME=value` | include directories and macros |
| `-mfcu` | the files are one compilation unit (`--mfcu` on the command line) |
| `// comment`, `# comment` | ignored |

Paths are relative to the list, and `$VAR` is expanded. Other `+` and `-`
options are ignored. SystemVerilog and Verilog are read, and of VHDL the
entity declarations (see [VHDL](#vhdl)): Liberty
`.lib`, LEF/DEF and compiled libraries are not (an `#addLibertyFile(...)`
line is a comment).

The design's source files are read as a compiler reads one command line: a
`` `define `` in one file holds in the files after it, until an `` `undef ``.
Library files are each read on their own, with only the `+define+` and `-D`
macros.

A module found in a `-y` directory may use others, so the search repeats
until nothing new turns up. Files from `-v`, `-y`/`--lib-dir` and `--lib` are library
files: their modules never become tops, so a technology library does not
add hundreds of roots.

### Black boxes and library cells

An instance of a module that is defined nowhere is kept as a **black box**:
it is in the tree tagged `[?]` (`u_cell (cellx) [?]`), the info pane says
"module not found", and the status bar counts them (`U`). In the schematic
it is a dashed box with a pin for every connection, all on one side since
their directions are unknown, so the signals wired to it are not left
dangling. It has no schematic, registers or source of its own. The
`unknown-module` error is still reported, as a simulator would fail on it.

Instances of modules from library files (cells and macros) are tagged
`[lib]` in the tree and drawn with a double border. The design's own RTL
keeps the plain single border, so it stands apart without using colour
(colours are kept for power domains):

```
┌─ u_core ──┐   ╔═ u_pad ═══╗   ┌╌ u_cell ╌╌┐
│ core      │   ║ padcell   ║   ╎ cellx?    ╎
┤clk      q├   ╢PAD      C╟   ┤A          ╎
└───────────┘   ╚═══════════╝   └╌╌╌╌╌╌╌╌╌╌╌┘
  your RTL       library cell     black box
```

In the web browser a library cell's border is doubled, a black box's is
dashed and a generate block's dash-dotted. To turn black boxes into real
cells, give their models with `--lib` or `--lib-dir`.

### VHDL

A `.vhd` or `.vhdl` file may be listed with the rest, given on the command
line, or found by name in a library directory. Only what is seen from outside
is read: each entity's generics and ports, and the packages their types come
from. Architectures are not, so an entity instantiated from SystemVerilog has
its real pins, directions and widths, but nothing inside: it is tagged
`[vhdl]`, its info pane says `VHDL entity (ports only)`, and its schematic
holds its ports alone. VHDL that instantiates SystemVerilog is not followed,
and an entity is never a top.

- **Types:** `std_(u)logic(_vector)`, `bit(_vector)`, `unsigned`, `signed`,
  `integer`, `natural`, `positive`, `boolean`, `real`, `string`, and the
  constants, subtypes, array and record types of packages named in `use`
  clauses. Records are shown as packed structs.
- **Ranges and defaults:** numbers, generics, package constants and
  `+ - * / ** mod rem abs`. Functions, attributes such as `'length`, and
  VHDL-2008 generic types and packages are not read; a `vhdl` warning says
  which port is affected, and no width is shown for it.
- **Names:** VHDL ignores case, so an entity and its generics and ports take
  the spelling of the SystemVerilog that instantiates them. A SystemVerilog
  module of the same name is used instead of the entity.
- A port named by a SystemVerilog keyword is shown escaped (`\reg`), as
  SystemVerilog has to write it.

## Keys

Press `space` for a menu in the bottom right corner, as in Helix: the next key
picks an entry, and any other key closes it. `space ?` lists these keys.

| Key | Action |
|---|---|
| `j` `k`, arrows | down, up (`5j` moves five) |
| `l`, `→`, `enter` | open a node; on an open node, step into it |
| `h`, `←` | close a node; on a closed node or leaf, go to the parent |
| `gg`, `G` | first row, last row (`12G` or `12gg` goes to row 12) |
| `ctrl-d` `ctrl-u` | half page down, up |
| `ctrl-f` `ctrl-b` | page down, up |
| `ctrl-e` `ctrl-y` | scroll the view one row |
| `H` `M` `L` | top, middle, bottom of the screen |
| `zo` `zc` `za` | open, close, toggle (`zc` on a leaf closes its parent) |
| `zO` | open everything below the node |
| `zR` `zM` | open all, close all |
| `zz` `zt` `zb` | scroll the node to the middle, top, bottom |
| `/` `?` | search forward, backward, with text or a regular expression |
| `n` `N` | next, previous match (wraps at either end) |
| `*` `#` | search for the module under the cursor: its other instances |
| `i` | show or hide the info pane on the right |
| `J` `K` | scroll the info pane down, up (`5J` scrolls five rows) |
| `ctrl-w >` `ctrl-w <` | widen, narrow the tree pane (`10 ctrl-w >` moves the divider ten columns) |
| `ctrl-w =` | put the divider back where it started |
| `esc` | clear search highlights and the message; in the prompt, cancel it. `n` and `N` still repeat the last search |
| `gh` `gs` | go to the hierarchy, schematic window |
| `space` | open the menu (`esc` closes it) |
| `space s` `space S` | find anything by name in the current schematic, in the whole design (below) |
| `space r` | choose the radix of parameter values: `h` hex (the default), `d` decimal, `b` binary, `o` octal |
| `space ?` | show these keys in a popup (`j` `k` scroll it; `space`, `esc` or `q` close it) |
| `q`, `ctrl-c` | quit |

`space s` and `space S` open a picker, as Helix's: type to narrow the list of
instances, interfaces, generate blocks, ports, nets, registers and instance
pins, move with the arrows (or `ctrl-p` `ctrl-n`), and press `enter` to go
there; `esc` closes it. `space s` lists the schematic shown (in the hierarchy,
that of the selected node), `space S` the whole design, which it reads the
first time, filling the list as it goes. Plain text matches fuzzily, its
letters in order but not necessarily together (`ucpalu`); a query with any of
`* + ? ^ $ | ( ) [ ] { } \` is a regular expression, matched as `/` matches
it.

Every search, in the pickers and with `/` and `?`, can be limited to some
kinds of thing with filters at the front of the query: `instance`,
`interface`, `block`, `port`, `net`, `register` and `pin`, or any start of one
that means only one (`-pi`, `+reg`).

| Query | Finds |
|---|---|
| `-pin -net clk` | `clk` in everything but pins and nets |
| `+port +net clk` | `clk` in ports and nets only |
| `+net` | every net |
| `+all clk` | everything, whatever the settings exclude |

With any `+`, only those kinds are searched; each `-` takes one away. The
first word that is not a filter, and all after it, is searched for as written,
so a pattern keeps its `+` and `-` (`g[0-9]`, `u_+alu`). A filter that could
mean two kinds (`-p`) is reported and filters nothing. In the schematic,
`+pin` also finds pins by name alone, and any `+` passes over unnamed logic.
The hierarchy holds only instances, interfaces and blocks. `search.exclude` in
the settings leaves kinds out of every search; `*` and `#` ignore both.

A search looks through the whole tree, not only the open part, and opens
whatever it needs to show a match. It matches instance names and module
names; a query with a `.` matches full hierarchical paths instead
(`/g_core[1].u_alu`). The query is text or a regular expression (Go syntax):
a name matches if it holds the query as written or the expression matches it,
so `^u_.*alu$` works and `g[0]` still finds `g[0]`. A dot repeated, as in
`.*`, does not make the query a path. `*` and `#` search for the name as it
stands. As in vim it is case-insensitive unless the query has a
capital letter. A bare `/` then `enter` repeats the last search.

In the prompt, `up` and `down` go through the searches typed before, at `/`
or `?`, as in vim: only those starting with what is already typed, and `down`
past the newest brings that back. `ctrl-p` and `ctrl-n` go through all of
them. The history lasts until the browser is closed.

The line of `/`, `?` and the pickers can be edited:

| Keys | |
| --- | --- |
| `left` `right`, `ctrl-b` `ctrl-f` | move by a character |
| `alt-left` `alt-right`, `ctrl-left` `ctrl-right`, `alt-b` `alt-f` | move by a word, which ends at a space or a `.` |
| `home` `end`, `ctrl-a` `ctrl-e` | move to the start, end (in a picker, `home` and `end` move in the list) |
| `backspace` `delete`, `ctrl-h` `ctrl-d` | delete the character before, under the cursor |
| `ctrl-w` `alt-backspace`, `alt-d` | delete the word before, after the cursor |
| `ctrl-u` `ctrl-k` | delete to the start, to the end |

The right-hand pane, on terminals at least 80 columns wide, shows the node's
path, module, where it is instantiated and defined, and its parameters.
Parameters set by the instantiation are marked `*`.
Their integers are all written in one radix, hex unless changed with `space r`:
`32'ha`, `32'b1010` or `32'o12`, with the width and without padding, or `10` in
decimal. The radix is not remembered between runs.

It also lists the node's registers: the variables its own code assigns in a
clocked process (`always_ff`, or `always @` with `posedge`, `negedge` or
`edge`), with their type and size in bits for this instance's parameters, and
their clock and edge. Output ports driven this way are marked `port`, and memories
count every bit. Registers inside a generate block are listed on that block's
node. A heading sums them up, such as `3 registers, 24 flip-flops, all
clocked by ↑clk`. The arrow is the clock edge: `↑` posedge, `↓` negedge, `↕`
either (`edge`). When registers use different clocks, or both edges of one,
the heading says `multi clock` and each row gives its own. Press `i` to hide it and
give the tree the full width, and `i` again to bring it back. When it holds
more than fits, `J` and `K` (or the wheel over it) scroll it, and its first
and last rows say how much is out of view.

### Windows

The bottom row of the screen is a bar naming sprout's windows, with the one
on screen highlighted. Each has a key after `g` (`gh` for the hierarchy, `gs`
for the schematic), and clicking its name in the bar also switches to it. The
node selected is shared between windows.

### Schematic

`gs` draws what the node selected in the hierarchy contains. Its ports are at
the sides, inputs on the left and outputs on the right. Inside, instances and
generate blocks are rectangles with their ports along their edges, registers
are flip-flops (`D`, `Q`, the clock's `>` and an asynchronous reset `R`, with
a bubble `○` on a clock or reset that acts on a falling edge), and
combinational logic is a cloud: one per `assign` and `always_comb`, and one
per clocked process that does more than copy a signal, named `always_ff
logic`, for the logic inside it that computes its flip-flops' `D` inputs. Signals flow from left to right, and wires run between the columns;
feedback through a register loops back along the bottom.

An interface carries signals both ways, so a connection to one is not given a
direction: the instances, blocks and logic that use it are all drawn on its
right, with a `◆` where its wire arrives. A generate block or process that
only reads an interface, or only drives it, is drawn as for any signal.

A clock or reset that is a bit or member of a signal (`posedge ck[CPU]`,
`posedge bus.ck`) is wired to that signal, and the info pane and register list
give the part, with constant indexes evaluated: `ck[1]`, `bus.ck`.

| Key | Action |
|---|---|
| `h` `j` `k` `l`, arrows | pan left, down, up, right (`10l` pans further) |
| `ctrl-d` `ctrl-u`, `ctrl-f` `ctrl-b` | half page, page down and up |
| `0` `$` | left, right edge |
| `gg` `G` | top, bottom |
| `tab` `shift-tab` | select the next, previous object; the info pane describes it |
| `enter` | open the selected instance or block (show its schematic and select it in the hierarchy), or logic (show its gates); with a pin of logic highlighted, open the logic with the pin's port highlighted inside, so `]` goes on through its gates; with another pin or port highlighted, follow it (an instance's pin goes in through its port) |
| `backspace`, `u` | back up to the parent, or out of logic |
| `(` `)` | highlight the selection's previous, next pin, with its net |
| `gd` | go to what drives the highlighted net, across module edges |
| `[` `]` | go to the highlighted net's previous, next load, wrapping round, including those in the parent where it leaves through an output port |
| `esc` | clear the selection, the highlighted net and the search highlight |
| `/` `?` | search the drawing shown, and only it, forward, backward: ports, instances, registers and nets by name or full path, and pins by path (`u_alu.clk`) |
| `n` `N` | next, previous match |
| `*` `#` | search for the selected instance's module, or the selected object's name |

With the mouse, click to select, double-click an instance or logic to open
it (or a pin to follow it), right-click to go back up, drag to pan, and scroll with the wheel: up and down, or with shift (or a
sideways wheel) left and right.

Click a wire to highlight its net; its name is written along it, wherever
there is room on a straight stretch of wire, and the info pane lists what
drives it and where it goes. A second click on a crossing picks the other
wire. The status bar names what is selected after the module's path (a
pin with its net, an instance with its module, or the highlighted net),
shortening the path rather than the name when the window is narrow.

Click a pin's name, or a port, to highlight it and light its net; `gd` then
goes to the net's driver and `]` and `[` step through its loads, each with
the pin the net arrives at highlighted, so you can walk a net from end to
end. Neither stops at a module's edge where the way on is clear: `gd` goes
up through an input port to what drives the instance's pin in the parent,
and down through an instance's output to what drives it inside, until it
reaches a register, logic or a port of the top. It stops at an edge where
the net has no single driver, or a pin is wired to an expression of several
signals. `]` and `[` only step through loads: an instance's or a generate
block's pin is a load, which `enter` goes into, but where the net leaves
through an output port they go on to what reads it in the parent (up to
2,000 loads, for a clock). Inside a logic cloud's gates both stay in the
cloud. Double-click a pin (or press `enter` on it) to follow its signal: an
input goes to what drives it, an output to its first load. Following crosses
the hierarchy: an instance's pin goes down to the port inside, and a port goes up
to the parent, on to the driver of an input or the loads of an output there.

Search works as in the hierarchy (smartcase, by substring, sharing the last
query) but within the drawing on screen: it matches instances by name or
module, other objects (ports, flip-flops, logic) by name, and nets by name;
a query with a dot matches instances and blocks by path. Matches are
highlighted, and the search moves through them column by column, objects
first and then nets; landing on a net highlights it. With only a net
highlighted, `*` and `#` search for its name.

Opening logic shows its gates: operators as small rounded boxes, `if`, `?:`
and `case` as multiplexers (`S` is the select), and anything harder, such as a
loop, as one box. A clocked process's asynchronous reset is left out, as it
goes to the flip-flops' `R`. The info pane shows the source, numbered and
coloured, as it does whenever logic is selected. A port of the gates follows back out to the cloud's pin. `i`, `J` `K`, `ctrl-w` and `space` work as in the
hierarchy.

### Mouse

Drag the divider between the panes to resize them; neither pane gets
narrower than 20 columns. Click a row to select it and open or close it, and
scroll with the wheel: it scrolls whichever pane the pointer is over. sprout captures the mouse to do this, so to select text on screen hold
your terminal's override key while dragging (shift in most terminals, option
in iTerm2 and Terminal.app).

### Web browser

```sh
sprout gui -f filelists/soc.f --top soc_top
```

`sprout gui` takes the same flags, loads the design, then serves the browser
as a web page on a free port of `localhost` and opens it in your default web
browser. It stops on `ctrl-c`.

| Flag | Meaning |
|---|---|
| `--addr host:port` | listen here instead, such as `localhost:8080` |
| `--no-open` | print the address without opening a browser |

The page shows the same windows, info pane, status bar and window bar, in
the theme's colours, with the same keys and mouse actions, except that `q`
does nothing (close the tab instead).

Its schematic window draws in vector graphics, with the usual symbols:
instances are rectangles, generate blocks dashed ones, registers flip-flops
with the clock's triangle (and a bubble on a falling-edge clock or reset), logic a cloud, and inside logic, AND, OR, XOR and
NOT are gate symbols (with a bubble for an inverted one), a multiplexer a
trapezoid with its select coming up from below, and other operators boxes.
Wires join at dots. Everything in the terminal's schematic works the same
way, and the drawing also zooms: `+` and `-`, `=` to fit it to the window,
or the wheel with `ctrl` (or a trackpad's pinch), round the pointer. The
wheel alone pans, sideways with `shift`. Outside macOS, browsers keep `ctrl-w` to close the
tab, so drag the divider to resize the panes there. The server answers only
requests addressed to `localhost`, unless `--addr` names another interface,
so other web sites cannot read the design through your browser.

## Configuration

`~/.config/sprout/config.yaml` (or `$XDG_CONFIG_HOME/sprout/config.yaml`) sets
the colours, the starting layout and what searches leave out. `sprout init` writes it with every
default spelt out, ready to edit; it leaves an existing file alone unless
given `--force`, and `--config file` writes somewhere else. Every key is
optional; these are the defaults:

```yaml
theme:
  instance: "#89b4fa"     # instance names
  module: "#a6adc8"       # (module names)
  block: "#f9e2af"        # generate blocks
  param: "#94e2d5"        # parameter values
  selected_fg: "#1e1e2e"  # the cursor row
  selected_bg: "#89b4fa"
  match: "#f38ba8"        # search matches
  status_fg: "#cdd6f4"    # the status bar
  status_bg: "#313244"
  border: "#45475a"       # the pane divider
  guide: "#585b70"        # tree lines
  label: "#7f849c"        # labels and fold markers
  error: "#f38ba8"        # error count and messages
  warning: "#fab387"      # warning count

loading:
  whimsical_loading: false  # true grows a tree while loading, then waits for a key
  colours:                  # the scene on the whimsical loading screen
    tree_trunk: "#a87f5f"
    tree_leaf: "#a6e3a1"
    tree_shade: "#5e9e63"   # leaves in shadow
    tree_ground: "#6c5b4b"
    sky_sun: "#f9e2af"
    sky_rays: "#fab387"
    sky_bird: "#9399b2"
    sky_cloud: "#cdd6f4"

layout:
  info_width: 0           # starting width of the info pane; 0 sizes it from the terminal
  show_info: true         # false starts with the info pane hidden (i shows it)

search:
  exclude: []             # kinds searches leave out, e.g. [pin]: instance, interface,
                          # block, port, net, register, pin
```

`theme` colours the browser; the loading scene has its own colours under
`loading.colours`, so changing one leaves the other alone. A colour is
`#rrggbb`, `#rgb` or an ANSI colour number (`0` to `255`). An
unknown key or a value that is not a colour is an error, so a typo is not
silently ignored.

## Terminals

[docs/quirks](docs/quirks) records the oddities of terminals that sprout works
around, such as older tmux.

## Layout

| Package | Role |
|---|---|
| `internal/cli` | command line |
| `internal/design` | file lists, parsing and elaboration through svparse's public packages |
| `internal/hier` | sprout's own hierarchy model, independent of svparse types; UPF data will attach here |
| `internal/vhdl` | reads VHDL entity and package declarations, for `internal/design` |
| `internal/config` | `config.yaml` |
| `internal/schematic` | lays out a node's netlist as a schematic with routed wires, in text or SVG |
| `internal/tui` | the bubbletea browser |
| `internal/gui` | the web browser: an HTTP server and an embedded page |

## Development

```sh
go build ./... && go vet ./... && go test -race ./... && test -z "$(gofmt -l .)"
go run . -f ../minisoc/filelists/soc.f --top soc_top    # small hand-written SoC
go run . -f ../demosoc/filelists/soc.f --top soc_top    # 69,000-instance stress test
```

The picture at the top, `docs/scene.svg`, is drawn by the loading screen's
own code, and a test fails if it falls out of step. After changing the scene
or its default colours, redraw it with
`go test ./internal/tui -run TestSceneSVG -update`.

## Licence

BSD 3-Clause. See [LICENSE](LICENSE).
