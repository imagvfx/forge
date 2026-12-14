package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/imagvfx/forge"
)

// assignedTestDB creates shows /s and /t, shots /s/a, /s/b and /t/c, and part
// /s/a/comp, as admin@x.com.
// Shots /s/a and /t/c are assigned to bob@x.com, and /t is archived.
func assignedTestDB(t *testing.T) (*sql.DB, context.Context) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	err = Init(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := forge.ContextWithUserName(context.Background(), "admin@x.com")
	for _, u := range []string{"admin@x.com", "bob@x.com", "carol@x.com"} {
		err = AddUser(db, ctx, &forge.User{Name: u})
		if err != nil {
			t.Fatal(err)
		}
	}
	defs := []forge.Default{
		{EntryType: "show", Name: "fps", Type: "int"},
		{EntryType: "shot", Name: "assignee", Type: "user"},
		{EntryType: "shot", Name: "note", Type: "text"},
		{EntryType: "shot", Name: "tags", Type: "tag"},
		{EntryType: "part", Name: "note", Type: "text"},
	}
	for _, typ := range []string{"show", "shot", "part"} {
		err = AddEntryType(db, ctx, typ)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range defs {
		d.Category = "property"
		err = AddDefault(db, ctx, &d)
		if err != nil {
			t.Fatal(err)
		}
	}
	ents := []*forge.Entry{
		{Path: "/s", Type: "show"},
		{Path: "/s/a", Type: "shot"},
		{Path: "/s/b", Type: "shot"},
		{Path: "/t", Type: "show"},
		{Path: "/t/c", Type: "shot"},
		{Path: "/s/a/comp", Type: "part"},
	}
	for _, e := range ents {
		err = AddEntry(db, ctx, e)
		if err != nil {
			t.Fatal(err)
		}
	}
	setProps(t, db, ctx, "assign", []string{"/s/a", "/t/c"}, map[string]string{"assignee": "bob@x.com"})
	err = ArchiveEntry(db, ctx, "/t")
	if err != nil {
		t.Fatal(err)
	}
	return db, ctx
}

func TestAssignedEntries(t *testing.T) {
	db, ctx := assignedTestDB(t)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	ents, err := assignedEntries(tx, ctx, "bob@x.com")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/s/a"}
	if !reflect.DeepEqual(ents, want) {
		t.Fatalf("got %v, want %v", ents, want)
	}
}

func TestSeenMark(t *testing.T) {
	db, _ := assignedTestDB(t)
	bob := forge.ContextWithUserName(context.Background(), "bob@x.com")
	check := func(want int) {
		t.Helper()
		tx, err := db.BeginTx(bob, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		got, err := seenMark(tx, bob, "bob@x.com")
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	check(0)
	prev, err := MarkAllSeen(db, bob, "bob@x.com", 5)
	if err != nil {
		t.Fatal(err)
	}
	if prev != 0 {
		t.Fatalf("prev: got %v, want 0", prev)
	}
	// An older log does not move the mark back.
	prev, err = MarkAllSeen(db, bob, "bob@x.com", 3)
	if err != nil {
		t.Fatal(err)
	}
	if prev != 5 {
		t.Fatalf("prev: got %v, want 5", prev)
	}
	check(5)
	_, err = MarkAllSeen(db, bob, "carol@x.com", 9)
	if err == nil {
		t.Fatal("another user: want an error")
	}
	// Unmark moves the mark back only.
	err = UnmarkAllSeen(db, bob, "bob@x.com", 7)
	if err != nil {
		t.Fatal(err)
	}
	check(5)
	err = UnmarkAllSeen(db, bob, "bob@x.com", 2)
	if err != nil {
		t.Fatal(err)
	}
	check(2)
	err = UnmarkAllSeen(db, bob, "carol@x.com", 0)
	if err == nil {
		t.Fatal("another user: want an error")
	}
}

func TestPinChange(t *testing.T) {
	db, ctx := assignedTestDB(t)
	bob := forge.ContextWithUserName(context.Background(), "bob@x.com")
	check := func(want map[int]bool) {
		t.Helper()
		pinned, err := PinnedChanges(db, bob, "bob@x.com")
		if err != nil {
			t.Fatal(err)
		}
		got := make(map[int]bool)
		for _, ec := range pinned {
			for _, c := range ec.Changes {
				got[c.ID] = true
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	check(map[int]bool{})
	logs, err := EntryLogs(db, ctx, "/s/a")
	if err != nil {
		t.Fatal(err)
	}
	first := logs[0].ID
	last := logs[len(logs)-1].ID
	for _, id := range []int{first, last} {
		err = PinChange(db, bob, "bob@x.com", id)
		if err != nil {
			t.Fatal(err)
		}
	}
	check(map[int]bool{first: true, last: true})
	err = UnpinChange(db, bob, "bob@x.com", first)
	if err != nil {
		t.Fatal(err)
	}
	check(map[int]bool{last: true})
	err = PinChange(db, bob, "bob@x.com", 9999)
	if err == nil {
		t.Fatal("missing log: want an error")
	}
	err = PinChange(db, bob, "carol@x.com", first)
	if err == nil {
		t.Fatal("another user: want an error")
	}
}

func TestAssignedChanges(t *testing.T) {
	db, ctx := assignedTestDB(t)
	bob := forge.ContextWithUserName(context.Background(), "bob@x.com")
	// Log times come from the db, so set them after.
	// The old log also hides the earlier assignee log, as the scan stops there.
	setProps(t, db, ctx, "old", []string{"/s/a"}, map[string]string{"note": "old"})
	setProps(t, db, ctx, "two days", []string{"/s/a"}, map[string]string{"note": "two days"})
	ago := func(d time.Duration) string {
		return time.Now().UTC().Add(-d).Format("2006-01-02 15:04:05")
	}
	_, err := db.Exec(`UPDATE logs SET time=? WHERE ctx_id='old'`, ago(unseenLimit+time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`UPDATE logs SET time=? WHERE ctx_id='two days'`, ago(48*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	setProps(t, db, ctx, "c1", []string{"/s/a"}, map[string]string{"note": "n1"})
	setProps(t, db, ctx, "c2", []string{"/s/a"}, map[string]string{"tags": "+x"})
	setProps(t, db, ctx, "c3", []string{"/s"}, map[string]string{"fps": "24"})
	setProps(t, db, ctx, "c4", []string{"/s/a/comp", "/s/b"}, map[string]string{"note": "p1"})
	find := forge.AssignedChangeFinder{User: "bob@x.com", Ancestors: true, Descendants: true}
	get := func(find forge.AssignedChangeFinder) []string {
		t.Helper()
		changes, err := AssignedChanges(db, bob, find)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0)
		for _, ec := range changes {
			for _, c := range ec.Changes {
				got = append(got, ec.EntryPath+" "+c.Name+" "+c.Before+">"+c.Value)
			}
		}
		return got
	}
	// Bob can read /s/a, as the assignee, but not /s.
	want := []string{
		"/s/a/comp note >p1",
		"/s/a note old>two days",
		"/s/a note two days>n1",
		"/s/a tags >+x",
	}
	got := get(find)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("no access to /s: got %q, want %q", got, want)
	}
	err = AddAccess(db, ctx, &forge.Access{EntryPath: "/s", Name: "bob@x.com", Value: "rw"})
	if err != nil {
		t.Fatal(err)
	}
	// Bob's own change.
	setProps(t, db, bob, "c5", []string{"/s/a"}, map[string]string{"note": "n2"})
	want = []string{
		"/s/a/comp note >p1",
		"/s fps >24",
		"/s/a note old>two days",
		"/s/a note two days>n1",
		"/s/a tags >+x",
	}
	got = get(find)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("all: got %q, want %q", got, want)
	}
	find.Ancestors = false
	find.Descendants = false
	want = []string{
		"/s/a note old>two days",
		"/s/a note two days>n1",
		"/s/a tags >+x",
	}
	got = get(find)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("assigned only: got %q, want %q", got, want)
	}
	changes, err := AssignedChanges(db, bob, find)
	if err != nil {
		t.Fatal(err)
	}
	// Pin n1 and see all; the pinned one stays in the list too until seen.
	last := 0
	for _, c := range changes[0].Changes {
		last = max(last, c.ID)
		if c.Value != "n1" {
			continue
		}
		err = PinChange(db, bob, "bob@x.com", c.ID)
		if err != nil {
			t.Fatal(err)
		}
	}
	got = get(find)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pinned: got %q, want %q", got, want)
	}
	_, err = MarkAllSeen(db, bob, "bob@x.com", last)
	if err != nil {
		t.Fatal(err)
	}
	got = get(find)
	if len(got) != 0 {
		t.Fatalf("seen: got %q, want none", got)
	}
	pinned, err := PinnedChanges(db, bob, "bob@x.com")
	if err != nil {
		t.Fatal(err)
	}
	got = make([]string, 0)
	for _, ec := range pinned {
		for _, c := range ec.Changes {
			got = append(got, ec.EntryPath+" "+c.Name+" "+c.Before+">"+c.Value)
		}
	}
	want = []string{
		"/s/a note two days>n1",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pinned changes: got %q, want %q", got, want)
	}
}
