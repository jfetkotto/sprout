// sprout's web browser: the terminal browser's windows, info pane and keys
// in a page. The whole tree comes once from /api/tree; a node's details come
// from /api/node/N as it is selected, and searches from /api/search. The
// schematic window is in schematic.js.
"use strict";

// helpSections lists every binding. Keep it in step with keys() below, and
// with helpSections in internal/tui/help.go and the table in README.md.
const helpSections = [
  ["Move", [
    ["j k", "down, up"],
    ["l", "open, or step in"],
    ["h", "close, or go to parent"],
    ["gg G", "first, last row"],
    ["ctrl-d ctrl-u", "half page down, up"],
    ["ctrl-f ctrl-b", "page down, up"],
    ["ctrl-e ctrl-y", "scroll one row"],
    ["H M L", "screen top, middle, bottom"],
  ]],
  ["Fold", [
    ["zo zc za", "open, close, toggle"],
    ["zO", "open everything below"],
    ["zR zM", "open all, close all"],
    ["zz zt zb", "row to middle, top, bottom"],
  ]],
  ["Search", [
    ["/ ?", "search (+net -pin filter)"],
    ["up down", "in /, past searches"],
    ["n N esc", "next, previous, clear"],
    ["* #", "same module, fwd, back"],
  ]],
  ["View", [
    ["i", "show or hide the info pane"],
    ["J K", "scroll the info pane"],
    ["ctrl-w > <", "widen, narrow the tree"],
    ["ctrl-w =", "reset the split"],
    ["gh gs", "hierarchy, schematic window"],
    ["space s S", "find in schematic, design"],
    ["space r", "parameter radix"],
    ["space ?", "this help"],
  ]],
];

// menuItems lists the entries of each menu, as menuItems in
// internal/tui/menu.go does: the key, what it says, and either the menu it
// goes on to (sub) or what it does (run).
function menuItems(name) {
  if (name === "space") {
    return [
      { key: "s", what: "search schematic", run: () => openPicker(false) },
      { key: "S", what: "search design", run: () => openPicker(true) },
      { key: "r", what: "parameter radix", sub: "radix" },
      { key: "?", what: "keys", run: () => { S.help = true; } },
    ];
  }
  if (name === "radix") {
    return radixes.map((r, i) => ({
      key: r[0], what: r, current: S.radix === i,
      run: () => {
        S.radix = i;
        say("Parameter radix: " + r);
      },
    }));
  }
  return [];
}

// radixes are the bases parameter values can be written in, in the order of a
// parameter's values from the server.
const radixes = ["hex", "decimal", "binary", "octal"];

// windows are the browser's windows, each switched to by g and its key.
const windows = [
  { id: "hierarchy", name: "Hierarchy", key: "h" },
  { id: "schematic", name: "Schematic", key: "s" },
];

// helpHint is shown at the right of the status bar, for anyone who does
// not know the keys.
const helpHint = "Press <space> ? for help";

const maxCount = 99999;
const minPane = 20; // characters

const $ = (id) => document.getElementById(id);
const el = (tag, cls, text) => {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
};

// The design, in preorder: parallel arrays indexed by node.
let T = null;
let N = 0;
let parent, isLast;

// The view, as in the terminal browser's Model.
const S = {
  win: "hierarchy", // the window on screen
  expanded: null, // Uint8Array, by node
  rows: [], // visible nodes, in display order
  rowOf: null, // Int32Array: a node's row, or -1 when hidden
  cursor: 0,
  offset: 0,
  infoW: 0, // characters; 0 sizes it from the window
  hideInfo: false,
  count: 0,
  pending: "",
  pendingCount: 0,
  searching: false,
  input: null, // the line of the / or ? prompt
  searchDir: 1,
  query: "",
  literal: false, // the query is a name, not a pattern
  matches: null, // node indexes, in preorder; null after esc
  isMatch: null, // Uint8Array
  msg: "",
  msgError: false,
  help: false,
  menu: "", // the name of the open menu
  radix: 0, // of parameter values, an index into radixes
  errors: 0,
  warnings: 0,
  unresolved: 0,
};

const nodeCache = new Map();
let charW = 8, rowH = 20;

