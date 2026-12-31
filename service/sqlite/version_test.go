package sqlite

import (
	"context"
	"database/sql"
	"path"
	"sort"
	"strings"
	"testing"

	"github.com/imagvfx/forge"
)

const testVersionType = "shot_version"

// versionTestDB lets the shot /a have versions.
func versionTestDB(t *testing.T) (*sql.DB, context.Context) {
	db, ctx := revertTestDB(t)
	err := AddEntryType(db, ctx, testVersionType)
	if err != nil {
		t.Fatal(err)
	}
	defs := []forge.Default{
		{EntryType: "shot", Name: "version", Type: "text"},
		{EntryType: "shot", Name: "status", Type: "text"},
		{EntryType: testVersionType, Name: "status", Type: "text", Value: "ready"},
		{EntryType: testVersionType, Name: "note", Type: "text"},
		{EntryType: testVersionType, Name: "due", Type: "date"},
	}
	for _, d := range defs {
		d.Category = "property"
		err := AddDefault(db, ctx, &d)
		if err != nil {
			t.Fatal(err)
		}
	}
	err = AddGlobal(db, ctx, &forge.Global{EntryType: "shot", Name: "version_type", Type: "text", Value: testVersionType})
	if err != nil {
		t.Fatal(err)
	}
	err = AddGlobal(db, ctx, &forge.Global{EntryType: "shot", Name: "version_properties", Type: "text", Value: "status note due"})
	if err != nil {
		t.Fatal(err)
	}
	return db, ctx
}

// addVersions adds versions, and makes each of them the current one.
func addVersions(t *testing.T, db *sql.DB, ctx context.Context, paths ...string) {
	t.Helper()
	for _, p := range paths {
		err := AddEntry(db, ctx, &forge.Entry{Path: p, Type: testVersionType})
		if err != nil {
			t.Fatal(err)
		}
		err = updateVersionProp(db, ctx, path.Dir(p), "version", path.Base(p))
		if err != nil {
			t.Fatal(err)
		}
	}
}

func updateVersionProp(db *sql.DB, ctx context.Context, path, name, val string) error {
	return UpdateProperty(db, ctx, forge.PropertyUpdater{EntryPath: path, Name: name, Value: &val})
}

func TestAddVersion(t *testing.T) {
	db, ctx := versionTestDB(t)
	add := func(path string) {
		t.Helper()
		err := AddEntry(db, ctx, &forge.Entry{Path: path, Type: testVersionType})
		if err != nil {
			t.Fatal(err)
		}
	}
	own := map[string]string{"version": "", "status": "wip", "note": "own"}
	setProps(t, db, ctx, "own", []string{"/a"}, map[string]string{"status": "wip", "note": "own"})
	// A version starts from its own defaults, and the entry does not change.
	add("/a/v002")
	checkProps(t, db, ctx, "/a", own)
	checkProps(t, db, ctx, "/a/v002", map[string]string{"status": "ready", "note": ""})
	setProps(t, db, ctx, "fill", []string{"/a/v002"}, map[string]string{"note": "two"})
	checkProps(t, db, ctx, "/a", own)
	// The entry takes all of the values when it becomes current.
	setProps(t, db, ctx, "first", []string{"/a"}, map[string]string{"version": "v002"})
	checkProps(t, db, ctx, "/a", map[string]string{"version": "v002", "status": "ready", "note": "two"})
	add("/a/v010")
	add("/a/v003")
	add("/a/v004")
	setProps(t, db, ctx, "back", []string{"/a"}, map[string]string{"version": "v002"})
	vers, err := EntryVersions(db, ctx, "/a")
	if err != nil {
		t.Fatal(err)
	}
	got := ""
	for _, v := range vers {
		got += v.Name() + " "
	}
	if got != "v002 v003 v004 v010 " {
		t.Errorf("got versions %v", got)
	}
}

