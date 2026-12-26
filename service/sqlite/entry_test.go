package sqlite

import (
	"testing"

	"github.com/imagvfx/forge"
)

func TestAddEntryPredefinedSubEntries(t *testing.T) {
	db, ctx := revertTestDB(t)
	for _, typ := range []string{"part", "part.ani", "version", "elem"} {
		err := AddEntryType(db, ctx, typ)
		if err != nil {
			t.Fatal(err)
		}
	}
	defs := []forge.Default{
		{Name: ".sub_entry_types", Type: "text", Value: "part, version"},
		{Name: ".predefined_sub_entries", Type: "text", Value: "*:part.ani, main:part"},
	}
	for _, d := range defs {
		d.EntryType = "shot"
		d.Category = "property"
		err := AddDefault(db, ctx, &d)
		if err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		path    string
		typ     string
		wantErr bool
	}{
		{path: "/a/ani", typ: "part"},
		{path: "/a/v001", typ: "version"},
		{path: "/a/any", typ: "elem"},
		{path: "/a/main", typ: "version", wantErr: true},
	}
	for _, c := range cases {
		err := AddEntry(db, ctx, &forge.Entry{Path: c.path, Type: c.typ})
		if (err != nil) != c.wantErr {
			t.Errorf("%v as %v: got error %v, want error %v", c.path, c.typ, err, c.wantErr)
		}
	}
}
