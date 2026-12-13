package main

import (
	"slices"
	"testing"

	"github.com/imagvfx/forge"
	"github.com/imagvfx/forge/service/sqlite"
)

func TestReadSubEntries(t *testing.T) {
	db, err := testDB(t)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := adminContext()
	err = sqlite.AddUser(db, ctx, &forge.User{Name: "admin@imagvfx.com"})
	if err != nil {
		t.Fatal(err)
	}
	for _, typ := range []string{"show", "shot", "part"} {
		err = sqlite.AddEntryType(db, ctx, typ)
		if err != nil {
			t.Fatal(err)
		}
	}
	ents := []*forge.Entry{
		{Path: "/p", Type: "show"},
		{Path: "/p/s1", Type: "shot"},
		{Path: "/p/s1/comp", Type: "part"},
		{Path: "/p/s1/comp/fix", Type: "part"},
		{Path: "/p/s1/note", Type: "shot"},
		{Path: "/p/s2", Type: "shot"},
		{Path: "/p/s2/comp", Type: "part"},
	}
	for _, e := range ents {
		err = sqlite.AddEntry(db, ctx, e)
		if err != nil {
			t.Fatal(err)
		}
	}
	parentTypes := map[string][]string{
		"/p":         nil,
		"/p/s1":      {"part"},
		"/p/s1/comp": {"part"},
	}
	got, err := readSubEntries(db, ctx, parentTypes, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"/p":         {"/p/s1", "/p/s2"},
		"/p/s1":      {"/p/s1/comp", "/p/s1/comp/fix"},
		"/p/s1/comp": {"/p/s1/comp/fix"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d parents, want %d", len(got), len(want))
	}
	for parent, wantPaths := range want {
		paths := []string{}
		for _, e := range got[parent] {
			paths = append(paths, e.Path)
		}
		slices.Sort(paths)
		if !slices.Equal(paths, wantPaths) {
			t.Fatalf("%v: got %v, want %v", parent, paths, wantPaths)
		}
	}
}
