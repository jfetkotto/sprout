// The schematic window: a node's schematic, drawn by the server as SVG
// (/api/schematic/N), to pan and zoom, select, open, and follow signals
// through, as the terminal browser's schematic window does. The SVG's
// parts carry data-obj, data-pin and data-net attributes that index the
// objects and nets sent with it.
"use strict";

// schematicHelp lists the window's bindings. Keep it in step with schKey
// below, schematicHelp in internal/tui/help.go and README.md.
const schematicHelp = [
  ["Move", [
    ["h j k l", "pan left, down, up, right"],
    ["ctrl-d ctrl-u", "half page down, up"],
    ["ctrl-f ctrl-b", "page down, up"],
    ["0 $", "left, right edge"],
    ["gg G", "top, bottom"],
    ["+ -", "zoom in, out"],
    ["=", "fit the drawing"],
  ]],
  ["Select", [
    ["tab shift-tab", "next, previous object"],
    ["enter", "open; on a pin, into logic through it, or follow it"],
    ["backspace u", "up to the parent"],
    ["( )", "previous, next pin of the selection"],
    ["gd", "the net's driver, across modules"],
    ["[ ]", "its previous, next load"],
    ["esc", "clear the selection"],
  ]],
  ["Search", [
    ["/ ?", "search forward, backward"],
    ["n N", "next, previous match"],
    ["* #", "search for the selected module"],
  ]],
  ["Mouse", [
    ["click", "select; a wire's net; a pin and its net"],
    ["double-click", "open; follow a pin"],
    ["right-click", "up to the parent"],
    ["drag, wheel", "pan; shift-wheel sideways"],
    ["ctrl-wheel", "zoom"],
  ]],
  ["View", [
    ["i", "show or hide the info pane"],
    ["J K", "scroll the info pane"],
    ["ctrl-w > <", "widen, narrow the drawing"],
    ["ctrl-w =", "reset the split"],
    ["gh gs", "hierarchy, schematic window"],
    ["space", "this help"],
  ]],
];

const SC = {
  node: -1,
  cloud: -1, // the cloud whose gates are shown, as a cell index, or -1
  data: null,
  cache: new Map(), // "node/cloud" to its data
  svg: null,
  objEls: [], // the objects' <g> elements, by index
  netEls: [], // the nets' <g> elements, by index
  // The drawing's top left in the pane, and its zoom.
  x: 0,
  y: 0,
  scale: 1,
  shownScale: 0, // the zoom the SVG was last sized for
  sel: -1,
  // The selected object's pin highlighted (k+1 for input k, -(k+1) for
  // output k), or 0.
  pin: 0,
  net: -1, // the highlighted net, or -1
  // The load of it last jumped to, or whose pin is highlighted, for ] and
  // [ to go on from.
  load: -1,
  // The walk ] and [ are taking along a net's loads across the hierarchy,
  // kept while the selection stays on its ends: {net, ends, complete, at}.
  trace: null,
  labelled: null, // the net group whose name is written along it
  matches: null,
  matchKey: "",
  hideMatches: false,
};

const minScale = 0.05, maxScale = 4;

async function schData(node, cloud) {
  const key = node + "/" + cloud;
  let d = SC.cache.get(key);
  if (!d) {
    d = await getJSON("api/schematic/" + node + (cloud >= 0 ? "?cloud=" + cloud : ""));
    d.netOf = new Map(d.nets.map((n, i) => [n.name, i]));
    SC.cache.set(key, d);
  }
  return d;
}

// showSchematic shows node's schematic, or with cloud the gates of that
// logic cell, from the top left with nothing selected.
async function showSchematic(node, cloud = -1) {
  if (node < 0) return;
  const d = await schData(node, cloud);
  Object.assign(SC, { node, cloud, data: d, sel: -1, pin: 0, net: -1, load: -1, x: 0, y: 0, scale: 1, hideMatches: false });
  const canvas = $("sch-canvas");
  canvas.innerHTML = d.svg;
  SC.svg = canvas.firstElementChild;
  SC.shownScale = 0;
  SC.labelled = null;
  SC.objEls = [...SC.svg.querySelectorAll(".obj")];
  SC.netEls = [];
  for (const g of SC.svg.querySelectorAll(".net")) SC.netEls[Number(g.dataset.net)] = g;
  clampView();
}

const selObj = () => (SC.data && SC.sel >= 0 ? SC.data.objects[SC.sel] : null);
const paneSize = () => [$("sch").clientWidth, $("sch").clientHeight];

// clampView keeps the drawing on screen: one smaller than the pane can sit
// anywhere in it, a larger one can be moved until either edge shows.
function clampView() {
  if (!SC.data) return;
  const [vw, vh] = paneSize();
  const w = SC.data.width * SC.scale, h = SC.data.height * SC.scale;
  SC.x = clamp(SC.x, Math.min(0, vw - w), Math.max(0, vw - w));
  SC.y = clamp(SC.y, Math.min(0, vh - h), Math.max(0, vh - h));
}

