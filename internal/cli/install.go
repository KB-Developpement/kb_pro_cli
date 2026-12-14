package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"
	"golang.org/x/sync/errgroup"

	"github.com/KB-Developpement/kb_pro_cli/internal/apps"
	"github.com/KB-Developpement/kb_pro_cli/internal/bench"
	"github.com/KB-Developpement/kb_pro_cli/internal/config"
	"github.com/KB-Developpement/kb_pro_cli/internal/errlog"
	"github.com/KB-Developpement/kb_pro_cli/internal/license"
	"github.com/KB-Developpement/kb_pro_cli/internal/ui"
)

// newAddCmd returns the "add" subcommand: download KB apps into the bench
// (extract, pip install -e, build assets) without installing on any site.
// Equivalent to "bench get-app".
func newAddCmd() *cobra.Command {
	var appsFlag, versionFlag string
	var skipFrappeCheck bool

	cmd := &cobra.Command{
		Use:   "add",
		Short: "Download KB apps into the bench (no site install)",
		Long: `Download selected KB apps into the bench apps folder.

Performs the full bench get-app equivalent: extracts the archive, installs
Python/Node dependencies, registers the editable package, and builds JS/CSS assets.
Apps can be installed on a site afterwards with: kb site-install

Examples:
  kb add                                # Interactive — pick apps from a menu
  kb add --apps kb_app,other_app        # Non-interactive
  kb add --apps kb_pro --version v1.2.0 # Pin a specific tag/branch/commit
`,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireInitializedForCLI(); err != nil {
				return err
			}
			if !bench.InBenchContainer() {
				return fmt.Errorf("kb must be run inside a Frappe bench container — use: ffm shell <bench-name>")
			}
			if err := requireKBFrappe(skipFrappeCheck); err != nil {
				return err
			}
			return runAdd(cmd.Context(), parseAppsFlag(appsFlag), versionFlag)
		},
	}

	cmd.Flags().StringVar(&appsFlag, "apps", "", "Comma-separated list of app names (required with --no-input)")
	cmd.Flags().StringVar(&versionFlag, "version", "", "Git tag, branch, or commit — one app only (default: the latest release on the app's line)")
	cmd.Flags().BoolVar(&skipFrappeCheck, "skip-frappe-check", false, "Run even if apps/frappe is still stock Frappe")
	return cmd
}

// newSiteInstallCmd returns the "site-install" subcommand: install already-downloaded
// KB apps on the active Frappe site. Equivalent to "bench install-app".
func newSiteInstallCmd() *cobra.Command {
	var appsFlag string
	var skipFrappeCheck bool

	cmd := &cobra.Command{
		Use:   "site-install",
		Short: "Install already-downloaded KB apps on this site",
		Long: `Install KB apps that are already present in the bench onto the active Frappe site.

Runs bench install-app for each selected app, which performs DocType sync,
fixture imports, hook execution, and all other Frappe site-level setup.
Use "kb add" first to download apps that are not yet in the bench.

Examples:
  kb site-install                       # Interactive — pick from downloaded apps
  kb site-install --apps kb_app         # Non-interactive
  kb site-install --no-input --apps kb_app  # CI usage
`,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireInitializedForCLI(); err != nil {
				return err
			}
			if !bench.InBenchContainer() {
				return fmt.Errorf("kb must be run inside a Frappe bench container — use: ffm shell <bench-name>")
			}
			if err := requireKBFrappe(skipFrappeCheck); err != nil {
				return err
			}
			site, err := bench.DetectSiteName()
			if err != nil {
				return fmt.Errorf("could not detect site name: %w\nSet the active site with: bench use <site>", err)
			}
			if !globalFlags.Quiet {
				fmt.Fprintln(os.Stderr, ui.Dim.Render("Site: "+site))
			}
			return runSiteInstall(cmd.Context(), site, parseAppsFlag(appsFlag))
		},
	}

	cmd.Flags().StringVar(&appsFlag, "apps", "", "Comma-separated list of app names (required with --no-input)")
	cmd.Flags().BoolVar(&skipFrappeCheck, "skip-frappe-check", false, "Run even if apps/frappe is still stock Frappe")
	return cmd
}