async function getJSON(url) {
  const r = await fetch(url);
  if (!r.ok) throw new Error(`${url}: ${r.status} ${await r.text()}`);
  return r.json();
}

async function start() {
  try {
    const [info, tree] = await Promise.all([getJSON("api/info"), getJSON("api/tree")]);
    for (const [k, v] of Object.entries(info.theme)) {
      if (v) document.documentElement.style.setProperty("--" + k.replace(/_/g, "-"), v);
    }
    document.title = "sprout: " + (info.tops || []).join(", ");
    S.errors = info.errors;
    S.warnings = info.warnings;
    S.unresolved = info.unresolved;
    setTree(tree);
  } catch (e) {
    $("loading").textContent = "Could not load the design: " + e.message;
    $("loading").className = "error";
    return;
  }
  $("loading").hidden = true;
  measure();
  layout();
  render();
}

// tone is "macro" for an instance of a library cell, "vhdl" for one of a VHDL
// entity, "unresolved" for a black box (a module defined nowhere), else "".
function tone(i) {
  return (T.tone && T.tone[i]) || "";
}

// tag marks a library cell or black box after its module name, as the
// terminal browser does: text, since colours are kept for power domains.
function tag(t) {
  return { unresolved: " [?]", vhdl: " [vhdl]", macro: " [lib]" }[t] || "";
}

function isBlackBox(i) {
  return tone(i) === "unresolved";
}

function setTree(tree) {
  T = tree;
  N = tree.name.length;
  parent = new Int32Array(N).fill(-1);
  isLast = new Uint8Array(N);
  const stack = [];
  for (let i = 0; i < N; i++) {
    const d = tree.depth[i];
    stack.length = d;
    if (d > 0) parent[i] = stack[d - 1];
    stack.push(i);
    // The next sibling, if any, starts straight after this subtree.
    const next = i + tree.descendants[i] + 1;
    isLast[i] = next >= N || tree.depth[next] < d ? 1 : 0;
  }
  S.expanded = new Uint8Array(N);
  S.isMatch = new Uint8Array(N);
  S.rowOf = new Int32Array(N).fill(-1);
  for (let i = 0; i < N; i += tree.descendants[i] + 1) S.expanded[i] = 1; // the tops
  rebuild();
}

const hasChildren = (i) => T.descendants[i] > 0;

// rebuild recomputes the visible rows, keeping the cursor on the same node
// or on its nearest visible ancestor.
function rebuild() {
  let keep = current();
  for (const i of S.rows) S.rowOf[i] = -1;
  S.rows = [];
  for (let i = 0; i < N;) {
    S.rowOf[i] = S.rows.length;
    S.rows.push(i);
    i += S.expanded[i] ? 1 : T.descendants[i] + 1;
  }
  while (keep >= 0 && S.rowOf[keep] < 0) keep = parent[keep];
  if (keep >= 0) S.cursor = S.rowOf[keep];
  clampCursor();
  ensureVisible();
}

function current() {
  return S.cursor >= 0 && S.cursor < S.rows.length ? S.rows[S.cursor] : -1;
}

function treeHeight() {
  // The pane area, as the tree is hidden while the schematic shows.
  return Math.max(Math.floor($("browser").clientHeight / rowH), 1);
}

const scrollOff = () => Math.min(3, Math.floor((treeHeight() - 1) / 2));
const clamp = (v, lo, hi) => Math.min(Math.max(v, lo), hi);

function clampCursor() {
  S.cursor = clamp(S.cursor, 0, Math.max(S.rows.length - 1, 0));
}

function ensureVisible() {
  const h = treeHeight(), so = scrollOff();
  if (S.cursor < S.offset + so) S.offset = S.cursor - so;
  if (S.cursor > S.offset + h - 1 - so) S.offset = S.cursor - h + 1 + so;
  S.offset = clamp(S.offset, 0, Math.max(S.rows.length - h, 0));
}

function moveTo(row) {
  S.cursor = row;
  clampCursor();
  ensureVisible();
}

