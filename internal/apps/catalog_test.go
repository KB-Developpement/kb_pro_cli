package apps

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func entry(id string) CatalogEntry {
	return CatalogEntry{App: id, Title: id, Tier: "full", Repository: id, Package: id, Directory: id, Aliases: []string{}}
}

func TestBuiltinNamesTheRenamedApps(t *testing.T) {
	names := map[string]App{}
	for _, a := range Builtin() {
		names[a.Name] = a
	}
	for _, want := range []string{"kb_rh", "kb_impexp", "kb_lending"} {
		if _, ok := names[want]; !ok {
			t.Errorf("built-in list lacks %s", want)
		}
	}
	for _, old := range []string{"HR2025", "AchatsExtern"} {
		if _, ok := names[old]; ok {
			t.Errorf("%s is an older name, not a row", old)
		}
	}
	if a, ok := ByName("HR2025"); !ok || a.Name != "kb_rh" {
		t.Errorf("ByName(HR2025) = %+v, %t", a, ok)
	}
	if Canon("AchatsExtern") != "kb_impexp" || Canon("kb_pro") != "kb_pro" || Canon("nope") != "nope" {
		t.Error("Canon")
	}
}

func TestFromCatalog(t *testing.T) {
	fw := entry("kb_frappe")
	fw.Package, fw.Directory, fw.Framework = "frappe", "frappe", true
	renamed := entry("kb_new")
	renamed.Repository, renamed.Aliases, renamed.Line = "kb_new_repo", []string{"OldNew"}, 7
	other := entry("kb_other")
	other.Package = "other_pkg"
	trick := entry("kb_trick")
	trick.Directory, trick.Package = "frappe", "frappe"
	bad := entry("../x")
	twice := entry("kb_pro")

	rows, skipped := FromCatalog([]CatalogEntry{fw, entry("kb_pro"), renamed, other, trick, bad, twice})
	var names []string
	for _, r := range rows {
		names = append(names, r.Name)
	}
	if want := []string{"kb_pro", "kb_new"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("rows = %v, want %v (skipped %v)", names, want, skipped)
	}
	n := rows[1]
	if n.Repository() != "kb_new_repo" || n.PackageName() != "kb_new" || n.Dir() != "kb_new" || n.Line != 1 ||
		n.URL != "https://github.com/KB-Developpement/kb_new_repo" || !reflect.DeepEqual(n.Aliases, []string{"OldNew"}) {
		t.Errorf("kb_new = %+v (the line is this build's, never the server's)", n)
	}
	if len(skipped) != 4 {
		t.Errorf("skipped = %v", skipped)
	}
	joined := strings.Join(skipped, "\n")
	for _, want := range []string{"kb_other", "kb_trick", "not a valid identifier", "listed twice"} {
		if !strings.Contains(joined, want) {
			t.Errorf("skipped lacks %q: %v", want, skipped)
		}
	}
}

func TestFromCatalogRefusesAliasThatIsAnApp(t *testing.T) {
	a := entry("kb_a")
	a.Aliases = []string{"kb_b"}
	rows, skipped := FromCatalog([]CatalogEntry{a, entry("kb_b")})
	// kb_b is refused as "listed twice": its name is already kb_a's older name.
	if len(rows) != 1 || rows[0].Name != "kb_a" || len(skipped) != 1 {
		t.Fatalf("rows = %+v, skipped = %v", rows, skipped)
	}
}

func TestUseAndCanon(t *testing.T) {
	saved := All
	defer func() { All = saved }()
	e := entry("kb_new")
	e.Aliases = []string{"OldNew"}
	rows, _ := FromCatalog([]CatalogEntry{entry("kb_pro"), e})
	Use(rows)
	if len(All) != 2 || Canon("OldNew") != "kb_new" {
		t.Fatalf("All = %+v", All)
	}
	if _, ok := ByName("OldNew"); !ok {
		t.Error("ByName must find an app by its older name")
	}
	Use(nil)
	if len(All) != 2 {
		t.Error("an empty list must not replace the app list")
	}
}

func TestCatalogCache(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	if err := SaveCatalog(dir, "https://a", []CatalogEntry{entry("kb_pro")}, now); err != nil {
		t.Fatal(err)
	}
	got, at, ok := LoadCatalog(dir, "https://a")
	if !ok || len(got) != 1 || got[0].App != "kb_pro" || !at.Equal(now) {
		t.Fatalf("load = %v %v %t", got, at, ok)
	}
	if _, _, ok := LoadCatalog(dir, "https://b"); ok {
		t.Error("a catalogue saved for another license server must not be used")
	}
	if _, _, ok := LoadCatalog(t.TempDir(), "https://a"); ok {
		t.Error("no file, no catalogue")
	}
	if err := SaveCatalog(dir, "https://a", nil, now); err == nil {
		t.Error("an empty catalogue must not be saved")
	}
}
