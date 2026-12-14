package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigDirPrecedence(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("KB_BENCH_ROOT", root)
	t.Setenv("KB_CONFIG_DIR", "")

	if got, want := ConfigDir(), filepath.Join(home, ".config", "kb"); got != want {
		t.Fatalf("without a bench directory: %s, want %s", got, want)
	}
	// .kb exists in every bench kb touched (lock, journal); only .kb/config counts.
	if err := os.MkdirAll(filepath.Join(root, ".kb"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := ConfigDir(); got != filepath.Join(home, ".config", "kb") {
		t.Fatalf(".kb alone must not move the configuration: %s", got)
	}
	if err := os.MkdirAll(BenchConfigDir(root), 0o700); err != nil {
		t.Fatal(err)
	}
	if got, want := ConfigDir(), filepath.Join(root, ".kb", "config"); got != want {
		t.Fatalf("with a bench directory: %s, want %s", got, want)
	}
	other := t.TempDir()
	t.Setenv("KB_CONFIG_DIR", other)
	if got := ConfigDir(); got != other {
		t.Fatalf("KB_CONFIG_DIR must win: %s", got)
	}
}