// goTo shows node i, opening its ancestors, and puts the cursor on it; a
// node off screen is brought to the middle.
function goTo(i) {
  let changed = false;
  for (let p = parent[i]; p >= 0; p = parent[p]) {
    if (!S.expanded[p]) {
      S.expanded[p] = 1;
      changed = true;
    }
  }
  if (changed) rebuild();
  const row = S.rowOf[i], h = treeHeight();
  if (row < S.offset || row >= S.offset + h) S.offset = row - Math.floor(h / 2);
  moveTo(row);
}

function setExpanded(i, open) {
  if (i < 0 || !hasChildren(i) || !!S.expanded[i] === open) return;
  S.expanded[i] = open ? 1 : 0;
  rebuild();
}

function setAll(open) {
  for (let i = 0; i < N; i++) S.expanded[i] = open && hasChildren(i) ? 1 : 0;
  rebuild();
}

function openSubtree(i) {
  for (let d = i; d <= i + T.descendants[i]; d++) S.expanded[d] = hasChildren(d) ? 1 : 0;
  rebuild();
}

function openOrDescend() {
  const cur = current();
  if (cur < 0 || !hasChildren(cur)) return;
  if (!S.expanded[cur]) setExpanded(cur, true);
  else moveTo(S.cursor + 1);
}

function closeOrAscend() {
  const cur = current();
  if (cur < 0) return;
  if (hasChildren(cur) && S.expanded[cur]) setExpanded(cur, false);
  else if (parent[cur] >= 0) moveTo(S.rowOf[parent[cur]]);
}

function scroll(delta) {
  S.offset = clamp(S.offset + delta, 0, Math.max(S.rows.length - treeHeight(), 0));
  moveTo(S.cursor + delta);
}

function scrollView(delta) {
  const h = treeHeight();
  S.offset = clamp(S.offset + delta, 0, Math.max(S.rows.length - h, 0));
  S.cursor = clamp(S.cursor, S.offset, S.offset + h - 1);
  clampCursor();
}

function scrollInfo(lines) {
  $("info").scrollTop += lines * rowH;
}

function say(s, isErr) {
  S.msg = s;
  S.msgError = isErr;
}

// Search.

// searchURL asks for the query; a literal one is a name, as * and # search
// for, and not a pattern.
const searchURL = () => "api/search?q=" + encodeURIComponent(S.query) + (S.literal ? "&literal=1" : "");

async function setQuery(q, literal = S.literal) {
  if (S.matches) for (const i of S.matches) S.isMatch[i] = 0;
  S.query = q;
  S.literal = literal;
  const found = await getJSON(searchURL());
  S.matches = found.matches;
  S.problem = found.problem || "";
  for (const i of S.matches) S.isMatch[i] = 1;
  await schFind();
}

function clearHighlights() {
  if (S.matches) for (const i of S.matches) S.isMatch[i] = 0;
  S.matches = null;
}

// searchIndex is the first position in sorted a holding a value >= v.
function searchIndex(a, v) {
  let lo = 0, hi = a.length;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (a[mid] < v) lo = mid + 1;
    else hi = mid;
  }
  return lo;
}

async function repeatSearch(dir, n) {
  if (!S.query) return say("No previous search", true);
  if (!S.matches) await setQuery(S.query);
  const m = S.matches;
  if (m.length === 0) return say(S.problem || "Pattern not found: " + S.query, true);
  let at = current(), wrapped = false;
  for (let k = 0; k < n; k++) {
    let i;
    if (dir > 0) {
      i = searchIndex(m, at + 1);
      if (i === m.length) [i, wrapped] = [0, true];
    } else {
      i = searchIndex(m, at) - 1;
      if (i < 0) [i, wrapped] = [m.length - 1, true];
    }
    at = m[i];
  }
  goTo(at);
  if (wrapped && dir > 0) say("search hit BOTTOM, continuing at TOP", true);
  else if (wrapped) say("search hit TOP, continuing at BOTTOM", true);
  else say((dir > 0 ? "/" : "?") + S.query, false);
}

async function searchWord(dir) {
  const cur = current();
  if (cur < 0) return;
  S.searchDir = dir;
  await setQuery(T.module[cur] || T.name[cur], true);
  await repeatSearch(dir, 1);
}