// newInstallCmd returns the "install" subcommand: download KB apps and install
// them on the active Frappe site in one step. Equivalent to
// "bench get-app <url> && bench install-app <app>".
func newInstallCmd() *cobra.Command {
	var appsFlag, versionFlag string
	var skipFrappeCheck bool

	cmd := &cobra.Command{
		Use:     "install",
		Aliases: []string{"i"},
		Short:   "Download and install KB apps on this site",
		Long: `Download selected KB apps and install them on the active Frappe site.

Combines "kb add" (download + assets) and "kb site-install" (bench install-app)
in a single command.

Examples:
  kb install                            # Interactive — pick apps from a menu
  kb install --apps kb_app,other_app    # Non-interactive install
  kb install --apps kb_pro --version v1.2.0  # Pin a tag/branch/commit (one app only)
  kb install --no-input --apps kb_app   # CI usage
`,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireInitializedForCLI(); err != nil {
				return err
			}
			if !bench.InBenchContainer() {
				return fmt.Errorf("kb must be run inside a Frappe bench container — use: ffm shell <bench-name>")
			}
			if err := requireKBFrappe(skipFrappeCheck); err != nil {
				return err
			}
			site, err := bench.DetectSiteName()
			if err != nil {
				return fmt.Errorf("could not detect site name: %w\nSet the active site with: bench use <site>", err)
			}
			if !globalFlags.Quiet {
				fmt.Fprintln(os.Stderr, ui.Dim.Render("Site: "+site))
			}
			return runInstall(cmd.Context(), site, parseAppsFlag(appsFlag), versionFlag)
		},
	}

	cmd.Flags().StringVar(&appsFlag, "apps", "", "Comma-separated list of app names (required with --no-input)")
	cmd.Flags().StringVar(&versionFlag, "version", "", "Git tag, branch, or commit — one app only (default: the latest release on the app's line)")
	cmd.Flags().BoolVar(&skipFrappeCheck, "skip-frappe-check", false, "Run even if apps/frappe is still stock Frappe")
	return cmd
}

// ── Core runners ─────────────────────────────────────────────────────────────

// errNotAttempted marks an app that was never started because an earlier app
// left the journal pending: nothing else may touch the bench until it resolves.
var errNotAttempted = errors.New("not attempted: an earlier app left the journal pending — fix that first")

// refuseVersionWithMany rejects --version when more than one app is selected.
// A tag, branch or commit names one repository's ref; applying it to several
// apps silently used the latest release for each instead.
func refuseVersionWithMany(selected []string, version string) error {
	if len(selected) > 1 && strings.TrimSpace(version) != "" {
		return fmt.Errorf("--version can be used with exactly one app, but %d apps were selected — run the apps one at a time, or drop --version to get each app's line release", len(selected))
	}
	return nil
}

// guardApps preflights the Git guard for a whole selection of license ids. Names
// that are not registry apps are left to the caller's own validation.
func guardApps(names []string) error {
	var dirs []string
	for _, n := range names {
		if a, ok := apps.ByName(n); ok {
			dirs = append(dirs, a.Dir())
		}
	}
	return bench.GitGuardAll(bench.Root(), dirs)
}

// runAdd downloads selected apps into the bench and performs all post-download
// steps: pip install -e, bench build, apps.json sync.
func runAdd(ctx context.Context, preselected []string, versionFromFlag string) error {
	if err := refuseVersionWithMany(preselected, versionFromFlag); err != nil {
		return err
	}
	return runLocked(ctx, func() error { return doAdd(ctx, preselected, versionFromFlag) })
}

