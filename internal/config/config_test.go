package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func write(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMissingFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "none.yaml")
	cfg, err := Load(p, false)
	if err != nil || !reflect.DeepEqual(cfg, Default()) {
		t.Errorf("optional missing file: %+v, %v", cfg, err)
	}
	if _, err := Load(p, true); err == nil {
		t.Error("required missing file: want an error")
	}
}

func TestPartialOverride(t *testing.T) {
	cfg, err := Load(write(t, "theme:\n  match: \"#ff0000\"\n  guide: 240\n"), true)
	if err != nil {
		t.Fatal(err)
	}
	want := Default()
	want.Theme.Match, want.Theme.Guide = "#ff0000", "240"
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("got %+v, want %+v", cfg.Theme, want.Theme)
	}
}

func TestEmptyFile(t *testing.T) {
	cfg, err := Load(write(t, ""), true)
	if err != nil || !reflect.DeepEqual(cfg, Default()) {
		t.Errorf("empty file: %+v, %v", cfg, err)
	}
}

func TestBadColour(t *testing.T) {
	_, err := Load(write(t, "theme:\n  match: pinkish\n"), true)
	if err == nil || !strings.Contains(err.Error(), "theme.match") {
		t.Errorf("err = %v, want one naming theme.match", err)
	}
}

func TestUnknownKey(t *testing.T) {
	_, err := Load(write(t, "theme:\n  instnace: \"#fff\"\n"), true)
	if err == nil || !strings.Contains(err.Error(), "instnace") {
		t.Errorf("err = %v, want one naming the misspelt key", err)
	}
}

func TestValidColour(t *testing.T) {
	for s, want := range map[string]bool{
		"#abc": true, "#A0B1C2": true, "0": true, "255": true,
		"256": false, "#abcd": false, "red": false, "": false, "-1": false,
	} {
		if got := ValidColour(s); got != want {
			t.Errorf("ValidColour(%q) = %v", s, got)
		}
	}
}

func TestDefaultPath(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	if p, _ := DefaultPath(); p != "/xdg/sprout/config.yaml" {
		t.Errorf("with XDG_CONFIG_HOME: %s", p)
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "/home/u")
	if p, _ := DefaultPath(); p != "/home/u/.config/sprout/config.yaml" {
		t.Errorf("without XDG_CONFIG_HOME: %s", p)
	}
}

func TestShowInfo(t *testing.T) {
	if !Default().Layout.ShowInfo {
		t.Error("the info pane should show by default")
	}
	cfg, err := Load(write(t, "layout:\n  info_width: 30\n"), true)
	if err != nil || !cfg.Layout.ShowInfo {
		t.Errorf("show_info left out: %+v, %v", cfg.Layout, err)
	}
	cfg, err = Load(write(t, "layout:\n  show_info: false\n"), true)
	if err != nil || cfg.Layout.ShowInfo {
		t.Errorf("show_info: false: %+v, %v", cfg.Layout, err)
	}
}

func TestDefaultFile(t *testing.T) {
	path := write(t, string(DefaultFile))
	cfg, err := Load(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg, Default()) {
		t.Errorf("default.yaml differs from Default:\n%+v\n%+v", cfg, Default())
	}
	// Every setting is spelt out, so the file shows what can be set.
	var want, got map[string]any
	out, err := yaml.Marshal(Default())
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(out, &want); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(DefaultFile, &got); err != nil {
		t.Fatal(err)
	}
	var check func(prefix string, want, got map[string]any)
	check = func(prefix string, want, got map[string]any) {
		for k, v := range want {
			g, ok := got[k]
			if !ok {
				t.Errorf("default.yaml lacks %s%s", prefix, k)
				continue
			}
			if sub, ok := v.(map[string]any); ok {
				gsub, _ := g.(map[string]any)
				check(prefix+k+".", sub, gsub)
			}
		}
	}
	check("", want, got)
	if !strings.Contains(string(DefaultFile), "whimsical_loading: false") {
		t.Error("default.yaml should turn whimsical_loading off")
	}
}

func TestSceneColours(t *testing.T) {
	cfg, err := Load(write(t, "loading:\n  colours:\n    sky_bird: \"#000\"\n"), true)
	if err != nil || cfg.Loading.Colours.SkyBird != "#000" || cfg.Loading.Colours.SkySun != Default().Loading.Colours.SkySun {
		t.Errorf("loading.colours.sky_bird: %+v, %v", cfg.Loading.Colours, err)
	}
	if cfg.Theme != Default().Theme {
		t.Error("a scene colour changed the theme")
	}
	_, err = Load(write(t, "loading:\n  colours:\n    tree_leaf: green\n"), true)
	if err == nil || !strings.Contains(err.Error(), "loading.colours.tree_leaf") {
		t.Errorf("bad scene colour: %v", err)
	}
	// They are no longer theme keys.
	if _, err := Load(write(t, "theme:\n  tree_leaf: \"#000\"\n"), true); err == nil {
		t.Error("theme.tree_leaf should be an unknown key")
	}
}

func TestLoading(t *testing.T) {
	if Default().Loading.WhimsicalLoading {
		t.Error("whimsical_loading should be off by default")
	}
	cfg, err := Load(write(t, "loading:\n  whimsical_loading: true\n"), true)
	if err != nil || !cfg.Loading.WhimsicalLoading {
		t.Errorf("loading.whimsical_loading: true: %+v, %v", cfg.Loading, err)
	}
	for _, removed := range []string{"full_grow", "wait_for_key"} {
		if _, err := Load(write(t, "loading:\n  "+removed+": true\n"), true); err == nil {
			t.Errorf("the removed %s should be an unknown key", removed)
		}
	}
}

func TestLayout(t *testing.T) {
	cfg, err := Load(write(t, "layout:\n  info_width: 48\n"), true)
	if err != nil || cfg.Layout.InfoWidth != 48 || cfg.Theme != Default().Theme {
		t.Errorf("layout: %+v, %v", cfg, err)
	}
	_, err = Load(write(t, "layout:\n  info_width: -3\n"), true)
	if err == nil || !strings.Contains(err.Error(), "layout.info_width") {
		t.Errorf("negative width: err = %v", err)
	}
}

func TestHexColour(t *testing.T) {
	for s, want := range map[string]string{
		"#abc": "#abc", "#A0B1C2": "#A0B1C2", "0": "#000000", "9": "#ff0000",
		"16": "#000000", "21": "#0000ff", "212": "#ff87d7", "231": "#ffffff",
		"232": "#080808", "255": "#eeeeee", "256": "", "red": "",
	} {
		if got := HexColour(s); got != want {
			t.Errorf("HexColour(%q) = %q, want %q", s, got, want)
		}
	}
}

func TestSearchExclude(t *testing.T) {
	if got := Default().Search.Excluded(); got != 0 {
		t.Errorf("the defaults exclude %v", got)
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	write := func(s string) {
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("search:\n  exclude: [pin, net]\n")
	cfg, err := Load(path, true)
	if err != nil || cfg.Search.Excluded() == 0 {
		t.Errorf("exclude: %v, %v", cfg.Search, err)
	}
	write("search:\n  exclude: [pins]\n")
	if _, err := Load(path, true); err == nil || !strings.Contains(err.Error(), "search.exclude") {
		t.Errorf("unknown kind: %v", err)
	}
}
