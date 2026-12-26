package main

import (
	"reflect"
	"slices"
	"testing"

	"github.com/imagvfx/forge"
	"github.com/imagvfx/forge/service/sqlite"
)

func TestBuildStatusSummary(t *testing.T) {
	entry := func(props map[string]string) *forge.Entry {
		m := make(map[string]*forge.Property)
		for k, v := range props {
			m[k] = &forge.Property{Name: k, Value: v, Eval: v}
		}
		return &forge.Entry{Property: m}
	}
	input := map[string]map[string][]*forge.Entry{
		"shot": {
			"": {
				entry(map[string]string{"status": "done"}),
				entry(map[string]string{"status": "done", "temp_status": ""}),
				entry(map[string]string{"status": "done", "temp_status": "  \t "}),
				entry(map[string]string{"status": "done", "temp_status": "1"}),
				entry(map[string]string{"temp_status": "maybe"}),
				entry(map[string]string{}),
			},
		},
		"asset": {
			"": {
				entry(map[string]string{"status": "inprogress", "temp_status": "temp"}),
			},
		},
	}
	got := buildStatusSummary(input)
	shotDone := got["shot"]["done"]
	if shotDone == nil {
		t.Fatal("shot done count is nil")
	}
	if shotDone.Normal != 3 || shotDone.Temp != 1 {
		t.Fatalf("shot done: want Normal=3 Temp=1, got %+v", *shotDone)
	}
	shotNone := got["shot"][""]
	if shotNone == nil {
		t.Fatal("shot empty status count is nil")
	}
	if shotNone.Normal != 1 || shotNone.Temp != 1 {
		t.Fatalf("shot empty: want Normal=1 Temp=1, got %+v", *shotNone)
	}
	assetInProgress := got["asset"]["inprogress"]
	if assetInProgress == nil {
		t.Fatal("asset inprogress count is nil")
	}
	if assetInProgress.Normal != 0 || assetInProgress.Temp != 1 {
		t.Fatalf("asset inprogress: want Normal=0 Temp=1, got %+v", *assetInProgress)
	}
}

func TestParseSearchQuery(t *testing.T) {
	cases := []struct {
		search string
		want   searchQuery
	}{
		{"", searchQuery{}},
		{"  cff  status=done ", searchQuery{words: []string{"cff", "status=done"}}},
		{"-mode:entry /a/b /a/c", searchQuery{mode: "entry", words: []string{"/a/b", "/a/c"}}},
		{"-by:status done -x", searchQuery{by: "status", words: []string{"done", "-x"}}},
		{"-sub:comp,lit -get:part -group:status", searchQuery{subs: []string{"comp", "lit"}, gets: []string{"part"}, group: "status"}},
		{"-group:a -group:b", searchQuery{group: "b"}},
		{"type=shot cff", searchQuery{hasType: true, words: []string{"type=shot", "cff"}}},
		{"type:sh", searchQuery{hasType: true, words: []string{"type:sh"}}},
		{"subtype=shot", searchQuery{words: []string{"subtype=shot"}}},
	}
	for _, c := range cases {
		got := parseSearchQuery(c.search)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %+v, want %+v", c.search, got, c.want)
		}
	}
}