function matchPos() {
  const cur = current();
  if (cur < 0 || !S.isMatch[cur] || !S.matches) return 0;
  return searchIndex(S.matches, cur) + 1;
}

// Keys.

// keyName names a key as the terminal browser does: "j", "G", "ctrl+d",
// "enter", "esc". It returns "" for a key the browser should keep.
function keyName(e) {
  if (e.metaKey) return "";
  if (e.altKey) {
    // The browser keeps alt, but in a prompt it moves and deletes by words.
    // e.code, because on a Mac option changes the letter typed.
    if (e.ctrlKey || !(S.searching || P)) return "";
    const word = {
      ArrowLeft: "left", ArrowRight: "right", Backspace: "backspace",
      KeyB: "b", KeyF: "f", KeyD: "d",
    }[e.code];
    return word ? "alt+" + word : "";
  }
  const named = {
    ArrowDown: "down", ArrowUp: "up", ArrowLeft: "left", ArrowRight: "right",
    Enter: "enter", Escape: "esc", Backspace: "backspace", " ": "space",
    PageDown: "pgdown", PageUp: "pgup", Home: "home", End: "end", Delete: "delete",
    Tab: e.shiftKey ? "shift+tab" : "tab",
  };
  let k = named[e.key] || (e.key.length === 1 ? e.key : "");
  if (!k) return "";
  if (e.ctrlKey) k = "ctrl+" + (k.length === 1 ? k.toLowerCase() : k);
  return k;
}

function searchKey(e, k) {
  switch (k) {
    case "enter": {
      S.searching = false;
      const typed = lineText(S.input);
      if (typed) addHistory(typed);
      const q = typed || S.query; // a bare "/" repeats the last search
      if (!q) return;
      // A bare "/" repeats the last search as it was.
      return setQuery(q, typed ? false : S.literal).then(() => {
        if (S.win === "schematic") return schRepeatSearch(S.searchDir, 1);
        return repeatSearch(S.searchDir, 1);
      });
    }
    case "esc": case "ctrl+c": case "ctrl+[":
      S.searching = false;
      return;
    case "up": return recallHistory(S.input, -1, true);
    case "down": return recallHistory(S.input, 1, true);
    case "ctrl+p": return recallHistory(S.input, -1, false);
    case "ctrl+n": return recallHistory(S.input, 1, false);
  }
  if ((k === "backspace" || k === "ctrl+h") && !S.input.text.length) {
    S.searching = false;
    return;
  }
  const before = lineText(S.input);
  editLine(S.input, e, k);
  if (lineText(S.input) !== before) restHistory(); // a new line to recall from
}

// menuKey handles a key while a menu is open. Any key closes the menu, and
// one it lists then acts.
function menuKey(k) {
  const item = menuItems(S.menu).find((i) => i.key === k);
  S.menu = "";
  if (!item) return;
  if (item.run) return item.run();
  S.menu = item.sub;
}

