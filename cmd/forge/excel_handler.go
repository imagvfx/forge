package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"sort"
	"strings"

	"github.com/imagvfx/forge"
	"github.com/imagvfx/forge/service/sqlite"
	"github.com/xuri/excelize/v2"
)

func (h *pageHandler) handleDownloadAsExcel(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	user := forge.UserNameFromContext(ctx)
	_, err := sqlite.GetUser(h.db, ctx, user)
	if err != nil {
		return err
	}

	// I don't really know why, but r.ParseForm doesn't put the form data in r.Form.
	// this is a temporary workaround.
	r.FormValue("paths")

	paths, ok := r.PostForm["paths"]
	if !ok {
		return fmt.Errorf("please specify paths")
	}
	exposeSub := make(map[string]bool)
	exposeSubTypes := make(map[string][]string)

	validTypes, err := sqlite.FindEntryTypes(h.db, ctx)
	if err != nil {
		return err
	}
	validType := make(map[string]bool)
	for _, t := range validTypes {
		validType[t] = true
	}

	ents := make(map[string][]*forge.Entry)              // [type][]entry
	thumbnail := make(map[string]*forge.Thumbnail)       // [path]thumbnail
	allSubEntry := make(map[string]map[string]bool)      // [type][sub-entry]
	subEntry := make(map[string]map[string]*forge.Entry) // [path][sub-entry]entry
	exposing := make([]*forge.Entry, 0)                  // entries exposing sub entries
	parentTypes := make(map[string][]string)             // [path]sub-entry-types
	for _, pth := range paths {
		ent, err := sqlite.GetEntry(h.db, ctx, pth)
		if err != nil {
			return err
		}
		if ents[ent.Type] == nil {
			ents[ent.Type] = make([]*forge.Entry, 0)
			glbs, err := sqlite.Globals(h.db, ctx, ent.Type)
			if err != nil {
				return err
			}
			expSub := false
			var exp *forge.Global
			for _, g := range glbs {
				if g.Name == "expose_sub_entries" {
					expSub = true
					exp = g
					break
				}
			}
			if expSub {
				expSubTypes := make([]string, 0)
				for _, typ := range strings.Fields(exp.Value) {
					if validType[typ] {
						expSubTypes = append(expSubTypes, typ)
					}
				}
				exposeSub[ent.Type] = expSub
				exposeSubTypes[ent.Type] = expSubTypes
			}
		}
		ents[ent.Type] = append(ents[ent.Type], ent)
		th, err := sqlite.GetThumbnail(h.db, ctx, pth)
		if err != nil {
			var notFound *forge.NotFoundError
			if !errors.As(err, &notFound) {
				return err
			}
		}
		thumbnail[pth] = th
		if !exposeSub[ent.Type] {
			continue
		}
		exposing = append(exposing, ent)
		parentTypes[pth] = exposeSubTypes[ent.Type]
	}
	// Only these properties of sub entries are written.
	subsByPath, err := readSubEntries(h.db, ctx, parentTypes, []string{"assignee", "status", "due"})
	if err != nil {
		return err
	}
	for _, ent := range exposing {
		if allSubEntry[ent.Type] == nil {
			allSubEntry[ent.Type] = make(map[string]bool)
		}
		subEntry[ent.Path] = make(map[string]*forge.Entry)
		for _, sub := range subsByPath[ent.Path] {
			subName := sub.Path[len(ent.Path)+1:]
			allSubEntry[ent.Type][subName] = true
			subEntry[ent.Path][subName] = sub
		}
	}
	sortedSubEntries := make(map[string][]string)
	for typ, sub := range allSubEntry {
		for name := range sub {
			sortedSubEntries[typ] = append(sortedSubEntries[typ], name)
		}
		// TODO: sort by default order?
		sort.Strings(sortedSubEntries[typ])
	}
	propsExport := make(map[string][]string)     // [type][]property
	numProps := make(map[string]int)             // [type]number-of-props
	propIndex := make(map[string]map[string]int) // [type][property]index
	for typ := range ents {
		var props []string
		globals, err := sqlite.Globals(h.db, ctx, typ)
		if err != nil {
			return err
		}
		for _, g := range globals {
			if g.Name == "property_filter" {
				props = strings.Fields(g.Value)
				break
			}
		}
		if props == nil {
			props = make([]string, 0)
			defs, err := sqlite.Defaults(h.db, ctx, typ)
			if err != nil {
				return err
			}
			for _, d := range defs {
				if d.Category != "property" {
					continue
				}
				props = append(props, d.Name)
			}
		}
		propsExport[typ] = props
	}
	for typ, props := range propsExport {
		numProps[typ] = len(props)
		propIndex[typ] = make(map[string]int)
		for i, p := range props {
			propIndex[typ][p] = i
		}
	}
	xl := excelize.NewFile()
	tiny := &tinyThumbnails{}
	sheet_idx := 0
	for typ, typeEnts := range ents {
		sheet, err := addTypeSheet(xl, typ, sheet_idx == 0)
		if err != nil {
			return err
		}
		cell, err := excelize.CoordinatesToCellName(1, 1)
		if err != nil {
			return err
		}
		labels := make([]any, numProps[typ]+3)
		// Bulk update reads only a column named "thumbnail", so the star keeps it
		// from replacing the stored thumbnails with these small jpegs.
		labels[0] = "*thumbnail"
		labels[1] = "parent"
		labels[2] = "name"
		for i, prop := range propsExport[typ] {
			labels[i+3] = prop
		}
		for _, sub := range sortedSubEntries[typ] {
			if strings.Index(sub, "/") == -1 {
				// direct sub entry
				labels = append(labels, "sub:"+sub)
			}
		}
		sheet.SetRow(cell, labels)

		// to look up the column of a label
		labelIndex := make(map[string]int)
		for i, l := range labels {
			labelIndex[l.(string)] = i
		}

		row := 1
		for _, ent := range typeEnts {
			row++
			// thumbnail at first column
			err := tiny.add(xl, typ, row, thumbnail[ent.Path])
			if err != nil {
				return err
			}

			rowData := make([]any, len(labels))
			// rowData[0] is just a placeholder for the thumbnail
			rowData[1] = filepath.Dir(ent.Path)
			rowData[2] = filepath.Base(ent.Path)
			for prop, p := range ent.Property {
				idx, ok := labelIndex[prop]
				if ok {
					rowData[idx] = p.Value
				}
			}

			// NOTE: sub-entry properties are exported for management convenience,
			// so the data can be changed before it is written.
			for _, sub := range sortedSubEntries[ent.Type] {
				subEnt, ok := subEntry[ent.Path][sub]
				if !ok {
					continue
				}
				dirSub, restSub, _ := strings.Cut(sub, "/")
				subIdx := labelIndex["sub:"+dirSub]
				cellData := rowData[subIdx]
				data := ""
				if cellData != nil {
					data = cellData.(string) + "\n"
				}
				if restSub != "" {
					data += restSub + ": "
				}
				assignee := subEnt.Property["assignee"]
				if assignee == nil || assignee.Value == "" {
					data += "(assignee)"
				} else {
					data += assignee.Eval // yes, Eval.
				}
				data += "  "
				status := subEnt.Property["status"]
				if status == nil || status.Value == "" {
					data += "(none)"
				} else {
					data += status.Value
				}
				data += "  "
				due := subEnt.Property["due"]
				if due == nil || due.Value == "" {
					// would not add "(due)" as the cell looks cleaner
				} else {
					data += due.Value
				}
				rowData[subIdx] = data
			}
			cell, err := excelize.CoordinatesToCellName(2, row)
			if err != nil {
				return err
			}
			sheet.SetRow(cell, rowData[1:], excelize.RowOpts{Height: 54})
		}
		sheet.Flush()

		sheet_idx++
	}
	tiny.store(h.db, ctx)
	w.Header().Set("Content-Type", "application/vnd.ms-excel")
	w.Header().Set("Content-Disposition", "attachment;") // filename should be set in the client script.
	xl.WriteTo(w)
	return nil
}