function pan(dx, dy) {
  SC.x += dx;
  SC.y += dy;
  clampView();
}

// zoomAt zooms by factor, keeping the point (px, py) of the pane still.
function zoomAt(factor, px, py) {
  const s = clamp(SC.scale * factor, minScale, maxScale);
  SC.x = px - (px - SC.x) * s / SC.scale;
  SC.y = py - (py - SC.y) * s / SC.scale;
  SC.scale = s;
  clampView();
}

function fit() {
  if (!SC.data) return;
  const [vw, vh] = paneSize();
  SC.scale = clamp(Math.min(vw / SC.data.width, vh / SC.data.height), minScale, 1);
  SC.x = (vw - SC.data.width * SC.scale) / 2;
  SC.y = (vh - SC.data.height * SC.scale) / 2;
  clampView();
}

// selectObject selects object i, bringing it to the middle if it is not
// all in view.
function selectObject(i) {
  SC.sel = i;
  SC.pin = 0;
  scrollTo(...SC.data.objects[i].box);
}

// highlightPin selects object i with its pin highlighted (0 for a port,
// which is a pin itself), and lights the pin's net, which ] and [ then go
// on from.
function highlightPin(i, pin) {
  const o = SC.data.objects[i];
  selectObject(i);
  SC.pin = pin;
  SC.load = -1;
  const p = o.kind === "port" ? (o.in[0] || o.out[0]) : pinOf(o, pin);
  SC.net = p ? p.net : -1;
  if (SC.net < 0) return;
  SC.data.nets[SC.net].loads.forEach((e, k) => {
    if (e.obj === i && endPin(e) === pin) SC.load = k;
  });
}

const pinOf = (o, pin) => (pin > 0 ? o.in[pin - 1] : pin < 0 ? o.out[-pin - 1] : null);

// endPin is the pin where a net meets an object, numbered as SC.pin is;
// 0 for a port.
function endPin(e) {
  if (SC.data.objects[e.obj].kind === "port") return 0;
  return e.out ? -(e.pin + 1) : e.pin + 1;
}

// stepPin highlights the selection's next (dir 1) or previous pin, inputs
// then outputs, wrapping round.
function stepPin(dir) {
  const o = selObj();
  if (!o) return say("Select something to step through its pins first", true);
  if (o.kind === "port") return highlightPin(SC.sel, 0);
  const pins = [...o.in.map((_, k) => k + 1), ...o.out.map((_, k) => -(k + 1))];
  if (pins.length === 0) return say(o.name + " has no pins", true);
  let at = pins.indexOf(SC.pin);
  if (at < 0) at = dir < 0 ? pins.length - 1 : 0;
  else at = (at + dir + pins.length) % pins.length;
  highlightPin(SC.sel, pins[at]);
}

// scrollTo brings the box at (bx, by), bw by bh in the drawing's pixels, to
// the middle of the pane if it is not all in view.
function scrollTo(bx, by, bw, bh) {
  const s = SC.scale;
  const [vw, vh] = paneSize();
  const left = SC.x + bx * s, top = SC.y + by * s;
  if (left < 0 || top < 0 || left + bw * s > vw || top + bh * s > vh) {
    SC.x = vw / 2 - (bx + bw / 2) * s;
    SC.y = vh / 2 - (by + bh / 2) * s;
    clampView();
  }
}

// Keys.

