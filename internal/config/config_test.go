package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	if err != nil || cfg != Default() {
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
	if cfg != want {
		t.Errorf("got %+v, want %+v", cfg.Theme, want.Theme)
	}
}

func TestEmptyFile(t *testing.T) {
	cfg, err := Load(write(t, ""), true)
	if err != nil || cfg != Default() {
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

func TestShowDetail(t *testing.T) {
	if !Default().Layout.ShowDetail {
		t.Error("the detail pane should show by default")
	}
	cfg, err := Load(write(t, "layout:\n  detail_width: 30\n"), true)
	if err != nil || !cfg.Layout.ShowDetail {
		t.Errorf("show_detail left out: %+v, %v", cfg.Layout, err)
	}
	cfg, err = Load(write(t, "layout:\n  show_detail: false\n"), true)
	if err != nil || cfg.Layout.ShowDetail {
		t.Errorf("show_detail: false: %+v, %v", cfg.Layout, err)
	}
}

func TestLayout(t *testing.T) {
	cfg, err := Load(write(t, "layout:\n  detail_width: 48\n"), true)
	if err != nil || cfg.Layout.DetailWidth != 48 || cfg.Theme != Default().Theme {
		t.Errorf("layout: %+v, %v", cfg, err)
	}
	_, err = Load(write(t, "layout:\n  detail_width: -3\n"), true)
	if err == nil || !strings.Contains(err.Error(), "layout.detail_width") {
		t.Errorf("negative width: err = %v", err)
	}
}
