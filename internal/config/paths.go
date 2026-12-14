package config

import (
	"os"
	"path/filepath"
	"strings"
)

// benchConfigDir is the bench-local configuration directory, relative to the
// bench root.
const benchConfigDir = ".kb/config"

// defaultBenchRoot is the bench root inside the standard ffm container.
const defaultBenchRoot = "/workspace/frappe-bench"

// ConfigDir returns the directory that holds kb's settings, the machine id
// and the license files.
//
// Precedence:
//  1. KB_CONFIG_DIR, when set;
//  2. <bench root>/.kb/config, when that directory exists (bench root:
//     KB_BENCH_ROOT or /workspace/frappe-bench);
//  3. ~/.config/kb.
//
// The second form exists for container benches: the home directory there is
// part of the container, so it is lost when the container is recreated and it
// is not shared with the worker and scheduler containers, while the bench
// directory is a mount all of them see. `kb license relocate` creates the
// directory and moves the files; the KB Frappe fork looks in the same place.
func ConfigDir() string {
	if v := strings.TrimSpace(os.Getenv("KB_CONFIG_DIR")); v != "" {
		return v
	}
	root := strings.TrimSpace(os.Getenv("KB_BENCH_ROOT"))
	if root == "" {
		root = defaultBenchRoot
	}
	if dir := filepath.Join(root, benchConfigDir); isDir(dir) {
		return dir
	}
	return HomeConfigDir()
}

// HomeConfigDir is ~/.config/kb, the location used when nothing else applies.
func HomeConfigDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "kb")
}

// BenchConfigDir is <root>/.kb/config for a bench root.
func BenchConfigDir(root string) string { return filepath.Join(root, benchConfigDir) }

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