// key handles one key in the browser; it returns a promise for a search.
function key(e, k) {
  if (S.searching) return searchKey(e, k);
  if (P) return pickerKey(e, k);
  if (S.help) {
    switch (k) {
      case "j": case "down": $("help-body").scrollTop += rowH; break;
      case "k": case "up": $("help-body").scrollTop -= rowH; break;
      default: S.help = false;
    }
    return;
  }
  if (S.menu) return menuKey(k);
  if (S.pending) {
    const p = S.pending, n = S.pendingCount;
    S.pending = "";
    S.pendingCount = 0;
    return chord(p + k, n);
  }
  if (k.length === 1 && k >= "0" && k <= "9" && (k !== "0" || S.count > 0)) {
    S.count = Math.min(S.count * 10 + Number(k), maxCount);
    return;
  }
  const counted = S.count > 0, n = Math.max(S.count, 1);
  S.count = 0;
  if (k !== "esc") S.msg = "";
  if (S.win === "schematic") {
    const r = schKey(k, n);
    if (r !== false) return r;
  }
  const h = treeHeight();

  switch (k) {
    case "esc":
      S.msg = "";
      clearHighlights();
      break;
    case "j": case "down": moveTo(S.cursor + n); break;
    case "k": case "up": moveTo(S.cursor - n); break;
    case "l": case "right": case "enter": openOrDescend(); break;
    case "h": case "left": closeOrAscend(); break;
    case "g": case "z": case "ctrl+w":
      S.pending = k;
      S.pendingCount = n;
      break;
    case "G": moveTo(counted ? n - 1 : S.rows.length - 1); break;
    case "ctrl+d": scroll(n * Math.max(Math.floor(h / 2), 1)); break;
    case "ctrl+u": scroll(-n * Math.max(Math.floor(h / 2), 1)); break;
    case "ctrl+f": case "pgdown": scroll(n * Math.max(h - 2, 1)); break;
    case "ctrl+b": case "pgup": scroll(-n * Math.max(h - 2, 1)); break;
    case "ctrl+e": scrollView(n); break;
    case "ctrl+y": scrollView(-n); break;
    case "H": {
      const so = S.offset === 0 ? 0 : scrollOff();
      moveTo(S.offset + Math.max(n - 1, so));
      break;
    }
    case "M": {
      const last = Math.min(S.offset + h, S.rows.length) - 1;
      moveTo(Math.floor((S.offset + last) / 2));
      break;
    }
    case "L": {
      const last = Math.min(S.offset + h, S.rows.length) - 1;
      const so = last === S.rows.length - 1 ? 0 : scrollOff();
      moveTo(last - Math.max(n - 1, so));
      break;
    }
    case "home": moveTo(0); break;
    case "end": moveTo(S.rows.length - 1); break;
    case "space": S.menu = "space"; break;
    case "J": scrollInfo(n); break;
    case "K": scrollInfo(-n); break;
    case "i":
      S.hideInfo = !S.hideInfo;
      layout();
      break;
    case "/": startSearch(1); break;
    case "?": startSearch(-1); break;
    case "n": return repeatSearch(S.searchDir, n);
    case "N": return repeatSearch(-S.searchDir, n);
    case "*": return searchWord(1);
    case "#": return searchWord(-1);
  }
}

function startSearch(dir) {
  S.searching = true;
  S.input = newLine();
  restHistory();
  S.searchDir = dir;
}

// setWindow shows window id; the schematic shows the node selected in the
// hierarchy.
function setWindow(id) {
  S.win = id;
  layout();
  if (id === "schematic" && isBlackBox(current())) return showInParent(current());
  if (id === "schematic" && current() !== SC.node) return showSchematic(current());
}

function chord(c, n) {
  const cur = current();
  const w = windows.find((w) => "g" + w.key === c);
  if (w) return setWindow(w.id);
  if (S.win === "schematic") {
    if (c === "gg") pan(0, Infinity);
    if (c === "gd") return traceDriver();
    return; // the tree's folds are out of sight
  }
  switch (c) {
    case "gg": moveTo(n - 1); break;
    case "zo": setExpanded(cur, true); break;
    case "zO": openSubtree(cur); break;
    case "zc":
      if (hasChildren(cur) && S.expanded[cur]) setExpanded(cur, false);
      else if (parent[cur] >= 0) setExpanded(parent[cur], false);
      break;
    case "za": setExpanded(cur, !S.expanded[cur]); break;
    case "zR": setAll(true); break;
    case "zM": setAll(false); break;
    case "zz": S.offset = S.cursor - Math.floor(treeHeight() / 2); ensureVisible(); break;
    case "zt": S.offset = S.cursor; ensureVisible(); break;
    case "zb": S.offset = S.cursor - treeHeight() + 1; ensureVisible(); break;
    case "ctrl+w>": case "ctrl+w<": case "ctrl+w=": {
      // ctrl-w > widens the tree, so narrows the info pane.
      if (S.hideInfo) return;
      const d = infoChars();
      if (c.endsWith(">")) S.infoW = d - n;
      else if (c.endsWith("<")) S.infoW = d + n;
      else S.infoW = 0;
      layout();
    }
  }
}

// The panes.

function measure() {
  const probe = el("span", "", "x".repeat(100));
  probe.style.cssText = "position:absolute;visibility:hidden;white-space:pre";
  $("tree").appendChild(probe);
  charW = probe.getBoundingClientRect().width / 100;
  probe.remove();
  rowH = parseFloat(getComputedStyle($("status")).height) || rowH;
}

