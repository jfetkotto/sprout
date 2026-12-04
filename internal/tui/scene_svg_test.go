package tui

import (
	"flag"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jfetkotto/sprout/internal/config"
	"github.com/jfetkotto/sprout/internal/design"
)

var update = flag.Bool("update", false, "rewrite docs/scene.svg from the loading screen's scene")

// sceneSVG is the README's picture of the loading screen: the scene, fully
// grown, in the default colours, on a dark background like a terminal's.
// It is drawn from the same code as the screen, a square for each pixel.
func sceneSVG() string {
	m := New(design.Options{}, config.Default())
	colours := map[pixel]color.Color{
		pxTrunk: m.st.treeTrunk, pxLeaf: m.st.treeLeaf, pxShade: m.st.treeShade,
		pxGround: m.st.treeGround, pxSun: m.st.skySun, pxRay: m.st.skyRays,
		pxBird: m.st.skyBird, pxCloud: m.st.skyCloud,
	}
	const px, pad = 8, 2                              // pixel size and padding, in SVG units and pixels
	w, h, t := sceneMaxW, 2*treeRows, growFrames()+20 // birds and clouds in view
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" shape-rendering="crispEdges">`+"\n",
		(w+2*pad)*px, (h+2*pad)*px, (w+2*pad)*px, (h+2*pad)*px)
	fmt.Fprintf(&b, `<rect width="100%%" height="100%%" rx="%d" fill="#1e1e2e"/>`+"\n", 2*px)
	for y := range h {
		// One rectangle for each run of a colour along a row.
		for x := 0; x < w; {
			p := sceneAt(x, y, t, w)
			end := x + 1
			for end < w && sceneAt(end, y, t, w) == p {
				end++
			}
			if c, ok := colours[p]; ok {
				r, g, bl, _ := c.RGBA()
				fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" fill="#%02x%02x%02x"/>`+"\n",
					(x+pad)*px, (y+pad)*px, (end-x)*px, px, r>>8, g>>8, bl>>8)
			}
			x = end
		}
	}
	b.WriteString("</svg>\n")
	return b.String()
}

// TestSceneSVG keeps the README's picture in step with the scene: run it
// with -update after changing the scene or its default colours.
func TestSceneSVG(t *testing.T) {
	path := filepath.Join("..", "..", "docs", "scene.svg")
	want := sceneSVG()
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Errorf("%s is out of date; run go test ./internal/tui -run TestSceneSVG -update", path)
	}
}
