package main

import (
	"errors"
	"testing"
	"time"

	"github.com/imagvfx/forge"
)

// TestEntryPropertyData checks the order of values, missing properties and
// invalid values.
func TestEntryPropertyData(t *testing.T) {
	at := time.Unix(100, 0)
	ent := &forge.Entry{
		Path: "/proj/s01",
		Type: "shot",
		Property: map[string]*forge.Property{
			"plate":  {Type: "text", Eval: "/plate", UpdatedAt: at},
			"frames": {Type: "int", Eval: "x", ValueError: errors.New("not int"), UpdatedAt: at},
		},
	}
	ents := map[string]map[string][]*forge.Entry{"shot": {"": {ent}}}
	filters := map[string][]string{"shot": {"frames", "note", "plate"}}
	got, err := entryPropertyData(ents, filters)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"entries":{"/proj/s01":[["x",100,"not int"],null,["/plate",100]]},"types":{"shot":["int","","text"]}}`
	if string(got) != want {
		t.Fatalf("want %s, got %s", want, got)
	}
}
