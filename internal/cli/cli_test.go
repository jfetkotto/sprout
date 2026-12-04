package cli

import (
	"errors"
	"flag"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/sprout/internal/config"
	"github.com/jfetkotto/sprout/internal/tui"
)

func TestParse(t *testing.T) {
	s, err := Parse([]string{"-f", "a.f", "--top", "soc_top", "-Iinc", "-DX=1", "-f", "b.f", "extra.sv"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	d := s.Design
	if !slices.Equal(d.Filelists, []string{"a.f", "b.f"}) || !slices.Equal(d.Tops, []string{"soc_top"}) ||
		!slices.Equal(d.IncludeDirs, []string{"inc"}) || !slices.Equal(d.Defines, []string{"X=1"}) ||
		!slices.Equal(d.Files, []string{"extra.sv"}) {
		t.Errorf("design options = %+v", d)
	}
}

func TestParseGrow(t *testing.T) {
	s, err := Parse([]string{"-f", "a.f", "--grow"}, io.Discard)
	if err != nil || !s.UI.FullGrow {
		t.Errorf("--grow: %+v, %v", s, err)
	}
	if s, _ := Parse([]string{"-f", "a.f"}, io.Discard); s.UI.FullGrow {
		t.Error("FullGrow set without --grow")
	}
	if strings.Contains(usage, "grow") {
		t.Error("--grow is hidden, but the usage mentions it")
	}
}

func TestUIOptions(t *testing.T) {
	cfg := config.Default()
	for _, c := range []struct {
		flag, setting, want bool
	}{
		{false, false, false}, {true, false, true}, {false, true, true}, {true, true, true},
	} {
		cfg.Loading.FullGrow = c.setting
		s := &Settings{UI: tui.UI{FullGrow: c.flag}}
		if got := uiOptions(s, cfg).FullGrow; got != c.want {
			t.Errorf("--grow %v, full_grow %v: FullGrow %v", c.flag, c.setting, got)
		}
	}
}

func TestParseNeedsDesign(t *testing.T) {
	if _, err := Parse([]string{"--top", "x"}, io.Discard); err == nil {
		t.Error("want an error with no -f and no files")
	}
}

func TestParseHelp(t *testing.T) {
	if _, err := Parse([]string{"-h"}, io.Discard); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("err = %v, want flag.ErrHelp", err)
	}
	if code := Run([]string{"-h"}, io.Discard, io.Discard); code != 0 {
		t.Errorf("-h exit = %d", code)
	}
	if code := Run([]string{"--bogus"}, io.Discard, io.Discard); code != 2 {
		t.Errorf("bad flag exit = %d", code)
	}
}
