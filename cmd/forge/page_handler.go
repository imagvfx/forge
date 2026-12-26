package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/md5"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/imagvfx/forge"
	"github.com/imagvfx/forge/service/sqlite"
)

func httpStatusFromError(err error) int {
	if err == nil {
		return http.StatusOK
	}
	var notFound *forge.NotFoundError
	if errors.As(err, &notFound) {
		return http.StatusNotFound
	}
	var unauthorized *forge.UnauthorizedError
	if errors.As(err, &unauthorized) {
		return http.StatusUnauthorized
	}
	return http.StatusBadRequest
}

func handleError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	status := httpStatusFromError(err)
	if status == http.StatusNotFound {
		http.Error(w, err.Error(), status)
		return
	}
	// Log unauthorized and undefined errors.
	log.Print(err)
	http.Error(w, err.Error(), status)
}

type pageHandler struct {
	db    *sql.DB
	cfg   *forge.Config
	login *loginHandler
}

func (h *pageHandler) Handler(handleFunc func(ctx context.Context, w http.ResponseWriter, r *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := func() error {
			session, err := getSession(r)
			if err != nil {
				clearSession(w)
				return err
			}
			user := session["user"]
			if user == "" {
				h.login.Handle(w, r)
				return nil
			}
			err = checkSession(h.db, r.Context(), session)
			var notFound *forge.NotFoundError
			if errors.As(err, &notFound) {
				clearSession(w)
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return nil
			}
			if err != nil {
				return err
			}
			ctx := forge.ContextWithContextID(r.Context(), uuid.NewString())
			ctx = forge.ContextWithUserName(ctx, user)
			return handleFunc(ctx, w, r)
		}()
		handleError(w, err)
	}
}

type statusCount struct {
	Normal int
	Temp   int
}

// buildStatusSummary counts normal and temporary statuses per entry type.
func buildStatusSummary(subEntsByTypeByGroup map[string]map[string][]*forge.Entry) map[string]map[string]*statusCount {
	summary := make(map[string]map[string]*statusCount)
	for typ, byType := range subEntsByTypeByGroup {
		num := make(map[string]*statusCount)
		for _, byGroup := range byType {
			for _, ent := range byGroup {
				statVal := ""
				stat := ent.Property["status"]
				if stat != nil {
					statVal = stat.Value
				}
				c := num[statVal]
				if c == nil {
					c = &statusCount{}
					num[statVal] = c
				}
				if isTempStatus(ent) {
					c.Temp += 1
				} else {
					c.Normal += 1
				}
			}
		}
		summary[typ] = num
	}
	return summary
}

func isTempStatus(ent *forge.Entry) bool {
	prop := ent.Property["temp_status"]
	if prop == nil {
		return false
	}
	return strings.TrimSpace(prop.Value) != ""
}

// searchQuery is a search on the entry page, split into its options and the
// words to search for.
type searchQuery struct {
	mode    string   // -mode:
	by      string   // -by:
	subs    []string // -sub:
	gets    []string // -get:
	group   string   // -group:
	hasType bool     // a type= or type: word
	words   []string // words other than the options above
}

// parseSearchQuery splits a search into its options and words.
// A later option replaces an earlier one of the same kind.
func parseSearchQuery(search string) searchQuery {
	var sq searchQuery
	for _, q := range strings.Fields(search) {
		v, ok := strings.CutPrefix(q, "-mode:")
		if ok {
			sq.mode = v
			continue
		}
		v, ok = strings.CutPrefix(q, "-by:")
		if ok {
			sq.by = v
			continue
		}
		v, ok = strings.CutPrefix(q, "-sub:")
		if ok {
			sq.subs = strings.Split(v, ",")
			continue
		}
		v, ok = strings.CutPrefix(q, "-get:")
		if ok {
			sq.gets = strings.Split(v, ",")
			continue
		}
		v, ok = strings.CutPrefix(q, "-group:")
		if ok {
			sq.group = v
			continue
		}
		if strings.HasPrefix(q, "type=") || strings.HasPrefix(q, "type:") {
			sq.hasType = true
		}
		sq.words = append(sq.words, q)
	}
	return sq
}

// inheritedThumbnails returns the path of the thumbnail to show for each
// entry, which is the entry's own or the nearest ancestor's.
// It walks up from all entries together and checks the unchecked paths of
// each step with one call of hasThumbnails, so shared ancestors are read once.
func inheritedThumbnails(ents []*forge.Entry, hasThumbnails func(paths []string) (map[string]bool, error)) (map[string]string, error) {
	hasThumbnail := make(map[string]bool)
	thumbnailPath := make(map[string]string)
	thumbnailChecked := make(map[string]bool)
	for _, ent := range ents {
		thumbnailChecked[ent.Path] = true
		if ent.HasThumbnail {
			hasThumbnail[ent.Path] = true
		}
	}
	lookup := make(map[string]string)
	for _, ent := range ents {
		lookup[ent.Path] = ent.Path
	}
	for len(lookup) != 0 {
		unchecked := make([]string, 0)
		queued := make(map[string]bool)
		for entPath, pth := range lookup {
			for thumbnailChecked[pth] && !hasThumbnail[pth] && pth != "/" {
				pth = filepath.Dir(pth)
			}
			if hasThumbnail[pth] {
				thumbnailPath[entPath] = pth
				delete(lookup, entPath)
				continue
			}
			if thumbnailChecked[pth] {
				// Reached the root without a thumbnail.
				delete(lookup, entPath)
				continue
			}
			lookup[entPath] = pth
			if !queued[pth] {
				queued[pth] = true
				unchecked = append(unchecked, pth)
			}
		}
		if len(unchecked) == 0 {
			break
		}
		has, err := hasThumbnails(unchecked)
		if err != nil {
			return nil, err
		}
		for pth, ok := range has {
			thumbnailChecked[pth] = true
			hasThumbnail[pth] = ok
		}
	}
	return thumbnailPath, nil
}

// prevNextEntries returns the siblings before and after the entry in path
// order, wrapping around at both ends.
// It returns nils when the entry has no other sibling.
func prevNextEntries(siblings []*forge.Entry, path string) (*forge.Entry, *forge.Entry) {
	if len(siblings) <= 1 {
		return nil, nil
	}
	sort.Slice(siblings, func(i, j int) bool {
		return siblings[i].Path < siblings[j].Path
	})
	idx := -1
	for i := range siblings {
		if siblings[i].Path == path {
			idx = i
			break
		}
	}
	p := idx - 1
	if p < 0 {
		p = len(siblings) - 1
	}
	n := idx + 1
	if n >= len(siblings) {
		n = 0
	}
	return siblings[p], siblings[n]
}

