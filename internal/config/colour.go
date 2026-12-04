package config

import (
	"fmt"
	"strconv"
)

// ansi16 are xterm's colours for the first 16 ANSI numbers.
var ansi16 = [16]string{
	"#000000", "#800000", "#008000", "#808000", "#000080", "#800080", "#008080", "#c0c0c0",
	"#808080", "#ff0000", "#00ff00", "#ffff00", "#0000ff", "#ff00ff", "#00ffff", "#ffffff",
}

// HexColour returns a colour from the settings as CSS can use it: #rgb and
// #rrggbb as they are, and an ANSI number as the hex colour xterm shows for
// it. It returns "" for something that is not a colour.
func HexColour(s string) string {
	if hexColour.MatchString(s) {
		return s
	}
	n, err := strconv.Atoi(s)
	switch {
	case err != nil || n < 0 || n > 255:
		return ""
	case n < 16:
		return ansi16[n]
	case n < 232:
		// The 6x6x6 cube: each step is 0, then 95 to 255 in 40s.
		level := func(i int) int {
			if i == 0 {
				return 0
			}
			return 55 + 40*i
		}
		n -= 16
		return fmt.Sprintf("#%02x%02x%02x", level(n/36), level(n/6%6), level(n%6))
	default:
		g := 8 + 10*(n-232)
		return fmt.Sprintf("#%02x%02x%02x", g, g, g)
	}
}
