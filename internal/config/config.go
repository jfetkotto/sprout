// Package config loads sprout's settings from config.yaml.
package config

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"go.yaml.in/yaml/v3"

	"github.com/jfetkotto/sprout/internal/hier"
)

// Theme holds the colours of the browser. Each is "#rrggbb", "#rgb" or an
// ANSI colour number from 0 to 255.
type Theme struct {
	Instance   string `yaml:"instance"`
	Module     string `yaml:"module"`
	Block      string `yaml:"block"`
	Param      string `yaml:"param"`
	SelectedFG string `yaml:"selected_fg"`
	SelectedBG string `yaml:"selected_bg"`
	Match      string `yaml:"match"`
	StatusFG   string `yaml:"status_fg"`
	StatusBG   string `yaml:"status_bg"`
	Border     string `yaml:"border"`
	Guide      string `yaml:"guide"`
	Label      string `yaml:"label"`
	Error      string `yaml:"error"`
	Warning    string `yaml:"warning"`
}

// SceneColours holds the colours of the whimsical loading screen's scene.
// They are kept apart from the Theme, which colours the browser itself, so
// a theme can be changed without repainting the scene and the other way
// round.
type SceneColours struct {
	// The tree that grows on the loading screen.
	TreeTrunk  string `yaml:"tree_trunk"`
	TreeLeaf   string `yaml:"tree_leaf"`
	TreeShade  string `yaml:"tree_shade"`
	TreeGround string `yaml:"tree_ground"`
	// The sky around it.
	SkySun   string `yaml:"sky_sun"`
	SkyRays  string `yaml:"sky_rays"`
	SkyBird  string `yaml:"sky_bird"`
	SkyCloud string `yaml:"sky_cloud"`
}

// Layout sizes the panes.
type Layout struct {
	// InfoWidth is the starting width of the right-hand info pane in
	// columns; 0 sizes it from the terminal width. It can be changed while
	// browsing, by dragging the divider or with ctrl-w < and >.
	InfoWidth int `yaml:"info_width"`
	// ShowInfo says whether the info pane is shown at start; i
	// shows and hides it while browsing.
	ShowInfo bool `yaml:"show_info"`
}

// Loading sets up the loading screen.
type Loading struct {
	// WhimsicalLoading shows a scene while the design loads, a tree growing
	// with the sun, birds and clouds behind it, and keeps it up once the
	// design has loaded until a key is pressed (q and esc quit instead).
	// Off, the default, the loading screen is the progress text alone and
	// the browser opens as soon as the design is ready.
	WhimsicalLoading bool `yaml:"whimsical_loading"`
	// Colours paints the scene.
	Colours SceneColours `yaml:"colours"`
}

// Search sets up the searches: / and ?, space s and space S.
type Search struct {
	// Exclude lists kinds of thing searches leave out: instance, interface,
	// block, port, net, register or pin. A + filter in a query overrides it.
	Exclude []string `yaml:"exclude"`
}

// Excluded is the kinds Exclude names; Load has checked them.
func (s Search) Excluded() hier.Kinds {
	k, _ := hier.KindsNamed(s.Exclude)
	return k
}

// Config is the whole configuration file.
type Config struct {
	Theme   Theme   `yaml:"theme"`
	Layout  Layout  `yaml:"layout"`
	Loading Loading `yaml:"loading"`
	Search  Search  `yaml:"search"`
}