func (h *pageHandler) handleBackupAsExcel(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	user := forge.UserNameFromContext(ctx)
	_, err := sqlite.GetUser(h.db, ctx, user)
	if err != nil {
		return err
	}
	root := strings.TrimSpace(r.FormValue("root"))
	if root == "" {
		return fmt.Errorf("please specify root path to backup")
	}
	rootEnt, err := sqlite.GetEntry(h.db, ctx, root)
	if err != nil {
		return err
	}
	ents, err := sqlite.SearchEntries(h.db, ctx, forge.EntrySearcher{SearchRoot: root, Keywords: strings.Fields("name:")})
	if err != nil {
		return err
	}
	ents = append(ents, rootEnt)
	entsPerType := make(map[string][]*forge.Entry) // [type][]entry
	thumbnail := make(map[string]*forge.Thumbnail) // [path]thumbnail
	for _, ent := range ents {
		if entsPerType[ent.Type] == nil {
			entsPerType[ent.Type] = make([]*forge.Entry, 0)
		}
		entsPerType[ent.Type] = append(entsPerType[ent.Type], ent)
		thumb, err := sqlite.GetThumbnail(h.db, ctx, ent.Path)
		if err != nil {
			var notFound *forge.NotFoundError
			if !errors.As(err, &notFound) {
				return err
			}
		}
		thumbnail[ent.Path] = thumb
	}
	for _, ents := range entsPerType {
		sort.Slice(ents, func(i, j int) bool {
			return strings.Compare(ents[i].Path, ents[j].Path) <= 0
		})
	}
	propsPerType := make(map[string][]string)
	for typ, ents := range entsPerType {
		for _, ent := range ents {
			// only need to check one per type
			props := []string{
				"thumbnail",
				"path",
				"env",
			}
			for _, p := range ent.Property {
				props = append(props, p.Name)
			}
			propsPerType[typ] = props
			break
		}
	}
	entryEnvs := make(map[string]string)
	for _, ent := range ents {
		var envs []*forge.Property
		if ent.Path == root {
			// should save inherited environs for the backup root
			envs, err = sqlite.EntryEnvirons(h.db, ctx, ent.Path)
			if err != nil {
				return err
			}
		} else {
			envs, err = sqlite.GetEnvirons(h.db, ctx, ent.Path)
			if err != nil {
				return err
			}
		}
		environ := make([]string, 0, len(envs))
		for _, e := range envs {
			// giving types to environs was a mistake, they will eventually be simple text
			val := strings.ReplaceAll(e.Eval, "\n", "\\n") // escape newline
			environ = append(environ, e.Name+"="+val)
		}
		entryEnvs[ent.Path] = strings.Join(environ, "\n")
	}

	entryAccessList := make(map[string]string)
	for _, ent := range ents {
		var accs []*forge.Access
		if ent.Path == root {
			// should save inherited accesses for the backup root
			accs, err = sqlite.EntryAccessList(h.db, ctx, ent.Path)
			if err != nil {
				return err
			}
		} else {
			accs, err = sqlite.GetAccessList(h.db, ctx, ent.Path)
			if err != nil {
				return err
			}
		}
		accessList := make([]string, 0, len(accs))
		for _, a := range accs {
			// giving types to environs was a mistake, they will eventually be simple text
			accessList = append(accessList, a.Name+"="+a.Value)
		}
		entryAccessList[ent.Path] = strings.Join(accessList, "\n")
	}
	xl := excelize.NewFile()
	tiny := &tinyThumbnails{}
	sheet_idx := 0
	for typ, ents := range entsPerType {
		sheet, err := addTypeSheet(xl, typ, sheet_idx == 0)
		if err != nil {
			return err
		}
		firstEnt := ents[0]
		props := make([]string, 0, len(firstEnt.Property))
		for prop := range firstEnt.Property {
			props = append(props, prop)
		}
		sort.Strings(props)
		// Bulk update reads only a column named "thumbnail", so the star keeps it
		// from replacing the stored thumbnails with these small jpegs.
		labels := []any{
			"*thumbnail",
			"path",
			"env",
			"access",
		}
		for _, prop := range props {
			labels = append(labels, prop)
		}
		cell, _ := excelize.CoordinatesToCellName(1, 1)
		sheet.SetRow(cell, labels)

		row := 2 // first row is for labels
		for _, ent := range ents {
			// thumbnail
			err := tiny.add(xl, typ, row, thumbnail[ent.Path])
			if err != nil {
				return err
			}
			// props
			cell, err = excelize.CoordinatesToCellName(2, row)
			if err != nil {
				return err
			}
			rowData := make([]any, 0, len(props)+1)
			rowData = append(rowData, ent.Path)
			rowData = append(rowData, entryEnvs[ent.Path])
			rowData = append(rowData, entryAccessList[ent.Path])
			for _, prop := range props {
				p := ent.Property[prop]
				rowData = append(rowData, p.Value)
			}
			err = sheet.SetRow(cell, rowData, excelize.RowOpts{Height: 54})
			if err != nil {
				return err
			}
			row++
		}
		sheet.Flush()
		sheet_idx++
	}
	tiny.store(h.db, ctx)
	w.Header().Set("Content-Type", "application/vnd.ms-excel")
	w.Header().Set("Content-Disposition", "attachment;") // filename should be set in the client script.
	xl.WriteTo(w)
	return nil
}