func doAdd(ctx context.Context, preselected []string, versionFromFlag string) error {
	// Sampled before anything touches apps/ — see devServerAction.
	devWasRunning := bench.IsDevServerRunning()

	if err := guardApps(preselected); err != nil {
		return err
	}
	token, serverURL, err := licenseTokenAndServer(ctx)
	if err != nil {
		return err
	}

	inBench := bench.DetectAppsInBench()

	var alreadyPresent, notLicensed []string
	var selectable []apps.App
	allowedSet := allowedSetFn()
	for _, app := range apps.All {
		switch {
		case !allowedSet[app.Name]:
			notLicensed = append(notLicensed, app.Name)
		case inBench[app.Dir()]:
			alreadyPresent = append(alreadyPresent, app.Name)
		default:
			selectable = append(selectable, app)
		}
	}

	if !globalFlags.Quiet {
		if len(notLicensed) > 0 {
			fmt.Fprintln(os.Stderr, ui.Dim.Render("Not in your license: "+strings.Join(notLicensed, ", ")))
		}
		if len(alreadyPresent) > 0 {
			fmt.Fprintln(os.Stderr, ui.Dim.Render("Already in bench: "+strings.Join(alreadyPresent, ", ")))
		}
	}
	if len(selectable) == 0 {
		fmt.Fprintln(os.Stdout, ui.Success.Render("All KB apps are already present in the bench."))
		return nil
	}

	selected, err := selectAppsInteractiveOrFlag(selectable, preselected, "Select KB apps to add to bench")
	if err != nil || len(selected) == 0 {
		return err
	}

	downloadRef, err := resolveDownloadRef(selected, versionFromFlag, preselected == nil)
	if err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			return nil
		}
		return err
	}

	fmt.Fprintln(os.Stdout)
	dlResults := downloadApps(ctx, appsByNames(selected), downloadRef, serverURL, token)

	results := applyDownloads(ctx, bench.CmdAdd, dlResults, true)
	if anySucceeded(results) {
		fmt.Fprintln(os.Stdout)
		maybeRestartDevServer(ctx, devWasRunning)
	}
	failures := printSummary(results)
	pause()
	return summaryError(failures, len(results))
}

// runSiteInstall installs already-downloaded apps onto the given site.
func runSiteInstall(ctx context.Context, site string, preselected []string) error {
	return runLocked(ctx, func() error { return doSiteInstall(ctx, site, preselected) })
}

func doSiteInstall(ctx context.Context, site string, preselected []string) error {
	// Sampled before anything touches apps/ — see devServerAction.
	devWasRunning := bench.IsDevServerRunning()

	allowedSet := allowedSetFn()
	if allowedSet == nil {
		return fmt.Errorf("license required to install apps — run: kb activate")
	}

	installed, detectErr := bench.DetectInstalledApps(site)
	if detectErr != nil && !globalFlags.Quiet {
		fmt.Fprintln(os.Stderr, ui.Dim.Render("Warning: could not detect installed apps — all downloaded apps will be shown"))
	}
	inBench := bench.DetectAppsInBench()

	var selectable []apps.App
	for _, app := range apps.All {
		if inBench[app.Dir()] && !installed[app.PackageName()] && allowedSet[app.Name] {
			selectable = append(selectable, app)
		}
	}
	if len(selectable) == 0 {
		fmt.Fprintln(os.Stdout, ui.Dim.Render("No downloaded apps waiting to be installed on this site."))
		return nil
	}

	selected, err := selectAppsInteractiveOrFlag(selectable, preselected, "Select downloaded apps to install on site")
	if err != nil || len(selected) == 0 {
		return err
	}

	fmt.Fprintln(os.Stdout)
	results := siteInstallApps(ctx, site, selected)
	if anySucceeded(results) {
		fmt.Fprintln(os.Stdout)
		maybeRestartDevServer(ctx, devWasRunning)
	}
	failures := printSummary(results)
	pause()
	return summaryError(failures, len(results))
}

// appPlan is what a "kb install" run has to do: apps that must still be
// downloaded into the bench, and apps that are already there and only need
// "bench install-app" on the site.
type appPlan struct {
	Download        []string
	SiteInstallOnly []string
}

// planInstall decides what "kb install" does with each explicitly named app.
//
// "kb install" means "download if needed, then install on this site": an app
// already downloaded into the bench but not installed on the site skips the
// download/build phase instead of being refused. Every other rejection is
// reported with its precise reason. A nil preselected means the caller has not
// chosen anything yet (interactive picker) and plans nothing.
//
// It is pure so the whole decision table can be tested without a bench.
func planInstall(all []apps.App, allowed map[string]bool, inBench, installed map[string]bool, preselected []string) (appPlan, error) {
	if preselected == nil {
		return appPlan{}, nil
	}
	byName := indexByName(all)

	var plan appPlan
	for _, name := range preselected {
		_, known := byName[name]
		switch {
		case !known:
			return appPlan{}, fmt.Errorf("app %q is not a KB app", name)
		case !allowed[name]:
			return appPlan{}, fmt.Errorf("app %q is not in your license", name)
		case installed[name]:
			return appPlan{}, fmt.Errorf("app %q is already installed on this site — use: kb upgrade to update it", name)
		case inBench[name]:
			plan.SiteInstallOnly = append(plan.SiteInstallOnly, name)
		default:
			plan.Download = append(plan.Download, name)
		}
	}
	return plan, nil
}

