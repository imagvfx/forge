package main

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/imagvfx/forge/service/sqlite"
)

// testDB returns a sql db for a test, caller is responsible for close when the process ends.
func testDB(t *testing.T) (*sql.DB, error) {
	tempDir := t.TempDir()
	tempDB := filepath.Join(tempDir, "temp.db")
	db, err := sqlite.Open(tempDB)
	if err != nil {
		return nil, err
	}
	err = sqlite.Init(db)
	if err != nil {
		return nil, err
	}
	return db, nil
}

func equalError(e1, e2 error) bool {
	return errorString(e1) == errorString(e2)
}

func errorString(e error) string {
	if e == nil {
		return ""
	}
	return e.Error()
}
