package main

import (
	"fmt"
	"reflect"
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

func TestVersionPages(t *testing.T) {
	db, err := testDB(t)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := adminContext()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	update := func(path, name, val string) {
		t.Helper()
		check(sqlite.UpdateProperty(db, ctx, forge.PropertyUpdater{EntryPath: path, Name: name, Value: &val}))
	}
	check(sqlite.AddUser(db, ctx, &forge.User{Name: "admin@imagvfx.com"}))
	for _, typ := range []string{"part", "take"} {
		check(sqlite.AddEntryType(db, ctx, typ))
		check(sqlite.AddDefault(db, ctx, &forge.Default{EntryType: typ, Category: "property", Name: "note", Type: "text"}))
	}
	check(sqlite.AddDefault(db, ctx, &forge.Default{EntryType: "part", Category: "property", Name: "version", Type: "text"}))
	check(sqlite.AddGlobal(db, ctx, &forge.Global{EntryType: "part", Name: "version_type", Type: "text", Value: "take"}))
	check(sqlite.AddGlobal(db, ctx, &forge.Global{EntryType: "part", Name: "version_properties", Type: "text", Value: "note"}))
	check(sqlite.AddEntry(db, ctx, &forge.Entry{Path: "/a", Type: "part"}))
	update("/a", "note", "before")
	for _, v := range []string{"v001", "v002"} {
		check(sqlite.AddEntry(db, ctx, &forge.Entry{Path: "/a/" + v, Type: "take"}))
		update("/a", "version", v)
		update("/a", "note", "note of "+v)
	}
	// A late change on a past version stays with that version.
	update("/a/v001", "note", "late")
	ent, err := sqlite.GetEntry(db, ctx, "/a")
	check(err)
	h := &pageHandler{db: db}
	for path, want := range map[string]string{"/a": "map[] false", "/a/v001": "map[note:true] false", "/a/v002": "map[note:true] true"} {
		e, err := sqlite.GetEntry(db, ctx, path)
		check(err)
		names, current, err := h.copiedProperties(ctx, e)
		check(err)
		got := fmt.Sprint(names, current)
		if got != want {
			t.Errorf("%v: got %v, want %v", path, got, want)
		}
	}
	history := func(name string) []string {
		t.Helper()
		groups, err := h.itemHistory(ctx, ent, "property", name)
		check(err)
		got := make([]string, 0)
		for _, g := range groups {
			for _, l := range g.Logs {
				got = append(got, g.Version+":"+l.Value)
			}
		}
		return got
	}
	want := []string{":before", "v001:note of v001", "v001:late", "v002:note of v002"}
	got := history("note")
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	want = []string{":v001", ":v002"}
	got = history("version")
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	// The current version comes last, even without a log.
	check(sqlite.AddEntry(db, ctx, &forge.Entry{Path: "/a/v000", Type: "take"}))
	update("/a", "version", "v000")
	ent, err = sqlite.GetEntry(db, ctx, "/a")
	check(err)
	groups, err := h.itemHistory(ctx, ent, "property", "note")
	check(err)
	got = make([]string, 0)
	for _, g := range groups {
		got = append(got, fmt.Sprintf("%v later=%v norevert=%v", g.Version, g.Later, g.NoRevert))
	}
	want = []string{
		" later=false norevert=true",
		"v001 later=true norevert=false",
		"v002 later=true norevert=false",
		"v000 later=false norevert=false",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