func (h *pageHandler) handleEntry(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	path := r.URL.Path
	user := forge.UserNameFromContext(ctx)
	u, err := sqlite.GetUser(h.db, ctx, user)
	if err != nil {
		return err
	}
	isAdmin, err := sqlite.IsAdmin(h.db, ctx, user)
	if err != nil {
		return err
	}
	userWritable := false
	err = sqlite.UserWrite(h.db, ctx, path)
	if err != nil {
		var ne *forge.NotFoundError
		var ue *forge.UnauthorizedError
		if !errors.As(err, &ne) && !errors.As(err, &ue) {
			return err
		}
	} else {
		userWritable = true
	}
	setting, err := sqlite.GetUserSetting(h.db, ctx, user)
	if err != nil {
		return err
	}
	pageSetting, err := sqlite.GetUserDataSection(h.db, ctx, user, "entry_page")
	if err != nil {
		var e *forge.NotFoundError
		if !errors.As(err, &e) {
			return err
		}
		// prevent nil dereference
		pageSetting = &forge.UserDataSection{}
	}
	ent, err := sqlite.GetEntry(h.db, ctx, path)
	if err != nil {
		return err
	}
	props, err := sqlite.EntryProperties(h.db, ctx, path)
	if err != nil {
		return err
	}
	versionType, versionProps, versions, nextVersion, err := h.readVersions(ctx, ent)
	if err != nil {
		return err
	}
	copiedProps, isCurrentVersion, err := h.copiedProperties(ctx, ent)
	if err != nil {
		return err
	}
	envs, err := sqlite.EntryEnvirons(h.db, ctx, path)
	if err != nil {
		return err
	}
	acs, err := sqlite.EntryAccessList(h.db, ctx, path)
	if err != nil {
		return err
	}
	// Get entries from current path or search results.
	resultsFromSearch := false
	var subEnts []*forge.Entry
	search := r.FormValue("search")
	if r.FormValue("search_query") != "" {
		// previously we used "search_query" field instead of "search".
		search = r.FormValue("search_query")
	}
	searchEntryType := r.FormValue("search_entry_type")
	if _, ok := r.Form["search_entry_type"]; ok {
		if searchEntryType != setting.EntryPageSearchEntryType {
			err := sqlite.UpdateUserSetting(h.db, ctx, forge.UserSettingUpdater{User: user, Key: "entry_page_search_entry_type", Value: searchEntryType})
			if err != nil {
				return err
			}
			// the update doesn't affect the setting we already read
			setting.EntryPageSearchEntryType = searchEntryType
		}
	}
	var sq searchQuery
	if search != "" || searchEntryType != "" {
		// User pressed the search button.
		// Note that it clears the search instead if every search field is empty.
		err := func() error {
			if searchEntryType == "" && search == "" {
				// user is not searching
				return nil
			}
			resultsFromSearch = true
			sq = parseSearchQuery(search)
			if sq.mode == "entry" {
				// TODO: delete this mode when ui use '-by' search on Alt+Enter
				//
				// sql cannot handle the query if the path list is too long,
				// so get them one by one
				paths := make([]string, 0)
				for _, q := range sq.words {
					if strings.HasPrefix(q, "/") {
						paths = append(paths, q)
					}
				}
				for _, p := range paths {
					ent, err := sqlite.GetEntry(h.db, ctx, p)
					if err != nil {
						var e *forge.NotFoundError
						if !errors.As(err, &e) {
							return err
						}
						continue
					}
					subEnts = append(subEnts, ent)
				}
				return nil
			}
			if sq.by != "" {
				vals := make([]string, 0, len(sq.words))
				for _, q := range sq.words {
					if strings.HasPrefix(q, "-") {
						continue
					}
					vals = append(vals, q)
				}
				ents, err := sqlite.SearchEntriesByPropertyValues(h.db, ctx, path, sq.by, vals)
				if err != nil {
					return err
				}
				subEnts = append(subEnts, ents...)
				return nil
			}
			// default search
			keywords := sq.words
			if !sq.hasType && searchEntryType != "" {
				keywords = append([]string{"type=" + searchEntryType}, keywords...)
			}
			ents, err := sqlite.SearchEntries(h.db, ctx, forge.EntrySearcher{SearchRoot: path, Keywords: keywords})
			if err != nil {
				return err
			}
			subEnts = ents
			return nil
		}()
		if err != nil {
			return err
		}
	}
	hiddenTypes, err := h.hiddenTypes(ctx)
	if err != nil {
		return err
	}
	if !resultsFromSearch {
		// Normal entry page
		subEnts, err = sqlite.SubEntries(h.db, ctx, path)
		if err != nil {
			return err
		}
		subEnts = slices.DeleteFunc(subEnts, func(e *forge.Entry) bool { return slices.Contains(hiddenTypes, e.Type) })
		searchEntryType = setting.EntryPageSearchEntryType
	}
	if len(sq.subs) > 0 {
		origSubEnts := subEnts
		subEnts = make([]*forge.Entry, 0)
		for _, ent := range origSubEnts {
			for _, name := range sq.subs {
				ent, err := sqlite.GetEntry(h.db, ctx, ent.Path+"/"+name)
				if err != nil {
					var e *forge.NotFoundError
					if !errors.As(err, &e) {
						return err
					}
					continue
				}
				subEnts = append(subEnts, ent)
			}
		}
	}
	newSubEnts := make(map[string]*forge.Entry)
	if len(sq.gets) > 0 {
		for _, ent := range subEnts {
			for _, typ := range sq.gets {
				if typ == ent.Type {
					newSubEnts[ent.Path] = ent
					break
				}
			}
			if _, ok := newSubEnts[ent.Path]; ok {
				// ent is already one of the needed types.
				continue
			}
			// get the ancestor of the types, if there is one.
			ancs, err := sqlite.FindEntries(h.db, ctx, forge.EntryFinder{
				ChildPath: &ent.Path,
				Types:     sq.gets,
			})
			if err != nil {
				return err
			}
			if len(ancs) == 0 {
				continue
			}
			sort.Slice(ancs, func(i, j int) bool {
				// reverse sort, so the nearest ancestor comes first.
				return strings.Compare(ancs[i].Path, ancs[j].Path) > 0
			})
			anc := ancs[0]
			newSubEnts[anc.Path] = anc
		}
		subEnts = make([]*forge.Entry, 0, len(newSubEnts))
		for _, ent := range newSubEnts {
			subEnts = append(subEnts, ent)
		}
		sort.Slice(subEnts, func(i, j int) bool {
			return strings.Compare(subEnts[i].Path, subEnts[j].Path) < 0
		})
	}
	// Organize the sub entries by type and by parent.
	subEntsByTypeByGroup := make(map[string]map[string][]*forge.Entry) // map[type]map[parent]
	if !resultsFromSearch {
		// Even without any sub entry, the entry page needs the sub type labels.
		p := ent.Property[".sub_entry_types"]
		if p != nil {
			for _, subtyp := range strings.Split(p.Value, ",") {
				if subtyp != "" {
					t := strings.TrimSpace(subtyp)
					subEntsByTypeByGroup[t] = make(map[string][]*forge.Entry)
				}
			}
		}
	}
	entryByPath := make(map[string]*forge.Entry)
	groupByProp := setting.EntryGroupBy
	if sq.group != "" {
		groupByProp = sq.group
	}
	if groupByProp == "" {
		for _, e := range subEnts {
			// at least one group is needed
			if subEntsByTypeByGroup[e.Type] == nil {
				// This should come from search results.
				subEntsByTypeByGroup[e.Type] = make(map[string][]*forge.Entry)
			}
			byGroup := subEntsByTypeByGroup[e.Type]
			if byGroup[""] == nil {
				byGroup[""] = make([]*forge.Entry, 0)
			}
			byGroup[""] = append(byGroup[""], e)
			subEntsByTypeByGroup[e.Type] = byGroup
		}
	} else if groupByProp == "parent" {
		for _, e := range subEnts {
			if subEntsByTypeByGroup[e.Type] == nil {
				// This should come from search results.
				subEntsByTypeByGroup[e.Type] = make(map[string][]*forge.Entry)
			}
			byGroup := subEntsByTypeByGroup[e.Type]
			parent := filepath.Dir(e.Path)
			if _, ok := entryByPath[parent]; !ok {
				p, err := sqlite.GetEntry(h.db, ctx, parent)
				if err != nil {
					return err
				}
				entryByPath[parent] = p
			}
			if e.Path == "/" {
				parent = ""
			}
			if byGroup[parent] == nil {
				byGroup[parent] = make([]*forge.Entry, 0)
			}
			byGroup[parent] = append(byGroup[parent], e)
			subEntsByTypeByGroup[e.Type] = byGroup
		}
	} else {
		var sub, prop string
		before, after, found := strings.Cut(groupByProp, ".")
		if found {
			sub = before
			prop = after
		} else {
			prop = before
		}
		for _, ent := range subEnts {
			byGroup := subEntsByTypeByGroup[ent.Type]
			if byGroup == nil {
				// This should come from search results.
				byGroup = make(map[string][]*forge.Entry)
			}
			path := ent.Path
			if sub != "" {
				path += "/" + sub
			}
			var e *forge.Entry
			if _, ok := entryByPath[path]; !ok {
				e, err = sqlite.GetEntry(h.db, ctx, path)
				if err != nil {
					var e *forge.NotFoundError
					if !errors.As(err, &e) {
						return err
					}
				}
			}
			v := ""
			if prop != "" && e != nil {
				pr := e.Property[prop]
				if pr != nil {
					v = pr.Eval
				}
			}
			if byGroup[v] == nil {
				byGroup[v] = make([]*forge.Entry, 0)
			}
			byGroup[v] = append(byGroup[v], ent)
			subEntsByTypeByGroup[ent.Type] = byGroup
		}
	}
	statusSummary := buildStatusSummary(subEntsByTypeByGroup)
	searches := make([][][2]string, 0)
	searchAt := []string{"/"}
	if ent.Path != "/" {
		toks := strings.Split(ent.Path, "/")
		showPath := strings.Join(toks[:2], "/")
		searchAt = append(searchAt, showPath)
	}
	for _, at := range searchAt {
		atSearches := make([][2]string, 0)
		show, err := sqlite.GetEntry(h.db, ctx, at)
		if err != nil {
			return err
		}
		search, ok := show.Property["search"]
		if ok {
			for _, s := range strings.Split(search.Eval, "\n") {
				if s == "" {
					atSearches = append(atSearches, [2]string{})
					continue
				}
				name, query, ok := strings.Cut(s, "|")
				if !ok {
					continue
				}
				atSearches = append(atSearches, [2]string{name, query})
			}
		}
		searches = append(searches, atSearches)
	}
	tag := make(map[string]map[string]bool)
	for _, ent := range subEnts {
		for _, p := range ent.Property {
			if p.Type == "tag" && p.Name == "tag" {
				if tag[p.Name] == nil {
					tag[p.Name] = make(map[string]bool)
				}
				for _, v := range strings.Split(p.Value, "\n") {
					if v == "" {
						continue
					}
					tag[p.Name][v] = true
				}
			}
		}
	}
	entryTags := make(map[string][]string)
	for t, val := range tag {
		entryTags[t] = make([]string, 0, len(val))
		for v := range val {
			entryTags[t] = append(entryTags[t], v)
		}
		sort.Strings(entryTags[t])
	}
	// Sort sub entries.
	entrySortProp := make(map[string]string)
	entrySortDesc := make(map[string]bool)
	for typ, prop := range setting.EntryPageSortProperty {
		if prop == "" {
			continue
		}
		desc := false
		prefix := string(prop[0])
		if prefix == "+" {
		} else if prefix == "-" {
			desc = true
		} else {
			continue
		}
		prop = prop[1:]
		entrySortProp[typ] = prop
		entrySortDesc[typ] = desc
	}
	sortEntries := func(ents []*forge.Entry) {
		sort.Slice(ents, func(i, j int) bool {
			a := ents[i]
			b := ents[j]
			cmp := strings.Compare(a.Type, b.Type)
			if cmp != 0 {
				return cmp < 0
			}
			typ := a.Type
			k := 1
			if entrySortDesc[typ] {
				k = -1
			}
			cmp = func() int {
				sortProp := entrySortProp[typ]
				if sortProp == "" {
					return 0
				}
				aProp := a.Property[sortProp]
				if aProp == nil {
					return -1
				}
				bProp := b.Property[sortProp]
				if bProp == nil {
					return 1
				}
				// Even when properties have the same name, their types can be different.
				cmp := k * strings.Compare(aProp.Type, bProp.Type)
				if cmp != 0 {
					return cmp
				}
				if aProp.Value == "" {
					cmp++
				}
				if bProp.Value == "" {
					cmp--
				}
				if cmp != 0 {
					return cmp
				}
				cmp = k * forge.CompareProperty(aProp.Type, aProp.Value, bProp.Value)
				if cmp != 0 {
					return cmp
				}
				// Entries with the same value are always sorted by name in ascending order.
				return strings.Compare(a.Name(), b.Name())
			}()
			if cmp != 0 {
				return cmp < 0
			}
			// Sort entries by path, in the order set by entrySortDesc.
			cmp = k * strings.Compare(a.Path, b.Path)
			return cmp <= 0
		})
	}
	for _, byGroup := range subEntsByTypeByGroup {
		for _, subEnts := range byGroup {
			sortEntries(subEnts)
		}
	}
	// Determine property filter for entry types
	defaultProp := make(map[string]map[string]bool)
	propFilters := make(map[string][]string)
	entTypes := []string{ent.Type}
	for typ := range subEntsByTypeByGroup {
		if typ != ent.Type {
			entTypes = append(entTypes, typ)
		}
	}
	sortProps := func(props []string) {
		sort.Slice(props, func(i, j int) bool {
			a := props[i]
			b := props[j]
			if !strings.HasPrefix(a, ".") && strings.HasPrefix(b, ".") {
				return true
			}
			if strings.HasPrefix(a, ".") && !strings.HasPrefix(b, ".") {
				return false
			}
			cmp := strings.Compare(a, b)
			return cmp <= 0
		})
	}
	baseTypes, err := sqlite.FindBaseEntryTypes(h.db, ctx)
	if err != nil {
		return err
	}
	for _, typ := range baseTypes {
		defaults, err := sqlite.Defaults(h.db, ctx, typ)
		if err != nil {
			return err
		}
		for _, d := range defaults {
			if d.Category == "property" && !strings.HasPrefix(d.Name, ".") {
				if defaultProp[typ] == nil {
					defaultProp[typ] = make(map[string]bool)
				}
				defaultProp[typ][d.Name] = true
			}
		}
		// global property filter
		g, err := sqlite.GetGlobal(h.db, ctx, typ, "property_filter")
		if err != nil {
			var e *forge.NotFoundError
			if !errors.As(err, &e) {
				return err
			}
			// no filter exists
			props := make([]string, 0)
			for p := range defaultProp[typ] {
				if !strings.HasPrefix(p, ".") {
					props = append(props, p)
				}
			}
			sortProps(props)
			propFilters[typ] = props
			continue
		}
		propFilters[typ] = strings.Fields(g.Value)
	}
	for typ := range propFilters {
		for _, p := range propFilters[typ] {
			delete(defaultProp[typ], p)
		}
	}
	hiddenProps := make(map[string][]string)
	for typ, prop := range defaultProp {
		hiddenProps[typ] = make([]string, 0)
		for p := range prop {
			hiddenProps[typ] = append(hiddenProps[typ], p)
		}
	}
	for _, props := range hiddenProps {
		sortProps(props)
	}
	dirEntryVisibleProp := make(map[string]bool)
	for _, p := range propFilters[ent.Type] {
		dirEntryVisibleProp[p] = true
	}
	dirEntryHiddenProps := make([]string, 0)
	for _, p := range ent.Property {
		if !dirEntryVisibleProp[p.Name] {
			dirEntryHiddenProps = append(dirEntryHiddenProps, p.Name)
		}
	}
	sortProps(dirEntryHiddenProps)
	// Get sub entries if needed.
	subEntryGroups := make(map[string][][]*forge.Entry)
	subEntryTypes := make(map[string][]string)
	showSubEntry := make(map[string]bool)
	summarySubEntry := make(map[string]bool)
	validTypes, err := sqlite.FindEntryTypes(h.db, ctx)
	if err != nil {
		return err
	}
	validType := make(map[string]bool)
	for _, typ := range validTypes {
		validType[typ] = true
	}
	for _, sub := range subEnts {
		_, ok := subEntryTypes[sub.Type]
		if ok {
			continue
		}
		// expose_sub_entries might have entry types to expose later.
		subtypes, err := sqlite.GetGlobal(h.db, ctx, sub.Type, "expose_sub_entries")
		if err != nil {
			var e *forge.NotFoundError
			if !errors.As(err, &e) {
				return err
			}
			continue
		}
		showSubEntry[sub.Type] = true
		subEntryTypes[sub.Type] = strings.Fields(subtypes.Value)
		// summary_sub_entries needs expose_sub_entries to take effect
		_, err = sqlite.GetGlobal(h.db, ctx, sub.Type, "summary_sub_entries")
		if err != nil {
			var e *forge.NotFoundError
			if !errors.As(err, &e) {
				return err
			}
			continue
		}
		summarySubEntry[sub.Type] = true
	}
	// Sub entries only show these properties and sort by their sort property.
	subProps := []string{"status", "temp_status", "assignee", "reviewer", "due"}
	for _, prop := range entrySortProp {
		if !slices.Contains(subProps, prop) {
			subProps = append(subProps, prop)
		}
	}
	// Read sub entries of the exposing entries together.
	parentTypes := make(map[string][]string)
	for _, sub := range subEnts {
		typs, ok := subEntryTypes[sub.Type]
		if !ok {
			continue
		}
		if len(typs) == 0 {
			parentTypes[sub.Path] = nil
			continue
		}
		valids := []string{}
		for _, typ := range typs {
			if !validType[typ] {
				continue
			}
			valids = append(valids, typ)
		}
		if len(valids) == 0 {
			continue
		}
		parentTypes[sub.Path] = valids
	}
	subsByPath, err := readSubEntries(h.db, ctx, parentTypes, subProps)
	if err != nil {
		return err
	}
	subEntriesByParent := make(map[*forge.Entry][]*forge.Entry)
	for _, sub := range subEnts {
		_, ok := subEntryTypes[sub.Type]
		if !ok {
			continue
		}
		subEntriesByParent[sub] = subsByPath[sub.Path]
	}
	for sub, subEntList := range subEntriesByParent {
		sortEntries(subEntList)
		entryOrder := make(map[string]int)
		for i, subEnt := range subEntList {
			entryOrder[subEnt.Path] = i
		}
		toks := make(map[string][]string)
		for _, subEnt := range subEntList {
			remain := subEnt.Path[len(sub.Path)+1:]
			toks[subEnt.Path] = strings.Split(remain, "/")
		}
		sort.Slice(subEntList, func(i, j int) bool {
			a := subEntList[i]
			b := subEntList[j]
			n := len(toks[a.Path])
			if len(toks[b.Path]) < n {
				n = len(toks[b.Path])
			}
			aPath := sub.Path
			bPath := sub.Path
			for i := 0; i < n; i++ {
				aPath += "/" + toks[a.Path][i]
				bPath += "/" + toks[b.Path][i]
				aOrd := entryOrder[aPath]
				bOrd := entryOrder[bPath]
				if aOrd == bOrd {
					continue
				}
				return aOrd < bOrd
			}
			return strings.Compare(a.Path, b.Path) < 0
		})
		groups := make([][]*forge.Entry, 0)
		oldg := ""
		grp := make([]*forge.Entry, 0)
		for _, subEnt := range subEntList {
			remain := subEnt.Path[len(sub.Path)+1:]
			g, _, _ := strings.Cut(remain, "/")
			if g != oldg && len(grp) != 0 {
				groups = append(groups, grp)
				grp = make([]*forge.Entry, 0)
			}
			grp = append(grp, subEnt)
			oldg = g
		}
		if len(grp) != 0 {
			groups = append(groups, grp)
		}
		subEntryGroups[sub.Path] = groups
	}
	// The dir entry shows its due like a sub entry, so it needs its end status too.
	// TODO: weird way to get all sub types, fix when we have a global one.
	endTypes := []string{ent.Type}
	for typ, gtyps := range subEntryTypes {
		endTypes = append(endTypes, typ)
		endTypes = append(endTypes, gtyps...)
	}
	endStatus := make(map[string]map[string]bool)
	for _, t := range endTypes {
		if endStatus[t] != nil {
			continue
		}
		endStatus[t] = make(map[string]bool)
		g, err := sqlite.GetGlobal(h.db, ctx, t, "end_status")
		if err != nil {
			var e *forge.NotFoundError
			if !errors.As(err, &e) {
				return err
			}
			continue
		}
		stats := strings.Fields(g.Value)
		for _, s := range stats {
			if s == "_" {
				s = ""
			}
			endStatus[t][s] = true
		}
	}
	possibleStatus, err := readPossibleStatus(h.db, ctx, baseTypes)
	if err != nil {
		return err
	}
	// Get thumbnail paths of entries.
	thumbnailPath, err := inheritedThumbnails(append(subEnts, ent), func(paths []string) (map[string]bool, error) {
		return sqlite.HasThumbnails(h.db, ctx, paths)
	})
	if err != nil {
		return fmt.Errorf("check thumbnail info: %w", err)
	}
	entryPinned := false
	for _, p := range setting.PinnedPaths {
		if p == path {
			entryPinned = true
			break
		}
	}
	var prevEntry *forge.Entry
	var nextEntry *forge.Entry
	if !resultsFromSearch && ent.Path != "/" {
		// Normal entry page
		siblings, err := sqlite.SubEntries(h.db, ctx, filepath.Dir(ent.Path))
		if err != nil {
			return err
		}
		prevEntry, nextEntry = prevNextEntries(siblings, ent.Path)
	}
	users, err := sqlite.ActiveUsers(h.db, ctx)
	if err != nil {
		return err
	}
	disabledUsers, err := sqlite.DisabledUsers(h.db, ctx)
	if err != nil {
		return err
	}
	recipe := struct {
		User                     *forge.User
		UserIsAdmin              bool
		UserWritable             bool
		UserSetting              *forge.UserSetting
		PageSetting              *forge.UserDataSection
		DirEntry                 *forge.Entry
		EntryByPath              map[string]*forge.Entry
		PrevEntry                *forge.Entry
		NextEntry                *forge.Entry
		DirEntryPinned           bool
		SearchEntryType          string
		Search                   string
		QueryHasType             bool
		ResultsFromSearch        bool
		GroupByOverride          string
		GroupByProp              string
		EntriesByTypeByGroup     map[string]map[string][]*forge.Entry
		StatusSummary            map[string]map[string]*statusCount
		EndStatus                map[string]map[string]bool
		Searches                 [][][2]string // [at][][name, query]
		EntryTags                map[string][]string
		ShowSubEntry             map[string]bool
		SummarySubEntry          map[string]bool
		SubEntryGroups           map[string][][]*forge.Entry
		DirEntryHiddenProperties []string
		HiddenProperties         map[string][]string
		PropertyFilters          map[string][]string
		PossibleStatus           map[string][]forge.Status
		Properties               []*forge.Property
		HiddenTypes              []string
		VersionType              string
		VersionProperties        map[string]bool
		Versions                 []*forge.Entry
		NextVersionName          string
		CopiedProperties         map[string]bool
		IsCurrentVersion         bool
		Environs                 []*forge.Property
		AccessList               []*forge.Access
		ThumbnailPath            map[string]string
		BaseEntryTypes           []string
		Users                    []*forge.User
		DisabledUsers            []*forge.User
	}{
		User:                     u,
		UserIsAdmin:              isAdmin,
		UserWritable:             userWritable,
		UserSetting:              setting,
		PageSetting:              pageSetting,
		DirEntry:                 ent,
		EntryByPath:              entryByPath,
		PrevEntry:                prevEntry,
		NextEntry:                nextEntry,
		DirEntryPinned:           entryPinned,
		SearchEntryType:          searchEntryType,
		Search:                   search,
		QueryHasType:             sq.hasType,
		ResultsFromSearch:        resultsFromSearch,
		GroupByOverride:          sq.group,
		GroupByProp:              groupByProp,
		EntriesByTypeByGroup:     subEntsByTypeByGroup,
		StatusSummary:            statusSummary,
		EndStatus:                endStatus,
		Searches:                 searches,
		EntryTags:                entryTags,
		ShowSubEntry:             showSubEntry,
		SummarySubEntry:          summarySubEntry,
		SubEntryGroups:           subEntryGroups,
		DirEntryHiddenProperties: dirEntryHiddenProps,
		HiddenProperties:         hiddenProps,
		PropertyFilters:          propFilters,
		PossibleStatus:           possibleStatus,
		Properties:               props,
		HiddenTypes:              hiddenTypes,
		VersionType:              versionType,
		VersionProperties:        versionProps,
		Versions:                 versions,
		NextVersionName:          nextVersion,
		CopiedProperties:         copiedProps,
		IsCurrentVersion:         isCurrentVersion,
		Environs:                 envs,
		AccessList:               acs,
		ThumbnailPath:            thumbnailPath,
		BaseEntryTypes:           baseTypes,
		Users:                    users,
		DisabledUsers:            disabledUsers,
	}
	// The page can be several megabytes, so compress it when possible.
	var out io.Writer = w
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		gz := gzip.NewWriter(w)
		defer gz.Close()
		out = gz
	}
	err = Tmpl.ExecuteTemplate(out, "entry.bml", recipe)
	if err != nil {
		return err
	}
	return nil
}

