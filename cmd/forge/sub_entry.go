package main

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"

	"github.com/imagvfx/forge"
	"github.com/imagvfx/forge/service/sqlite"
)

// readSubEntries reads the sub entries of parents together.
// A parent without types gets its direct children.
// Others get their descendants of the types, and nested parents all get them.
// It loads only props when props is not empty.
func readSubEntries(db *sql.DB, ctx context.Context, parentTypes map[string][]string, props []string) (map[string][]*forge.Entry, error) {
	// Group parents by how their sub entries are read.
	parents := make([]string, 0)
	typedParents := make(map[string][]string)
	for p, typs := range parentTypes {
		if len(typs) == 0 {
			parents = append(parents, p)
			continue
		}
		key := strings.Join(typs, " ")
		typedParents[key] = append(typedParents[key], p)
	}
	// Read direct children.
	subs := make(map[string][]*forge.Entry)
	found, err := sqlite.FindEntries(db, ctx, forge.EntryFinder{ParentPaths: parents, Properties: props})
	if err != nil {
		return nil, err
	}
	for _, e := range found {
		parent := filepath.Dir(e.Path)
		subs[parent] = append(subs[parent], e)
	}
	// Read descendants of the types for parents that expose the same types.
	for key, paths := range typedParents {
		found, err := sqlite.FindEntries(db, ctx, forge.EntryFinder{AncestorPaths: paths, Types: strings.Fields(key), Properties: props})
		if err != nil {
			return nil, err
		}
		isParent := make(map[string]bool)
		for _, p := range paths {
			isParent[p] = true
		}
		for _, e := range found {
			for p := filepath.Dir(e.Path); p != "/"; p = filepath.Dir(p) {
				if isParent[p] {
					subs[p] = append(subs[p], e)
				}
			}
		}
	}
	return subs, nil
}
