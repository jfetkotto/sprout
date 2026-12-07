package hier

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The words both browsers use to describe a node, so they say the same.

// RelPath shows a path relative to the working directory when it is under
// it, which is shorter and is what a user would type.
func RelPath(p string) string {
	wd, err := os.Getwd()
	if err != nil {
		return p
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	if r, err := filepath.Rel(wd, abs); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	return p
}

// Plural is "1 register" or "3 registers".
func Plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// RegisterHeading sums up a node's registers in words, such as
// "3 registers, 24 flip-flops, all clocked by ↑clk". A clock and its edge
// count as one clocking, so registers on both edges of clk are "multi
// clock", and each row then gives its own.
func RegisterHeading(regs []Register, flops int) string {
	head := Plural(len(regs), "register") + ", " + Plural(flops, "flip-flop")
	var clocks []string
	named := true
	for _, r := range regs {
		if ck := r.ClockLabel(); ck == "" {
			named = false
		} else if !slices.Contains(clocks, ck) {
			clocks = append(clocks, ck)
		}
	}
	switch {
	case len(clocks) == 1 && named && len(regs) == 1:
		head += ", clocked by " + clocks[0]
	case len(clocks) == 1 && named:
		head += ", all clocked by " + clocks[0]
	case len(clocks) > 1:
		head += ", multi clock"
	}
	return head
}

// edgeArrows show which edge of its clock a register is clocked on.
var edgeArrows = map[string]string{"posedge": "↑", "negedge": "↓", "edge": "↕"}

// ClockLabel is the register's clock with an arrow for its edge, such as
// "↑clk" or "↑ck[1]"; empty when the clock is not a signal.
func (r Register) ClockLabel() string {
	switch {
	case r.ClockText != "":
		return edgeArrows[r.Edge] + r.ClockText
	case r.Clock != "":
		return edgeArrows[r.Edge] + r.Clock
	}
	return ""
}
