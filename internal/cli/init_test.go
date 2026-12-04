package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jfetkotto/sprout/internal/config"
)

func TestInit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "sprout", "config.yaml")

	var out, errOut bytes.Buffer
	if code := Init(nil, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), path) {
		t.Errorf("output does not name %s: %q", path, out.String())
	}
	cfg, err := config.Load(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg, config.Default()) || cfg.Loading.WhimsicalLoading {
		t.Errorf("written settings are not the defaults: %+v", cfg)
	}

	// A second run leaves the (edited) file alone.
	if err := os.WriteFile(path, []byte("layout:\n  show_info: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	errOut.Reset()
	if code := Init(nil, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "--force") {
		t.Errorf("existing file: exit %d, %q", code, errOut.String())
	}
	if b, _ := os.ReadFile(path); string(b) != "layout:\n  show_info: false\n" {
		t.Error("init overwrote an existing file without --force")
	}
	if code := Init([]string{"--force"}, &out, &errOut); code != 0 {
		t.Fatalf("--force: exit %d", code)
	}
	if b, _ := os.ReadFile(path); !bytes.Equal(b, config.DefaultFile) {
		t.Error("--force did not overwrite the file")
	}

	// --config writes elsewhere, making the directories.
	other := filepath.Join(dir, "a", "b", "s.yaml")
	if code := Init([]string{"--config", other}, &out, &errOut); code != 0 {
		t.Fatalf("--config: exit %d", code)
	}
	if _, err := os.Stat(other); err != nil {
		t.Error(err)
	}

	if code := Init([]string{"extra"}, &out, &errOut); code != 2 {
		t.Errorf("stray argument: exit %d, want 2", code)
	}
}