// addTypeSheet adds the sheet of an entry type and opens its stream writer.
// The first sheet renames the default one instead of adding a new one.
// The sheet fits the thumbnail column and freezes the label row.
func addTypeSheet(xl *excelize.File, typ string, first bool) (*excelize.StreamWriter, error) {
	if first {
		xl.SetSheetName("Sheet1", typ)
	} else {
		xl.NewSheet(typ)
	}
	sheet, err := xl.NewStreamWriter(typ)
	if err != nil {
		return nil, err
	}
	// 16 is not in pixels.
	sheet.SetColWidth(1, 1, 16)
	err = sheet.SetPanes(&excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	if err != nil {
		return nil, err
	}
	return sheet, nil
}

// tinyThumbnails puts thumbnails in the sheets and keeps the tiny jpegs made
// on the spot, to store them after the export.
type tinyThumbnails struct {
	made []*forge.Thumbnail
}

// add puts the tiny jpeg of the thumbnail in the first column of the row.
// A nil thumbnail leaves the cell empty.
func (t *tinyThumbnails) add(xl *excelize.File, sheet string, row int, thumb *forge.Thumbnail) error {
	if thumb == nil {
		return nil
	}
	made := thumb.Tiny == nil
	data, err := excelThumbnail(thumb)
	if err != nil {
		return err
	}
	if made {
		thumb.Tiny = data
		t.made = append(t.made, thumb)
	}
	return addExcelThumbnail(xl, sheet, row, data)
}

// store saves the tiny jpegs made on the spot, so the next export is faster.
// A failure is only logged, as the export itself is done.
func (t *tinyThumbnails) store(db *sql.DB, ctx context.Context) {
	err := sqlite.SetTinyThumbnails(db, ctx, t.made)
	if err != nil {
		log.Printf("set tiny thumbnails: %v", err)
	}
}
