package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/KB-Developpement/kb_pro_cli/internal/apps"
	"github.com/KB-Developpement/kb_pro_cli/internal/bench"
	"github.com/KB-Developpement/kb_pro_cli/internal/config"
	"github.com/KB-Developpement/kb_pro_cli/internal/errlog"
	"github.com/KB-Developpement/kb_pro_cli/internal/license"
	"github.com/KB-Developpement/kb_pro_cli/internal/ui"
)

// The app list is the license server's catalogue (GET /apps, "catalog"), kept
// in <config dir>/catalog.json between runs. A new app, a renamed repository
// or an older name of an app therefore reach kb without a kb release. The
// built-in list is used until the catalogue has been read once, and whenever
// the server predates it.

// catalogMaxAge is how old the cached catalogue may be before a licensed
// operation reads it again.
const catalogMaxAge = time.Hour

// catalogAutoRefresh lets licensed operations and `kb activate` read the
// catalogue on their own. Tests that count requests turn it off.
var catalogAutoRefresh = true

// catalogRefreshTimeout bounds the refresh done before a licensed operation.
const catalogRefreshTimeout = 20 * time.Second

// loadCachedCatalog makes the cached catalogue the app list. It never fails:
// without a usable cache the list stays as it is.
func loadCachedCatalog() {
	entries, _, ok := apps.LoadCatalog(config.ConfigDir(), config.ResolveLicenseServerURL())
	if !ok {
		return
	}
	rows, skipped := apps.FromCatalog(entries)
	for _, s := range skipped {
		errlog.Logf("app catalogue: left out %s", s)
	}
	apps.Use(rows)
}

// useCatalog stores the catalogue of a GET /apps answer and makes it the app
// list. An answer without one (an older server) changes nothing. It reports
// whether the list was replaced.
func useCatalog(serverURL string, entries []apps.CatalogEntry) bool {
	if len(entries) == 0 {
		return false
	}
	rows, skipped := apps.FromCatalog(entries)
	for _, s := range skipped {
		errlog.Logf("app catalogue: left out %s", s)
	}
	if len(rows) == 0 {
		return false
	}
	if err := apps.SaveCatalog(config.ConfigDir(), serverURL, entries, time.Now()); err != nil {
		errlog.Logf("app catalogue: not saved: %v", err)
	}
	apps.Use(rows)
	return true
}

// refreshCatalog reads the catalogue from the license server when the cached
// one is missing or older than catalogMaxAge (or always, when force is set).
// It is best effort: a server that cannot be reached or that predates the
// catalogue leaves the list as it is, and the operation carries on.
func refreshCatalog(ctx context.Context, serverURL, token string, force bool) {
	if !catalogAutoRefresh {
		return
	}
	if !force {
		if _, at, ok := apps.LoadCatalog(config.ConfigDir(), serverURL); ok && time.Since(at) < catalogMaxAge && time.Since(at) >= 0 {
			return
		}
	}
	ctx, cancel := context.WithTimeout(ctx, catalogRefreshTimeout)
	defer cancel()
	resp, err := fetchAppsFn(ctx, serverURL, token)
	if err != nil {
		if !errors.Is(err, license.ErrAppsUnsupported) {
			errlog.Logf("app catalogue: refresh failed: %v", err)
		}
		return
	}
	useCatalog(serverURL, resp.Catalog)
}

// configFiles are the files kb keeps in its configuration directory.
var configFiles = []string{
	"config.json", "machine-id", "license.json", "license.jwt", "license_key",
	"previous-fingerprint", "catalog.json", ".update_check.json",
}