// readVersions returns the type of the versions of an entry, the names of the properties
// that belong to them, the versions to show from the oldest, and a name for the next one.
// The type is empty when the entry does not use versions.
// It also lets the version properties of ent be those of its current version,
// so an edit on the page goes to that version, even when another one becomes current meanwhile.
func (h *pageHandler) readVersions(ctx context.Context, ent *forge.Entry) (string, map[string]bool, []*forge.Entry, string, error) {
	typ, names, err := h.versionGlobals(ctx, ent.Type)
	if err != nil {
		return "", nil, nil, "", err
	}
	if typ == "" {
		return "", nil, nil, "", nil
	}
	vers, err := sqlite.EntryVersions(h.db, ctx, ent.Path)
	if err != nil {
		return "", nil, nil, "", err
	}
	next := nextVersionName(vers)
	cur := ent.Property["version"]
	for _, v := range vers {
		if cur == nil || v.Name() != cur.Value {
			continue
		}
		for n := range names {
			if ent.Property[n] != nil && v.Property[n] != nil {
				ent.Property[n] = v.Property[n]
			}
		}
	}
	return typ, names, vers, next, nil
}

// versionGlobals returns the type of the versions of an entry type, and the names
// of the properties that belong to them.
// The type is empty when the entry type does not use versions.
func (h *pageHandler) versionGlobals(ctx context.Context, entryType string) (string, map[string]bool, error) {
	globals := make(map[string]string)
	for _, name := range []string{"version_type", "version_properties"} {
		g, err := sqlite.GetGlobal(h.db, ctx, entryType, name)
		if err != nil {
			var e *forge.NotFoundError
			if errors.As(err, &e) {
				continue
			}
			return "", nil, err
		}
		globals[name] = strings.TrimSpace(g.Value)
	}
	names := make(map[string]bool)
	for _, n := range strings.Fields(globals["version_properties"]) {
		names[n] = true
	}
	return globals["version_type"], names, nil
}