// installSelectable returns the apps "kb install" can act on: licensed and not
// yet installed on this site. Apps already downloaded into the bench stay in
// the list — install completes them with bench install-app.
func installSelectable(all []apps.App, allowed map[string]bool, installed map[string]bool) []apps.App {
	var selectable []apps.App
	for _, app := range all {
		if allowed[app.Name] && !installed[app.PackageName()] {
			selectable = append(selectable, app)
		}
	}
	return selectable
}

// installOptionLabel renders a picker row for "kb install", flagging apps that
// are already in the bench so the extra work is visibly skipped.
func installOptionLabel(name string, inBench bool) string {
	if inBench {
		return name + "  (already downloaded — will install on site)"
	}
	return name
}

// runInstall downloads selected apps when needed and installs them on the site.
func runInstall(ctx context.Context, site string, preselected []string, versionFromFlag string) error {
	if err := refuseVersionWithMany(preselected, versionFromFlag); err != nil {
		return err
	}
	return runLocked(ctx, func() error { return doInstall(ctx, site, preselected, versionFromFlag) })
}

func doInstall(ctx context.Context, site string, preselected []string, versionFromFlag string) error {
	// Sampled before anything touches apps/ — see devServerAction.
	devWasRunning := bench.IsDevServerRunning()

	// The whole named selection is refused if any of its directories holds a
	// .git, including apps that would only be site-installed.
	if err := guardApps(preselected); err != nil {
		return err
	}
	token, serverURL, err := licenseTokenAndServer(ctx)
	if err != nil {
		return err
	}

	installed, detectErr := bench.DetectInstalledApps(site)
	if detectErr != nil && !globalFlags.Quiet {
		fmt.Fprintln(os.Stderr, ui.Dim.Render("Warning: could not detect installed apps — all apps will be shown"))
	}
	inBench := bench.DetectAppsInBench()
	allowedSet := allowedSetFn()

	if !globalFlags.Quiet {
		var alreadyInstalled, notLicensed []string
		for _, app := range apps.All {
			switch {
			case !allowedSet[app.Name]:
				notLicensed = append(notLicensed, app.Name)
			case installed[app.PackageName()]:
				alreadyInstalled = append(alreadyInstalled, app.Name)
			}
		}
		if len(notLicensed) > 0 {
			fmt.Fprintln(os.Stderr, ui.Dim.Render("Not in your license: "+strings.Join(notLicensed, ", ")))
		}
		if len(alreadyInstalled) > 0 {
			fmt.Fprintln(os.Stderr, ui.Dim.Render("Already installed: "+strings.Join(alreadyInstalled, ", ")))
		}
	}

	selected := preselected
	if selected == nil {
		selectable := installSelectable(apps.All, allowedSet, installed)
		if len(selectable) == 0 {
			fmt.Fprintln(os.Stdout, ui.Success.Render("All KB apps are already installed on this site."))
			return nil
		}
		selected, err = selectAppsInteractive(selectable, "Select KB apps to install", func(a apps.App) string {
			return installOptionLabel(a.Name, inBench[a.Dir()])
		})
		if err != nil || len(selected) == 0 {
			return err
		}
		if err := guardApps(selected); err != nil {
			return err
		}
	}

	plan, err := planInstall(apps.All, allowedSet, inBench, installed, selected)
	if err != nil {
		return err
	}

	// Phases 1 and 2 only concern apps that are not in the bench yet.
	var addResults []installResult
	if len(plan.Download) > 0 {
		downloadRef, refErr := resolveDownloadRef(plan.Download, versionFromFlag, preselected == nil)
		if refErr != nil {
			if errors.Is(refErr, huh.ErrUserAborted) {
				return nil
			}
			return refErr
		}

		fmt.Fprintln(os.Stdout)

		// Phase 1: parallel downloads (outside the bench).
		dlResults := downloadApps(ctx, appsByNames(plan.Download), downloadRef, serverURL, token)

		// Phase 2: sequential, in input order, one journal transaction per app:
		// extraction, apps.txt, requirements, pip, build, apps.json, receipt.
		addResults = applyDownloads(ctx, bench.CmdInstall, dlResults, false)
	}

	// Phase 3: sequential bench install-app — for apps that passed phase 2 and
	// for apps that were already downloaded into the bench. Nothing runs after
	// an app left the journal pending.
	fmt.Fprintln(os.Stdout)
	stopped := false
	for _, r := range addResults {
		if errors.Is(r.err, bench.ErrJournalPending) {
			stopped = true
		}
	}
	var installResults []installResult
	for _, r := range addResults {
		if r.err != nil {
			installResults = append(installResults, r)
			continue
		}
		if stopped {
			installResults = append(installResults, installResult{r.name, errNotAttempted})
			continue
		}
		installResults = append(installResults, siteInstallApps(ctx, site, []string{r.name})...)
	}
	if stopped {
		for _, n := range plan.SiteInstallOnly {
			installResults = append(installResults, installResult{n, errNotAttempted})
		}
	} else {
		installResults = append(installResults, siteInstallApps(ctx, site, plan.SiteInstallOnly)...)
	}

	if anySucceeded(installResults) {
		fmt.Fprintln(os.Stdout)
		maybeRestartDevServer(ctx, devWasRunning)
	}
	failures := printSummary(installResults)
	pause()
	return summaryError(failures, len(installResults))
}