func TestVersionProperties(t *testing.T) {
	db, ctx := versionTestDB(t)
	addVersions(t, db, ctx, "/a/v1", "/a/v2")
	setProps(t, db, ctx, "v1", []string{"/a/v1"}, map[string]string{"note": "one", "due": "2026/01/01"})
	checkProps(t, db, ctx, "/a", map[string]string{"note": "", "due": ""})
	// A change of the entry or its current version goes to both.
	setProps(t, db, ctx, "ver", []string{"/a/v2"}, map[string]string{"note": "ver"})
	checkProps(t, db, ctx, "/a", map[string]string{"note": "ver"})
	setProps(t, db, ctx, "ent", []string{"/a"}, map[string]string{"note": "ent"})
	checkProps(t, db, ctx, "/a/v2", map[string]string{"note": "ent"})
	checkProps(t, db, ctx, "/a", map[string]string{"note": "ent"})
	setProps(t, db, ctx, "back", []string{"/a"}, map[string]string{"version": "v1"})
	checkProps(t, db, ctx, "/a", map[string]string{"note": "one", "due": "2026/01/01"})
	checkProps(t, db, ctx, "/a/v2", map[string]string{"note": "ent", "due": ""})
}

func TestDeleteCurrentVersion(t *testing.T) {
	db, ctx := versionTestDB(t)
	addVersions(t, db, ctx, "/a/v1", "/a/v2")
	setProps(t, db, ctx, "two", []string{"/a"}, map[string]string{"note": "two"})
	err := DeleteEntry(db, ctx, "/a/v2")
	if err != nil {
		t.Fatal(err)
	}
	// The entry keeps the values, and works as one without versions.
	checkProps(t, db, ctx, "/a", map[string]string{"version": "v2", "note": "two"})
	setProps(t, db, ctx, "own", []string{"/a"}, map[string]string{"note": "own"})
	checkProps(t, db, ctx, "/a", map[string]string{"note": "own"})
	checkProps(t, db, ctx, "/a/v1", map[string]string{"note": ""})
}

func TestInvalidVersion(t *testing.T) {
	db, ctx := versionTestDB(t)
	addVersions(t, db, ctx, "/a/v1", "/a/v2")
	for _, v := range []string{"v3", ".", "..", "../b", "/a/v2"} {
		err := updateVersionProp(db, ctx, "/a", "version", v)
		if err == nil {
			t.Errorf("%v: want error", v)
		}
	}
	err := DeleteEntryRecursive(db, ctx, "/a")
	if err != nil {
		t.Errorf("delete an entry with versions: %v", err)
	}
}

func TestSubmitVersion(t *testing.T) {
	db, ctx := versionTestDB(t)
	val := func(s string) *string { return &s }
	err := SubmitVersion(db, ctx, "/a", "v1", []forge.PropertyUpdater{{Name: "note", Value: val("one")}, {Name: "frames", Value: val("10")}})
	if err != nil {
		t.Fatal(err)
	}
	err = SubmitVersion(db, forge.ContextWithContextID(ctx, "v2"), "/a", "v2", []forge.PropertyUpdater{{Name: "note", Value: val("two")}, {Name: "frames", Value: val("20")}})
	if err != nil {
		t.Fatal(err)
	}
	checkProps(t, db, ctx, "/a", map[string]string{"version": "v2", "note": "two", "status": "ready", "frames": "20"})
	checkProps(t, db, ctx, "/a/v2", map[string]string{"note": "two", "status": "ready"})
	checkProps(t, db, ctx, "/a/v1", map[string]string{"note": "one", "status": "ready"})
	// The entry takes the note once, without an empty one before it.
	logs, err := ContextLogs(db, ctx, "v2")
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0)
	for _, l := range logs {
		if l.EntryPath == "/a" && l.Name == "note" {
			got = append(got, l.Action+":"+l.Value)
		}
	}
	if strings.Join(got, " ") != "copy:two" {
		t.Errorf("got note logs %q", got)
	}
}