// copiedProperties returns the names of the properties of a version that are copied to
// its parent when it is current, and whether it is.
// It returns no names when ent is not a version.
func (h *pageHandler) copiedProperties(ctx context.Context, ent *forge.Entry) (map[string]bool, bool, error) {
	if ent.Path == "/" {
		return nil, false, nil
	}
	parent, err := sqlite.GetEntry(h.db, ctx, filepath.Dir(ent.Path))
	if err != nil {
		var e *forge.NotFoundError
		if errors.As(err, &e) {
			// The user may see only this entry.
			return nil, false, nil
		}
		return nil, false, err
	}
	typ, names, err := h.versionGlobals(ctx, parent.Type)
	if err != nil {
		return nil, false, err
	}
	if typ == "" || typ != ent.Type {
		return nil, false, nil
	}
	cur := parent.Property["version"]
	return names, cur != nil && cur.Value == ent.Name(), nil
}

// nextVersionName suggests a name by adding one to the number of the last version that has one.
// It returns an empty name when no version ends with a number.
func nextVersionName(versions []*forge.Entry) string {
	if len(versions) == 0 {
		return "v001"
	}
	for _, v := range slices.Backward(versions) {
		prefix := strings.TrimRight(v.Name(), "0123456789")
		num := v.Name()[len(prefix):]
		n, err := strconv.Atoi(num)
		if err != nil {
			continue
		}
		return fmt.Sprintf("%s%0*d", prefix, len(num), n+1)
	}
	return ""
}

