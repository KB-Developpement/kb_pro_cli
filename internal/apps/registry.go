package apps

// App represents a predefined KB-Developpement Frappe app.
type App struct {
	// Name is the license/download identifier (the JWT allowed_apps value) and,
	// in Phase 0, also the Frappe app name used for bench install-app and the
	// GitHub repository name.
	Name string
	// URL is the HTTPS git clone URL used for bench get-app.
	URL string
	// Tier is informational metadata: "standard" or "full".
	// The authoritative allowed_apps list comes from the license JWT, not this field.
	Tier string
	// Line is the release line this build installs (the kb_frappe major the
	// app's releases target). It is explicit, mirrored in the server's
	// app_lines, and never derived from an app's own semver. Zero means "no
	// line": downloads for such a row are refused before any HTTP request.
	Line int
	// Package is the Python/Frappe app name. Phase 0 defaults it to Name.
	Package string
	// Directory is the apps/<directory> folder. Phase 0 defaults it to Name.
	Directory string
	// Repo is the GitHub repository name when it differs from Name.
	Repo string
	// Title is the name shown to people; empty means Name.
	Title string
	// Aliases are older license identifiers of the same app (HR2025 for
	// kb_rh). A license that holds one covers the app.
	Aliases []string
}

// row builds a registry row with the Phase 0 defaults: line 1, and package and
// directory equal to the app name.
func row(name, tier string) App {
	return App{
		Name:      name,
		URL:       "https://github.com/KB-Developpement/" + name,
		Tier:      tier,
		Line:      1,
		Package:   name,
		Directory: name,
	}
}

// LicenseID is the identifier used in the license token and in /download/{app}.
func (a App) LicenseID() string { return a.Name }

// Repository is the GitHub repository name under the KB-Developpement org:
// Repo when the catalogue names one, otherwise Name.
func (a App) Repository() string {
	if a.Repo != "" {
		return a.Repo
	}
	return a.Name
}

// PackageName is the Python/Frappe app name, defaulting to Name.
func (a App) PackageName() string {
	if a.Package != "" {
		return a.Package
	}
	return a.Name
}

// Dir is the apps/<directory> folder name, defaulting to Name.
func (a App) Dir() string {
	if a.Directory != "" {
		return a.Directory
	}
	return a.Name
}

// aliased is row plus the app's older license identifiers.
func aliased(name, tier string, aliases ...string) App {
	a := row(name, tier)
	a.Aliases = aliases
	return a
}

// Builtin returns the app list compiled into this build. It is what kb uses
// until the license server's catalogue has been read once (see catalog.go):
// from then on the server's list replaces it, so a new app needs no kb
// release.
func Builtin() []App {
	return []App{
		row("kb_pro", "standard"),
		row("kb_compta", "standard"),
		row("kb_cheque", "standard"),
		row("kb_facilite", "standard"),
		row("kb_print", "standard"),
		aliased("kb_rh", "full", "HR2025"),
		row("kb_distri", "full"),
		row("kb_commercial", "full"),
		aliased("kb_impexp", "full", "AchatsExtern"),
		row("kb_lending", "full"),
	}
}

// All is the list of KB-Developpement apps available for installation: the
// built-in list, replaced by the license server's catalogue once it is known
// (Use).
var All = Builtin()

// Framework is the internal identity of the KB Frappe fork: license id
// kb_frappe, installed as directory and package "frappe", release line 1. It
// is used only for receipts, adopt and init-kb-frappe. It is deliberately NOT
// part of All, so upgrade, --all and every picker behave as before.
var Framework = App{
	Name:      "kb_frappe",
	URL:       "https://github.com/KB-Developpement/kb_frappe",
	Tier:      "standard",
	Line:      1,
	Package:   "frappe",
	Directory: "frappe",
}

// ByName returns the registry row (or the framework identity) for a license
// id. An older identifier finds the app it names today.
func ByName(name string) (App, bool) {
	name = Canon(name)
	for _, a := range All {
		if a.Name == name {
			return a, true
		}
	}
	if name == Framework.Name {
		return Framework, true
	}
	return App{}, false
}

// ByDirectory returns the registry row (or the framework identity) installed in
// apps/<dir>.
func ByDirectory(dir string) (App, bool) {
	for _, a := range All {
		if a.Dir() == dir {
			return a, true
		}
	}
	if dir == Framework.Dir() {
		return Framework, true
	}
	return App{}, false
}
