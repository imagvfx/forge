package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/imagvfx/forge"
)

// revertTestDB creates shot entries /a, /b and /c, as admin@x.com.
func revertTestDB(t *testing.T) (*sql.DB, context.Context) {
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
	for _, u := range []string{"admin@x.com", "bob@x.com"} {
		err = AddUser(db, ctx, &forge.User{Name: u})
		if err != nil {
			t.Fatal(err)
		}
	}
	err = AddEntryType(db, ctx, "shot")
	if err != nil {
		t.Fatal(err)
	}
	defs := []forge.Default{
		{Name: "note", Type: "text", Value: "n0"},
		{Name: "owner", Type: "user"},
		{Name: "due", Type: "date"},
		{Name: "frames", Type: "int"},
		{Name: "tags", Type: "tag"},
		{Name: "links", Type: "entry_link"},
		{Name: "talk", Type: "chat"},
	}
	for _, d := range defs {
		d.EntryType = "shot"
		d.Category = "property"
		err = AddDefault(db, ctx, &d)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"/a", "/b", "/c"} {
		err = AddEntry(db, ctx, &forge.Entry{Path: p, Type: "shot"})
		if err != nil {
			t.Fatal(err)
		}
	}
	return db, ctx
}

func setProps(t *testing.T, db *sql.DB, ctx context.Context, ctxID string, paths []string, props map[string]string) {
	ctx = forge.ContextWithContextID(ctx, ctxID)
	ctx = forge.ContextWithTime(ctx, time.Now())
	for _, pth := range paths {
		for name, v := range props {
			err := UpdateProperty(db, ctx, forge.PropertyUpdater{EntryPath: pth, Name: name, Value: &v})
			if err != nil {
				t.Fatalf("%v %v: %v", pth, name, err)
			}
		}
	}
}

func checkProps(t *testing.T, db *sql.DB, ctx context.Context, pth string, want map[string]string) {
	t.Helper()
	for name, w := range want {
		p, err := GetProperty(db, ctx, pth, name)
		if err != nil {
			t.Fatal(err)
		}
		if p.Value != w {
			t.Errorf("%v %v: got %q, want %q", pth, name, p.Value, w)
		}
	}
}