// TestSubmitVersionError checks that a failed submit changes nothing.
func TestSubmitVersionError(t *testing.T) {
	val := func(s string) *string { return &s }
	cases := []struct {
		label, path, version string
		upds                 []forge.PropertyUpdater
		want                 string
	}{
		{"existing version", "/a", "v1", []forge.PropertyUpdater{{Name: "note", Value: val("new")}, {Name: "frames", Value: val("20")}}, "entry exists"},
		{"bad value of the entry", "/a", "v2", []forge.PropertyUpdater{{Name: "note", Value: val("new")}, {Name: "frames", Value: val("x")}}, "/a frames"},
		{"bad value of the version", "/a", "v2", []forge.PropertyUpdater{{Name: "frames", Value: val("20")}, {Name: "due", Value: val("x")}}, "/a/v2 due"},
		{"unknown property", "/a", "v2", []forge.PropertyUpdater{{Name: "note", Value: val("new")}, {Name: "unknown", Value: val("x")}}, "/a unknown"},
		{"no version name", "/a", "", []forge.PropertyUpdater{{Name: "note", Value: val("new")}}, "version name not specified"},
		{"version of another version", "/a", "v1/v2", []forge.PropertyUpdater{{Name: "frames", Value: val("20")}}, "invalid version name"},
		{"no version type", "/a/v1", "v2", []forge.PropertyUpdater{{Name: "note", Value: val("new")}}, "does not use versions"},
	}
	for _, c := range cases {
		t.Run(c.label, func(t *testing.T) {
			db, ctx := versionTestDB(t)
			err := SubmitVersion(db, ctx, "/a", "v1", []forge.PropertyUpdater{{Name: "note", Value: val("one")}, {Name: "frames", Value: val("10")}})
			if err != nil {
				t.Fatal(err)
			}
			err = SubmitVersion(db, ctx, c.path, c.version, c.upds)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got error %v, want %q", err, c.want)
			}
			checkProps(t, db, ctx, "/a", map[string]string{"version": "v1", "note": "one", "frames": "10"})
			checkProps(t, db, ctx, "/a/v1", map[string]string{"note": "one"})
			vers, err := EntryVersions(db, ctx, "/a")
			if err != nil {
				t.Fatal(err)
			}
			if len(vers) != 1 {
				t.Errorf("got %v versions, want 1", len(vers))
			}
		})
	}
}

func TestNoVersionType(t *testing.T) {
	db, ctx := versionTestDB(t)
	err := DeleteGlobal(db, ctx, "shot", "version_type")
	if err != nil {
		t.Fatal(err)
	}
	setProps(t, db, ctx, "own", []string{"/a"}, map[string]string{"version": "any text", "note": "own"})
	checkProps(t, db, ctx, "/a", map[string]string{"version": "any text", "note": "own"})
}