// hiddenTypes returns the entry types that have the hidden global.
func (h *pageHandler) hiddenTypes(ctx context.Context) ([]string, error) {
	name := "hidden"
	globals, err := sqlite.FindGlobals(h.db, ctx, forge.GlobalFinder{Name: &name})
	if err != nil {
		return nil, err
	}
	types := make([]string, 0)
	for _, g := range globals {
		if g.Value == "1" {
			types = append(types, g.EntryType)
		}
	}
	return types, nil
}

// historyGroup is the logs of an item on an entry, or on one of its versions.
type historyGroup struct {
	Entry *forge.Entry
	// Version is empty for the logs of the entry itself.
	Version string
	Current bool
	// Later tells that the version comes after the current one.
	Later bool
	// NoRevert is set for the logs before the versions when there is a current version,
	// as a revert would change that version.
	NoRevert bool
	Logs     []*forge.Log
}

// itemHistory returns the logs of an item of an entry.
// For a property that belongs to the versions, the logs of each version follow,
// from the oldest version, but with the current one at the end.
// It then leaves out the values copied to the entry, as the versions have the original logs.
func (h *pageHandler) itemHistory(ctx context.Context, ent *forge.Entry, ctg, name string) ([]*historyGroup, error) {
	_, names, vers, _, err := h.readVersions(ctx, ent)
	if err != nil {
		return nil, err
	}
	if ctg != "property" || !names[name] || len(vers) == 0 {
		logs, err := sqlite.GetLogs(h.db, ctx, ent.Path, ctg, name)
		if err != nil {
			return nil, err
		}
		return []*historyGroup{{Entry: ent, Logs: logs}}, nil
	}
	groups := []*historyGroup{{Entry: ent}}
	var current *historyGroup
	cur := ent.Property["version"]
	for _, v := range vers {
		g := &historyGroup{Entry: v, Version: v.Name(), Later: current != nil}
		if cur != nil && cur.Value == v.Name() {
			g.Current = true
			current = g
			continue
		}
		groups = append(groups, g)
	}
	if current != nil {
		groups[0].NoRevert = true
		groups = append(groups, current)
	}
	history := make([]*historyGroup, 0)
	for _, g := range groups {
		logs, err := sqlite.FindLogs(h.db, ctx, forge.LogFinder{EntryPath: &g.Entry.Path, Category: &ctg, Name: &name})
		if err != nil {
			return nil, err
		}
		g.Logs = slices.DeleteFunc(logs, func(l *forge.Log) bool { return l.Action == "copy" })
		if len(g.Logs) != 0 || g.Current {
			history = append(history, g)
		}
	}
	return history, nil
}

