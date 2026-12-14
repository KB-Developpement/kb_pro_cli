package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/KB-Developpement/kb_pro_cli/internal/apps"
	"github.com/KB-Developpement/kb_pro_cli/internal/config"
	"github.com/KB-Developpement/kb_pro_cli/internal/license"
)

func catEntry(id string) apps.CatalogEntry {
	return apps.CatalogEntry{App: id, Title: id, Tier: "full", Repository: id, Package: id, Directory: id, Aliases: []string{}}
}

// withCatalog turns the automatic refresh on for one test and makes the
// license server answer GET /apps with entries. It returns the call counter.
func withCatalog(t *testing.T, entries []apps.CatalogEntry) *int {
	t.Helper()
	calls := 0
	savedAll, savedFetch := apps.All, fetchAppsFn
	catalogAutoRefresh = true
	fetchAppsFn = func(context.Context, string, string) (*license.AppsResponse, error) {
		calls++
		return &license.AppsResponse{Catalog: entries}, nil
	}
	t.Cleanup(func() {
		apps.All, fetchAppsFn, catalogAutoRefresh = savedAll, savedFetch, false
	})
	return &calls
}

// An app this build has never heard of is installed once the server lists it,
// from the repository the server names.
func TestAddInstallsAnAppKnownOnlyToTheServer(t *testing.T) {
	h := newBenchH(t)
	fresh := catEntry("kb_new")
	fresh.Repository, fresh.Aliases = "kb_new_repo", []string{"OldNew"}
	calls := withCatalog(t, []apps.CatalogEntry{catEntry("kb_pro"), fresh})

	if out, err := h.exec("add", "--apps", "kb_new"); err != nil {
		t.Fatalf("kb add kb_new: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(h.appDir("kb_new"), "kb_new", "hooks.py")); err != nil {
		t.Fatalf("apps/kb_new was not installed: %v", err)
	}
	rs := h.receipt("kb_new")
	if rs.Receipt == nil || rs.Receipt.Repository != "KB-Developpement/kb_new_repo" || rs.Receipt.App != "kb_new" {
		t.Fatalf("receipt = %+v", rs.Receipt)
	}
	if *calls != 1 {
		t.Errorf("catalogue requests = %d, want 1", *calls)
	}

	// The catalogue is kept: the next run starts with it and asks nothing.
	if _, _, ok := apps.LoadCatalog(config.ConfigDir(), config.ResolveLicenseServerURL()); !ok {
		t.Fatal("the catalogue was not cached")
	}
	apps.All = apps.Builtin()
	if out, err := h.exec("status"); err != nil {
		t.Fatalf("kb status: %v\n%s", err, out)
	}
	if _, ok := apps.ByName("OldNew"); !ok {
		t.Error("the cached catalogue was not loaded at start (older name unknown)")
	}
	if *calls != 1 {
		t.Errorf("a fresh cache must not be fetched again: %d requests", *calls)
	}
}

// A server that predates the catalogue changes nothing.
func TestOlderServerKeepsBuiltinList(t *testing.T) {
	h := newBenchH(t)
	calls := withCatalog(t, nil)
	fetchAppsFn = func(context.Context, string, string) (*license.AppsResponse, error) {
		*calls++
		return nil, license.ErrAppsUnsupported
	}
	if out, err := h.exec("add", "--apps", "kb_pro"); err != nil {
		t.Fatalf("kb add kb_pro: %v\n%s", err, out)
	}
	if len(apps.All) != len(apps.Builtin()) {
		t.Errorf("app list changed: %d rows", len(apps.All))
	}
	if _, _, ok := apps.LoadCatalog(config.ConfigDir(), config.ResolveLicenseServerURL()); ok {
		t.Error("nothing should be cached")
	}
}

func TestRelocateConfigMovesTheActivation(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("KB_BENCH_ROOT", root)
	t.Setenv("KB_CONFIG_DIR", "")
	src := filepath.Join(home, ".config", "kb")
	must(t, os.MkdirAll(src, 0o700))
	must(t, os.MkdirAll(filepath.Join(root, "apps"), 0o755))
	for name, body := range map[string]string{"machine-id": "id-1\n", "license.jwt": "a.b.c\n", "license_key": "k\n", "config.json": "{}\n"} {
		write(t, filepath.Join(src, name), body)
	}

	moved, dir, err := relocateConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(moved) != 4 || dir != filepath.Join(root, ".kb", "config") {
		t.Fatalf("moved %v to %s", moved, dir)
	}
	if got := config.ConfigDir(); got != dir {
		t.Fatalf("ConfigDir = %s, want the bench directory", got)
	}
	data, err := os.ReadFile(filepath.Join(dir, "machine-id"))
	if err != nil || string(data) != "id-1\n" {
		t.Fatalf("machine-id = %q, %v (the activation must stay the same)", data, err)
	}
	if fi, _ := os.Stat(filepath.Join(dir, "license_key")); fi.Mode().Perm() != 0o600 {
		t.Errorf("license_key mode %v", fi.Mode().Perm())
	}
	if fi, _ := os.Stat(dir); fi.Mode().Perm() != 0o700 {
		t.Errorf("directory mode %v", fi.Mode().Perm())
	}
	if _, err := os.Stat(filepath.Join(src, "machine-id")); !os.IsNotExist(err) {
		t.Error("the home copy should be gone")
	}
	// Again: nothing left to move, nothing overwritten.
	write(t, filepath.Join(src, "machine-id"), "id-2\n")
	moved, _, err = relocateConfig(root)
	if err != nil || len(moved) != 0 {
		t.Fatalf("second run moved %v, %v", moved, err)
	}
	data, _ = os.ReadFile(filepath.Join(dir, "machine-id"))
	if string(data) != "id-1\n" {
		t.Error("the bench copy must win")
	}
}

func TestFirstActivationInABenchUsesTheBenchDirectory(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("KB_BENCH_ROOT", root)
	t.Setenv("KB_CONFIG_DIR", "")
	must(t, os.MkdirAll(filepath.Join(root, "apps", "frappe", "frappe", "kb_license"), 0o755))

	// An older KB Frappe reads ~/.config/kb only: nothing moves.
	write(t, filepath.Join(root, "apps", "frappe", "frappe", "kb_license", "token.py"), "def license_path(): ...\n")
	adoptBenchConfigDir()
	if got, want := config.ConfigDir(), filepath.Join(home, ".config", "kb"); got != want {
		t.Fatalf("ConfigDir = %s, want %s (older KB Frappe)", got, want)
	}
	write(t, filepath.Join(root, "apps", "frappe", "frappe", "kb_license", "token.py"), "def bench_config_dir(): ...\n")
	adoptBenchConfigDir()
	if got, want := config.ConfigDir(), filepath.Join(root, ".kb", "config"); got != want {
		t.Fatalf("ConfigDir = %s, want %s", got, want)
	}

	// An installation already activated from the home directory is left alone.
	home2, root2 := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home2)
	t.Setenv("KB_BENCH_ROOT", root2)
	must(t, os.MkdirAll(filepath.Join(root2, "apps", "frappe", "frappe", "kb_license"), 0o755))
	write(t, filepath.Join(root2, "apps", "frappe", "frappe", "kb_license", "token.py"), "def bench_config_dir(): ...\n")
	must(t, os.MkdirAll(filepath.Join(home2, ".config", "kb"), 0o700))
	write(t, filepath.Join(home2, ".config", "kb", "machine-id"), "id\n")
	adoptBenchConfigDir()
	if got, want := config.ConfigDir(), filepath.Join(home2, ".config", "kb"); got != want {
		t.Fatalf("ConfigDir = %s, want %s (existing activation)", got, want)
	}
}

// `kb updates` reports an app the server listed in the very answer it reads.
func TestUpdatesReportsAnAppFromTheSameAnswer(t *testing.T) {
	h := newBenchH(t)
	entries := []apps.CatalogEntry{catEntry("kb_pro"), catEntry("kb_new")}
	withCatalog(t, entries)
	if out, err := h.exec("add", "--apps", "kb_pro,kb_new"); err != nil {
		t.Fatalf("kb add: %v\n%s", err, out)
	}
	// A run that starts without the catalogue: only the built-in list.
	if err := os.Remove(filepath.Join(config.ConfigDir(), "catalog.json")); err != nil {
		t.Fatal(err)
	}
	apps.All = apps.Builtin()
	rows, err := checkUpdates(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rows {
		if r.App == "kb_new" {
			found = true
		}
	}
	if !found {
		t.Fatalf("kb_new is missing from the rows: %+v", rows)
	}
}
