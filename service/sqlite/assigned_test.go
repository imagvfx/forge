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
	// The seen mark moves either way.
	before, err := SetSeenMark(db, bob, "bob@x.com", 8)
	if err != nil {
		t.Fatal(err)
	}
	if before != 2 {
		t.Fatalf("before: got %d, want 2", before)
	}
	check(8)
	before, err = SetSeenMark(db, bob, "bob@x.com", 4)
	if err != nil {
		t.Fatal(err)
	}
	if before != 8 {
		t.Fatalf("before: got %d, want 8", before)
	}
	check(4)
	_, err = SetSeenMark(db, bob, "bob@x.com", -1)
	if err == nil {
		t.Fatal("negative: want an error")
	}
	_, err = SetSeenMark(db, bob, "carol@x.com", 9)
	if err == nil {
		t.Fatal("another user: want an error")
	}
}

func TestAssignedChanges(t *testing.T) {
	db, ctx := assignedTestDB(t)
	bob := forge.ContextWithUserName(context.Background(), "bob@x.com")
	// Log times come from the db, so set them after.
	setProps(t, db, ctx, "old", []string{"/s/a"}, map[string]string{"note": "old"})
	setProps(t, db, ctx, "two days", []string{"/s/a"}, map[string]string{"note": "two days"})
	ago := func(d time.Duration) string {
		return time.Now().UTC().Add(-d).Format("2006-01-02 15:04:05")
	}
	_, err := db.Exec(`UPDATE logs SET time=? WHERE ctx_id='old'`, ago(MaxChangeDays*24*time.Hour+time.Hour))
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
	// show lists the changes, with a star on the seen ones.
	show := func(changes []*forge.Change) []string {
		got := make([]string, 0)
		for _, c := range changes {
			s := c.EntryPath + " " + c.Name + " " + c.Before + ">" + c.Value
			if c.Overwritten {
				s += " ~"
			}
			if c.Seen {
				s += " *"
			}
			got = append(got, s)
		}
		return got
	}
	get := func(find forge.AssignedChangeFinder) ([]string, bool) {
		t.Helper()
		changes, more, err := AssignedChanges(db, bob, find)
		if err != nil {
			t.Fatal(err)
		}
		return show(changes), more
	}
	check := func(label string, find forge.AssignedChangeFinder, want []string, wantMore bool) {
		t.Helper()
		got, more := get(find)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%v: got %q, want %q", label, got, want)
		}
		if more != wantMore {
			t.Fatalf("%v: more: got %v, want %v", label, more, wantMore)
		}
	}
	find := forge.AssignedChangeFinder{User: "bob@x.com", Ancestors: true, Descendants: true, Limit: 10}
	// Bob can read /s/a, as the assignee, but not /s.
	// The note set again later is overwritten.
	check("no access to /s", find, []string{
		"/s/a/comp note >p1",
		"/s/a tags >+x",
		"/s/a note two days>n1",
		"/s/a note old>two days ~",
	}, false)
	err = AddAccess(db, ctx, &forge.Access{EntryPath: "/s", Name: "bob@x.com", Value: "rw"})
	if err != nil {
		t.Fatal(err)
	}
	// Bob's own change.
	setProps(t, db, bob, "c5", []string{"/s/a"}, map[string]string{"note": "n2"})
	// Bob's own change overwrites too.
	all := []string{
		"/s/a/comp note >p1",
		"/s fps >24",
		"/s/a tags >+x",
		"/s/a note two days>n1 ~",
		"/s/a note old>two days ~",
	}
	check("all", find, all, false)
	page := find
	page.Offset = 2
	page.Limit = 2
	check("page 2", page, all[2:4], true)
	page.Offset = 4
	check("page 3", page, all[4:], false)
	changes, _, err := AssignedChanges(db, bob, find)
	if err != nil {
		t.Fatal(err)
	}
	until := find
	until.Until = changes[2].ID
	// A change after until does not overwrite.
	check("until tags", until, []string{
		"/s/a tags >+x",
		"/s/a note two days>n1",
		"/s/a note old>two days ~",
	}, false)
	only := find
	only.Ancestors = false
	only.Descendants = false
	check("assigned only", only, all[2:], false)
	_, err = MarkAllSeen(db, bob, "bob@x.com", changes[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	check("seen", find, []string{}, false)
	// Days show the seen changes too.
	days := find
	days.Days = 1
	check("1 day", days, []string{
		"/s/a/comp note >p1 *",
		"/s fps >24 *",
		"/s/a tags >+x *",
		"/s/a note two days>n1 ~ *",
	}, false)
	days.Days = MaxChangeDays
	check("30 days", days, []string{
		"/s/a/comp note >p1 *",
		"/s fps >24 *",
		"/s/a tags >+x *",
		"/s/a note two days>n1 ~ *",
		"/s/a note old>two days ~ *",
	}, false)
	days.Days = MaxChangeDays + 1
	_, _, err = AssignedChanges(db, bob, days)
	if err == nil {
		t.Fatal("too many days: want an error")
	}
	// Users show how they are called, or their names.
	for u, called := range map[string]string{"admin@x.com": "Zed", "carol@x.com": "Amy"} {
		err = UpdateUser(db, ctx, forge.UserUpdater{Name: u, Called: &called})
		if err != nil {
			t.Fatal(err)
		}
	}
	err = AddAccess(db, ctx, &forge.Access{EntryPath: "/s", Name: "carol@x.com", Value: "rw"})
	if err != nil {
		t.Fatal(err)
	}
	carol := forge.ContextWithUserName(context.Background(), "carol@x.com")
	setProps(t, db, carol, "c6", []string{"/s/a"}, map[string]string{"note": "n3"})
	days.Days = MaxChangeDays
	changes, _, err = AssignedChanges(db, bob, days)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0)
	for _, c := range changes {
		got = append(got, c.UserCalled)
	}
	want := []string{"Amy", "Zed", "Zed", "Zed", "Zed", "Zed"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("called: got %q, want %q", got, want)
	}
}