// Default returns the built-in settings, used for anything the file leaves
// out.
func Default() Config {
	return Config{Theme: Theme{
		Instance:   "#89b4fa",
		Module:     "#a6adc8",
		Block:      "#f9e2af",
		Param:      "#94e2d5",
		SelectedFG: "#1e1e2e",
		SelectedBG: "#89b4fa",
		Match:      "#f38ba8",
		StatusFG:   "#cdd6f4",
		StatusBG:   "#313244",
		Border:     "#45475a",
		Guide:      "#585b70",
		Label:      "#7f849c",
		Error:      "#f38ba8",
		Warning:    "#fab387",
	}, Search: Search{Exclude: []string{}}, Layout: Layout{ShowInfo: true}, Loading: Loading{Colours: SceneColours{
		TreeTrunk:  "#a87f5f",
		TreeLeaf:   "#a6e3a1",
		TreeShade:  "#5e9e63",
		TreeGround: "#6c5b4b",
		SkySun:     "#f9e2af",
		SkyRays:    "#fab387",
		SkyBird:    "#9399b2",
		SkyCloud:   "#cdd6f4",
	}}}
}

// DefaultFile is a settings file holding every default, with comments, as
// sprout init writes it. A test keeps it in step with Default.
//
//go:embed default.yaml
var DefaultFile []byte

// DefaultPath is $XDG_CONFIG_HOME/sprout/config.yaml, or
// ~/.config/sprout/config.yaml when XDG_CONFIG_HOME is not set. The XDG
// fallback is used on macOS too, rather than ~/Library/Application Support,
// because that is where terminal tools keep their settings.
func DefaultPath() (string, error) {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "sprout", "config.yaml"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "sprout", "config.yaml"), nil
}

// Load reads the configuration at path over the defaults. A missing file
// gives the defaults, unless required is set (the path was asked for by
// name). Unknown keys and colours that do not parse are errors, so a typo
// does not silently leave the default in place.
func Load(path string, required bool) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && !required {
			return cfg, nil
		}
		return cfg, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return Default(), fmt.Errorf("%s: %w", path, err)
	}
	if cfg.Layout.InfoWidth < 0 {
		return Default(), fmt.Errorf("%s: layout.info_width: %d is negative (0 sizes the pane automatically)", path, cfg.Layout.InfoWidth)
	}
	if _, err := hier.KindsNamed(cfg.Search.Exclude); err != nil {
		return Default(), fmt.Errorf("%s: search.exclude: %w", path, err)
	}
	if err := cfg.Theme.validate(); err != nil {
		return Default(), fmt.Errorf("%s: %w", path, err)
	}
	if err := cfg.Loading.Colours.validate(); err != nil {
		return Default(), fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

var hexColour = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// ValidColour reports whether s is a colour sprout understands.
func ValidColour(s string) bool {
	if hexColour.MatchString(s) {
		return true
	}
	n, err := strconv.Atoi(s)
	return err == nil && n >= 0 && n <= 255
}

type colourField struct{ key, val string }

// checkColours returns an error naming the first field, under section, that
// is not a colour.
func checkColours(section string, fields []colourField) error {
	for _, f := range fields {
		if !ValidColour(f.val) {
			return fmt.Errorf("%s.%s: %q is not a colour (want #rrggbb, #rgb or 0-255)", section, f.key, f.val)
		}
	}
	return nil
}

func (c SceneColours) validate() error {
	return checkColours("loading.colours", []colourField{
		{"tree_trunk", c.TreeTrunk}, {"tree_leaf", c.TreeLeaf},
		{"tree_shade", c.TreeShade}, {"tree_ground", c.TreeGround},
		{"sky_sun", c.SkySun}, {"sky_rays", c.SkyRays}, {"sky_bird", c.SkyBird},
		{"sky_cloud", c.SkyCloud},
	})
}

func (t Theme) validate() error {
	return checkColours("theme", []colourField{
		{"instance", t.Instance}, {"module", t.Module}, {"block", t.Block},
		{"param", t.Param}, {"selected_fg", t.SelectedFG}, {"selected_bg", t.SelectedBG},
		{"match", t.Match}, {"status_fg", t.StatusFG}, {"status_bg", t.StatusBG},
		{"border", t.Border}, {"guide", t.Guide}, {"label", t.Label},
		{"error", t.Error}, {"warning", t.Warning},
	})
}