func (h *pageHandler) handleEntryLogs(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	user := forge.UserNameFromContext(ctx)
	u, err := sqlite.GetUser(h.db, ctx, user)
	if err != nil {
		return err
	}
	isAdmin, err := sqlite.IsAdmin(h.db, ctx, user)
	if err != nil {
		return err
	}
	path := r.FormValue("path")
	ent, err := sqlite.GetEntry(h.db, ctx, path)
	if err != nil {
		return err
	}
	ctg := r.FormValue("category")
	name := r.FormValue("name")
	if ctg != "" || name != "" {
		history, err := h.itemHistory(ctx, ent, ctg, name)
		if err != nil {
			return err
		}
		// when the item type is user, we need their names along with ids
		users, err := sqlite.ActiveUsers(h.db, ctx)
		if err != nil {
			return err
		}
		disabledUsers, err := sqlite.DisabledUsers(h.db, ctx)
		if err != nil {
			return err
		}
		users = append(users, disabledUsers...)
		called := map[string]string{}
		for _, u := range users {
			called[u.Name] = u.Called
		}
		for _, g := range history {
			for _, l := range g.Logs {
				l.When = l.When.Local()
				if l.Type == "user" {
					user := l.Value
					value := called[user]
					if user != "" {
						if value == "" {
							value = "unknown user"
						}
						value += " (" + user + ")"
					}
					l.Value = value
				}
			}
		}
		recipe := struct {
			User        *forge.User
			UserIsAdmin bool
			Entry       *forge.Entry
			Category    string
			Name        string
			History     []*historyGroup
			Users       []*forge.User
		}{
			User:        u,
			UserIsAdmin: isAdmin,
			Entry:       ent,
			Category:    ctg,
			Name:        name,
			History:     history,
			Users:       users,
		}
		err = Tmpl.ExecuteTemplate(w, "entry-item-history.bml", recipe)
		if err != nil {
			return err
		}
		return nil
	} else {
		logs, err := sqlite.EntryLogs(h.db, ctx, path)
		if err != nil {
			return err
		}
		for _, l := range logs {
			l.When = l.When.Local()
		}
		recipe := struct {
			User        *forge.User
			UserIsAdmin bool
			Entry       *forge.Entry
			Logs        []*forge.Log
		}{
			User:        u,
			UserIsAdmin: isAdmin,
			Entry:       ent,
			Logs:        logs,
		}
		err = Tmpl.ExecuteTemplate(w, "entry-logs.bml", recipe)
		if err != nil {
			return err
		}
		return nil
	}
}

