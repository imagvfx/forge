package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/imagvfx/forge"
)

func userCtx(user string) context.Context {
	return forge.ContextWithUserName(context.Background(), user)
}

// accessTestDB creates a db with these users, groups and entries.
// admin@x.com is the admin as the first user.
// artists has alice@x.com and bob@x.com, and leads has alice@x.com.
// Entries are /show, /show/shot1 and /show/shot2, with no access rules.
func accessTestDB(t *testing.T) *sql.DB {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	err = Init(db)
	if err != nil {
		t.Fatal(err)
	}
	admin := userCtx("admin@x.com")
	for _, u := range []string{"admin@x.com", "alice@x.com", "bob@x.com", "carol@x.com"} {
		err = AddUser(db, admin, &forge.User{Name: u})
		if err != nil {
			t.Fatal(err)
		}
	}
	members := []forge.Member{
		{Group: "artists", Member: "alice@x.com"},
		{Group: "artists", Member: "bob@x.com"},
		{Group: "leads", Member: "alice@x.com"},
	}
	for _, g := range []string{"artists", "leads"} {
		err = AddGroup(db, admin, &forge.Group{Name: g})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range members {
		err = AddGroupMember(db, admin, &m)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, typ := range []string{"show", "shot"} {
		err = AddEntryType(db, admin, typ)
		if err != nil {
			t.Fatal(err)
		}
	}
	err = AddDefault(db, admin, &forge.Default{EntryType: "shot", Category: "property", Name: "assignee", Type: "user"})
	if err != nil {
		t.Fatal(err)
	}
	ents := []forge.Entry{
		{Path: "/show", Type: "show"},
		{Path: "/show/shot1", Type: "shot"},
		{Path: "/show/shot2", Type: "shot"},
	}
	for _, e := range ents {
		err = AddEntry(db, admin, &e)
		if err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func addTestAccess(t *testing.T, db *sql.DB, path, name, mode string) {
	err := AddAccess(db, userCtx("admin@x.com"), &forge.Access{EntryPath: path, Name: name, Value: mode})
	if err != nil {
		t.Fatal(err)
	}
}

// accessOf returns the user's mode on path as seen from reads and writes.
// It returns an empty mode when the entry reads as not found.
func accessOf(db *sql.DB, user, path string) (string, error) {
	ctx := userCtx(user)
	_, err := GetEntry(db, ctx, path)
	var notFound *forge.NotFoundError
	if errors.As(err, &notFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	err = UserWrite(db, ctx, path)
	var unauthorized *forge.UnauthorizedError
	if errors.As(err, &unauthorized) {
		return "r", nil
	}
	if err != nil {
		return "", err
	}
	return "rw", nil
}

type accessCase struct {
	user string
	path string
	want string
}

func checkAccess(t *testing.T, db *sql.DB, cases []accessCase) {
	t.Helper()
	for _, c := range cases {
		got, err := accessOf(db, c.user, c.path)
		if err != nil {
			t.Errorf("%v on %v: %v", c.user, c.path, err)
			continue
		}
		if got != c.want {
			t.Errorf("%v on %v: got %q, want %q", c.user, c.path, got, c.want)
		}
	}
}

func TestAccessDisabledUser(t *testing.T) {
	db := accessTestDB(t)
	addTestAccess(t, db, "/show", "carol@x.com", "rw")
	disabled := true
	err := UpdateUser(db, userCtx("admin@x.com"), forge.UserUpdater{Name: "carol@x.com", Disabled: &disabled})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/", "/show"} {
		_, err = accessOf(db, "carol@x.com", path)
		if err == nil {
			t.Errorf("%v: disabled user got access", path)
		}
	}
}

func TestAccessAdminAndRoot(t *testing.T) {
	db := accessTestDB(t)
	checkAccess(t, db, []accessCase{
		{user: "admin@x.com", path: "/show/shot1", want: "rw"},
		{user: "bob@x.com", path: "/show", want: ""},
	})
	// Writing to / without a rule reports not found, so only check the read.
	_, err := GetEntry(db, userCtx("bob@x.com"), "/")
	if err != nil {
		t.Errorf("bob@x.com on /: %v", err)
	}
}

func TestAccessCloserRuleWins(t *testing.T) {
	db := accessTestDB(t)
	addTestAccess(t, db, "/show", "artists", "rw")
	addTestAccess(t, db, "/show/shot1", "artists", "r")
	checkAccess(t, db, []accessCase{
		{user: "bob@x.com", path: "/show", want: "rw"},
		{user: "bob@x.com", path: "/show/shot1", want: "r"},
		{user: "bob@x.com", path: "/show/shot2", want: "rw"},
		{user: "carol@x.com", path: "/show/shot2", want: ""},
	})
}

func TestAccessUserRuleBeatsGroup(t *testing.T) {
	db := accessTestDB(t)
	addTestAccess(t, db, "/show", "artists", "rw")
	addTestAccess(t, db, "/show", "bob@x.com", "r")
	checkAccess(t, db, []accessCase{
		{user: "alice@x.com", path: "/show", want: "rw"},
		{user: "bob@x.com", path: "/show", want: "r"},
	})
}

func TestAccessMostPermissiveGroup(t *testing.T) {
	db := accessTestDB(t)
	addTestAccess(t, db, "/show", "artists", "r")
	addTestAccess(t, db, "/show", "leads", "rw")
	checkAccess(t, db, []accessCase{
		{user: "alice@x.com", path: "/show", want: "rw"},
		{user: "bob@x.com", path: "/show", want: "r"},
	})
}

func TestAccessAssignee(t *testing.T) {
	db := accessTestDB(t)
	bob := "bob@x.com"
	err := UpdateProperty(db, userCtx("admin@x.com"), forge.PropertyUpdater{EntryPath: "/show/shot1", Name: "assignee", Value: &bob})
	if err != nil {
		t.Fatal(err)
	}
	checkAccess(t, db, []accessCase{
		{user: "bob@x.com", path: "/show/shot1", want: "rw"},
		{user: "bob@x.com", path: "/show/shot2", want: ""},
		{user: "bob@x.com", path: "/show", want: ""},
	})
}

// TestAccessReadByPath checks reads that take a path without loading the entry.
func TestAccessReadByPath(t *testing.T) {
	db := accessTestDB(t)
	addTestAccess(t, db, "/show", "alice@x.com", "r")
	err := AddThumbnail(db, userCtx("admin@x.com"), &forge.Thumbnail{EntryPath: "/show", Data: []byte("x")})
	if err != nil {
		t.Fatal(err)
	}
	var notFound *forge.NotFoundError
	_, err = GetThumbnail(db, userCtx("alice@x.com"), "/show")
	if err != nil {
		t.Errorf("thumbnail by alice: %v", err)
	}
	_, err = GetThumbnail(db, userCtx("bob@x.com"), "/show")
	if !errors.As(err, &notFound) {
		t.Errorf("thumbnail by bob: got %v, want not found", err)
	}
	_, err = CountAllSubEntries(db, userCtx("alice@x.com"), "/show")
	if err != nil {
		t.Errorf("count by alice: %v", err)
	}
	_, err = CountAllSubEntries(db, userCtx("bob@x.com"), "/show")
	if !errors.As(err, &notFound) {
		t.Errorf("count by bob: got %v, want not found", err)
	}
}

// TestAddUserAccess checks that only an admin can add another user,
// and that a user can add themselves.
func TestAddUserAccess(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	err = Init(db)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		ctxUser string
		user    string
		ok      bool
	}{
		{"admin@x.com", "admin@x.com", true},
		{"alice@x.com", "alice@x.com", true},
		{"alice@x.com", "bob@x.com", false},
		{"", "bob@x.com", false},
		{"admin@x.com", "bob@x.com", true},
	}
	for _, c := range cases {
		err := AddUser(db, userCtx(c.ctxUser), &forge.User{Name: c.user})
		if (err == nil) != c.ok {
			t.Errorf("%q adds %q: got %v, want ok=%v", c.ctxUser, c.user, err, c.ok)
		}
	}
}
