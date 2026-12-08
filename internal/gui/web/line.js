// The text of a prompt, / ? or a picker's, with a cursor in it, and the
// history of searches, as internal/tui/prompt.go has them.
"use strict";

// newLine is a prompt's text as characters, and the one the cursor is on.
const newLine = (s = "") => ({ text: [...s], at: [...s].length });
const lineText = (l) => l.text.join("");

function setLine(l, s) {
  l.text = [...s];
  l.at = l.text.length;
}

function insertLine(l, s) {
  const chars = [...s];
  l.text.splice(l.at, 0, ...chars);
  l.at += chars.length;
}

// cutLine removes from i up to j and leaves the cursor at i.
function cutLine(l, i, j) {
  l.text.splice(i, j - i);
  l.at = i;
}

// Words end at spaces and at the dots of a path.
const wordGap = (c) => c === " " || c === ".";

function wordLeft(l) {
  let i = l.at;
  while (i > 0 && wordGap(l.text[i - 1])) i--;
  while (i > 0 && !wordGap(l.text[i - 1])) i--;
  return i;
}

function wordRight(l) {
  let i = l.at;
  while (i < l.text.length && wordGap(l.text[i])) i++;
  while (i < l.text.length && !wordGap(l.text[i])) i++;
  return i;
}

// editLine applies an editing key, or inserts what the key typed.
function editLine(l, e, k) {
  const end = l.text.length;
  switch (k) {
    case "left": case "ctrl+b": l.at = Math.max(l.at - 1, 0); return;
    case "right": case "ctrl+f": l.at = Math.min(l.at + 1, end); return;
    case "home": case "ctrl+a": l.at = 0; return;
    case "end": case "ctrl+e": l.at = end; return;
    case "alt+left": case "ctrl+left": case "alt+b": l.at = wordLeft(l); return;
    case "alt+right": case "ctrl+right": case "alt+f": l.at = wordRight(l); return;
    case "backspace": case "ctrl+h": if (l.at > 0) cutLine(l, l.at - 1, l.at); return;
    case "delete": case "ctrl+d": if (l.at < end) cutLine(l, l.at, l.at + 1); return;
    case "ctrl+w": case "alt+backspace": {
      // Back over the spaces and then the word, but not the dot before it.
      let i = l.at;
      while (i > 0 && l.text[i - 1] === " ") i--;
      while (i > 0 && !wordGap(l.text[i - 1])) i--;
      if (i === l.at && i > 0) i--; // the cursor is just after a dot
      cutLine(l, i, l.at);
      return;
    }
    case "alt+d": cutLine(l, l.at, wordRight(l)); return;
    case "ctrl+u": cutLine(l, 0, l.at); return;
    case "ctrl+k": cutLine(l, l.at, end); return;
  }
  if (e.key.length === 1 && !e.ctrlKey && !e.altKey) insertLine(l, e.key);
}

// drawLine puts the line in box after prefix, with the cursor shown, and
// scrolls a long one so that the cursor is in sight.
function drawLine(box, prefix, l) {
  const under = l.at < l.text.length;
  const cursor = el("span", under ? "cursor" : "", under ? l.text[l.at] : "█");
  box.replaceChildren(prefix + l.text.slice(0, l.at).join(""), cursor,
    l.text.slice(l.at + 1).join(""));
  const past = cursor.getBoundingClientRect().right - box.getBoundingClientRect().right;
  box.scrollLeft = past > 0 ? box.scrollLeft + past : 0;
}

// The searches typed at / and ?, oldest first, recalled with the arrows as
// vim does. at is the entry recalled, and entries.length when none is.
const searches = { entries: [], at: 0, typed: "" };
const historyMax = 100;

const restHistory = () => { searches.at = searches.entries.length; };

function addHistory(s) {
  searches.entries = searches.entries.filter((e) => e !== s);
  searches.entries.push(s);
  searches.entries.splice(0, searches.entries.length - historyMax);
  restHistory();
}

// recallHistory puts the next older (by -1) or newer (by 1) entry in l. With
// match, only entries starting with what was typed are recalled.
function recallHistory(l, by, match) {
  const h = searches;
  if (h.at === h.entries.length) h.typed = lineText(l);
  for (let i = h.at + by; i >= 0 && i < h.entries.length; i += by) {
    if (!match || h.entries[i].startsWith(h.typed)) {
      h.at = i;
      setLine(l, h.entries[i]);
      return;
    }
  }
  if (by > 0 && h.at < h.entries.length) {
    restHistory();
    setLine(l, h.typed);
  }
}
