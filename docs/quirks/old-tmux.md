# The screen is jumbled inside older tmux

## Symptom

Scrolling or panning leaves fragments of rows in the wrong places, and each
move adds more. Resizing the pane clears it until the next move. Seen with
tmux 2.7, the version on RHEL 8.

## Cause

bubbletea draws through ultraviolet, which chooses control sequences from the
name in `TERM` alone. For `tmux*` and `screen*` it uses two that older tmux
silently ignores:

| Sequence | Does | In tmux |
|---|---|---|
| HPA, ``CSI n ` `` | move to column n | from 2.9 |
| SD, `CSI n T` | scroll down n lines | not in 2.7 to 3.0; in 3.4 |

The renderer only redraws what it believes has changed, so a lost sequence is
never put right.

`TERM=xterm-256color` is not a full workaround: it stops HPA but not SD.

## What sprout does

`internal/tui/termcompat.go` rewrites what the renderer sends, for every
terminal:

- HPA becomes CHA, `CSI n G`, which does the same.
- SD becomes n of RI, `ESC M`, as the renderer itself sends to a terminal it
  believes lacks SD. This relies on the cursor being on the top line of the
  scroll region, where the renderer puts it.

There is no detection or setting: `TERM` does not give a version, and over
`ssh` it is all there is to go on.

## Checking

`TestRendererOutputIsCompatible` runs the real renderer and fails if either
sequence gets through. After updating bubbletea or ultraviolet, also compare
`tmux capture-pane -p` between tmux 2.7 (it builds from its release tarball)
and a new tmux, after scrolling with the info pane both shown and hidden, and
panning a large schematic.

## When it can go

When ultraviolet stops sending both to `tmux*` and `screen*`. It still sends
them in `v0.0.0-20261204153200-39a299002c94`.
