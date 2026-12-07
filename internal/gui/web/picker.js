// The pickers of space s and space S, as internal/tui/picker.go has them: type
// to narrow the list, move with the arrows, and enter goes to the item. The
// server matches, so the page and the terminal browser find the same things.
"use strict";

// P is the open picker, or null.
let P = null;

function openPicker(design) {
  let node = -1, cloud = -1;
  if (!design) {
    // In the hierarchy, the schematic is the one gs would show.
    node = S.win === "schematic" ? SC.node : current();
    if (S.win === "schematic") cloud = SC.cloud;
    if (node < 0) return;
    if (isBlackBox(node)) return sayBlackBox(node);
  }
  P = { design, node, cloud, query: "", found: null, sel: 0, top: 0, asked: 0 };
  return pickerFetch();
}

// pickerFetch asks for the query's matches, and asks again while the design
// is still being read. Answers to older questions are dropped.
async function pickerFetch() {
  const p = P, asked = ++p.asked;
  const where = p.design ? "" : `&node=${p.node}&cloud=${p.cloud}`;
  const found = await getJSON("api/find?q=" + encodeURIComponent(p.query) + where);
  if (P !== p || p.asked !== asked) return;
  p.found = found;
  p.sel = Math.max(Math.min(p.sel, found.items.length - 1), 0);
  renderPicker();
  if (found.indexed < found.nodes) setTimeout(() => {
    if (P === p && p.asked === asked) pickerFetch().catch((e) => say(e.message, true));
  }, 20);
}

const pickerRows = () => Math.max(Math.floor((window.innerHeight * 0.8) / rowH) - 3, 1);

function pickerKey(e, k) {
  const p = P, n = p.found ? p.found.items.length : 0;
  const page = Math.max(pickerRows() - 1, 1);
  const query = p.query;
  switch (k) {
    case "esc": case "ctrl+[": P = null; return;
    case "enter":
      if (p.sel >= n) return;
      P = null;
      return jump(p, p.found.items[p.sel]);
    case "up": case "ctrl+p": case "shift+tab": if (n) p.sel = (p.sel + n - 1) % n; return;
    case "down": case "ctrl+n": case "tab": if (n) p.sel = (p.sel + 1) % n; return;
    case "pgup": p.sel = Math.max(p.sel - page, 0); return;
    case "pgdown": p.sel = Math.max(Math.min(p.sel + page, n - 1), 0); return;
    case "home": p.sel = 0; return;
    case "end": p.sel = Math.max(n - 1, 0); return;
    case "backspace": case "ctrl+h": p.query = [...p.query].slice(0, -1).join(""); break;
    case "ctrl+u": p.query = ""; break;
    case "ctrl+w": p.query = trimWord(p.query); break;
    default:
      if (e.key.length === 1 && !e.ctrlKey) p.query += e.key;
  }
  if (p.query !== query) {
    p.sel = 0;
    p.top = 0;
    return pickerFetch();
  }
}

const isNode = (it) => it.kind === "instance" || it.kind === "interface" || it.kind === "block";

// jump goes to an item picked in picker p: an instance or block to its row in
// the hierarchy, or in the schematic to its box in its parent's drawing;
// anything else to its place in a schematic, with the hierarchy following.
async function jump(p, it) {
  if (isNode(it)) {
    goTo(it.node);
    if (S.win !== "schematic") return;
    const up = parent[it.node] < 0 ? it.node : parent[it.node];
    if (SC.node !== up || SC.cloud >= 0) await showSchematic(up);
    const i = SC.data.objects.findIndex((o) => o.node === it.node);
    if (i >= 0) selectObject(i);
    return;
  }
  goTo(it.node);
  S.win = "schematic";
  layout();
  const cloud = p.design ? -1 : p.cloud;
  if (SC.node !== it.node || SC.cloud !== cloud) await showSchematic(it.node, cloud);
  Object.assign(SC, { sel: -1, pin: 0, net: -1 });
  if (it.kind === "net") {
    const k = SC.data.nets.findIndex((n) => n.name === it.name);
    if (k >= 0) return showNet(k);
  }
  const objects = SC.data.objects;
  for (let i = 0; i < objects.length; i++) {
    const o = objects[i];
    if (it.kind === "port" && o.kind === "port" && o.name === it.name) return highlightPin(i, 0);
    if (it.kind === "register" && o.kind === "flop" && o.name === it.name) return selectObject(i);
    if (it.kind === "pin" && o.kind === "instance" && o.name === it.of) {
      const input = o.in.findIndex((x) => x.name === it.name);
      if (input >= 0) return highlightPin(i, input + 1);
      const output = o.out.findIndex((x) => x.name === it.name);
      if (output >= 0) return highlightPin(i, -output - 1);
    }
  }
  say(`${it.label} is not drawn in the schematic of ${pathOf(it.node)}`, true);
}

function renderPicker() {
  $("picker").hidden = !P;
  if (!P) return;
  const f = P.found;
  let count = f ? `${f.total}/${f.of}` : "";
  if (f && f.note) count = `${f.note}  ${count}`;
  if (f && f.indexed < f.nodes) count += `  indexing ${Math.floor((f.indexed * 100) / f.nodes)}%`;
  $("picker-query").textContent = "> " + P.query + "█";
  $("picker-count").textContent = count;
  const rows = pickerRows(), items = f ? f.items : [];
  P.top = Math.min(Math.max(P.top, P.sel - rows + 1), P.sel);
  const shown = items.slice(P.top, P.top + rows);
  const lines = shown.map((it, i) => {
    const line = el("div", "item" + (P.top + i === P.sel ? " current" : ""));
    line.dataset.item = String(P.top + i);
    line.append(el("span", "kind", it.kind), el("span", "name", it.label), el("span", "where", it.where));
    return line;
  });
  while (lines.length < rows) lines.push(el("div", "item", " "));
  $("picker-list").replaceChildren(...lines);
}

$("picker").addEventListener("click", (e) => {
  if (!P) return;
  let done;
  const row = e.target.closest(".item");
  if (row && row.dataset.item !== undefined) {
    const p = P;
    P = null;
    done = jump(p, p.found.items[Number(row.dataset.item)]);
  } else if (e.target === $("picker")) {
    P = null;
  }
  render();
  if (done && done.then) done.then(render, (err) => { say(err.message, true); render(); });
});

$("picker").addEventListener("wheel", (e) => {
  e.preventDefault();
  if (!P || !P.found) return;
  P.sel = Math.max(Math.min(P.sel + Math.sign(e.deltaY), P.found.items.length - 1), 0);
  renderPicker();
}, { passive: false });