// schKey handles a key in the schematic window. It returns false for one
// the browser's common keys handle, else true or a promise.
function schKey(k, n) {
  const d = SC.data;
  const [vw, vh] = paneSize();
  const step = 40;
  switch (k) {
    case "h": case "left": pan(n * step, 0); break;
    case "l": case "right": pan(-n * step, 0); break;
    case "j": case "down": pan(0, -n * step); break;
    case "k": case "up": pan(0, n * step); break;
    case "ctrl+d": pan(0, -n * vh / 2); break;
    case "ctrl+u": pan(0, n * vh / 2); break;
    case "ctrl+f": case "pgdown": pan(0, -n * Math.max(vh - step, step)); break;
    case "ctrl+b": case "pgup": pan(0, n * Math.max(vh - step, step)); break;
    case "0": case "home": pan(Infinity, 0); break;
    case "$": case "end": pan(-Infinity, 0); break;
    case "G": pan(0, -Infinity); break;
    case "+": zoomAt(1.25 ** n, vw / 2, vh / 2); break;
    case "-": zoomAt(0.8 ** n, vw / 2, vh / 2); break;
    case "=": fit(); break;
    case "tab": case "shift+tab": {
      if (!d || d.objects.length === 0) break;
      const len = d.objects.length, step = k === "tab" ? n : -n;
      let i = SC.sel;
      if (i < 0 && step < 0) i = 0;
      selectObject((((i + step) % len) + len) % len);
      break;
    }
    case "enter": {
      const o = selObj();
      if (o && o.kind === "logic" && SC.pin !== 0 && SC.cloud < 0) return diveCloud(SC.pin);
      if (o && (o.kind === "port" || SC.pin !== 0)) return follow(SC.sel, SC.pin);
      return openSelected();
    }
    case "backspace": case "u": return schUp();
    case "esc":
      S.msg = "";
      SC.sel = SC.net = -1;
      SC.pin = 0;
      SC.hideMatches = true;
      break;
    case "(": stepPin(-1); break;
    case ")": stepPin(1); break;
    case "[": case "]":
      if (SC.net < 0) return say("Click a wire or a pin to pick a net first", true);
      return stepLoad(k === "]" ? 1 : -1);
    case "n": return schRepeatSearch(S.searchDir, n);
    case "N": return schRepeatSearch(-S.searchDir, n);
    case "*": return schSearchWord(1);
    case "#": return schSearchWord(-1);
    case "space": case "i": case "J": case "K": case "g": case "ctrl+w": case "/": case "?":
      return false;
    default:
      // The hierarchy's other keys do nothing here, rather than moving a
      // tree that is out of sight.
  }
  return true;
}

// openSelected opens what is selected: an instance or block shows its
// schematic, and logic its gates.
async function openSelected() {
  const o = selObj();
  if (!o) return;
  if (o.kind === "logic" && SC.cloud < 0) return showSchematic(SC.node, o.cell);
  if (o.node >= 0 && isBlackBox(o.node)) return sayBlackBox(o.node);
  if (o.node >= 0) {
    goTo(o.node);
    return showSchematic(o.node);
  }
  say("Only instances, generate blocks and logic open", true);
}

function sayBlackBox(i) {
  say(`${T.name[i]} is a black box: module ${T.module[i]} is not defined`, true);
}

// showInParent shows the schematic of node i's parent with i selected, for a
// black box, which has no schematic of its own.
async function showInParent(i) {
  if (parent[i] < 0) return;
  await showSchematic(parent[i]);
  const k = SC.data.objects.findIndex((o) => o.node === i);
  if (k >= 0) selectObject(k);
  sayBlackBox(i);
}

// schUp goes up: out of a cloud's gates, or to the parent, with what it
// came from selected.
async function schUp() {
  if (SC.cloud >= 0) return leaveCloud();
  const from = SC.node, p = parent[from];
  if (p < 0) return say("Already at the top", true);
  goTo(p);
  await showSchematic(p);
  const i = SC.data.objects.findIndex((o) => o.node === from);
  if (i >= 0) selectObject(i);
}

// leaveCloud goes back from a cloud's gates to the node's schematic, with
// the cloud selected, and returns it.
async function leaveCloud() {
  const cell = SC.cloud;
  await showSchematic(SC.node);
  const i = SC.data.objects.findIndex((o) => o.cell === cell);
  if (i < 0) return null;
  selectObject(i);
  return SC.data.objects[i];
}

// Following signals.

// follow follows pin of object i (k+1 for input k, -(k+1) for output k),
// or a port. Within a drawing it goes to the other end of the wire: an
// input to its driver, an output to its loads, one after another. An
// instance's pin goes down into it, to the port it connects to, and a port
// goes up to the parent, on to the driver of an input or the loads of an
// output there.
async function follow(i, pin) {
  const o = SC.data.objects[i];
  if (o.kind === "port") return followPort(o);
  if (o.node >= 0) return followDown(o, pin);
  if (pin > 0) {
    const ni = pinNet(o.in[pin - 1]);
    if (ni >= 0) jumpToDriver(ni);
  } else if (pin < 0) {
    const ni = pinNet(o.out[-pin - 1]);
    if (ni >= 0) jumpToLoad(ni);
  }
}

function pinNet(p) {
  if (p.net < 0) say(p.name + " is not connected", true);
  return p.net;
}

// endName names where a net meets an object: "u_alu.y", "count.D" or
// "port pc".
function endName(e) {
  const o = SC.data.objects[e.obj];
  if (o.kind === "port") return "port " + o.name;
  const pins = e.out ? o.out : o.in;
  return e.pin < pins.length ? pinName(o, pins[e.pin]) : o.name;
}

// pinName names pin p of object o in a message: "u_alu.y", or for a
// flop's clock, drawn as a triangle named ">", "count clock", and logic by
// where it is written, "assign, line 12" (as hier.PinName does).
function pinName(o, p) {
  if (o.kind === "logic" && o.line) return `${o.name}, line ${o.line}`;
  if (o.kind === "flop" && p.name === ">") return o.name + " clock";
  return p.name ? o.name + "." + p.name : o.name;
}