func (h *pageHandler) handleThumbnail(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	if !strings.HasPrefix(r.URL.Path, "/thumbnail/") {
		return fmt.Errorf("invalid thumbnail path")
	}
	path := strings.TrimPrefix(r.URL.Path, "/thumbnail")
	thumb, err := sqlite.GetThumbnail(h.db, ctx, path)
	if err != nil {
		return err
	}
	sum := md5.Sum(thumb.Data)
	hash := base64.URLEncoding.EncodeToString(sum[:])
	if r.Header.Get("If-None-Match") == hash {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	// Old thumbnails are png and new ones are webp.
	w.Header().Set("Content-Type", http.DetectContentType(thumb.Data))
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", hash)
	_, err = io.Copy(w, bytes.NewReader(thumb.Data))
	if err != nil {
		return err
	}
	return nil
}

func (h *pageHandler) handleUsers(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	editMode := false
	edit := r.FormValue("edit")
	if edit != "" {
		editMode = true
	}
	user := forge.UserNameFromContext(ctx)
	u, err := sqlite.GetUser(h.db, ctx, user)
	if err != nil {
		return err
	}
	isAdmin, err := sqlite.IsAdmin(h.db, ctx, user)
	if err != nil {
		return err
	}
	users, err := sqlite.ActiveUsers(h.db, ctx)
	if err != nil {
		return err
	}
	disabledUsers, err := sqlite.DisabledUsers(h.db, ctx)
	if err != nil {
		return err
	}
	recipe := struct {
		User          *forge.User
		UserIsAdmin   bool
		EditMode      bool
		Users         []*forge.User
		DisabledUsers []*forge.User
		Members       map[string][]*forge.Member
	}{
		User:          u,
		UserIsAdmin:   isAdmin,
		EditMode:      editMode,
		Users:         users,
		DisabledUsers: disabledUsers,
	}
	err = Tmpl.ExecuteTemplate(w, "users.bml", recipe)
	if err != nil {
		return err
	}
	return nil
}

func (h *pageHandler) handleGroups(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	user := forge.UserNameFromContext(ctx)
	u, err := sqlite.GetUser(h.db, ctx, user)
	if err != nil {
		return err
	}
	isAdmin, err := sqlite.IsAdmin(h.db, ctx, user)
	if err != nil {
		return err
	}
	groups, err := sqlite.FindGroups(h.db, ctx, forge.GroupFinder{})
	if err != nil {
		return err
	}
	members := make(map[string][]*forge.Member)
	for _, g := range groups {
		mems, err := sqlite.GroupMembers(h.db, ctx, g.Name)
		if err != nil {
			return err
		}
		members[g.Name] = mems
	}
	recipe := struct {
		User        *forge.User
		UserIsAdmin bool
		Groups      []*forge.Group
		Members     map[string][]*forge.Member
	}{
		User:        u,
		UserIsAdmin: isAdmin,
		Groups:      groups,
		Members:     members,
	}
	err = Tmpl.ExecuteTemplate(w, "groups.bml", recipe)
	if err != nil {
		return err
	}
	return nil
}

func (h *pageHandler) handleEntryTypes(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	user := forge.UserNameFromContext(ctx)
	u, err := sqlite.GetUser(h.db, ctx, user)
	if err != nil {
		return err
	}
	isAdmin, err := sqlite.IsAdmin(h.db, ctx, user)
	if err != nil {
		return err
	}
	typeNames, err := sqlite.FindBaseEntryTypes(h.db, ctx)
	if err != nil {
		return err
	}
	recipe := struct {
		User           *forge.User
		UserIsAdmin    bool
		EntryTypeNames []string
	}{
		User:           u,
		UserIsAdmin:    isAdmin,
		EntryTypeNames: typeNames,
	}
	err = Tmpl.ExecuteTemplate(w, "types.bml", recipe)
	if err != nil {
		return err
	}
	return nil
}

func (h *pageHandler) handleEachEntryType(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	user := forge.UserNameFromContext(ctx)
	u, err := sqlite.GetUser(h.db, ctx, user)
	if err != nil {
		return err
	}
	isAdmin, err := sqlite.IsAdmin(h.db, ctx, user)
	if err != nil {
		return err
	}
	toks := strings.Split(r.URL.Path, "/")
	tname := toks[2]
	if tname == "" {
		return fmt.Errorf("entry type not specified")
	}
	allTypeNames, err := sqlite.FindEntryTypes(h.db, ctx)
	if err != nil {
		return err
	}
	typeNames := make([]string, 0)
	for _, tn := range allTypeNames {
		if tn == tname {
			typeNames = append(typeNames, tn)
			continue
		}
		if strings.HasPrefix(tn, tname+".") {
			typeNames = append(typeNames, tn)
			continue
		}
	}
	if len(typeNames) == 0 {
		return fmt.Errorf("entry type not found: %v", tname)
	}
	sort.Strings(typeNames)
	// TODO: maybe better to have this in package forge?
	type EntryType struct {
		Name     string
		Globals  []*forge.Global
		Defaults []*forge.Default
	}
	types := make([]*EntryType, 0)
	for _, tname := range typeNames {
		globals, err := sqlite.Globals(h.db, ctx, tname)
		if err != nil {
			return err
		}
		defaults, err := sqlite.Defaults(h.db, ctx, tname)
		if err != nil {
			return err
		}
		t := &EntryType{
			Name:     tname,
			Globals:  globals,
			Defaults: defaults,
		}
		types = append(types, t)
	}
	recipe := struct {
		User        *forge.User
		UserIsAdmin bool
		EntryTypes  []*EntryType
	}{
		User:        u,
		UserIsAdmin: isAdmin,
		EntryTypes:  types,
	}
	err = Tmpl.ExecuteTemplate(w, "type.bml", recipe)
	if err != nil {
		return err
	}
	return nil
}

func (h *pageHandler) handleSetting(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	user := forge.UserNameFromContext(ctx)
	u, err := sqlite.GetUser(h.db, ctx, user)
	if err != nil {
		return err
	}
	isAdmin, err := sqlite.IsAdmin(h.db, ctx, user)
	if err != nil {
		return err
	}
	setting, err := sqlite.GetUserSetting(h.db, ctx, user)
	if err != nil {
		return err
	}
	data, err := sqlite.FindUserData(h.db, ctx, forge.UserDataFinder{User: user})
	if err != nil {
		return err
	}
	recipe := struct {
		User        *forge.User
		UserIsAdmin bool
		Setting     *forge.UserSetting
		UserData    []*forge.UserDataSection
	}{
		User:        u,
		UserIsAdmin: isAdmin,
		Setting:     setting,
		UserData:    data,
	}
	err = Tmpl.ExecuteTemplate(w, "setting.bml", recipe)
	if err != nil {
		return err
	}
	return nil
}

func (h *pageHandler) handleUserData(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	user := forge.UserNameFromContext(ctx)
	u, err := sqlite.GetUser(h.db, ctx, user)
	if err != nil {
		return err
	}
	isAdmin, err := sqlite.IsAdmin(h.db, ctx, user)
	if err != nil {
		return err
	}
	section := strings.TrimPrefix(r.URL.Path, "/user-data/")
	data, err := sqlite.FindUserData(h.db, ctx, forge.UserDataFinder{User: user, Section: &section, WithDisabled: true})
	if err != nil {
		return err
	}
	if len(data) != 1 {
		return forge.NotFound("not found user data section: %s", section)
	}
	// TODO: change User to *forge.User in every template
	recipe := struct {
		User        *forge.User
		UserIsAdmin bool
		Section     *forge.UserDataSection
	}{
		User:        u,
		UserIsAdmin: isAdmin,
		Section:     data[0],
	}
	err = Tmpl.ExecuteTemplate(w, "user-data.bml", recipe)
	if err != nil {
		return err
	}
	return nil
}

// assignedFinder returns the finder of the user's assigned changes.
// Parents are on unless the user turned them off, and children are off
// unless the user turned them on.
// Entries go by their latest change, newest first, unless the user picked
// the name sort or flipped the order.
// The sorts before entry grouping read as their entry sorts.
func assignedFinder(db *sql.DB, ctx context.Context, user string) (forge.AssignedChangeFinder, error) {
	find := forge.AssignedChangeFinder{User: user, Ancestors: true}
	sec := sqlite.AssignedSection
	data, err := sqlite.FindUserData(db, ctx, forge.UserDataFinder{User: user, Section: &sec})
	if err != nil {
		return find, err
	}
	if len(data) != 0 {
		find.Ancestors = data[0].Data["parents"] != "off"
		find.Descendants = data[0].Data["children"] == "on"
		sort := data[0].Data["sort"]
		find.ByName = sort == "name" || sort == "entry_name"
		find.Reverse = data[0].Data["order"] == "oldest"
	}
	return find, nil
}

// assignedPageSize is how many changes a page of the assigned page shows.
const assignedPageSize = 200

// queryInt returns the int of the query value, or zero when it is empty.
func queryInt(r *http.Request, key string) (int, error) {
	v := r.FormValue(key)
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%v should be a number: %v", key, v)
	}
	return n, nil
}

// readPossibleStatus returns the possible status of each base type, with
// their colors.
// A type without possible_status has none.
func readPossibleStatus(db *sql.DB, ctx context.Context, baseTypes []string) (map[string][]forge.Status, error) {
	possibleStatus := make(map[string][]forge.Status)
	for _, typ := range baseTypes {
		status := make([]forge.Status, 0)
		p, err := sqlite.GetGlobal(db, ctx, typ, "possible_status")
		if err != nil {
			var e *forge.NotFoundError
			if !errors.As(err, &e) {
				return nil, err
			}
			possibleStatus[typ] = status
			continue
		}
		for _, ps := range strings.Fields(p.Value) {
			toks := strings.Split(ps, ":")
			name := toks[0]
			color := ""
			if len(toks) > 1 {
				color = toks[1]
			}
			status = append(status, forge.Status{Name: name, Color: color})
		}
		possibleStatus[typ] = status
	}
	return possibleStatus, nil
}

// assignedThumbnails returns the path of the thumbnail to show for the entry
// of each change, its own or the nearest readable ancestor's.
func assignedThumbnails(db *sql.DB, ctx context.Context, changes []*forge.Change) (map[string]string, error) {
	paths := make([]string, 0)
	added := make(map[string]bool)
	for _, c := range changes {
		if added[c.EntryPath] {
			continue
		}
		added[c.EntryPath] = true
		paths = append(paths, c.EntryPath)
	}
	has := func(paths []string) (map[string]bool, error) {
		return readableThumbnails(db, ctx, paths)
	}
	own, err := has(paths)
	if err != nil {
		return nil, err
	}
	ents := make([]*forge.Entry, 0, len(paths))
	for _, p := range paths {
		ents = append(ents, &forge.Entry{Path: p, HasThumbnail: own[p]})
	}
	return inheritedThumbnails(ents, has)
}