const columns = () => Math.floor(window.innerWidth / charW);

// infoChars is the info pane's width in characters: as the user set it,
// or sized from the window as the terminal browser sizes it.
function infoChars() {
  const w = columns();
  let d = S.infoW || clamp(Math.floor(w * 2 / 5), 32, 64);
  return clamp(d, minPane, Math.max(w - 1 - minPane, minPane));
}

function layout() {
  $("tree").hidden = S.win !== "hierarchy";
  $("sch").hidden = S.win !== "schematic";
  $("info").classList.toggle("hidden", S.hideInfo);
  $("divider").classList.toggle("hidden", S.hideInfo);
  $("info").style.width = infoChars() + "ch";
}

// Drawing.

function guides(i) {
  const d = T.depth[i];
  if (d === 0) return "";
  const parts = new Array(d);
  let a = i;
  for (let k = d - 1; k >= 0; k--) {
    const last = isLast[a];
    if (k === d - 1) parts[k] = last ? "└─" : "├─";
    else parts[k] = last ? "  " : "│ ";
    a = parent[a];
  }
  return parts.join("");
}

function marker(i) {
  if (!hasChildren(i)) return T.depth[i] === 0 ? "  " : "─ ";
  return S.expanded[i] ? "▾ " : "▸ ";
}

function renderTree() {
  const tree = $("tree"), h = treeHeight();
  ensureVisible();
  const frag = document.createDocumentFragment();
  for (let r = S.offset; r < Math.min(S.offset + h, S.rows.length); r++) {
    const i = S.rows[r];
    const row = el("div", "row");
    row.dataset.row = r;
    if (T.block[i]) row.classList.add("block");
    if (r === S.cursor) row.classList.add("selected");
    row.append(el("span", "guide", guides(i)), el("span", "mark", marker(i)));
    const name = el("span", "name", T.name[i]);
    if (S.isMatch[i]) name.classList.add("match");
    row.append(name);
    if (T.module[i]) row.append(el("span", "module", " (" + T.module[i] + ")" + tag(tone(i))));
    frag.append(row);
  }
  tree.replaceChildren(frag);
}

let shownInfo = "";
let shownRadix = 0;

// renderInfo fills the info pane: the node selected in the hierarchy, or
// what is selected in the schematic.
async function renderInfo() {
  if (S.hideInfo) return;
  const key = S.win === "schematic"
    ? `s/${SC.node}/${SC.cloud}/${SC.sel}/${SC.net}`
    : "h/" + current();
  const radix = S.radix;
  if (key === shownInfo && radix === shownRadix) return;
  // A change of radix alone keeps the place in the pane.
  const at = key === shownInfo ? $("info").scrollTop : 0;
  shownInfo = key;
  shownRadix = radix;
  const content = S.win === "schematic" ? await schInfo() : await nodeInfo(current());
  // The selection, or the radix, moved on while it loaded.
  if (shownInfo !== key || shownRadix !== radix) return;
  $("info").replaceChildren(content || "");
  $("info").scrollTop = at;
}

// nodeInfo describes node i.
async function nodeInfo(i) {
  if (i < 0) return null;
  let n = nodeCache.get(i);
  if (!n) {
    n = await getJSON("api/node/" + i);
    nodeCache.set(i, n);
  }
  return infoContent(n);
}