// ── Shared download + apply helpers ───────────────────────────────────────────

type dlResult struct {
	app apps.App
	dl  *license.Download
	err error
}

// appsByNames resolves license ids to registry rows, in the given order.
func appsByNames(names []string) []apps.App {
	out := make([]apps.App, 0, len(names))
	for _, n := range names {
		if a, ok := apps.ByName(n); ok {
			out = append(out, a)
		}
	}
	return out
}

// downloadApps fetches the archives of all selected apps in parallel (bounded
// by downloadConcurrency) into the OS temp directory, outside the bench. It
// never returns an error — per-app failures are captured in the returned slice,
// in input order. ref, when set, is the explicit --version for a single app.
func downloadApps(ctx context.Context, selected []apps.App, ref, serverURL, token string) []dlResult {
	results := make([]dlResult, len(selected))
	var mu sync.Mutex

	fmt.Fprintf(os.Stdout, "Downloading %d app(s) from license server…\n", len(selected))

	g, gCtx := errgroup.WithContext(ctx)
	g.SetLimit(downloadConcurrency)

	for i, app := range selected {
		g.Go(func() error {
			dlCtx, dlCancel := context.WithTimeout(gCtx, 10*time.Minute)
			defer dlCancel()

			dl, dlErr := license.DownloadApp(dlCtx, serverURL, token, license.DownloadRequest{
				App:        app.LicenseID(),
				Repository: app.Repository(),
				Line:       app.Line,
				Ref:        ref,
			})

			mu.Lock()
			results[i] = dlResult{app: app, dl: dl, err: dlErr}
			if dlErr != nil {
				errlog.Logf("download %s: %v", app.Name, dlErr)
				fmt.Fprintf(os.Stdout, "  %s %s — %v\n", ui.Failure.Render("✗"), ui.AppName.Render(app.Name), dlErr)
			} else {
				fmt.Fprintf(os.Stdout, "  %s %s\n", ui.Success.Render("↓"), ui.AppName.Render(app.Name))
			}
			mu.Unlock()
			return nil // never abort sibling downloads on a single failure
		})
	}
	_ = g.Wait()
	fmt.Fprintln(os.Stdout)
	return results
}

// printTransactionNotes reports the copies a transaction kept or moved.
func printTransactionNotes(app string, res bench.ApplyResult) {
	for _, l := range res.Legacy {
		fmt.Fprintf(os.Stdout, "  %s %s: moved a leftover to %s (kb never deletes it)\n", ui.Dim.Render("·"), app, l)
	}
	if res.Retained != "" {
		fmt.Fprintf(os.Stdout, "  %s %s: it had no receipt, so the previous tree is kept at %s — delete it yourself once you are sure\n", ui.Dim.Render("·"), app, res.Retained)
	}
	if res.StockDiscarded {
		fmt.Fprintf(os.Stdout, "  %s %s: the stock Frappe tree was not kept — every commit was already upstream and can be cloned again\n", ui.Dim.Render("·"), app)
	}
}

