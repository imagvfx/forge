package sqlite

import (
	"errors"
	"strings"
	"testing"

	"github.com/imagvfx/forge"
)

func TestUpdateProperties(t *testing.T) {
	db, ctx := revertTestDB(t)
	upd := func(pth, name, value string) forge.PropertyUpdater {
		return forge.PropertyUpdater{EntryPath: pth, Name: name, Value: &value}
	}
	err := UpdateProperties(db, ctx, []forge.PropertyUpdater{upd("/a", "note", "n1"), upd("/a", "frames", "10"), upd("/b", "note", "b1")})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"note": "n1", "frames": "10"}
	checkProps(t, db, ctx, "/a", want)
	checkProps(t, db, ctx, "/b", map[string]string{"note": "b1"})
	fails := []struct {
		label string
		last  forge.PropertyUpdater
		err   string
	}{
		{"bad value", upd("/a", "frames", "x"), "/a frames: "},
		{"unknown property", upd("/a", "nope", "x"), "/a nope: "},
		{"empty name", upd("/a", "", "x"), "name not specified"},
		{"bad value of other entry", upd("/b", "frames", "x"), "/b frames: "},
		{"empty path", upd("", "note", "x"), "path not specified"},
	}
	for _, f := range fails {
		err := UpdateProperties(db, ctx, []forge.PropertyUpdater{upd("/a", "note", "n2"), f.last})
		if err == nil || !strings.Contains(err.Error(), f.err) {
			t.Errorf("%v: got error %v, want %q", f.label, err, f.err)
		}
		checkProps(t, db, ctx, "/a", want)
	}
	bob := forge.ContextWithUserName(ctx, "bob@x.com")
	err = UpdateProperties(db, bob, []forge.PropertyUpdater{upd("/a", "note", "n2")})
	var notFound *forge.NotFoundError
	if !errors.As(err, &notFound) {
		t.Errorf("hidden entry: got %v, want NotFoundError", err)
	}
}

// TestUpdatePropertyCopyPathRemap checks that a text value is saved with
// the path mapping of the user reversed.
func TestUpdatePropertyCopyPathRemap(t *testing.T) {
	db, ctx := revertTestDB(t)
	user := forge.UserNameFromContext(ctx)
	cases := []struct {
		remap string
		value string
		want  string
	}{
		{remap: "", value: "/mnt/a\n/other", want: "/mnt/a\n/other"},
		{remap: ";", value: "/mnt/a\n/other", want: "/mnt/a\n/other"},
		{remap: "/data;/mnt", value: "/mnt/a\n/other", want: "/data/a\n/other"},
	}
	for _, c := range cases {
		err := UpdateUserSetting(db, ctx, forge.UserSettingUpdater{User: user, Key: "copy_path_remap", Value: c.remap})
		if err != nil {
			t.Fatal(err)
		}
		err = UpdateProperty(db, ctx, forge.PropertyUpdater{EntryPath: "/a", Name: "note", Value: &c.value})
		if err != nil {
			t.Fatal(err)
		}
		checkProps(t, db, ctx, "/a", map[string]string{"note": c.want})
	}
}
