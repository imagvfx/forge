package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/imagvfx/forge"
)

// TestConcurrentWrites checks that writes at the same time wait for each other,
// and that a read does not wait for a write.
func TestConcurrentWrites(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	err = Init(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := forge.ContextWithUserName(context.Background(), "admin@imagvfx.com")
	err = AddUser(db, ctx, &forge.User{Name: "admin@imagvfx.com"})
	if err != nil {
		t.Fatal(err)
	}
	err = AddUserDataSection(db, ctx, "admin@imagvfx.com", "test")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range 20 {
				err := SetUserData(db, ctx, "admin@imagvfx.com", "test", strconv.Itoa(i), strconv.Itoa(j))
				if err != nil {
					t.Errorf("write %d of %d: %v", j, i, err)
				}
			}
		}()
	}
	wg.Wait()
	tx, err := beginWrite(db, ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	_, err = GetUser(db, ctx, "admin@imagvfx.com")
	if err != nil {
		t.Fatalf("read during a write: %v", err)
	}
}

// TestAddConfigTypes checks that only an admin can add types,
// that a failure adds nothing, that the next try adds all,
// and that only one succeeds when two add the same types at the same time.
func TestAddConfigTypes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	dbs := make([]*sql.DB, 2)
	for i := range dbs {
		db, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		err = Init(db)
		if err != nil {
			t.Fatal(err)
		}
		dbs[i] = db
	}
	count := func(table string) int {
		n := 0
		err := dbs[0].QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	show := forge.EntryTypeInfo{Name: "show", Properties: []forge.KeyTypeValue{{Key: "status", Type: "text"}}}
	bad := forge.EntryTypeInfo{Name: "shot", SubEntries: []forge.KeyTypeValue{{Key: "comp", Type: "none"}}}
	err := AddConfigTypes(dbs[0], userCtx("bob@x.com"), []forge.EntryTypeInfo{show})
	if err == nil {
		t.Fatal("want error for a non-admin user")
	}
	ctx := userCtx("system")
	err = AddConfigTypes(dbs[0], ctx, []forge.EntryTypeInfo{show, bad})
	if err == nil {
		t.Fatal("want error for a sub entry of an unknown type")
	}
	if count("entry_types") != 1 || count("default_properties") != 0 {
		t.Fatalf("after failure: got %d types and %d properties, want 1 and 0", count("entry_types"), count("default_properties"))
	}
	errs := make(chan error)
	for _, db := range dbs {
		go func() { errs <- AddConfigTypes(db, ctx, []forge.EntryTypeInfo{show}) }()
	}
	failed := 0
	for range dbs {
		err := <-errs
		if err != nil {
			failed++
		}
	}
	if failed != 1 {
		t.Errorf("got %d failures, want 1", failed)
	}
	if count("entry_types") != 2 || count("default_properties") != 1 {
		t.Fatalf("got %d types and %d properties, want 2 and 1", count("entry_types"), count("default_properties"))
	}
}