func TestRevertContext(t *testing.T) {
	db, ctx := revertTestDB(t)
	paths := []string{"/a", "/b"}
	setProps(t, db, ctx, "base", paths, map[string]string{
		"note": "base", "owner": "admin@x.com", "due": "2026/01/01", "frames": "10", "tags": "+keep",
	})
	setProps(t, db, ctx, "bulk", paths, map[string]string{
		"note": "new", "owner": "bob@x.com", "due": "2026/02/02", "frames": "20", "tags": "+x", "links": "+/c",
	})
	bulk := map[string]string{
		"note": "new", "owner": "bob@x.com", "due": "2026/02/02", "frames": "20", "tags": "keep\nx", "links": "/c",
	}
	base := map[string]string{
		"note": "base", "owner": "admin@x.com", "due": "2026/01/01", "frames": "10", "tags": "keep", "links": "",
	}
	rctx := forge.ContextWithContextID(ctx, "revert")
	got, err := Revert(db, rctx, forge.Reverter{ContextID: "bulk"}, true)
	if err != nil {
		t.Fatal(err)
	}
	want := &forge.RevertResult{Paths: []string{"/a", "/b"}, Names: []string{"due", "frames", "links", "note", "owner", "tags"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("dry run: got %+v, want %+v", got, want)
	}
	checkProps(t, db, ctx, "/a", bulk)
	_, err = Revert(db, rctx, forge.Reverter{ContextID: "bulk"}, false)
	if err != nil {
		t.Fatal(err)
	}
	checkProps(t, db, ctx, "/a", base)
	checkProps(t, db, ctx, "/b", base)
	// The revert itself can be reverted.
	_, err = Revert(db, ctx, forge.Reverter{ContextID: "revert"}, false)
	if err != nil {
		t.Fatal(err)
	}
	checkProps(t, db, ctx, "/a", bulk)
}

func TestRevertItem(t *testing.T) {
	db, ctx := revertTestDB(t)
	setProps(t, db, ctx, "bulk", []string{"/a", "/b"}, map[string]string{"note": "new"})
	_, err := Revert(db, ctx, forge.Reverter{ContextID: "bulk", EntryPath: "/a", Category: "property", Name: "note"}, false)
	if err != nil {
		t.Fatal(err)
	}
	// /a has no earlier log, so it gets the default.
	checkProps(t, db, ctx, "/a", map[string]string{"note": "n0"})
	checkProps(t, db, ctx, "/b", map[string]string{"note": "new"})
}

func TestRevertNothing(t *testing.T) {
	db, ctx := revertTestDB(t)
	setProps(t, db, ctx, "chat", []string{"/a"}, map[string]string{"talk": "+hi"})
	var notFound *forge.NotFoundError
	_, err := Revert(db, ctx, forge.Reverter{ContextID: "chat"}, false)
	if !errors.As(err, &notFound) {
		t.Fatalf("chat: got %v, want not found", err)
	}
	setProps(t, db, ctx, "bulk", []string{"/a"}, map[string]string{"note": "new"})
	bob := forge.ContextWithUserName(context.Background(), "bob@x.com")
	_, err = Revert(db, bob, forge.Reverter{ContextID: "bulk"}, false)
	if !errors.As(err, &notFound) {
		t.Fatalf("hidden entry: got %v, want not found", err)
	}
}

func TestRevertEnviron(t *testing.T) {
	db, ctx := revertTestDB(t)
	err := AddEnviron(db, ctx, &forge.Property{EntryPath: "/a", Name: "env", Type: "text", Value: "e1"})
	if err != nil {
		t.Fatal(err)
	}
	v := "e2"
	err = UpdateEnviron(db, forge.ContextWithContextID(ctx, "env"), forge.PropertyUpdater{EntryPath: "/a", Name: "env", Value: &v})
	if err != nil {
		t.Fatal(err)
	}
	_, err = Revert(db, ctx, forge.Reverter{ContextID: "env"}, false)
	if err != nil {
		t.Fatal(err)
	}
	e, err := GetEnviron(db, ctx, "/a", "env")
	if err != nil {
		t.Fatal(err)
	}
	if e.Value != "e1" {
		t.Fatalf("got %q, want e1", e.Value)
	}
}

func TestContextLogs(t *testing.T) {
	db, ctx := revertTestDB(t)
	setProps(t, db, ctx, "bulk", []string{"/a", "/b"}, map[string]string{"note": "new"})
	logs, err := ContextLogs(db, ctx, "bulk")
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0)
	for _, l := range logs {
		got = append(got, l.EntryPath+" "+l.Name)
	}
	want := []string{"/a note", "/b note"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	_, err = ContextLogs(db, ctx, "")
	if err == nil {
		t.Fatal("empty context id: want an error")
	}
	// bob has no access to the entries.
	bob := forge.ContextWithUserName(context.Background(), "bob@x.com")
	logs, err = ContextLogs(db, bob, "bulk")
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 0 {
		t.Fatalf("bob: got %d logs, want none", len(logs))
	}
}

func TestRevertDenied(t *testing.T) {
	db, ctx := revertTestDB(t)
	setProps(t, db, ctx, "bulk", []string{"/a", "/b"}, map[string]string{"note": "new"})
	bob := forge.ContextWithUserName(context.Background(), "bob@x.com")
	// bob cannot see /a and /b.
	_, err := Revert(db, bob, forge.Reverter{ContextID: "bulk"}, true)
	want := "cannot revert: this update changed entries you cannot see"
	if err == nil || err.Error() != want {
		t.Fatalf("hidden: got %v, want %q", err, want)
	}
	// bob can only read /a and /b.
	for _, p := range []string{"/a", "/b"} {
		err = AddAccess(db, ctx, &forge.Access{EntryPath: p, Name: "bob@x.com", Value: "r"})
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = Revert(db, bob, forge.Reverter{ContextID: "bulk"}, true)
	want = "cannot revert: no permission to change note of /a"
	if err == nil || err.Error() != want {
		t.Fatalf("read only: got %v, want %q", err, want)
	}
}