function infoContent(n) {
  const frag = document.createDocumentFragment();
  frag.append(el("h1", n.block ? "block" : "", n.name));
  const table = el("table");
  const kv = (k, v) => {
    const tr = el("tr");
    const td = el("td");
    if (typeof v === "string") td.textContent = v;
    else td.append(v);
    tr.append(el("td", "k", k), td);
    table.append(tr);
  };
  kv("path", n.path);
  if (n.block) kv("kind", "generate block");
  else kv(n.defKind, el("span", "module", n.module));
  if (n.tone === "unresolved") kv("status", "module not found: blackboxed");
  if (n.tone === "macro") kv("source", "library cell");
  if (n.tone === "vhdl") kv("source", "VHDL entity (ports only)");
  if (n.instance) kv("instance", n.instance);
  if (n.defined) kv("defined", n.defined);
  kv("children", String(n.children));
  if (n.below !== n.children) kv("below", String(n.below));
  frag.append(table);

  const params = (title, ps) => {
    if (ps.length === 0) return;
    const w = Math.max(...ps.map((p) => p.name.length));
    const s = el("section");
    s.append(el("div", "label", title));
    for (const p of ps) {
      const line = el("div");
      line.append(" ", el("span", "star", p.overridden ? "*" : " "), p.name.padEnd(w) + " ",
        el("span", "param", "= " + p.values[S.radix]));
      s.append(line);
    }
    frag.append(s);
  };
  params("parameters", n.params);
  params("localparams", n.localparams);
  if (n.params.some((p) => p.overridden)) frag.append(el("div", "label", " * set by the instantiation"));

  if (n.tone === "unresolved") frag.append(el("div", "label", "no definition: registers, source and logic are unknown"));
  const regs = n.registers;
  if (regs.length > 0) {
    const s = el("section");
    s.append(el("div", "label", n.regHeading));
    const w = (f) => Math.max(...regs.map((r) => f(r).length));
    const nameW = w((r) => r.name), typeW = w((r) => r.type), bitsW = w((r) => String(r.bits));
    const anyPort = regs.some((r) => r.port);
    const oneClock = regs.every((r) => (r.clock || "") === (regs[0].clock || ""));
    for (const r of regs) {
      const bits = r.bits > 0 ? String(r.bits) : "?";
      const line = el("div");
      line.append("  " + r.name.padEnd(nameW) + " ", el("span", "param", r.type.padEnd(typeW)),
        " " + bits.padStart(bitsW));
      let notes = "";
      if (anyPort) notes += r.port ? "  port" : "      ";
      if (!oneClock && r.clock) notes += "  " + r.clock;
      notes = notes.trimEnd();
      if (notes) line.append(el("span", "label", notes));
      s.append(line);
    }
    frag.append(s);
  }
  return frag;
}

function showCmd() {
  let s = S.count > 0 ? String(S.count) : "";
  if (S.pending) {
    if (S.pendingCount > 1) s += S.pendingCount;
    s += S.pending === "ctrl+w" ? "^W" : S.pending;
  }
  return s;
}

function renderStatus() {
  const left = $("status-left"), right = $("status-right");
  left.className = "";
  if (S.searching) {
    right.replaceChildren();
    left.className = "prompt";
    drawLine(left, S.searchDir < 0 ? "?" : "/", S.input);
    return;
  }
  left.scrollLeft = 0;
  const cur = current(), sch = S.win === "schematic";
  if (S.msg) {
    left.textContent = S.msg;
    if (S.msgError) left.className = "error";
  } else if (sch) {
    left.textContent = schStatusLeft();
  } else {
    left.textContent = cur >= 0 ? pathOf(cur) : "";
  }
  const parts = [];
  const pend = showCmd();
  if (pend) parts.push(el("span", "", pend));
  if (!sch && S.query && S.matches && S.matches.length > 0) {
    const p = matchPos();
    parts.push(el("span", "", `[${p > 0 ? p : "-"}/${S.matches.length}]`));
  }
  if (S.errors > 0) parts.push(el("span", "error", "E" + S.errors));
  if (S.warnings > 0) parts.push(el("span", "warning", "W" + S.warnings));
  if (S.unresolved > 0) parts.push(el("span", "", "U" + S.unresolved));
  parts.push(el("span", "", sch ? schStatusRight() : `${S.cursor + 1}/${S.rows.length}`));
  const hint = el("span", "hint", helpHint);
  right.replaceChildren(...parts, hint);
  // The hint gives way to the path or message on a narrow window.
  if (left.scrollWidth > left.clientWidth) hint.remove();
  // In the schematic the end names what is selected, so the start of the
  // path goes instead.
  if (sch && !S.msg && left.scrollWidth > left.clientWidth) {
    const full = left.textContent;
    let lo = 1, hi = full.length; // characters to drop from the start
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      left.textContent = "…" + full.slice(mid);
      if (left.scrollWidth > left.clientWidth) lo = mid + 1;
      else hi = mid;
    }
    left.textContent = "…" + full.slice(lo);
  }
}