func TestVersionPropertyType(t *testing.T) {
	cases := []struct {
		typ, one, two string
		invalid       bool
	}{
		{typ: "text", one: "a\nb", two: "c"},
		{typ: "int", one: "1", two: "2"},
		{typ: "date", one: "2026/01/01", two: "2026/02/02"},
		{typ: "timecode", one: "01:00:00:00", two: "02:00:00:00"},
		{typ: "user", one: "admin@x.com", two: "bob@x.com"},
		{typ: "search", one: "shots|type=shot", two: "notes|note=x"},
		{typ: "tag", one: "+a", invalid: true},
		{typ: "entry_link", one: "+/b", invalid: true},
		{typ: "entry_path", one: "/b", invalid: true},
		{typ: "entry_name", one: "/b", invalid: true},
	}
	for _, c := range cases {
		t.Run(c.typ, func(t *testing.T) {
			db, ctx := versionTestDB(t)
			for _, entType := range []string{"shot", testVersionType} {
				err := AddDefault(db, ctx, &forge.Default{EntryType: entType, Category: "property", Name: "value", Type: c.typ})
				if err != nil {
					t.Fatal(err)
				}
			}
			addVersions(t, db, ctx, "/a/v1", "/a/v2")
			val := "value"
			err := UpdateGlobal(db, ctx, forge.GlobalUpdater{EntryType: "shot", Name: "version_properties", Value: &val})
			if err != nil {
				t.Fatal(err)
			}
			err = updateVersionProp(db, ctx, "/a", "value", c.one)
			if c.invalid {
				if err == nil || !strings.Contains(err.Error(), "cannot be a version property") {
					t.Errorf("got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			checkProps(t, db, ctx, "/a/v2", map[string]string{"value": c.one})
			setProps(t, db, ctx, "past", []string{"/a/v1"}, map[string]string{"value": c.two})
			checkProps(t, db, ctx, "/a", map[string]string{"value": c.one})
			setProps(t, db, ctx, "switch", []string{"/a"}, map[string]string{"version": "v1"})
			checkProps(t, db, ctx, "/a", map[string]string{"value": c.two})
		})
	}
}

func TestRevertVersion(t *testing.T) {
	db, ctx := versionTestDB(t)
	revert := func(rev forge.Reverter) error {
		_, err := Revert(db, forge.ContextWithContextID(ctx, "revert "+rev.ContextID), rev, false)
		return err
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	addVersions(t, db, ctx, "/a/v1")
	setProps(t, db, ctx, "one", []string{"/a"}, map[string]string{"note": "one"})
	setProps(t, db, ctx, "sub", []string{"/a/v1"}, map[string]string{"note": "sub"})
	setProps(t, db, ctx, "sub2", []string{"/a/v1"}, map[string]string{"note": "sub2"})
	addVersions(t, db, ctx, "/a/v2")
	setProps(t, db, ctx, "two", []string{"/a"}, map[string]string{"note": "two"})
	setProps(t, db, ctx, "back", []string{"/a"}, map[string]string{"version": "v1"})
	setProps(t, db, ctx, "forth", []string{"/a"}, map[string]string{"version": "v2"})
	// An old change of v1 should not reach v2, even when it is reverted from the entry.
	must(revert(forge.Reverter{ContextID: "sub2"}))
	checkProps(t, db, ctx, "/a/v1", map[string]string{"note": "sub"})
	checkProps(t, db, ctx, "/a", map[string]string{"note": "two"})
	must(revert(forge.Reverter{ContextID: "sub", EntryPath: "/a/v1", Category: "property", Name: "note"}))
	checkProps(t, db, ctx, "/a/v1", map[string]string{"note": "one"})
	checkProps(t, db, ctx, "/a", map[string]string{"note": "two"})
	for _, id := range []string{"sub", "back"} {
		if revert(forge.Reverter{ContextID: id, EntryPath: "/a", Category: "property", Name: "note"}) == nil {
			t.Errorf("%v: a copied value is reverted", id)
		}
	}
	// It takes what v1 has now, not what it had.
	must(revert(forge.Reverter{ContextID: "forth"}))
	checkProps(t, db, ctx, "/a", map[string]string{"version": "v1", "note": "one"})
	checkProps(t, db, ctx, "/a/v2", map[string]string{"note": "two"})
}

func TestSortVersions(t *testing.T) {
	vers := make([]*forge.Entry, 0)
	for _, n := range []string{"v1", "v10", "final", "v2", "v11"} {
		vers = append(vers, &forge.Entry{Path: "/a/" + n})
	}
	sortVersions(vers)
	got := ""
	for _, v := range vers {
		got += v.Name() + " "
	}
	if got != "v1 v2 v10 final v11 " {
		t.Errorf("got %v", got)
	}
}

func TestSearchHiddenType(t *testing.T) {
	db, ctx := versionTestDB(t)
	setProps(t, db, ctx, "own", []string{"/a"}, map[string]string{"status": "ready"})
	addVersions(t, db, ctx, "/a/v1", "/a/v2")
	setProps(t, db, ctx, "old", []string{"/a/v1"}, map[string]string{"status": "retake"})
	err := AddGlobal(db, ctx, &forge.Global{EntryType: testVersionType, Name: "hidden", Type: "text", Value: "1"})
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"status=ready":                                  "/a",
		"status=retake":                                 "",
		"type=shot_version":                             "/a/v1 /a/v2",
		"type=shot_version status=retake":               "/a/v1",
		"*.status=retake":                               "",
		"*.status=retake *.type=shot_version type=shot": "/a",
		"type=shot_version status!=retake":              "/a/v2",
		"type!=shot":                                    "/",
		"(sub).status=retake":                           "",
		"(sub).type=shot_version type=shot":             "/a",
		"v*.status=retake":                              "",
		"v1.status=retake":                              "/a",
	}
	for q, want := range cases {
		ents, err := SearchEntries(db, ctx, forge.EntrySearcher{SearchRoot: "/", Keywords: strings.Fields(q)})
		if err != nil {
			t.Fatalf("%v: %v", q, err)
		}
		paths := make([]string, 0)
		for _, e := range ents {
			paths = append(paths, e.Path)
		}
		sort.Strings(paths)
		got := strings.Join(paths, " ")
		if got != want {
			t.Errorf("%v: got %q, want %q", q, got, want)
		}
	}
}
