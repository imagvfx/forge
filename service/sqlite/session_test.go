package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/imagvfx/forge"
)

func TestSession(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	err = Init(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	id1, err := AddSession(db, ctx, "alice@x.com")
	if err != nil {
		t.Fatal(err)
	}
	id2, err := AddSession(db, ctx, "alice@x.com")
	if err != nil {
		t.Fatal(err)
	}
	err = CheckSession(db, ctx, id1, "alice@x.com")
	if err != nil {
		t.Fatalf("alive session: %v", err)
	}
	var notFound *forge.NotFoundError
	err = CheckSession(db, ctx, id1, "bob@x.com")
	if !errors.As(err, &notFound) {
		t.Fatalf("other user: got %v, want not found", err)
	}
	err = DeleteSession(db, ctx, id1)
	if err != nil {
		t.Fatal(err)
	}
	err = CheckSession(db, ctx, id1, "alice@x.com")
	if !errors.As(err, &notFound) {
		t.Fatalf("deleted session: got %v, want not found", err)
	}
	err = CheckSession(db, ctx, id2, "alice@x.com")
	if err != nil {
		t.Fatalf("other session of the user: %v", err)
	}
	old := time.Now().UTC().Add(-sessionLifetime - time.Hour)
	_, err = db.Exec(`INSERT INTO sessions (id, user, created_at) VALUES ('old', 'alice@x.com', ?)`, old)
	if err != nil {
		t.Fatal(err)
	}
	_, err = AddSession(db, ctx, "alice@x.com")
	if err != nil {
		t.Fatal(err)
	}
	err = CheckSession(db, ctx, "old", "alice@x.com")
	if !errors.As(err, &notFound) {
		t.Fatalf("expired session: got %v, want not found", err)
	}
}