function renderWindows() {
  const bar = $("windows");
  bar.replaceChildren(...windows.map((w) => {
    const tab = el("span", "tab" + (w.id === S.win ? " current" : ""), w.name);
    tab.dataset.win = w.id;
    return tab;
  }));
}

function pathOf(i) {
  const names = [];
  for (let a = i; a >= 0; a = parent[a]) names.push(T.name[a]);
  return names.reverse().join(".");
}

let helpFor = "";

function renderHelp() {
  $("help").hidden = !S.help;
  if (!S.help || helpFor === S.win) return;
  helpFor = S.win;
  const body = $("help-body");
  body.replaceChildren();
  body.scrollTop = 0;
  for (const [title, keys] of S.win === "schematic" ? schematicHelp : helpSections) {
    const s = el("section");
    s.append(el("h2", "", title));
    for (const [k, what] of keys) {
      const line = el("div");
      line.append(el("span", "key", k), what);
      s.append(line);
    }
    body.append(s);
  }
}

function renderMenu() {
  $("menu").hidden = !S.menu;
  if (!S.menu) return;
  $("menu-box").replaceChildren(...menuItems(S.menu).map((i) => {
    const line = el("div");
    line.append(el("span", "key", i.key), "  " + i.what + (i.current ? " ✓" : ""));
    return line;
  }));
}

function render() {
  if (!T) return;
  if (S.win === "schematic") renderSch();
  else renderTree();
  renderStatus();
  renderWindows();
  renderHelp();
  renderMenu();
  renderPicker();
  renderInfo().catch((e) => say(e.message, true));
}

// Events.

document.addEventListener("keydown", (e) => {
  if (!T) return;
  const k = keyName(e);
  if (!k) return;
  e.preventDefault();
  const done = key(e, k);
  render();
  if (done && done.then) done.then(render, (err) => { say(err.message, true); render(); });
});

document.addEventListener("paste", (e) => {
  if (!S.searching) return;
  insertLine(S.input, (e.clipboardData.getData("text") || "").replace(/\s+/g, " "));
  restHistory();
  e.preventDefault();
  render();
});

$("tree").addEventListener("click", (e) => {
  const row = e.target.closest(".row");
  if (!row || S.help || S.menu || P) return;
  const r = Number(row.dataset.row);
  moveTo(r);
  setExpanded(S.rows[S.cursor], !S.expanded[S.rows[S.cursor]]); // a leaf: no-op
  render();
});

$("tree").addEventListener("wheel", (e) => {
  e.preventDefault();
  const lines = e.deltaMode === 1 ? e.deltaY : e.deltaY / rowH;
  scrollView(Math.sign(lines) * Math.max(1, Math.round(Math.abs(lines))));
  render();
}, { passive: false });

$("windows").addEventListener("click", (e) => {
  const tab = e.target.closest(".tab");
  if (!tab || S.help || S.menu || P) return;
  const r = setWindow(tab.dataset.win);
  render();
  if (r && r.then) r.then(render, (err) => { say(err.message, true); render(); });
});

$("menu").addEventListener("click", () => {
  S.menu = "";
  render();
});

$("help").addEventListener("click", (e) => {
  if (e.target === $("help")) {
    S.help = false;
    render();
  }
});

$("divider").addEventListener("pointerdown", (e) => {
  const div = $("divider");
  div.setPointerCapture(e.pointerId);
  div.classList.add("dragging");
  const move = (ev) => {
    S.infoW = Math.max(Math.round((window.innerWidth - ev.clientX) / charW), minPane);
    layout();
    render();
  };
  const up = () => {
    div.classList.remove("dragging");
    div.removeEventListener("pointermove", move);
    div.removeEventListener("pointerup", up);
  };
  div.addEventListener("pointermove", move);
  div.addEventListener("pointerup", up);
});

window.addEventListener("resize", () => {
  if (!T) return;
  layout();
  clampView();
  render();
});

start();