// newLicenseRelocateCmd is `kb license relocate`.
func newLicenseRelocateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "relocate",
		Short: "Keep the license files inside the bench instead of the home directory",
		Long: `Moves kb's settings, the machine id and the license files from ~/.config/kb
to <bench>/.kb/config.

In a container bench the home directory belongs to the container: it is lost
when the container is recreated (which would cost an activation seat) and the
worker and scheduler containers do not see it. The bench directory is a mount
they all share. The KB Frappe fork looks in <bench>/.kb/config too, from the
release that documents it.

The machine id moves with the files, so the activation stays the same.`,
		SilenceUsage: true,
		Annotations:  map[string]string{"skipChecks": "true"},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !forkReadsBenchConfigDir(bench.Root()) {
				return errors.New("the KB Frappe installed in this bench reads the license from ~/.config/kb only: upgrade it to 1.0.11 or later first")
			}
			moved, dir, err := relocateConfig(bench.Root())
			if err != nil {
				return err
			}
			if len(moved) == 0 {
				fmt.Fprintln(os.Stdout, ui.Dim.Render("Nothing to move: "+dir+" is already in use."))
				return nil
			}
			fmt.Fprintln(os.Stdout, ui.Success.Render(fmt.Sprintf("Moved %d file(s) to %s", len(moved), dir)))
			return nil
		},
	}
}

// relocateConfig creates <root>/.kb/config and moves the files of ~/.config/kb
// into it. A file already present in the bench directory is kept and the home
// copy left alone. It returns the names moved and the directory.
func relocateConfig(root string) (moved []string, dir string, err error) {
	if v := os.Getenv("KB_CONFIG_DIR"); v != "" {
		return nil, v, errors.New("KB_CONFIG_DIR is set: the configuration directory is chosen by the environment")
	}
	if st, statErr := os.Stat(filepath.Join(root, "apps")); statErr != nil || !st.IsDir() {
		return nil, "", fmt.Errorf("%s is not a bench (set KB_BENCH_ROOT)", root)
	}
	dir = config.BenchConfigDir(root)
	home := config.HomeConfigDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, dir, err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, dir, err
	}
	for _, name := range configFiles {
		src, dst := filepath.Join(home, name), filepath.Join(dir, name)
		data, readErr := os.ReadFile(src)
		if readErr != nil {
			continue // not there
		}
		if _, statErr := os.Stat(dst); statErr == nil {
			continue // the bench copy wins
		}
		if err := os.WriteFile(dst, data, 0o600); err != nil {
			return moved, dir, fmt.Errorf("write %s: %w", dst, err)
		}
		if err := os.Remove(src); err != nil {
			return moved, dir, fmt.Errorf("remove %s: %w", src, err)
		}
		moved = append(moved, name)
	}
	return moved, dir, nil
}

// forkReadsBenchConfigDir reports whether the framework installed in the bench
// reads the license from <bench>/.kb/config (KB Frappe 1.0.11 and later).
func forkReadsBenchConfigDir(root string) bool {
	data, err := os.ReadFile(filepath.Join(root, "apps", "frappe", "frappe", "kb_license", "token.py"))
	return err == nil && strings.Contains(string(data), "bench_config_dir")
}

// adoptBenchConfigDir makes a first activation in a bench durable: when kb
// runs in a bench, nothing has been activated from the home directory yet and
// the environment does not choose the directory and the installed KB Frappe
// reads that directory, it creates
// <bench>/.kb/config so the machine id and the license are written there.
func adoptBenchConfigDir() {
	if os.Getenv("KB_CONFIG_DIR") != "" || !bench.InBenchContainer() {
		return
	}
	dir := config.BenchConfigDir(bench.Root())
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		return
	}
	if !forkReadsBenchConfigDir(bench.Root()) {
		return // an older KB Frappe would look in the home directory and find no license
	}
	home := config.HomeConfigDir()
	for _, name := range []string{"machine-id", "license.jwt", "license.json", "license_key"} {
		if _, err := os.Stat(filepath.Join(home, name)); err == nil {
			return // an activation lives in the home directory: `kb license relocate` moves it
		}
	}
	if _, _, err := relocateConfig(bench.Root()); err != nil {
		errlog.Logf("bench configuration directory not created: %v", err)
	}
}
