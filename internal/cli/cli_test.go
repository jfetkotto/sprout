package cli

import (
	"errors"
	"flag"
	"io"
	"slices"
	"testing"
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

func TestParseLibraries(t *testing.T) {
	s, err := Parse([]string{"-f", "a.f", "--filelist", "b.f", "-l", "tech.f", "--lib", "ana.f", "--lib-dir", "cells", "--lib-dir", "pads"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	d := s.Design
	if !slices.Equal(d.Filelists, []string{"a.f", "b.f"}) || !slices.Equal(d.Libs, []string{"tech.f", "ana.f"}) ||
		!slices.Equal(d.LibDirs, []string{"cells", "pads"}) {
		t.Errorf("design options = %+v", d)
	}
	// "-y" is file-list syntax; on the command line it is --lib-dir.
	if _, err := Parse([]string{"-f", "a.f", "-y", "cells"}, io.Discard); err == nil {
		t.Error("-y: want an unknown-flag error")
	}
}

func TestParseMaxSteps(t *testing.T) {
	s, err := Parse([]string{"-f", "a.f", "--max-steps", "50000000"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if s.Design.MaxSteps != 50000000 {
		t.Errorf("MaxSteps = %d", s.Design.MaxSteps)
	}
	if _, err := Parse([]string{"-f", "a.f", "--max-steps", "-1"}, io.Discard); err == nil {
		t.Error("a negative budget was accepted")
	}
}

func TestParseSingleUnit(t *testing.T) {
	for _, gui := range []bool{false, true} {
		s, err := parse("sprout", []string{"--mfcu", "a.sv"}, io.Discard, gui)
		if err != nil {
			t.Fatal(err)
		}
		if !s.Design.SingleUnit {
			t.Errorf("gui %v: SingleUnit is not set", gui)
		}
	}
}
