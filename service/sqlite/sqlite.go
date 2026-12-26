package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/imagvfx/forge"
	_ "github.com/mattn/go-sqlite3"
)

// Open opens a db at path.
// It returns an error if it cannot open the db.
func Open(path string) (*sql.DB, error) {
	if path == "" {
		return nil, fmt.Errorf("db path required")
	}
	dsn := path + "?_foreign_keys=on&_busy_timeout=5000&_journal_mode=WAL&_synchronous=NORMAL"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, err
	}
	// sql.Open does not connect yet.
	err = db.Ping()
	if err != nil {
		return nil, err
	}
	return db, nil
}

// beginWrite begins a transaction that writes to the db.
//
// A plain BEGIN, which db.BeginTx runs, takes the write lock at the first write.
// It is a problem when the transaction reads before that:
//
//  1. A reads, without the lock.
//  2. B takes the lock, writes, and commits, which frees the lock.
//  3. A writes. The lock is free, but it fails with "database is locked",
//     as what A read is already old.
//
// Waiting cannot make it new, so SQLite fails at once, without waiting for busy_timeout.
//
// BEGIN IMMEDIATE takes the write lock before A reads, so B cannot write in between.
// Whoever comes later waits for the lock.
// Do not use it for a transaction that only reads. It does not have this problem,
// and would wait for writes for nothing.
//
// db.BeginTx has no option for BEGIN IMMEDIATE, but is still needed to get a *sql.Tx.
// A transaction cannot begin inside another, so the plain one is closed first.
func beginWrite(db *sql.DB, ctx context.Context) (*sql.Tx, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `ROLLBACK; BEGIN IMMEDIATE`)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	return tx, nil
}

// Init initializes the db.
// It is ok to initialize the db multiple times.
func Init(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = createEntryTypesTable(tx)
	if err != nil {
		return err
	}
	err = addRootEntryType(tx)
	if err != nil {
		return err
	}
	err = createDefaultSubEntriesTable(tx)
	if err != nil {
		return err
	}
	err = createDefaultPropertiesTable(tx)
	if err != nil {
		return err
	}
	err = createDefaultEnvironsTable(tx)
	if err != nil {
		return err
	}
	err = createDefaultAccessListTable(tx)
	if err != nil {
		return err
	}
	err = createGlobalsTable(tx)
	if err != nil {
		return err
	}
	err = createEntriesTable(tx)
	if err != nil {
		return err
	}
	err = addRootEntry(tx)
	if err != nil {
		return err
	}
	err = createThumbnailsTable(tx)
	if err != nil {
		return err
	}
	err = createPropertiesTable(tx)
	if err != nil {
		return err
	}
	err = createEnvironsTable(tx)
	if err != nil {
		return err
	}
	err = createAccessListTable(tx)
	if err != nil {
		return err
	}
	err = createLogsTable(tx)
	if err != nil {
		return err
	}
	err = createAccessorsTable(tx) // for user and group
	if err != nil {
		return err
	}
	err = createUserSettingsTable(tx)
	if err != nil {
		return err
	}
	err = createUserDataTable(tx)
	if err != nil {
		return err
	}
	err = addEveryoneGroup(tx)
	if err != nil {
		return err
	}
	err = addAdminGroup(tx)
	if err != nil {
		return err
	}
	err = createGroupMembersTable(tx)
	if err != nil {
		return err
	}
	err = createSessionsTable(tx)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// AddConfigTypes adds entry types of the config and their defaults.
// It adds all of them or none.
func AddConfigTypes(db *sql.DB, ctx context.Context, types []forge.EntryTypeInfo) error {
	tx, err := beginWrite(db, ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	user := forge.UserNameFromContext(ctx)
	if user == "" {
		return forge.Unauthorized("context user unspecified")
	}
	yes, err := isAdmin(tx, ctx, user)
	if err != nil {
		return err
	}
	if !yes {
		return forge.Unauthorized("user doesn't have permission to add config types: %v", user)
	}
	for _, t := range types {
		if t.Name == "root" {
			// root entry type should already be created.
			continue
		}
		err := addEntryType(tx, ctx, t.Name)
		if err != nil {
			return err
		}
	}
	for _, t := range types {
		for _, p := range t.SubEntries {
			err := addDefaultSubEntry(tx, ctx, &forge.Default{EntryType: t.Name, Name: p.Key, Type: p.Type, Value: p.Value})
			if err != nil {
				return err
			}
		}
		for _, p := range t.Properties {
			err := addDefaultProperty(tx, ctx, &forge.Default{EntryType: t.Name, Name: p.Key, Type: p.Type, Value: p.Value})
			if err != nil {
				return err
			}
		}
		for _, p := range t.Environs {
			err := addDefaultEnviron(tx, ctx, &forge.Default{EntryType: t.Name, Name: p.Key, Type: p.Type, Value: p.Value})
			if err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