function jumpToDriver(ni) {
  const n = SC.data.nets[ni];
  SC.net = ni;
  SC.load = -1;
  if (n.drivers.length === 0) return say(n.name + " has no driver here", true);
  const e = n.drivers[0];
  selectObject(e.obj);
  SC.pin = endPin(e);
  say(`${n.name} is driven by ${endName(e)}`, false);
}

// jumpToLoad highlights net ni and selects its next load (dir 1) or its
// previous one (-1), wrapping round, with the pin the net meets.
function jumpToLoad(ni, dir = 1) {
  const n = SC.data.nets[ni];
  if (n.loads.length === 0) {
    SC.net = ni;
    SC.load = -1;
    return say(n.name + " goes nowhere here", true);
  }
  const len = n.loads.length;
  let next;
  if (SC.net !== ni || SC.load < 0) next = dir < 0 ? len - 1 : 0;
  else next = (SC.load + dir + len) % len;
  SC.net = ni;
  SC.load = next;
  const e = n.loads[next];
  selectObject(e.obj);
  SC.pin = endPin(e);
  say(`${n.name} goes to ${endName(e)} (${next + 1} of ${n.loads.length})`, false);
}

async function followDown(o, pin) {
  const p = pin > 0 ? o.in[pin - 1] : pin < 0 ? o.out[-pin - 1] : null;
  if (!p) return;
  if (o.node >= 0 && isBlackBox(o.node)) return sayBlackBox(o.node);
  // A block's pins are the parent's signals, which it uses by name.
  const outside = p.net >= 0 ? SC.data.nets[p.net].name : "";
  goTo(o.node);
  await showSchematic(o.node);
  const d = SC.data;
  if (o.kind === "instance") {
    const i = d.objects.findIndex((x) => x.kind === "port" && x.name === p.name);
    if (i >= 0) {
      selectObject(i);
      SC.net = d.netOf.get(p.name) ?? -1;
      say(`Into ${o.name} through ${p.name}`, false);
    }
    return;
  }
  const ni = d.netOf.get(outside);
  if (ni === undefined) return;
  if (pin > 0) jumpToLoad(ni);
  else jumpToDriver(ni);
}

