// Package config loads sprout's settings from config.yaml.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"go.yaml.in/yaml/v3"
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

// Layout sizes the panes.
type Layout struct {
	// DetailWidth is the starting width of the right-hand detail pane in
	// columns; 0 sizes it from the terminal width. It can be changed while
	// browsing, by dragging the divider or with ctrl-w < and >.
	DetailWidth int `yaml:"detail_width"`
	// ShowDetail says whether the detail (info) pane is shown at start; i
	// shows and hides it while browsing.
	ShowDetail bool `yaml:"show_detail"`
}

// Config is the whole configuration file.
type Config struct {
	Theme  Theme  `yaml:"theme"`
	Layout Layout `yaml:"layout"`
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
	}, Layout: Layout{ShowDetail: true}}
}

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
	if cfg.Layout.DetailWidth < 0 {
		return Default(), fmt.Errorf("%s: layout.detail_width: %d is negative (0 sizes the pane automatically)", path, cfg.Layout.DetailWidth)
	}
	if err := cfg.Theme.validate(); err != nil {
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

func (t Theme) validate() error {
	for _, f := range []struct{ key, val string }{
		{"instance", t.Instance}, {"module", t.Module}, {"block", t.Block},
		{"param", t.Param}, {"selected_fg", t.SelectedFG}, {"selected_bg", t.SelectedBG},
		{"match", t.Match}, {"status_fg", t.StatusFG}, {"status_bg", t.StatusBG},
		{"border", t.Border}, {"guide", t.Guide}, {"label", t.Label},
		{"error", t.Error}, {"warning", t.Warning},
	} {
		if !ValidColour(f.val) {
			return fmt.Errorf("theme.%s: %q is not a colour (want #rrggbb, #rgb or 0-255)", f.key, f.val)
		}
	}
	return nil
}