// assignedStatusEntries returns the entry of each change, with only its
// status and temp_status.
// An entry hidden from the user, like an archived one, is left out.
func assignedStatusEntries(db *sql.DB, ctx context.Context, changes []*forge.Change) (map[string]*forge.Entry, error) {
	ents := make(map[string]*forge.Entry)
	for _, c := range changes {
		_, ok := ents[c.EntryPath]
		if ok {
			continue
		}
		found, err := sqlite.FindEntries(db, ctx, forge.EntryFinder{Path: &c.EntryPath, Properties: []string{"status", "temp_status"}})
		if err != nil {
			return nil, err
		}
		ents[c.EntryPath] = nil
		if len(found) != 0 {
			ents[c.EntryPath] = found[0]
		}
	}
	return ents, nil
}

// readableThumbnails reports whether the entry of each path has a thumbnail.
// An entry the user cannot read has none, as an assigned entry can be under
// one.
func readableThumbnails(db *sql.DB, ctx context.Context, paths []string) (map[string]bool, error) {
	has, err := sqlite.HasThumbnails(db, ctx, paths)
	var e *forge.NotFoundError
	if !errors.As(err, &e) {
		return has, err
	}
	// Check one at a time to leave out the entries not readable.
	has = make(map[string]bool)
	for _, p := range paths {
		one, err := sqlite.HasThumbnails(db, ctx, []string{p})
		if errors.As(err, &e) {
			// Mark it checked, or inheritedThumbnails asks again.
			has[p] = false
			continue
		}
		if err != nil {
			return nil, err
		}
		has[p] = one[p]
	}
	return has, nil
}

// handleAssigned shows a page of changes by others on the entries assigned to
// the user.
// Opening it marks all changes as seen, and shows those after the old mark,
// or those of the days in the query, seen or not.
// The query keeps the old mark, the offset, and the last log to show, so the
// pages and views hold still.
func (h *pageHandler) handleAssigned(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	user := forge.UserNameFromContext(ctx)
	u, err := sqlite.GetUser(h.db, ctx, user)
	if err != nil {
		return err
	}
	isAdmin, err := sqlite.IsAdmin(h.db, ctx, user)
	if err != nil {
		return err
	}
	find, err := assignedFinder(h.db, ctx, user)
	if err != nil {
		return err
	}
	offset, err := queryInt(r, "offset")
	if err != nil {
		return err
	}
	days, err := queryInt(r, "days")
	if err != nil {
		return err
	}
	after, err := queryInt(r, "after")
	if err != nil {
		return err
	}
	until, err := queryInt(r, "until")
	if err != nil {
		return err
	}
	if until == 0 {
		until, err = sqlite.LastLogID(h.db, ctx)
		if err != nil {
			return err
		}
		after, err = sqlite.MarkAllSeen(h.db, ctx, user, until)
		if err != nil {
			return err
		}
	}
	find.After = after
	find.Days = min(max(days, 0), sqlite.MaxChangeDays)
	if find.Days != 0 {
		// The days show all their changes, seen or not.
		find.After = 0
	}
	find.Until = until
	offset = max(offset, 0)
	find.Offset = offset
	find.Limit = assignedPageSize
	page, err := sqlite.AssignedChanges(h.db, ctx, find)
	if err != nil {
		return err
	}
	for _, c := range page.Changes {
		c.When = c.When.Local()
	}
	thumbnailPath, err := assignedThumbnails(h.db, ctx, page.Changes)
	if err != nil {
		return fmt.Errorf("check thumbnail info: %w", err)
	}
	entries, err := assignedStatusEntries(h.db, ctx, page.Changes)
	if err != nil {
		return err
	}
	baseTypes, err := sqlite.FindBaseEntryTypes(h.db, ctx)
	if err != nil {
		return err
	}
	possibleStatus, err := readPossibleStatus(h.db, ctx, baseTypes)
	if err != nil {
		return err
	}
	// An entry cell spans the rows of its changes on the page.
	entryRows := make(map[string]int)
	for _, c := range page.Changes {
		entryRows[c.EntryPath]++
	}
	recipe := struct {
		User           *forge.User
		UserIsAdmin    bool
		Ancestors      bool
		Descendants    bool
		ByName         bool
		Reverse        bool
		Days           int
		After          int
		Until          int
		Offset         int
		Changes        []*forge.Change
		ThumbnailPath  map[string]string
		EntryRows      map[string]int
		Entries        map[string]*forge.Entry
		PossibleStatus map[string][]forge.Status
		PrevOffset     int
		NextOffset     int
		More           bool
		MaxDays        int
		Cut            bool
	}{
		User:           u,
		UserIsAdmin:    isAdmin,
		Ancestors:      find.Ancestors,
		Descendants:    find.Descendants,
		ByName:         find.ByName,
		Reverse:        find.Reverse,
		Days:           find.Days,
		After:          after,
		Until:          find.Until,
		Offset:         page.Offset,
		Changes:        page.Changes,
		ThumbnailPath:  thumbnailPath,
		EntryRows:      entryRows,
		Entries:        entries,
		PossibleStatus: possibleStatus,
		PrevOffset:     max(page.Offset-assignedPageSize, 0),
		NextOffset:     page.Offset + len(page.Changes),
		More:           page.More,
		MaxDays:        sqlite.MaxChangeDays,
		Cut:            page.Cut,
	}
	return Tmpl.ExecuteTemplate(w, "assigned.bml", recipe)
}

// handleUpdatedBy shows what a context changed, as the entries and their items.
func (h *pageHandler) handleUpdatedBy(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	user := forge.UserNameFromContext(ctx)
	u, err := sqlite.GetUser(h.db, ctx, user)
	if err != nil {
		return err
	}
	isAdmin, err := sqlite.IsAdmin(h.db, ctx, user)
	if err != nil {
		return err
	}
	ctxID := r.FormValue("ctx_id")
	logs, err := sqlite.ContextLogs(h.db, ctx, ctxID)
	if err != nil {
		return err
	}
	// Group the items by entry, in the order they changed.
	type change struct {
		Path  string
		Items []string
	}
	changes := make([]*change, 0)
	byPath := make(map[string]*change)
	seen := make(map[string]bool)
	items := make([]string, 0)
	seenItem := make(map[string]bool)
	for _, l := range logs {
		if l.Category != "property" && l.Category != "environ" {
			continue
		}
		item := l.Name
		key := l.EntryPath + "\x00" + item
		if seen[key] {
			continue
		}
		seen[key] = true
		c := byPath[l.EntryPath]
		if c == nil {
			c = &change{Path: l.EntryPath}
			byPath[l.EntryPath] = c
			changes = append(changes, c)
		}
		c.Items = append(c.Items, item)
		if !seenItem[item] {
			seenItem[item] = true
			items = append(items, item)
		}
	}
	// Sort the names as Revert does, so they read the same in its dialog.
	sort.Strings(items)
	for _, c := range changes {
		sort.Strings(c.Items)
	}
	summary := ""
	if len(changes) != 0 {
		unit := "entries"
		if len(changes) == 1 {
			unit = "entry"
		}
		summary = fmt.Sprintf("Changed %v on %v %v.", strings.Join(items, ", "), len(changes), unit)
	}
	var first *forge.Log
	if len(logs) != 0 {
		first = logs[0]
		first.When = first.When.Local()
	}
	recipe := struct {
		User        *forge.User
		UserIsAdmin bool
		ContextID   string
		First       *forge.Log
		Summary     string
		Changes     []*change
	}{
		User:        u,
		UserIsAdmin: isAdmin,
		ContextID:   ctxID,
		First:       first,
		Summary:     summary,
		Changes:     changes,
	}
	return Tmpl.ExecuteTemplate(w, "updated-by.bml", recipe)
}
