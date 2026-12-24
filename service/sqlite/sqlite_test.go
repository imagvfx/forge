package sqlite

import (
	"context"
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