// applyDownloads runs, sequentially in input order, one journal transaction per
// downloaded app. If an app leaves the journal pending (a failed finalize), the
// remaining apps are not attempted. printSuccess prints a ✓ line per app
// (runAdd's final output); runInstall prints its own ✓/✗ later.
func applyDownloads(ctx context.Context, command string, dlResults []dlResult, printSuccess bool) []installResult {
	var results []installResult
	stopped := false
	for _, dr := range dlResults {
		name := dr.app.Name
		if dr.err != nil {
			// Already printed by downloadApps — just propagate the result.
			results = append(results, installResult{name, dr.err})
			continue
		}
		if stopped {
			os.Remove(dr.dl.Path)
			results = append(results, installResult{name, errNotAttempted})
			continue
		}

		opCtx, opCancel := context.WithTimeout(ctx, 10*time.Minute)
		var res bench.ApplyResult
		var applyErr error
		if spinErr := runWithSpinner(
			fmt.Sprintf("Adding %s to the bench…", ui.AppName.Render(name)),
			func() {
				res, applyErr = bench.ApplyArchive(opCtx, opCtx, bench.ApplyPlan{Command: command, App: dr.app, Download: dr.dl})
			},
		); spinErr != nil {
			applyErr = spinErr
		}
		opCancel()
		os.Remove(dr.dl.Path)

		if applyErr != nil {
			errlog.Logf("%s %s: %v", command, name, applyErr)
			if res.Output != "" {
				errlog.Logf("%s %s output:\n%s", command, name, res.Output)
				fmt.Fprintln(os.Stdout, ui.Dim.Render(res.Output))
			}
			fmt.Fprintf(os.Stdout, "%s %s: %v\n", ui.Failure.Render("✗"), ui.AppName.Render(name), applyErr)
			if errors.Is(applyErr, bench.ErrJournalPending) {
				stopped = true
			}
			results = append(results, installResult{name, applyErr})
			continue
		}
		if globalFlags.Verbose && res.Output != "" {
			fmt.Fprintln(os.Stdout, ui.Dim.Render(res.Output))
		}
		printTransactionNotes(name, res)
		if printSuccess {
			fmt.Fprintf(os.Stdout, "%s %s\n", ui.Success.Render("✓"), ui.AppName.Render(name))
		}
		results = append(results, installResult{name, nil})
	}
	return results
}

// siteInstallApps runs bench install-app sequentially for each app name.
func siteInstallApps(ctx context.Context, site string, names []string) []installResult {
	results := make([]installResult, 0, len(names))
	for _, name := range names {
		opCtx, opCancel := context.WithTimeout(ctx, 10*time.Minute)
		var opOut string
		var opErr error
		if spinErr := runWithSpinner(
			fmt.Sprintf("Installing %s on %s…", ui.AppName.Render(name), site),
			func() { opOut, opErr = bench.InstallApp(opCtx, site, name) },
		); spinErr != nil {
			opErr = spinErr
		}
		opCancel()
		if opErr != nil {
			errlog.Logf("site-install %s on %s: %v", name, site, opErr)
			fmt.Fprintf(os.Stdout, "%s %s: %v\n", ui.Failure.Render("✗"), ui.AppName.Render(name), opErr)
		} else {
			fmt.Fprintf(os.Stdout, "%s %s\n", ui.Success.Render("✓"), ui.AppName.Render(name))
			if globalFlags.Verbose && opOut != "" {
				fmt.Fprintln(os.Stdout, ui.Dim.Render(opOut))
			}
		}
		results = append(results, installResult{name, opErr})
	}
	return results
}

// ── Selection + misc helpers ──────────────────────────────────────────────────

// licenseAccess runs a license sync check and returns the cached token and server URL.
func licenseAccess(ctx context.Context) (token, serverURL string, err error) {
	if err = syncLicenseFn(ctx); err != nil {
		return
	}
	if allowedSetFn() == nil {
		err = fmt.Errorf("license required to download apps — run: kb activate")
		return
	}
	token, err = cachedTokenFn()
	if err != nil {
		err = fmt.Errorf("could not read license token: %w", err)
		return
	}
	serverURL = config.ResolveLicenseServerURL()
	return
}

// licenseTokenAndServer is licenseAccess followed by a refresh of the app
// catalogue when the cached one is old, so the operation sees the apps the
// server knows today.
func licenseTokenAndServer(ctx context.Context) (token, serverURL string, err error) {
	if token, serverURL, err = licenseAccess(ctx); err != nil {
		return
	}
	refreshCatalog(ctx, serverURL, token, false)
	return
}