async function followPort(o) {
  if (SC.cloud >= 0) {
    const c = await leaveCloud();
    if (!c) return;
    // An input may be a field, apb.psel, of the signal the cloud reads.
    const name = o.dir === "out" ? o.name : o.name.split(/[.[]/)[0];
    const cp = (o.dir === "out" ? c.out : c.in).find((p) => p.name === name);
    if (!cp) return;
    const ni = pinNet(cp);
    if (ni >= 0) (o.dir === "out" ? jumpToLoad : jumpToDriver)(ni);
    return;
  }
  const from = SC.node, p = parent[from];
  if (p < 0) return say(o.name + " is a port of the top", true);
  goTo(p);
  await showSchematic(p);
  const inst = SC.data.objects.find((x) => x.node === from);
  if (!inst) return;
  const cp = (o.dir === "out" ? inst.out : inst.in).find((x) => x.name === o.name);
  if (!cp) return;
  const ni = pinNet(cp);
  if (ni >= 0) (o.dir === "out" ? jumpToLoad : jumpToDriver)(ni);
}

// Search: the query matches the drawing's instances by name or module,
// other objects by name, and nets by name; a query with a dot matches
// instances and blocks by path. An object is its index and net k is
// objects.length + k, so the matches are in drawing order, objects first.
// Nets the gates of logic made up, whose names start with "·", are left
// out.

function schMatches() {
  const d = SC.data;
  if (!d || !S.query) return [];
  const key = SC.node + "/" + SC.cloud + "/" + S.query;
  if (SC.matches && SC.matchKey === key) return SC.matches;
  const q = S.query, fold = q.toLowerCase() === q, byPath = q.includes(".");
  const match = (s) => !!s && (fold ? s.toLowerCase() : s).includes(q);
  SC.matches = [];
  d.objects.forEach((o, i) => {
    let ok;
    if (byPath) ok = o.node >= 0 && match(pathOf(o.node));
    else if (o.kind === "instance") ok = match(o.name) || match(o.label);
    else ok = match(o.name);
    if (ok) SC.matches.push(i);
  });
  d.nets.forEach((n, k) => {
    if (!n.name.startsWith("·") && match(n.name)) SC.matches.push(d.objects.length + k);
  });
  SC.matchKey = key;
  return SC.matches;
}

// schAt is where the search goes on from: the selected object, the
// highlighted net, or -1, numbered as schMatches numbers them.
function schAt() {
  if (SC.sel >= 0) return SC.sel;
  if (SC.net >= 0) return SC.data.objects.length + SC.net;
  return -1;
}

function schRepeatSearch(dir, n) {
  if (!S.query) return say("No previous search", true);
  SC.hideMatches = false;
  const m = schMatches();
  if (m.length === 0) return say("Pattern not found in this schematic: " + S.query, true);
  const d = SC.data;
  let at = schAt(), wrapped = false;
  for (let k = 0; k < n; k++) {
    let i;
    if (dir > 0) {
      i = searchIndex(m, at + 1);
      if (i === m.length) [i, wrapped] = [0, true];
    } else {
      if (at < 0) at = d.objects.length + d.nets.length;
      i = searchIndex(m, at) - 1;
      if (i < 0) [i, wrapped] = [m.length - 1, true];
    }
    at = m[i];
  }
  if (at < d.objects.length) selectObject(at);
  else showNet(at - d.objects.length);
  const pos = `(${searchIndex(m, at) + 1} of ${m.length})`;
  if (wrapped && dir > 0) say("search hit BOTTOM, continuing at TOP " + pos, true);
  else if (wrapped) say("search hit TOP, continuing at BOTTOM " + pos, true);
  else say(`${dir > 0 ? "/" : "?"}${S.query} ${pos}`, false);
}

// schSearchWord is * and #: search for the module of the selected
// instance, the name of anything else, or with nothing selected, the
// highlighted net.
async function schSearchWord(dir) {
  const o = selObj();
  let q;
  if (o) q = o.kind === "instance" ? o.label : o.name;
  else if (SC.net >= 0) q = SC.data.nets[SC.net].name;
  else return say("Select something to search for first", true);
  S.searchDir = dir;
  await setQuery(q);
  schRepeatSearch(dir, 1);
}

// Drawing.

// renderSch shows the drawing as it stands. Zooming resizes the SVG rather
// than scaling it with a CSS transform, which a browser may do by stretching
// a picture of it, blurring it; the transform only moves it, by whole pixels
// so lines stay sharp.
function renderSch() {
  if (!SC.svg) return;
  if (SC.shownScale !== SC.scale) {
    SC.svg.setAttribute("width", SC.data.width * SC.scale);
    SC.svg.setAttribute("height", SC.data.height * SC.scale);
    SC.shownScale = SC.scale;
  }
  $("sch-canvas").style.transform = `translate(${Math.round(SC.x)}px, ${Math.round(SC.y)}px)`;
  for (const e of SC.svg.querySelectorAll(".selected, .lit, .match")) e.classList.remove("selected", "lit", "match");
  if (SC.sel >= 0) SC.objEls[SC.sel]?.classList.add("selected");
  if (SC.sel >= 0 && SC.pin !== 0) {
    for (const e of SC.svg.querySelectorAll(`[data-obj="${SC.sel}"][data-pin="${SC.pin}"]`)) e.classList.add("lit");
  }
  const lit = SC.netEls[SC.net];
  if (lit) {
    lit.classList.add("lit");
    lit.parentNode.append(lit); // on top of the other wires
  }
  if (SC.labelled !== lit) {
    SC.labelled?.querySelectorAll(".netlabel").forEach((t) => t.remove());
    if (lit) labelNet(lit, SC.data.nets[SC.net].name);
    SC.labelled = lit;
  }
  if (!SC.hideMatches) for (const i of schMatches()) SC.objEls[i]?.classList.add("match");
}

function schStatusLeft() {
  if (SC.node < 0) return "";
  let s = pathOf(SC.node);
  if (SC.cloud >= 0) s += ` › ${SC.data.cloudName} (line ${SC.data.cloudLine})`;
  const what = schShown();
  if (what) s += ` › ${what}`;
  return s;
}

// schShown names what is selected, or with nothing selected the highlighted
// net, for the status line, so it can be read without the info pane: a
// highlighted pin with its net, an instance with its module, a gate or
// constant by its symbol, a port or net marked as one.
function schShown() {
  const o = selObj();
  if (o && o.kind !== "port" && SC.pin !== 0) {
    const p = pinOf(o, SC.pin);
    const name = p ? pinName(o, p) : o.name;
    return SC.net >= 0 ? `${name} (net ${SC.data.nets[SC.net].name})` : name;
  }
  if (o) {
    if (o.kind === "port") return `port ${o.name}`;
    if (o.kind === "instance") return `${o.name} (${o.label})`;
    if (o.kind === "gate" || o.kind === "const") return o.label;
    return o.name;
  }
  if (SC.data && SC.net >= 0) return `net ${SC.data.nets[SC.net].name}`;
  return "";
}

function schStatusRight() {
  if (!SC.data) return "";
  return `${SC.sel >= 0 ? SC.sel + 1 : "-"}/${SC.data.objects.length}`;
}

// The info pane.

async function schInfo() {
  const d = SC.data;
  if (!d) return null;
  const o = selObj();
  if (SC.cloud >= 0) {
    const frag = document.createDocumentFragment();
    if (o) frag.append(objectInfo(o));
    else if (SC.net >= 0) frag.append(await netInfo());
    else {
      frag.append(el("h1", "", d.cloudName));
      if (d.source) frag.append(kvTable([["at", `${d.source.file}:${d.cloudLine}`]]));
    }
    frag.append(sourceSection(d.source));
    return frag;
  }
  if (!o && SC.net >= 0) return netInfo();
  if (!o) return nodeInfo(SC.node);
  if (o.node >= 0) return nodeInfo(o.node);
  const frag = document.createDocumentFragment();
  frag.append(objectInfo(o));
  if (o.kind === "logic") frag.append(sourceSection(o.source));
  return frag;
}

function kvTable(rows) {
  const table = el("table");
  for (const [k, v] of rows) {
    const tr = el("tr");
    tr.append(el("td", "k", k), el("td", "", v));
    table.append(tr);
  }
  return table;
}

function objectInfo(o) {
  const frag = document.createDocumentFragment();
  frag.append(el("h1", o.kind === "port" ? "port" : "", o.name));
  frag.append(kvTable(o.info));
  return frag;
}

// netInfo describes the net highlighted: for a signal, what the server says
// it is and which parts its drivers and loads use; otherwise (a flop's D
// input, a net inside a cloud's gates) just its ends.
async function netInfo() {
  const n = SC.data.nets[SC.net];
  if (SC.cloud < 0) {
    const info = await getJSON(`api/net/${SC.node}?net=${encodeURIComponent(n.name)}`);
    if (info.rows.length) {
      const table = el("table");
      for (const r of info.rows) {
        const tr = el("tr");
        const k = el("td", "k", r.key);
        k.style.paddingLeft = `${r.depth || 0}em`;
        tr.append(k, el("td", "", r.value));
        table.append(tr);
      }
      const frag = document.createDocumentFragment();
      frag.append(el("h1", "", n.name), table);
      return frag;
    }
  }
  const rows = [["kind", "net"]];
  n.drivers.forEach((e, i) => rows.push([i === 0 ? "driver" : "", endName(e)]));
  n.loads.forEach((e, i) => rows.push([i === 0 ? "loads" : "", endName(e)]));
  const frag = document.createDocumentFragment();
  frag.append(el("h1", "", n.name), kvTable(rows));
  return frag;
}

// sourceSection is logic's source, set apart from the rest of the pane by
// a rule and a heading naming its lines, numbered and coloured.
function sourceSection(src) {
  const s = el("section", "source");
  s.append(el("hr"));
  const head = el("div", "source-head");
  head.append(el("span", "title", "Source"));
  if (src) head.append(el("span", "label", src.from === src.to ? `  line ${src.from}` : `  lines ${src.from}-${src.to}`));
  s.append(head);
  if (!src) {
    s.append(el("div", "label", "(source not found)"));
    return s;
  }
  const w = String(src.to).length;
  const pre = el("pre");
  src.lines.forEach((line, i) => {
    const row = el("div");
    row.append(el("span", "label", String(src.from + i).padStart(w) + " "), ...highlight(line.replace(/\t/g, "  ")));
    pre.append(row);
  });
  s.append(pre);
  return s;
}

const svKeywords = new Set([
  "always", "always_comb", "always_ff", "always_latch", "assign", "begin", "end", "if", "else",
  "case", "casez", "casex", "endcase", "default", "for", "while", "posedge", "negedge", "or",
  "unique", "priority", "inside", "logic", "int", "foreach", "repeat", "return",
]);

// highlight colours a line of SystemVerilog: keywords, numbers and
// comments.
function highlight(line) {
  const out = [];
  const re = /(\/\/.*$)|([A-Za-z_][A-Za-z0-9_$]*)|([0-9']+[0-9a-fA-F_'hHbBdDoOsSxXzZ]*)|([^A-Za-z_0-9'/]+|\/)/g;
  let m;
  while ((m = re.exec(line)) !== null) {
    if (m[1]) out.push(el("span", "label", m[1]));
    else if (m[2]) out.push(svKeywords.has(m[2]) ? el("span", "kw", m[2]) : document.createTextNode(m[2]));
    else if (m[3]) out.push(el("span", "param", m[3]));
    else out.push(document.createTextNode(m[0]));
  }
  return out;
}

// The mouse.

// act renders after something the mouse did, and again when a promise it
// returned settles.
function act(r) {
  render();
  if (r && r.then) r.then(render, (err) => { say(err.message, true); render(); });
}

// schClick handles a click on target: a pin or port is highlighted with
// its net, an object is selected, and a wire highlights its net.
function schClick(target) {
  const pin = target.closest("[data-pin]");
  const obj = target.closest("[data-obj]");
  const net = target.closest("[data-net]");
  S.msg = "";
  if (pin) return highlightPin(Number(pin.dataset.obj), Number(pin.dataset.pin));
  if (obj) {
    const i = Number(obj.dataset.obj);
    if (SC.data.objects[i].kind === "port") return highlightPin(i, 0);
    SC.sel = i;
    SC.pin = 0;
    return;
  }
  SC.sel = -1;
  SC.pin = 0;
  if (net) {
    SC.net = Number(net.dataset.net);
    SC.load = -1;
  } else SC.net = -1;
}

{
  const pane = $("sch");
  let drag = null;
  pane.addEventListener("pointerdown", (e) => {
    if (e.button !== 0 || S.help || !SC.data) return;
    drag = { x: e.clientX, y: e.clientY, ox: SC.x, oy: SC.y, moved: false, id: e.pointerId };
  });
  pane.addEventListener("pointermove", (e) => {
    if (!drag) return;
    const dx = e.clientX - drag.x, dy = e.clientY - drag.y;
    if (!drag.moved && Math.hypot(dx, dy) < 4) return;
    if (!drag.moved) {
      drag.moved = true;
      pane.setPointerCapture(drag.id);
      pane.classList.add("dragging");
    }
    SC.x = drag.ox + dx;
    SC.y = drag.oy + dy;
    clampView();
    renderSch();
  });
  pane.addEventListener("pointerup", (e) => {
    if (!drag) return;
    const d = drag;
    drag = null;
    pane.classList.remove("dragging");
    if (!d.moved) act(schClick(e.target));
  });
  // A double click opens an object, and follows a pin or port.
  pane.addEventListener("dblclick", (e) => {
    const obj = e.target.closest("[data-obj]");
    if (!obj || !SC.data) return;
    const i = Number(obj.dataset.obj), pin = e.target.closest("[data-pin]");
    if (pin) return act(follow(i, Number(pin.dataset.pin)));
    if (SC.data.objects[i].kind === "port") return act(follow(i, 0));
    SC.sel = i;
    SC.pin = 0;
    act(openSelected());
  });
  pane.addEventListener("contextmenu", (e) => {
    e.preventDefault();
    if (SC.data) act(schUp());
  });
  pane.addEventListener("wheel", (e) => {
    e.preventDefault();
    if (!SC.data) return;
    const unit = e.deltaMode === 1 ? rowH : 1;
    if (e.ctrlKey || e.metaKey) {
      // A trackpad's pinch arrives as a wheel with ctrl held.
      const r = pane.getBoundingClientRect();
      zoomAt(Math.exp(-e.deltaY * unit * 0.01), e.clientX - r.left, e.clientY - r.top);
    } else {
      let dx = e.deltaX * unit, dy = e.deltaY * unit;
      if (e.shiftKey && dx === 0) [dx, dy] = [dy, 0];
      pan(-dx, -dy);
    }
    renderSch();
  }, { passive: false });
}

// Net names.

// netRuns are the horizontal runs of a net's wire, longest first, from its
// path: "M x y H x2" for each, in the SVG's own coordinates.
function netRuns(g) {
  const d = g.querySelector(".wire").getAttribute("d");
  const runs = [];
  for (const m of d.matchAll(/M(-?[\d.]+) (-?[\d.]+)H(-?[\d.]+)/g)) {
    const [x0, y, x1] = [Number(m[1]), Number(m[2]), Number(m[3])];
    runs.push({ x0: Math.min(x0, x1), x1: Math.max(x0, x1), y });
  }
  return runs.sort((a, b) => (b.x1 - b.x0) - (a.x1 - a.x0));
}

// labelNet writes a net's name just above each of its horizontal runs long
// enough to hold it, or the longest if none is; a few hundred at most, for
// a clock that goes everywhere.
function labelNet(g, name) {
  const runs = netRuns(g);
  const need = name.length * 6 + 12; // 10px monospace, and room at the ends
  let fit = runs.filter((r) => r.x1 - r.x0 >= need);
  if (fit.length === 0) fit = runs.slice(0, 1);
  const ns = "http://www.w3.org/2000/svg";
  for (const r of fit.slice(0, 300)) {
    const t = document.createElementNS(ns, "text");
    t.setAttribute("class", "netlabel");
    t.setAttribute("x", r.x0 + 6);
    t.setAttribute("y", r.y - 4);
    t.textContent = name;
    g.append(t);
  }
}

// showNet highlights net k with nothing selected, and brings it into view:
// its longest run, or else what drives it.
function showNet(k) {
  SC.sel = -1;
  SC.net = k;
  SC.load = -1;
  const runs = SC.netEls[k] ? netRuns(SC.netEls[k]) : [];
  const m = SC.data.margin;
  if (runs.length > 0) {
    const r = runs[0], [vw] = paneSize();
    const w = Math.min(r.x1 - r.x0, vw / SC.scale);
    scrollTo(r.x0 + m, r.y + m - 10, w, 20);
    return;
  }
  const e = SC.data.nets[k].drivers[0] || SC.data.nets[k].loads[0];
  if (e) scrollTo(...SC.data.objects[e.obj].box);
}

// Across the hierarchy: the server follows a net over module edges where
// that is unambiguous (/api/trace, hier.Node.Driver and Loads).

// traceDriver is gd: it goes to what drives the highlighted net. In a
// cloud's gates, and where the net has no single driver, it stays in the
// drawing.
async function traceDriver() {
  if (SC.net < 0) return say("Click a wire or a pin to pick a net first", true);
  if (SC.cloud >= 0) return jumpToDriver(SC.net);
  const from = SC.node, name = SC.data.nets[SC.net].name;
  const t = await getJSON(`api/trace/${from}?to=driver&net=${encodeURIComponent(name)}`);
  if (t.ends.length === 0) return jumpToDriver(SC.net);
  const e = t.ends[0];
  await goToEnd(e);
  say(`${name} is driven by ${endWhere(e, from)}`, false);
}

// stepLoad is ] and [: it goes to the highlighted net's next (dir 1) or
// previous load, across module edges, wrapping round. Stepping on from an
// end of the walk keeps to it; otherwise it starts again from the net
// highlighted, from the pin highlighted if that is one of its loads. In a
// cloud's gates it stays in the drawing.
async function stepLoad(dir) {
  if (SC.cloud >= 0) return jumpToLoad(SC.net, dir);
  let t = SC.trace;
  if (!t || t.at < 0 || !atEnd(t.ends[t.at])) {
    const name = SC.data.nets[SC.net].name;
    const r = await getJSON(`api/trace/${SC.node}?to=loads&net=${encodeURIComponent(name)}`);
    t = { net: name, ends: r.ends, complete: r.complete, at: -1 };
    r.ends.forEach((e, k) => { if (atEnd(e)) t.at = k; });
  }
  SC.trace = t;
  if (t.ends.length === 0) return say(t.net + " goes nowhere", true);
  const from = SC.node, len = t.ends.length;
  if (t.at < 0) t.at = dir < 0 ? len - 1 : 0;
  else t.at = (t.at + dir + len) % len;
  const e = t.ends[t.at];
  await goToEnd(e);
  say(`${t.net} goes to ${endWhere(e, from)} (${t.at + 1} of ${len}${t.complete ? "" : "+"})`, false);
}

// endWhere names end e for a message about a walk from node from: with
// the node's path when it is elsewhere.
const endWhere = (e, from) => (e.node === from ? e.name : `${e.name} in ${pathOf(e.node)}`);

// endObject is the object of the drawing shown that end e is on, or -1.
function endObject(e) {
  return SC.data.objects.findIndex((o) => (e.port >= 0 ? o.kind === "port" && o.port === e.port : o.cell === e.cell));
}

// goToEnd shows e's node, selects its object with the pin highlighted, and
// lights its net.
async function goToEnd(e) {
  if (e.node !== SC.node || SC.cloud >= 0) {
    goTo(e.node);
    await showSchematic(e.node);
  }
  const i = endObject(e);
  if (i >= 0) selectObject(i);
  SC.pin = e.pin;
  SC.net = SC.data.netOf.get(e.net) ?? -1;
  SC.load = -1;
}

// atEnd reports whether the selection is on e: its object, with its pin
// highlighted.
function atEnd(e) {
  if (!e || SC.cloud >= 0 || e.node !== SC.node || SC.sel < 0) return false;
  return SC.sel === endObject(e) && SC.pin === e.pin;
}

// diveCloud is enter on a pin of the selected logic cloud: it opens the
// cloud's gates with the port for that pin highlighted and its net lit, so
// a walk with ] can go on inside. An input's port may be a field or an
// element of the pin's signal (apb.psel for apb).
async function diveCloud(pin) {
  const o = selObj(), p = pinOf(o, pin);
  if (!p) return;
  await showSchematic(SC.node, o.cell);
  const i = SC.data.objects.findIndex((x) => x.kind === "port" &&
    (x.name === p.name || x.name.startsWith(p.name + ".") || x.name.startsWith(p.name + "[")));
  if (i < 0) return;
  highlightPin(i, 0);
  say(`Into ${o.name} through ${SC.data.objects[i].name}`, false);
}