func TestInheritedThumbnails(t *testing.T) {
	ents := []*forge.Entry{
		{Path: "/show/shot/a/0010", HasThumbnail: true},
		{Path: "/show/shot/a/0020"},
		{Path: "/show/shot/b/0010"},
		{Path: "/other/x"},
	}
	stored := map[string]bool{"/show/shot/a": true, "/show": true}
	calls := 0
	got, err := inheritedThumbnails(ents, func(paths []string) (map[string]bool, error) {
		calls++
		has := make(map[string]bool)
		for _, p := range paths {
			has[p] = stored[p]
		}
		return has, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"/show/shot/a/0010": "/show/shot/a/0010",
		"/show/shot/a/0020": "/show/shot/a",
		"/show/shot/b/0010": "/show",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	// One call for each step up, as shared ancestors are read together.
	if calls != 3 {
		t.Fatalf("got %v calls, want 3", calls)
	}
}

func TestNearestOfTypes(t *testing.T) {
	stored := []*forge.Entry{
		{Path: "/", Type: "root"},
		{Path: "/show", Type: "show"},
		{Path: "/show/a", Type: "group"},
		{Path: "/show/a/0020", Type: "shot"},
		{Path: "/show/a/b", Type: "group"},
		{Path: "/show/a/b/0010", Type: "shot"},
	}
	calls := 0
	find := func(find forge.EntryFinder) ([]*forge.Entry, error) {
		calls++
		found := make([]*forge.Entry, 0)
		for _, ent := range stored {
			if slices.Contains(find.Paths, ent.Path) && slices.Contains(find.Types, ent.Type) {
				found = append(found, ent)
			}
		}
		return found, nil
	}
	ents := []*forge.Entry{
		{Path: "/show/a/b/0010/lgt", Type: "part"},
		{Path: "/show/a/b/0010/ani", Type: "part"},
		{Path: "/show/a/0020", Type: "shot"},
		{Path: "/show/a/0020", Type: "shot"},
		{Path: "/other/x", Type: "part"},
	}
	cases := []struct {
		types []string
		want  []string
	}{
		{[]string{"shot"}, []string{"/show/a/0020", "/show/a/b/0010"}},
		{[]string{"group"}, []string{"/show/a", "/show/a/b"}},
		{[]string{"group", "shot"}, []string{"/show/a/0020", "/show/a/b/0010"}},
		{[]string{"root"}, []string{"/"}},
		{[]string{"asset"}, []string{}},
	}
	for _, c := range cases {
		calls = 0
		nearests, err := nearestOfTypes(ents, c.types, find)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0)
		for _, ent := range nearests {
			got = append(got, ent.Path)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v: got %v, want %v", c.types, got, c.want)
		}
		if calls != 1 {
			t.Errorf("%v: got %v calls, want 1", c.types, calls)
		}
	}
}

func TestPrevNextEntries(t *testing.T) {
	ents := func(paths ...string) []*forge.Entry {
		s := make([]*forge.Entry, 0)
		for _, p := range paths {
			s = append(s, &forge.Entry{Path: p})
		}
		return s
	}
	path := func(e *forge.Entry) string {
		if e == nil {
			return ""
		}
		return e.Path
	}
	cases := []struct {
		siblings   []*forge.Entry
		path       string
		prev, next string
	}{
		{ents("/a"), "/a", "", ""},
		{ents("/c", "/a", "/b"), "/b", "/a", "/c"},
		{ents("/c", "/a", "/b"), "/a", "/c", "/b"},
		{ents("/c", "/a", "/b"), "/c", "/b", "/a"},
	}
	for _, c := range cases {
		prev, next := prevNextEntries(c.siblings, c.path)
		if path(prev) != c.prev || path(next) != c.next {
			t.Errorf("%v: got %v %v, want %v %v", c.path, path(prev), path(next), c.prev, c.next)
		}
	}
}

func TestAssignedThumbnails(t *testing.T) {
	db, err := testDB(t)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := adminContext()
	for _, u := range []string{"admin@imagvfx.com", "bob@x.com"} {
		err = sqlite.AddUser(db, ctx, &forge.User{Name: u})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, typ := range []string{"show", "shot", "part"} {
		err = sqlite.AddEntryType(db, ctx, typ)
		if err != nil {
			t.Fatal(err)
		}
	}
	err = sqlite.AddDefault(db, ctx, &forge.Default{EntryType: "shot", Category: "property", Name: "assignee", Type: "user"})
	if err != nil {
		t.Fatal(err)
	}
	ents := []*forge.Entry{
		{Path: "/s", Type: "show"},
		{Path: "/s/a", Type: "shot"},
		{Path: "/s/b", Type: "shot"},
		{Path: "/s/b/comp", Type: "part"},
	}
	for _, e := range ents {
		err = sqlite.AddEntry(db, ctx, e)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"/s", "/s/b"} {
		err = sqlite.AddThumbnail(db, ctx, &forge.Thumbnail{EntryPath: p, Data: []byte("x")})
		if err != nil {
			t.Fatal(err)
		}
	}
	// Bob reads /s/a as its assignee and /s/b by access, but not /s.
	bob := "bob@x.com"
	err = sqlite.UpdateProperty(db, ctx, forge.PropertyUpdater{EntryPath: "/s/a", Name: "assignee", Value: &bob})
	if err != nil {
		t.Fatal(err)
	}
	err = sqlite.AddAccess(db, ctx, &forge.Access{EntryPath: "/s/b", Name: bob, Value: "r"})
	if err != nil {
		t.Fatal(err)
	}
	changes := []*forge.Change{}
	for _, p := range []string{"/s/a", "/s/b/comp", "/s/b", "/s/b/comp"} {
		changes = append(changes, &forge.Change{Log: &forge.Log{EntryPath: p}})
	}
	got, err := assignedThumbnails(db, userContext(bob), changes)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"/s/b": "/s/b", "/s/b/comp": "/s/b"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