// selectAppsInteractiveOrFlag validates preselected against the selectable list,
// or shows an interactive multi-select form when preselected is nil.
// Returns (nil, nil) when the user cancels the interactive form (Esc / Ctrl+C).
func selectAppsInteractiveOrFlag(selectable []apps.App, preselected []string, title string) ([]string, error) {
	if preselected != nil {
		byName := indexByName(selectable)
		for _, name := range preselected {
			if _, ok := byName[name]; !ok {
				return nil, fmt.Errorf("app %q is not available (not licensed, already in bench/installed, or unknown)", name)
			}
		}
		return preselected, nil
	}
	return selectAppsInteractive(selectable, title, nil)
}

// selectAppsInteractive shows the multi-select form, refusing up front when
// prompts are disabled. label renders each row (nil = the bare app name).
// Returns (nil, nil) when the user cancels the form (Esc / Ctrl+C).
func selectAppsInteractive(selectable []apps.App, title string, label func(apps.App) string) ([]string, error) {
	if globalFlags.NoInput {
		return nil, fmt.Errorf("specify apps with --apps when using --no-input")
	}
	selected, err := selectAppsLabeled(selectable, title, label)
	if errors.Is(err, huh.ErrUserAborted) {
		return nil, nil // Esc / Ctrl+C — treat as no selection, not an error
	}
	return selected, err
}

