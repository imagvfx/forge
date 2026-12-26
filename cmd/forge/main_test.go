package main

import (
	"testing"

	"github.com/imagvfx/forge"
	"github.com/imagvfx/forge/service/sqlite"
)

// TestDefaultConfig checks that entries can be added to a new db made with the default config.
// An override type, like category.shot, can only set properties that its base type has.
func TestDefaultConfig(t *testing.T) {
	db, err := testDB(t)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cfg, err := forge.LoadConfig("config/")
	if err != nil {
		t.Fatal(err)
	}
	err = sqlite.AddConfigTypes(db, userContext("system"), cfg.EntryType.Types)
	if err != nil {
		t.Fatal(err)
	}
	ctx := adminContext()
	err = sqlite.AddUser(db, ctx, &forge.User{Name: "admin@imagvfx.com"})
	if err != nil {
		t.Fatal(err)
	}
	ents := []*forge.Entry{
		{Path: "/test", Type: "show"},
		{Path: "/test/shot/cg", Type: "group"},
		{Path: "/test/shot/cg/0010", Type: "shot"},
		{Path: "/test/asset/char", Type: "group"},
		{Path: "/test/asset/char/yb", Type: "asset"},
	}
	for _, ent := range ents {
		err := sqlite.AddEntry(db, ctx, ent)
		if err != nil {
			t.Fatalf("add %v: %v", ent.Path, err)
		}
	}
}
