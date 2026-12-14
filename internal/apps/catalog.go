package apps

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// CatalogEntry is one app of the license server's catalogue, as GET /apps
// sends it under "catalog".
type CatalogEntry struct {
	App        string   `json:"app"`
	Title      string   `json:"title"`
	Tier       string   `json:"tier"`
	Repository string   `json:"repository"`
	Package    string   `json:"package"`
	Directory  string   `json:"directory"`
	Aliases    []string `json:"aliases"`
	Line       int      `json:"line"`
	Framework  bool     `json:"framework"`
	Licensed   bool     `json:"licensed"`
}

var (
	catalogIDRE   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	catalogNameRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)
)

// FromCatalog turns the server's catalogue into registry rows. It returns the
// rows and, for every entry it leaves out, why.
//
// The framework entry is left out silently: kb keeps its own identity for it
// (Framework). An entry is refused when a field is malformed, when its
// directory or package is "frappe", when it repeats an identifier, package or
// directory already taken, or when package or directory differ from the
// identifier: the pickers of this kb address an app by one name, so such an
// app needs a kb that knows it.
func FromCatalog(entries []CatalogEntry) (rows []App, skipped []string) {
	ids, taken := map[string]bool{}, map[string]bool{Framework.Name: true}
	for _, e := range entries {
		if e.Framework || e.App == Framework.Name {
			continue
		}
		refuse := func(why string) { skipped = append(skipped, fmt.Sprintf("%s: %s", e.App, why)) }
		switch {
		case !catalogIDRE.MatchString(e.App):
			skipped = append(skipped, fmt.Sprintf("%q: not a valid identifier", e.App))
			continue
		case !catalogNameRE.MatchString(e.Package) || !catalogNameRE.MatchString(e.Directory):
			refuse("package or directory is malformed")
			continue
		case !catalogIDRE.MatchString(e.Repository):
			refuse("repository is malformed")
			continue
		case e.Package == "frappe" || e.Directory == "frappe":
			refuse("package and directory \"frappe\" belong to the framework")
			continue
		case e.Package != e.App || e.Directory != e.App:
			refuse("its package or directory differs from its identifier, which this kb does not handle")
			continue
		case e.Tier != "standard" && e.Tier != "full":
			refuse("unknown tier")
			continue
		case taken[e.App]:
			refuse("listed twice")
			continue
		}
		a := row(e.App, e.Tier)
		a.Title = e.Title
		if e.Repository != e.App {
			a.Repo = e.Repository
			a.URL = "https://github.com/KB-Developpement/" + e.Repository
		}
		// e.Line (the server's default line) is not used: the line kb installs
		// is the one this build targets, never the server's current default.
		bad := false
		for _, al := range e.Aliases {
			if !catalogIDRE.MatchString(al) || taken[al] || ids[al] {
				bad = true
			}
		}
		if bad {
			refuse("an older name is malformed or already used")
			continue
		}
		for _, al := range e.Aliases {
			taken[al] = true
		}
		a.Aliases = append([]string(nil), e.Aliases...)
		taken[e.App], ids[e.App] = true, true
		rows = append(rows, a)
	}
	// An alias declared before the app whose identifier it reuses.
	for _, a := range rows {
		for _, al := range a.Aliases {
			if ids[al] {
				return nil, append(skipped, fmt.Sprintf("%s: older name %s is another app's identifier", a.Name, al))
			}
		}
	}
	return rows, skipped
}

// Use replaces All with rows. An empty list is ignored: kb never ends up with
// no app at all because of a bad answer.
func Use(rows []App) {
	if len(rows) > 0 {
		All = rows
	}
}

// Canon returns the current identifier of a license id: an older name gives
// the app it names today, anything else is returned unchanged.
func Canon(id string) string {
	for _, a := range All {
		for _, al := range a.Aliases {
			if al == id {
				return a.Name
			}
		}
	}
	return id
}

// catalogFile is the cached catalogue, next to the license files.
const catalogFile = "catalog.json"

// catalogCache is the stored form.
type catalogCache struct {
	FetchedAt time.Time      `json:"fetched_at"`
	Server    string         `json:"server"`
	Catalog   []CatalogEntry `json:"catalog"`
}

// SaveCatalog stores the server's catalogue in dir (0600, replaced in one
// step).
func SaveCatalog(dir, server string, entries []CatalogEntry, now time.Time) error {
	if len(entries) == 0 {
		return errors.New("empty catalogue")
	}
	data, err := json.MarshalIndent(catalogCache{FetchedAt: now.UTC(), Server: server, Catalog: entries}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".catalog-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, catalogFile))
}

// LoadCatalog reads the cached catalogue of dir written for server. ok is
// false when there is none, when it was written for another license server or
// when it cannot be read; kb then keeps the list it has.
func LoadCatalog(dir, server string) (entries []CatalogEntry, fetchedAt time.Time, ok bool) {
	data, err := os.ReadFile(filepath.Join(dir, catalogFile))
	if err != nil {
		return nil, time.Time{}, false
	}
	var c catalogCache
	if err := json.Unmarshal(data, &c); err != nil || len(c.Catalog) == 0 || c.Server != server {
		return nil, time.Time{}, false
	}
	return c.Catalog, c.FetchedAt, true
}