// parseAppsFlag splits a comma-separated app list into trimmed, non-empty names.
// Returns nil when flag is empty.
func parseAppsFlag(flag string) []string {
	if flag == "" {
		return nil
	}
	parts := strings.Split(flag, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if name := strings.TrimSpace(p); name != "" {
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// resolveDownloadRef returns the Git ref to pass to the license server (empty =
// the app's registry line). A ref names one repository, so more than one app
// with a ref is an error, not a silent "latest".
func resolveDownloadRef(selected []string, versionFromFlag string, usedInteractiveMenu bool) (string, error) {
	if err := refuseVersionWithMany(selected, versionFromFlag); err != nil {
		return "", err
	}
	if len(selected) != 1 {
		return "", nil
	}
	if usedInteractiveMenu {
		return promptOptionalDownloadRef(selected[0], strings.TrimSpace(versionFromFlag))
	}
	return strings.TrimSpace(versionFromFlag), nil
}

// promptOptionalDownloadRef asks for an optional tag/branch/commit for a single app.
func promptOptionalDownloadRef(appName, defaultRef string) (string, error) {
	ref := defaultRef
	err := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Version or tag (optional)").
				Description(fmt.Sprintf("Git ref for %s — leave blank for its release line", appName)).
				Value(&ref),
		),
	).WithKeyMap(formKeyMap()).Run()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(ref), nil
}

// selectApps shows a multi-select form and returns the chosen app names.
func selectApps(selectable []apps.App, title string) ([]string, error) {
	return selectAppsLabeled(selectable, title, nil)
}

// selectAppsLabeled is selectApps with a custom row renderer; label nil renders
// the bare app name. The value behind every row is always the app name.
func selectAppsLabeled(selectable []apps.App, title string, label func(apps.App) string) ([]string, error) {
	options := make([]huh.Option[string], len(selectable))
	for i, app := range selectable {
		text := app.Name
		if label != nil {
			text = label(app)
		}
		options[i] = huh.NewOption(text, app.Name)
	}

	var selected []string
	if err := huh.NewForm(
		huh.NewGroup(
			huh.NewMultiSelect[string]().
				Title(title).
				Description("Space to toggle · Enter to confirm · Esc/Ctrl+C to cancel").
				Options(options...).
				Value(&selected),
		),
	).WithKeyMap(formKeyMap()).Run(); err != nil {
		return nil, err
	}

	if len(selected) == 0 && !globalFlags.Quiet {
		fmt.Fprintln(os.Stdout, ui.Dim.Render("No apps selected."))
	}
	return selected, nil
}

// anySucceeded returns true if at least one result has no error.
func anySucceeded(results []installResult) bool {
	for _, r := range results {
		if r.err == nil {
			return true
		}
	}
	return false
}

// Outcomes of devServerAction.
const (
	devActionRestart = "restart" // dev server alive now — bounce it
	devActionStart   = "start"   // dev server died during the operation — bring it back
	devActionWarn    = "warn"    // prod bench — tell the operator to restart services
	devActionNone    = "none"    // nothing was running before or after
)

// devServerAction decides what to do with the web server after an operation
// that rewrote apps/ on disk. It is pure so the decision table can be tested
// without any process on the machine.
//
// wasRunning is sampled before the operation starts. Replacing apps/<app>
// crashes the werkzeug reloader inside `bench serve`, and honcho exits as soon
// as one of its children dies — so a bench that was running dev mode can be
// gone by the time we look. Restarting is impossible then (there is no process
// to pkill); it has to be started.
func devServerAction(runningNow, wasRunning, prodRunning bool) string {
	switch {
	case runningNow:
		return devActionRestart
	case wasRunning:
		return devActionStart
	case prodRunning:
		return devActionWarn
	default:
		return devActionNone
	}
}

// maybeRestartDevServer brings the web server back in line with the files on
// disk. devWasRunning must be the value bench.IsDevServerRunning() returned
// before the operation began. Silent when nothing was running either side.
func maybeRestartDevServer(ctx context.Context, devWasRunning bool) {
	runningNow := bench.IsDevServerRunning()
	prodRunning := false
	if !runningNow {
		prodRunning = bench.IsProdWebServerRunning()
	}

	switch devServerAction(runningNow, devWasRunning, prodRunning) {
	case devActionRestart:
		var restarted bool
		var restartErr error
		_ = runWithSpinner("Restarting dev server…", func() {
			restarted, restartErr = bench.RestartDevServerIfRunning(ctx)
		})
		switch {
		case restartErr != nil:
			errlog.Logf("restart dev server: %v", restartErr)
			fmt.Fprintf(os.Stdout, "%s Could not restart the dev server: %v\n", ui.Warn.Render("!"), restartErr)
		case restarted:
			fmt.Fprintln(os.Stdout, ui.Success.Render("✓")+" Dev server restarted.")
		case devWasRunning:
			// Died between our sample and the restart's own check: start it.
			if err := bench.StartDevServer(ctx); err != nil {
				errlog.Logf("start dev server: %v", err)
				fmt.Fprintf(os.Stdout, "%s The update stopped the dev server and it could not be started again: %v\n", ui.Warn.Render("!"), err)
			} else {
				fmt.Fprintln(os.Stdout, ui.Success.Render("✓")+" Dev server was stopped by the update — started again.")
			}
		}
	case devActionStart:
		var startErr error
		_ = runWithSpinner("Starting dev server…", func() {
			startErr = bench.StartDevServer(ctx)
		})
		if startErr != nil {
			errlog.Logf("start dev server: %v", startErr)
			fmt.Fprintf(os.Stdout, "%s The update stopped the dev server and it could not be started again: %v\n", ui.Warn.Render("!"), startErr)
		} else {
			fmt.Fprintln(os.Stdout, ui.Success.Render("✓")+" Dev server was stopped by the update — started again.")
		}
	case devActionWarn:
		fmt.Fprintln(os.Stdout, ui.Warn.Render("!")+" Restart the bench services to apply changes.")
	}
}

// indexByName builds a name → App lookup map.
func indexByName(list []apps.App) map[string]apps.App {
	m := make(map[string]apps.App, len(list))
	for _, a := range list {
		m[a.Name] = a
	}
	return m
}

type installResult struct {
	name string
	err  error
}

// printSummary prints success/failure counts and any failed app names.
// It returns the number of failed apps so callers can exit non-zero.
func printSummary(results []installResult) int {
	fmt.Fprintln(os.Stdout)
	successes, failures := 0, 0
	for _, r := range results {
		if r.err == nil {
			successes++
		} else {
			failures++
		}
	}
	if failures == 0 {
		fmt.Fprintln(os.Stdout, ui.Success.Render(fmt.Sprintf("Done — %d app(s) processed successfully.", successes)))
	} else {
		fmt.Fprintln(os.Stdout, ui.Bold.Render(fmt.Sprintf("%d succeeded, %d failed:", successes, failures)))
		for _, r := range results {
			if r.err != nil {
				fmt.Fprintf(os.Stdout, "  %s %s — %v\n", ui.Failure.Render("✗"), r.name, r.err)
			}
		}
	}
	return failures
}

// summaryError converts a failure count into the error returned by the runners,
// so scripted/CI invocations exit non-zero when at least one app failed.
func summaryError(failures, total int) error {
	if failures == 0 {
		return nil
	}
	return fmt.Errorf("%d of %d app(s) failed", failures, total)
}
