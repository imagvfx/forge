package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"log"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/imagvfx/forge"
	"github.com/imagvfx/forge/service/sqlite"
	"github.com/xuri/excelize/v2"

	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/tiff"
)

// maxRequestSize caps an api request body.
// It is large enough for excel files with thumbnails in bulk updates.
const maxRequestSize = 256 << 20

type apiHandler struct {
	db   *sql.DB
	apps *AppSessionManager
}

func (h *apiHandler) Handler(handleFunc func(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		msg, err := func() (any, error) {
			if r.Method != "POST" {
				return nil, fmt.Errorf("need POST, got %v", r.Method)
			}
			if r.ContentLength > maxRequestSize {
				// Round up so a request just over the limit does not show the limit.
				got := (r.ContentLength + 1<<20 - 1) >> 20
				return nil, fmt.Errorf("request too large: limited to %dMiB, got %dMiB", maxRequestSize>>20, got)
			}
			r.Body = http.MaxBytesReader(w, r.Body, maxRequestSize)
			var session map[string]string
			if r.FormValue("session") != "" {
				// app
				err := secureCookie.Decode("session", r.FormValue("session"), &session)
				if err != nil {
					return nil, fmt.Errorf("please app-login")
				}
			} else {
				// browser
				if !sameOrigin(r) {
					return nil, fmt.Errorf("cross-origin request: %v", r.Header.Get("Origin"))
				}
				s, err := getSession(r)
				if err != nil {
					clearSession(w)
					return nil, fmt.Errorf("please login")
				}
				session = s
			}
			err := checkSession(h.db, r.Context(), session)
			var notFound *forge.NotFoundError
			if errors.As(err, &notFound) {
				return nil, fmt.Errorf("please login")
			}
			if err != nil {
				return nil, err
			}
			if session["user"] == "" && r.URL.Path != "/api/app-login" {
				// The app asks for its session through app-login before it has one.
				return nil, fmt.Errorf("please login")
			}
			ctx := forge.ContextWithContextID(r.Context(), uuid.NewString())
			ctx = forge.ContextWithUserName(ctx, session["user"])
			return handleFunc(ctx, w, r)
		}()
		h.WriteResponse(w, r, msg, err)
	}
}

// sameOrigin reports whether the request has no Origin header or comes from the same host.
// Browsers set Origin on POST requests, while apps usually do not.
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return u.Host == r.Host
}

// WriteResponse writes the message and error as JSON.
// A large response is compressed when the client accepts gzip.
func (h *apiHandler) WriteResponse(w http.ResponseWriter, r *http.Request, m any, e error) {
	errStr := ""
	if e != nil {
		errStr = e.Error()
	}
	resp, _ := json.Marshal(forge.APIResponse{Msg: m, Err: errStr})
	w.Header().Set("Content-Type", "application/json")
	var out io.Writer = w
	if len(resp) > 1024 && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		gz := gzip.NewWriter(w)
		defer gz.Close()
		out = gz
	}
	w.WriteHeader(httpStatusFromError(e))
	_, err := out.Write(resp)
	if err != nil {
		log.Print(err)
	}
}

func (h *apiHandler) handleNotFound(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	return nil, fmt.Errorf("api not found: %s", r.URL)
}

func (h *apiHandler) handleAppLogin(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	key := r.FormValue("key")
	return h.apps.RecieveSession(key)
}

func (h *apiHandler) handleGetBaseEntryTypes(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	return sqlite.FindBaseEntryTypes(h.db, ctx)
}

func (h *apiHandler) handleAddEntryType(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	name := r.FormValue("name")
	err := sqlite.AddEntryType(h.db, ctx, name)
	if err != nil {
		return nil, err
	}
	return nil, nil
}

func (h *apiHandler) handleRenameEntryType(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	name := r.FormValue("name")
	newName := r.FormValue("new_name")
	err := sqlite.RenameEntryType(h.db, ctx, name, newName)
	return nil, err
}

func (h *apiHandler) handleDeleteEntryType(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	name := r.FormValue("name")
	err := sqlite.DeleteEntryType(h.db, ctx, name)
	return nil, err
}

func (h *apiHandler) handleAddDefault(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entType := r.FormValue("entry_type")
	ctg := r.FormValue("category")
	name := r.FormValue("name")
	typ := r.FormValue("type")
	value := r.FormValue("value")
	err := sqlite.AddDefault(h.db, ctx, &forge.Default{EntryType: entType, Category: ctg, Name: name, Type: typ, Value: value})
	return nil, err
}

func (h *apiHandler) handleUpdateDefault(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entType := r.FormValue("entry_type")
	ctg := r.FormValue("category")
	name := r.FormValue("name")
	newName := r.FormValue("new_name")
	typ := r.FormValue("type")
	value := r.FormValue("value")
	err := sqlite.UpdateDefault(h.db, ctx, forge.DefaultUpdater{EntryType: entType, Category: ctg, Name: name, NewName: &newName, Type: &typ, Value: &value})
	return nil, err
}

func (h *apiHandler) handleDeleteDefault(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entType := r.FormValue("entry_type")
	ctg := r.FormValue("category")
	name := r.FormValue("name")
	err := sqlite.DeleteDefault(h.db, ctx, entType, ctg, name)
	return nil, err
}

func (h *apiHandler) handleGetGlobals(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entType := r.FormValue("entry_type")
	return sqlite.Globals(h.db, ctx, entType)
}

func (h *apiHandler) handleAddGlobal(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entType := r.FormValue("entry_type")
	name := r.FormValue("name")
	typ := r.FormValue("type")
	value := r.FormValue("value")
	err := sqlite.AddGlobal(h.db, ctx, &forge.Global{EntryType: entType, Name: name, Type: typ, Value: value})
	return nil, err
}

func (h *apiHandler) handleUpdateGlobal(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entType := r.FormValue("entry_type")
	name := r.FormValue("name")
	typ := r.FormValue("type")
	value := r.FormValue("value")
	err := sqlite.UpdateGlobal(h.db, ctx, forge.GlobalUpdater{EntryType: entType, Name: name, Type: &typ, Value: &value})
	return nil, err
}

func (h *apiHandler) handleDeleteGlobal(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entType := r.FormValue("entry_type")
	name := r.FormValue("name")
	err := sqlite.DeleteGlobal(h.db, ctx, entType, name)
	return nil, err
}

func (h *apiHandler) handleCountAllSubEntries(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	path := r.FormValue("path")
	return sqlite.CountAllSubEntries(h.db, ctx, path)
}

func (h *apiHandler) handleSubEntries(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	path := r.FormValue("path")
	return sqlite.SubEntries(h.db, ctx, path)
}

func (h *apiHandler) handleParentEntries(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	path := r.FormValue("path")
	return sqlite.ParentEntries(h.db, ctx, path)
}

func (h *apiHandler) handleSearchEntries(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	from := r.FormValue("from")
	// type is DEPRECATED, use q directly.
	typ := r.FormValue("type")
	q := r.FormValue("q")
	if typ != "" {
		q = "type=" + typ + " " + q
	}
	return sqlite.SearchEntries(h.db, ctx, forge.EntrySearcher{SearchRoot: from, Keywords: strings.Fields(q)})
}

func (h *apiHandler) handleGetEntry(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	path := r.FormValue("path") // To parse multipart form.
	return sqlite.GetEntry(h.db, ctx, path)
}

func (h *apiHandler) handleGetEntries(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("")
	entPaths := r.PostForm["path"]
	if len(entPaths) == 0 {
		return nil, fmt.Errorf("path not defined")
	}
	ents := make([]*forge.Entry, 0)
	for _, pth := range entPaths {
		ent, err := sqlite.GetEntry(h.db, ctx, pth)
		if err != nil {
			return nil, err
		}
		ents = append(ents, ent)
	}
	return ents, nil
}

// infoValue is the rendered value of an info at a path.
type infoValue struct {
	Path      string
	HTML      string
	UpdatedAt time.Time
}

// handleRenderInfoValues renders the value of an info at each path for the entry page.
// Paths that don't have the info are skipped.
func (h *apiHandler) handleRenderInfoValues(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("") // To parse multipart form.
	entPaths := r.PostForm["path"]
	if len(entPaths) == 0 {
		return nil, fmt.Errorf("path not defined")
	}
	ctg := r.FormValue("category")
	name := r.FormValue("name")
	vals := make([]infoValue, 0, len(entPaths))
	for _, pth := range entPaths {
		v, err := h.renderInfoValue(ctx, ctg, pth, name)
		if err != nil {
			var notFound *forge.NotFoundError
			if errors.As(err, &notFound) {
				continue
			}
			return nil, err
		}
		vals = append(vals, v)
	}
	return vals, nil
}

// renderInfoValue renders the value of an info the same way the entry page does.
func (h *apiHandler) renderInfoValue(ctx context.Context, ctg, pth, name string) (infoValue, error) {
	switch ctg {
	case "property":
		p, err := sqlite.GetProperty(h.db, ctx, pth, name)
		if err != nil {
			return infoValue{}, err
		}
		return infoValue{Path: pth, HTML: string(infoValueElement(p)), UpdatedAt: p.UpdatedAt}, nil
	case "environ":
		e, err := sqlite.GetEnviron(h.db, ctx, pth, name)
		if err != nil {
			return infoValue{}, err
		}
		return infoValue{Path: pth, HTML: string(infoValueElement(e)), UpdatedAt: e.UpdatedAt}, nil
	case "access":
		a, err := sqlite.GetAccess(h.db, ctx, pth, name)
		if err != nil {
			return infoValue{}, err
		}
		html := `<div class="infoValue">` + esc(a.Value) + "</div>"
		return infoValue{Path: pth, HTML: html, UpdatedAt: a.UpdatedAt}, nil
	}
	return infoValue{}, fmt.Errorf("unknown category: %v", ctg)
}

func (h *apiHandler) handleAddEntry(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("") // To parse multipart form.
	entPaths := r.PostForm["path"]
	if len(entPaths) == 0 {
		return nil, fmt.Errorf("path not defined")
	}
	entTypes := r.PostForm["type"]
	if len(entTypes) == 0 {
		return nil, fmt.Errorf("type not defined")
	}
	if len(entTypes) != len(entPaths) {
		return nil, fmt.Errorf("number of types not matched to paths")
	}
	for i, entPath := range entPaths {
		typ := entTypes[i]
		err := sqlite.AddEntry(h.db, ctx, &forge.Entry{Path: entPath, Type: typ})
		if err != nil {
			return nil, err
		}
	}
	return nil, nil
}

// handleSubmitVersion adds a version to an entry, fills it, and makes it the current one.
// It takes names and values matched by order, for both the version and the entry.
// If one of them fails, nothing is changed.
func (h *apiHandler) handleSubmitVersion(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("") // To parse multipart form.
	names := r.PostForm["name"]
	values := r.PostForm["value"]
	if len(values) != len(names) {
		return nil, fmt.Errorf("number of names and values should be matched")
	}
	upds := make([]forge.PropertyUpdater, 0, len(names))
	for i, name := range names {
		value := cleanPropertyValue(values[i])
		upds = append(upds, forge.PropertyUpdater{Name: name, Value: &value})
	}
	err := sqlite.SubmitVersion(h.db, ctx, r.FormValue("path"), r.FormValue("version"), upds)
	return nil, err
}

func (h *apiHandler) handleRenameEntry(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entPath := r.FormValue("path")
	newName := r.FormValue("new-name")
	err := sqlite.RenameEntry(h.db, ctx, entPath, newName)
	return nil, err
}

func (h *apiHandler) handleArchiveEntry(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entPath := r.FormValue("path")
	err := sqlite.ArchiveEntry(h.db, ctx, entPath)
	return nil, err
}

func (h *apiHandler) handleUnarchiveEntry(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entPath := r.FormValue("path")
	err := sqlite.UnarchiveEntry(h.db, ctx, entPath)
	return nil, err
}

func (h *apiHandler) handleDeleteEntry(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("") // To parse multipart form.
	entPaths := r.PostForm["path"]
	if len(entPaths) == 0 {
		return nil, fmt.Errorf("path not defined")
	}
	delFn := sqlite.DeleteEntry
	recursive := r.FormValue("recursive")
	if recursive != "" {
		delFn = sqlite.DeleteEntryRecursive
	}
	for _, pth := range entPaths {
		err := delFn(h.db, ctx, pth)
		if err != nil {
			return nil, err
		}
	}
	return nil, nil
}

// propertyChange is a property changed by an update.
type propertyChange struct {
	Path  string
	Name  string
	Value string
}

// handleUpdateProperty updates a property of entries.
// It returns all changes, as entries that follow each other change together.
func (h *apiHandler) handleUpdateProperty(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("") // To parse multipart form.
	entPaths := r.PostForm["path"]
	if len(entPaths) == 0 {
		return nil, fmt.Errorf("path not defined")
	}
	name := r.FormValue("name")
	value := cleanPropertyValue(r.FormValue("value"))
	for _, pth := range entPaths {
		err := sqlite.UpdateProperty(h.db, ctx, forge.PropertyUpdater{EntryPath: pth, Name: name, Value: &value})
		if err != nil {
			return nil, err
		}
	}
	logs, err := sqlite.ContextLogs(h.db, ctx, forge.ContextIDFromContext(ctx))
	if err != nil {
		return nil, err
	}
	changes := make([]propertyChange, 0, len(logs))
	for _, l := range logs {
		if l.Category == "property" {
			changes = append(changes, propertyChange{Path: l.EntryPath, Name: l.Name, Value: l.Value})
		}
	}
	return changes, nil
}

// handleUpdateProperties updates properties of entries at once.
// It takes paths, names and values matched by order.
// If one of them fails, nothing is updated.
func (h *apiHandler) handleUpdateProperties(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("") // To parse multipart form.
	entPaths := r.PostForm["path"]
	if len(entPaths) == 0 {
		return nil, fmt.Errorf("path not defined")
	}
	names := r.PostForm["name"]
	if len(names) != len(entPaths) {
		return nil, fmt.Errorf("number of paths and names should be matched")
	}
	values := r.PostForm["value"]
	if len(values) != len(entPaths) {
		return nil, fmt.Errorf("number of paths and values should be matched")
	}
	upds := make([]forge.PropertyUpdater, 0, len(entPaths))
	for i, pth := range entPaths {
		value := cleanPropertyValue(values[i])
		upds = append(upds, forge.PropertyUpdater{EntryPath: pth, Name: names[i], Value: &value})
	}
	err := sqlite.UpdateProperties(h.db, ctx, upds)
	return nil, err
}

// cleanPropertyValue trims a value and removes what file managers add to dropped files.
func cleanPropertyValue(value string) string {
	value = strings.TrimSpace(value)
	// I first tried to remove this nautilus drop-file header in js, but it didn't work.
	// recent nautilus seems to have fixed it, so keep this until we have that version.
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "x-special/nautilus-clipboard\ncopy\n", "")
	value = strings.ReplaceAll(value, "file://", "")
	return value
}

func (h *apiHandler) handleGetProperty(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entPath := r.FormValue("path")
	name := r.FormValue("name")
	return sqlite.GetProperty(h.db, ctx, entPath, name)
}

func (h *apiHandler) handleGetProperties(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("") // To parse multipart form.
	entPaths := r.PostForm["path"]
	if len(entPaths) == 0 {
		return nil, fmt.Errorf("path not defined")
	}
	names := r.PostForm["name"]
	if len(names) == 0 {
		return nil, fmt.Errorf("name not defined")
	}
	if len(entPaths) != len(names) {
		return nil, fmt.Errorf("number of paths and names should be matched")
	}
	generous := r.FormValue("generous") != ""
	ps := make([]*forge.Property, 0, len(entPaths))
	for i := range entPaths {
		entPath := entPaths[i]
		name := names[i]
		p, err := sqlite.GetProperty(h.db, ctx, entPath, name)
		if err != nil {
			if generous {
				var notFound *forge.NotFoundError
				if errors.As(err, &notFound) {
					continue
				}
			}
			return nil, err
		}
		ps = append(ps, p)
	}
	return ps, nil
}

func (h *apiHandler) handleAddEnviron(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("") // To parse multipart form.
	entPaths := r.PostForm["path"]
	if len(entPaths) == 0 {
		return nil, fmt.Errorf("path not defined")
	}
	name := r.FormValue("name")
	typ := r.FormValue("type")
	value := r.FormValue("value")
	value = strings.TrimSpace(value)
	for _, pth := range entPaths {
		err := sqlite.AddEnviron(h.db, ctx, &forge.Property{EntryPath: pth, Name: name, Type: typ, Value: value})
		if err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func (h *apiHandler) handleUpdateEnviron(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("") // To parse multipart form.
	entPaths := r.PostForm["path"]
	if len(entPaths) == 0 {
		return nil, fmt.Errorf("path not defined")
	}
	name := r.FormValue("name")
	value := r.FormValue("value")
	value = strings.TrimSpace(value)
	for _, pth := range entPaths {
		err := sqlite.UpdateEnviron(h.db, ctx, forge.PropertyUpdater{EntryPath: pth, Name: name, Value: &value})
		if err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func (h *apiHandler) handleAddOrUpdateEnviron(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("") // To parse multipart form.
	entPaths := r.PostForm["path"]
	if len(entPaths) == 0 {
		return nil, fmt.Errorf("path not defined")
	}
	name := r.FormValue("name")
	value := r.FormValue("value")
	value = strings.TrimSpace(value)
	for _, pth := range entPaths {
		env, err := sqlite.GetEnviron(h.db, ctx, pth, name)
		if err != nil {
			var e *forge.NotFoundError
			if !errors.As(err, &e) {
				return nil, err
			}
		}
		if env != nil {
			err := sqlite.UpdateEnviron(h.db, ctx, forge.PropertyUpdater{EntryPath: pth, Name: name, Value: &value})
			if err != nil {
				return nil, err
			}
		} else {
			// bulk-addition only supports "text" environ, for now.
			err := sqlite.AddEnviron(h.db, ctx, &forge.Property{EntryPath: pth, Name: name, Type: "text", Value: value})
			if err != nil {
				return nil, err
			}
		}
	}
	return nil, nil
}

func (h *apiHandler) handleUpdateEntryEnvirons(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("") // To parse multipart form.
	entPaths := r.PostForm["path"]
	if len(entPaths) == 0 {
		return nil, fmt.Errorf("path not defined")
	}
	value := r.FormValue("value")
	value = strings.TrimSpace(value)
	// an environ can have a value with multiple lines.
	// if a line ends with a '\' character, merge it with the next line.
	blocks := make([]string, 0)
	block := ""
	for _, l := range strings.Split(value, "\n") {
		merge := false
		l = strings.TrimRight(l, " \t\r")
		if strings.HasSuffix(l, "\\") {
			l = l[:len(l)-1] + "\n"
			merge = true
		}
		block += l
		if merge {
			continue
		}
		blocks = append(blocks, block)
		block = ""
	}
	// handle blocks
	for _, b := range blocks {
		b = strings.TrimSpace(b)
		if b == "" {
			continue
		}
		for _, p := range entPaths {
			err := h.updateEntryEnviron(ctx, p, b)
			if err != nil {
				return nil, err
			}
		}
	}
	return nil, nil
}

// updateEntryEnviron updates an entry environ with a block that has update info.
// A block should start with a + or - prefix, followed by KEY=VALUE.
// VALUE may have multiple lines.
// It returns without doing anything if the given block is invalid.
func (h *apiHandler) updateEntryEnviron(ctx context.Context, pth, block string) error {
	if block == "" {
		return nil
	}
	prefix := string(block[0])
	block = block[1:]
	k, v, ok := strings.Cut(block, "=")
	// '+KEY' without '=' means it will update with the current value,
	// which is usually inherited from one of the ancestor entries.
	// It is useful for editing environs of multiple entries.
	keepValue := !ok
	switch prefix {
	case "+":
		env, err := sqlite.EntryEnviron(h.db, ctx, pth, k)
		if err != nil {
			var e *forge.NotFoundError
			if !errors.As(err, &e) {
				return err
			}
		}
		update := false
		if env != nil && env.EntryPath == pth {
			update = true
		}
		t := "text" // default environ type
		if keepValue && env != nil {
			t = env.Type
			v = env.Value
		}
		if update {
			return sqlite.UpdateEnviron(h.db, ctx, forge.PropertyUpdater{EntryPath: pth, Name: k, Value: &v})
		}
		return sqlite.AddEnviron(h.db, ctx, &forge.Property{EntryPath: pth, Name: k, Type: t, Value: v})
	case "-":
		env, err := sqlite.GetEnviron(h.db, ctx, pth, k)
		if err != nil {
			var e *forge.NotFoundError
			if errors.As(err, &e) {
				// nothing to do
				return nil
			}
			return err
		}
		delete := false
		if v == "" {
			// delete the environ whatever its value is.
			delete = true
		} else if v == env.Value {
			// delete the environ only when its value is v.
			delete = true
		}
		if !delete {
			return nil
		}
		return sqlite.DeleteEnviron(h.db, ctx, pth, k)
	default:
		return nil
	}
}

func (h *apiHandler) handleGetEnviron(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entPath := r.FormValue("path")
	name := r.FormValue("name")
	return sqlite.GetEnviron(h.db, ctx, entPath, name)
}

func (h *apiHandler) handleEntryEnvirons(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entPath := r.FormValue("path")
	return sqlite.EntryEnvirons(h.db, ctx, entPath)
}

func (h *apiHandler) handleDeleteEnviron(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("") // To parse multipart form.
	entPaths := r.PostForm["path"]
	if len(entPaths) == 0 {
		return nil, fmt.Errorf("path not defined")
	}
	name := r.FormValue("name")
	generous := r.FormValue("generous") != ""
	for _, pth := range entPaths {
		if generous {
			_, err := sqlite.GetEnviron(h.db, ctx, pth, name)
			if err != nil {
				var e *forge.NotFoundError
				if !errors.As(err, &e) {
					return nil, err
				}
				// the environ doesn't exist, but skip it as generous is set.
				continue
			}
		}
		err := sqlite.DeleteEnviron(h.db, ctx, pth, name)
		if err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func (h *apiHandler) handleAddAccess(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("") // To parse multipart form.
	entPaths := r.PostForm["path"]
	if len(entPaths) == 0 {
		return nil, fmt.Errorf("path not defined")
	}
	accessor := r.FormValue("name")
	mode := r.FormValue("value")
	mode = strings.TrimSpace(mode)
	for _, pth := range entPaths {
		err := sqlite.AddAccess(h.db, ctx, &forge.Access{EntryPath: pth, Name: accessor, Value: mode})
		if err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func (h *apiHandler) handleUpdateAccess(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("") // To parse multipart form.
	entPaths := r.PostForm["path"]
	if len(entPaths) == 0 {
		return nil, fmt.Errorf("path not defined")
	}
	accessor := r.FormValue("name")
	mode := r.FormValue("value")
	mode = strings.TrimSpace(mode)
	for _, pth := range entPaths {
		err := sqlite.UpdateAccess(h.db, ctx, forge.AccessUpdater{EntryPath: pth, Name: accessor, Value: &mode})
		if err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func (h *apiHandler) handleAddOrUpdateAccess(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("") // To parse multipart form.
	entPaths := r.PostForm["path"]
	if len(entPaths) == 0 {
		return nil, fmt.Errorf("path not defined")
	}
	accessor := r.FormValue("name")
	mode := r.FormValue("value")
	mode = strings.TrimSpace(mode)
	for _, pth := range entPaths {
		acl, err := sqlite.GetAccess(h.db, ctx, pth, accessor)
		if err != nil {
			var e *forge.NotFoundError
			if !errors.As(err, &e) {
				return nil, err
			}
		}
		if acl != nil {
			err := sqlite.UpdateAccess(h.db, ctx, forge.AccessUpdater{EntryPath: pth, Name: accessor, Value: &mode})
			if err != nil {
				return nil, err
			}
		} else {
			err = sqlite.AddAccess(h.db, ctx, &forge.Access{EntryPath: pth, Name: accessor, Value: mode})
			if err != nil {
				return nil, err
			}
		}
	}
	return nil, nil
}

func (h *apiHandler) handleUpdateEntryAccessList(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("") // To parse multipart form.
	entPaths := r.PostForm["path"]
	if len(entPaths) == 0 {
		return nil, fmt.Errorf("path not defined")
	}
	value := r.FormValue("value")
	value = strings.TrimSpace(value)
	for _, l := range strings.Split(value, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		for _, p := range entPaths {
			err := h.updateEntryAccess(ctx, p, l)
			if err != nil {
				return nil, err
			}
		}
	}
	return nil, nil
}

// updateEntryAccess updates an entry access with a line that has update info.
// The line should start with a + or - prefix, followed by KEY=VALUE.
// It returns without doing anything if the given line is invalid.
func (h *apiHandler) updateEntryAccess(ctx context.Context, pth, line string) error {
	if line == "" {
		return nil
	}
	prefix := string(line[0])
	line = line[1:]
	k, v, ok := strings.Cut(line, "=")
	// see updateEntryEnviron for why keepValue is needed.
	keepValue := !ok
	switch prefix {
	case "+":
		acc, err := sqlite.EntryAccess(h.db, ctx, pth, k)
		if err != nil {
			var e *forge.NotFoundError
			if !errors.As(err, &e) {
				return err
			}
		}
		update := false
		if acc != nil && acc.EntryPath == pth {
			update = true
		}
		if keepValue && acc != nil {
			v = acc.Eval
		}
		if update {
			return sqlite.UpdateAccess(h.db, ctx, forge.AccessUpdater{EntryPath: pth, Name: k, Value: &v})
		}
		return sqlite.AddAccess(h.db, ctx, &forge.Access{EntryPath: pth, Name: k, Value: v})
	case "-":
		acc, err := sqlite.GetAccess(h.db, ctx, pth, k)
		if err != nil {
			var e *forge.NotFoundError
			if errors.As(err, &e) {
				// nothing to do
				return nil
			}
			return err
		}
		delete := false
		if v == "" {
			// delete the access whatever its value is.
			delete = true
		} else if v == acc.Value {
			// delete the access only when its value is v.
			delete = true
		}
		if !delete {
			return nil
		}
		return sqlite.DeleteAccess(h.db, ctx, pth, k)
	default:
		return nil
	}
}

func (h *apiHandler) handleGetAccess(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entPath := r.FormValue("path")
	accessor := r.FormValue("name")
	return sqlite.GetAccess(h.db, ctx, entPath, accessor)
}

func (h *apiHandler) handleEntryAccessList(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entPath := r.FormValue("path")
	return sqlite.EntryAccessList(h.db, ctx, entPath)
}

func (h *apiHandler) handleDeleteAccess(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	r.FormValue("") // To parse multipart form.
	entPaths := r.PostForm["path"]
	if len(entPaths) == 0 {
		return nil, fmt.Errorf("path not defined")
	}
	name := r.FormValue("name")
	generous := r.FormValue("generous") != ""
	for _, pth := range entPaths {
		if generous {
			_, err := sqlite.GetAccess(h.db, ctx, pth, name)
			if err != nil {
				var e *forge.NotFoundError
				if !errors.As(err, &e) {
					return nil, err
				}
				// the access doesn't exist, but skip it as generous is set.
				continue
			}
		}
		err := sqlite.DeleteAccess(h.db, ctx, pth, name)
		if err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func (h *apiHandler) handleGetPropertyHistory(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	pth := r.FormValue("path")
	prop := r.FormValue("property")
	return sqlite.GetLogs(h.db, ctx, pth, "property", prop)
}

func (h *apiHandler) handleGetEnvironHistory(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	pth := r.FormValue("path")
	env := r.FormValue("environ")
	return sqlite.GetLogs(h.db, ctx, pth, "environ", env)
}

func (h *apiHandler) handleGetAccessHistory(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	pth := r.FormValue("path")
	acc := r.FormValue("access")
	return sqlite.GetLogs(h.db, ctx, pth, "access", acc)
}

func (h *apiHandler) handleGetAllGroups(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	return sqlite.FindGroups(h.db, ctx, forge.GroupFinder{})
}

func (h *apiHandler) handleAddGroup(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	group := r.FormValue("group")
	g := &forge.Group{
		Name: group,
	}
	err := sqlite.AddGroup(h.db, ctx, g)
	return nil, err
}

func (h *apiHandler) handleRenameGroup(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	group := r.FormValue("group")
	newName := r.FormValue("new-name")
	err := sqlite.UpdateGroup(h.db, ctx, forge.GroupUpdater{Name: group, NewName: &newName})
	return nil, err
}

func (h *apiHandler) handleGetGroupMembers(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	group := r.FormValue("group")
	return sqlite.GroupMembers(h.db, ctx, group)
}

func (h *apiHandler) handleAddGroupMember(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	group := r.FormValue("group")
	member := r.FormValue("member")
	err := sqlite.AddGroupMember(h.db, ctx, &forge.Member{Group: group, Member: member})
	return nil, err
}

func (h *apiHandler) handleDeleteGroupMember(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	group := r.FormValue("group")
	member := r.FormValue("member")
	err := sqlite.DeleteGroupMember(h.db, ctx, group, member)
	return nil, err
}

func (h *apiHandler) handleAddThumbnail(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entPath := r.FormValue("path")
	KiB := int64(1 << 10)
	r.ParseMultipartForm(100 * KiB) // 100KiB buffer size
	file, _, err := r.FormFile("file")
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(file)
	if err != nil {
		return nil, err
	}
	data, tiny, err := makeThumbnails(img)
	if err != nil {
		return nil, err
	}
	err = sqlite.AddThumbnail(h.db, ctx, &forge.Thumbnail{EntryPath: entPath, Data: data, Tiny: tiny})
	return nil, err
}

func (h *apiHandler) handleGetThumbnail(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entPath := r.FormValue("path")
	return sqlite.GetThumbnail(h.db, ctx, entPath)
}

func (h *apiHandler) handleUpdateThumbnail(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entPath := r.FormValue("path")
	KiB := int64(1 << 10)
	r.ParseMultipartForm(100 * KiB) // 100KiB buffer size
	file, _, err := r.FormFile("file")
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(file)
	if err != nil {
		return nil, err
	}
	data, tiny, err := makeThumbnails(img)
	if err != nil {
		return nil, err
	}
	err = sqlite.UpdateThumbnail(h.db, ctx, forge.ThumbnailUpdater{EntryPath: entPath, Data: data, Tiny: tiny})
	return nil, err
}

func (h *apiHandler) handleDeleteThumbnail(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	entPath := r.FormValue("path")
	err := sqlite.DeleteThumbnail(h.db, ctx, entPath)
	return nil, err
}

func (h *apiHandler) handleGetSessionUser(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	user := forge.UserNameFromContext(ctx)
	return sqlite.GetUser(h.db, ctx, user)
}

func (h *apiHandler) handleTestSession(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	// reaching here means the session is valid.
	return true, nil
}

func (h *apiHandler) handleGetAllUsers(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	return sqlite.FindUsers(h.db, ctx, forge.UserFinder{})
}

func (h *apiHandler) handleGetActiveUsers(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	return sqlite.ActiveUsers(h.db, ctx)
}

func (h *apiHandler) handleGetDisabledUsers(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	return sqlite.DisabledUsers(h.db, ctx)
}

func (h *apiHandler) handleAddUser(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	ctxUser := forge.UserNameFromContext(ctx)
	isAdmin, err := sqlite.IsAdmin(h.db, ctx, ctxUser)
	if err != nil {
		return nil, err
	}
	if !isAdmin {
		return nil, fmt.Errorf("non-admin user cannot add a user: %v", ctxUser)
	}
	user := r.FormValue("user")
	called := r.FormValue("called")
	_, err = sqlite.GetUser(h.db, ctx, user)
	if err == nil {
		return nil, fmt.Errorf("user already exists: %v", user)
	}
	var e *forge.NotFoundError
	if !errors.As(err, &e) {
		return nil, err
	}
	u := &forge.User{
		Name:   user,
		Called: called,
	}
	err = sqlite.AddUser(h.db, ctx, u)
	return nil, err
}

func (h *apiHandler) handleUpdateUserCalled(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	user := r.FormValue("user")
	ctxUser := forge.UserNameFromContext(ctx)
	isAdmin, err := sqlite.IsAdmin(h.db, ctx, ctxUser)
	if err != nil {
		return nil, err
	}
	if ctxUser != user && !isAdmin {
		return nil, fmt.Errorf("non-admin user cannot update another user: %v", ctxUser)
	}
	called := r.FormValue("called")
	err = sqlite.UpdateUser(h.db, ctx, forge.UserUpdater{Name: user, Called: &called})
	return nil, err
}

func (h *apiHandler) handleUpdateUserDisabled(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	user := r.FormValue("user")
	ctxUser := forge.UserNameFromContext(ctx)
	isAdmin, err := sqlite.IsAdmin(h.db, ctx, ctxUser)
	if err != nil {
		return nil, err
	}
	if ctxUser != user && !isAdmin {
		return nil, fmt.Errorf("non-admin user cannot update another user: %v", ctxUser)
	}
	v := r.FormValue("disabled")
	disabled, err := strconv.ParseBool(v)
	if err != nil {
		return nil, err
	}
	err = sqlite.UpdateUser(h.db, ctx, forge.UserUpdater{Name: user, Disabled: &disabled})
	return nil, err
}

func (h *apiHandler) handleGetUserSetting(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	user := r.FormValue("user")
	return sqlite.GetUserSetting(h.db, ctx, user)
}

func (h *apiHandler) handleUpdateUserSetting(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	// NOTE: don't use make, as maps that are not updated should be nil
	if r.FormValue("update_entry_page_hide_side_menu") != "" {
		v := r.FormValue("hide")
		hide, err := strconv.ParseBool(v)
		if err != nil {
			return nil, err
		}
		user := forge.UserNameFromContext(ctx)
		err = sqlite.UpdateUserSetting(h.db, ctx, forge.UserSettingUpdater{User: user, Key: "entry_page_hide_side_menu", Value: hide})
		return nil, err
	}
	if r.FormValue("update_entry_page_selected_category") != "" {
		selCategory := r.FormValue("category")
		user := forge.UserNameFromContext(ctx)
		err := sqlite.UpdateUserSetting(h.db, ctx, forge.UserSettingUpdater{User: user, Key: "entry_page_selected_category", Value: selCategory})
		return nil, err
	}
	if r.FormValue("update_entry_page_show_hidden_property") != "" {
		showHidden := r.FormValue("show_hidden")
		user := forge.UserNameFromContext(ctx)
		err := sqlite.UpdateUserSetting(h.db, ctx, forge.UserSettingUpdater{User: user, Key: "entry_page_show_hidden_property", Value: showHidden})
		return nil, err
	}
	if r.FormValue("update_entry_page_expand_property") != "" {
		v := r.FormValue("expand")
		expand, err := strconv.ParseBool(v)
		if err != nil {
			return nil, err
		}
		user := forge.UserNameFromContext(ctx)
		err = sqlite.UpdateUserSetting(h.db, ctx, forge.UserSettingUpdater{User: user, Key: "entry_page_expand_property", Value: expand})
		return nil, err
	}
	if r.FormValue("update_sort") != "" {
		entryType := r.FormValue("entry_page_entry_type")
		sortProp := r.FormValue("entry_page_sort_property") // sort by entry name if empty
		sortPrefix := "+"
		if r.FormValue("entry_page_sort_desc") != "" {
			sortPrefix = "-"
		}
		sortProperty := map[string]string{
			entryType: sortPrefix + sortProp,
		}
		user := forge.UserNameFromContext(ctx)
		err := sqlite.UpdateUserSetting(h.db, ctx, forge.UserSettingUpdater{User: user, Key: "entry_page_sort_property", Value: sortProperty})
		return nil, err
	}
	if r.FormValue("update_picked_property") != "" {
		entryType := r.FormValue("entry_type")
		picked := r.FormValue("picked_property")
		pickedProperty := map[string]string{
			entryType: picked,
		}
		user := forge.UserNameFromContext(ctx)
		err := sqlite.UpdateUserSetting(h.db, ctx, forge.UserSettingUpdater{User: user, Key: "picked_property", Value: pickedProperty})
		return nil, err
	}
	if r.FormValue("update_picked_property_input_size") != "" {
		size := strings.TrimSpace(r.FormValue("size"))
		toks := strings.Split(size, "x")
		if len(toks) != 2 {
			return nil, fmt.Errorf("size should be a {width}x{height} string: got %v", size)
		}
		// validate user input
		sx := strings.TrimSpace(toks[0])
		sy := strings.TrimSpace(toks[1])
		x, err := strconv.Atoi(sx)
		if err != nil {
			return nil, fmt.Errorf("size should be a {width}x{height} string: got %v", size)
		}
		y, err := strconv.Atoi(sy)
		if err != nil {
			return nil, fmt.Errorf("size should be a {width}x{height} string: got %v", size)
		}
		user := forge.UserNameFromContext(ctx)
		err = sqlite.UpdateUserSetting(h.db, ctx, forge.UserSettingUpdater{User: user, Key: "picked_property_input_size", Value: [2]int{x, y}})
		return nil, err
	}
	if r.FormValue("update_update_marker_lasts") != "" {
		v := r.FormValue("update_marker_lasts")
		var last int
		var err error
		if v == "" {
			last = -1
		} else {
			last, err = strconv.Atoi(v)
			if err != nil {
				return nil, fmt.Errorf("need integer value for update_marker_lasts: %v", v)
			}
		}
		user := forge.UserNameFromContext(ctx)
		err = sqlite.UpdateUserSetting(h.db, ctx, forge.UserSettingUpdater{User: user, Key: "update_marker_lasts", Value: last})
		return nil, err
	}
	if r.FormValue("update_quick_search") != "" {
		name := r.FormValue("quick_search_name")
		val := r.FormValue("quick_search_value")
		at := r.FormValue("quick_search_at")
		n, err := strconv.Atoi(at)
		if err != nil {
			return nil, fmt.Errorf("pinned_path_at cannot be converted to int: %v", at)
		}
		over := false
		if r.FormValue("quick_search_override") != "" {
			over = true
		}
		arr := forge.QuickSearchArranger{KV: forge.StringKV{K: name, V: val}, Index: n, Override: over}
		user := forge.UserNameFromContext(ctx)
		err = sqlite.UpdateUserSetting(h.db, ctx, forge.UserSettingUpdater{User: user, Key: "quick_searches", Value: arr})
		return nil, err
	}
	if r.FormValue("update_pinned_path") != "" {
		path := strings.TrimSpace(r.FormValue("pinned_path"))
		if path == "" {
			return nil, fmt.Errorf("pinned_path not provided")
		}
		at := r.FormValue("pinned_path_at")
		n, err := strconv.Atoi(at)
		if err != nil {
			return nil, fmt.Errorf("pinned_path_at cannot be converted to int: %v", at)
		}
		pinnedPath := forge.StringSliceArranger{
			Value: path,
			Index: n,
		}
		user := forge.UserNameFromContext(ctx)
		err = sqlite.UpdateUserSetting(h.db, ctx, forge.UserSettingUpdater{User: user, Key: "pinned_paths", Value: pinnedPath})
		return nil, err
	}
	if r.FormValue("update_recent_paths") != "" {
		path := strings.TrimSpace(r.FormValue("path"))
		if path == "" {
			return nil, fmt.Errorf("path not provided")
		}
		at := r.FormValue("path_at")
		n, err := strconv.Atoi(at)
		if err != nil {
			return nil, fmt.Errorf("path_at cannot be converted to int: %v", at)
		}
		recentPath := forge.StringSliceArranger{
			Value: path,
			Index: n,
		}
		user := forge.UserNameFromContext(ctx)
		err = sqlite.UpdateUserSetting(h.db, ctx, forge.UserSettingUpdater{User: user, Key: "recent_paths", Value: recentPath})
		return nil, err
	}
	if r.FormValue("update_programs_in_use") != "" {
		prog := strings.TrimSpace(r.FormValue("program"))
		if prog == "" {
			return nil, fmt.Errorf("program not provided")
		}
		at := r.FormValue("program_at")
		n, err := strconv.Atoi(at)
		if err != nil {
			return nil, fmt.Errorf("program_at cannot be converted to int: %v", at)
		}
		progsInUse := forge.StringSliceArranger{
			Value: prog,
			Index: n,
		}
		user := forge.UserNameFromContext(ctx)
		err = sqlite.UpdateUserSetting(h.db, ctx, forge.UserSettingUpdater{User: user, Key: "programs_in_use", Value: progsInUse})
		return nil, err
	}
	if r.FormValue("update_search_view") != "" {
		view := strings.TrimSpace(r.FormValue("view"))
		user := forge.UserNameFromContext(ctx)
		err := sqlite.UpdateUserSetting(h.db, ctx, forge.UserSettingUpdater{User: user, Key: "search_view", Value: view})
		return nil, err
	}
	if r.FormValue("update_entry_group_by") != "" {
		groupBy := strings.TrimSpace(r.FormValue("group_by"))
		user := forge.UserNameFromContext(ctx)
		err := sqlite.UpdateUserSetting(h.db, ctx, forge.UserSettingUpdater{User: user, Key: "entry_group_by", Value: groupBy})
		return nil, err
	}
	if r.FormValue("update_copy_path_remap") != "" {
		from := strings.TrimSpace(r.FormValue("from"))
		if strings.Contains(from, ";") {
			return nil, fmt.Errorf("remap from path cannot have semicolon(;) in it")
		}
		to := strings.TrimSpace(r.FormValue("to"))
		if strings.Contains(to, ";") {
			return nil, fmt.Errorf("remap to path cannot have semicolon(;) in it")
		}
		remap := from + ";" + to
		user := forge.UserNameFromContext(ctx)
		err := sqlite.UpdateUserSetting(h.db, ctx, forge.UserSettingUpdater{User: user, Key: "copy_path_remap", Value: remap})
		return nil, err
	}
	if r.FormValue("update_show_archived") != "" {
		val := strings.TrimSpace(r.FormValue("show"))
		show, _ := strconv.ParseBool(val)
		user := forge.UserNameFromContext(ctx)
		err := sqlite.UpdateUserSetting(h.db, ctx, forge.UserSettingUpdater{User: user, Key: "show_archived", Value: show})
		return nil, err
	}
	return nil, fmt.Errorf("no valid user-setting value found")
}

func (h *apiHandler) handleEnsureUserDataSection(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	user := forge.UserNameFromContext(ctx)
	section := r.FormValue("section")
	_, err := sqlite.GetUserDataSection(h.db, ctx, user, section)
	if err == nil {
		return nil, nil
	}
	e := &forge.NotFoundError{}
	if !errors.As(err, &e) {
		return nil, err
	}
	err = sqlite.AddUserDataSection(h.db, ctx, user, section)
	return nil, err
}

func (h *apiHandler) handleGetUserDataSection(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	user := forge.UserNameFromContext(ctx)
	section := r.FormValue("section")
	return sqlite.GetUserDataSection(h.db, ctx, user, section)
}

func (h *apiHandler) handleDeleteUserDataSection(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	user := forge.UserNameFromContext(ctx)
	section := r.FormValue("section")
	err := sqlite.DeleteUserDataSection(h.db, ctx, user, section)
	return nil, err
}

func (h *apiHandler) handleSetUserData(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	user := forge.UserNameFromContext(ctx)
	section := r.FormValue("section")
	key := r.FormValue("key")
	value := r.FormValue("value")
	err := sqlite.SetUserData(h.db, ctx, user, section, key, value)
	return nil, err
}

func (h *apiHandler) handleSetUserDataDisabled(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	user := forge.UserNameFromContext(ctx)
	section := r.FormValue("section")
	key := r.FormValue("key")
	disabled, err := strconv.ParseBool(r.FormValue("disabled"))
	if err != nil {
		return nil, err
	}
	err = sqlite.SetUserDataDisabled(h.db, ctx, user, section, key, disabled)
	return nil, err
}

func (h *apiHandler) handleDeleteUserData(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	user := forge.UserNameFromContext(ctx)
	section := r.FormValue("section")
	key := r.FormValue("key")
	err := sqlite.DeleteUserData(h.db, ctx, user, section, key)
	return nil, err
}

// handleDryRunBulkUpdate checks what a bulk update from an uploaded excel file will do.
//
// The result shows which entries will be added and which will be updated, in the following format.
// Entries in neither list already match the given data.
// Msg is null when Err is not empty.
//
//	{
//		"Err": "",
//		"Msg": {
//			"add": {
//				"{entry-type}": ["{entry}", ...],
//				...
//			}
//			"update": {
//				"{entry-type}": ["{entry}", ...],
//				...
//			}
//		}
//	}
func (h *apiHandler) handleDryRunBulkUpdate(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	// TODO
	return nil, nil
}

// handleBulkUpdate adds and/or updates multiple entries at once from an uploaded excel file.
//
// The first row of the file should hold the column labels.
// It needs 2 special columns, 'parent' and 'name'. They make up the full path of the entry, and cannot be empty.
// Each other column is a property of the entry. If the entry type does not have the property, it is skipped.
//
// The result shows an error if one happened during the process.
//
//	{
//		"Err": "",
//	}
//
// NOTE: With a non-empty "dryrun" form value, like "dryrun=1", it runs handleDryRunBulkUpdate and returns its result instead.
func (h *apiHandler) handleBulkUpdate(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	KiB := int64(1 << 10)
	r.ParseMultipartForm(100 * KiB) // 100KiB buffer size
	file, _, err := r.FormFile("file")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	addMode := false
	if r.FormValue("add") != "" {
		addMode = true
	}
	xlr, err := excelize.OpenReader(file)
	if err != nil {
		return nil, err
	}
	// TODO: I'd like to get the currently opened sheet, but ActiveSheetIndex doesn't return it.
	sheet := ""
	for _, sh := range xlr.GetSheetList() {
		vis, err := xlr.GetSheetVisible(sh)
		if err != nil {
			return nil, err
		}
		if vis {
			sheet = sh
			break
		}
	}
	if sheet == "" {
		return nil, fmt.Errorf("no sheet available")
	}
	rows, err := xlr.GetRows(sheet)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("no data to update in sheet %q", sheet)
	}
	propFor := make(map[int]string)
	labelRow := rows[0]
	nameIdx := -1
	idIdx := -1
	idProp := ""
	parentIdx := -1
	subIdx := -1
	thumbnailIdx := -1
	for i, p := range labelRow {
		if p == "name" {
			nameIdx = i
			continue
		}
		if p == "id" {
			return nil, fmt.Errorf("invalid 'id' field formatting in %q sheet: need id={property}, eg) id=shotcode", sheet)
		}
		if strings.HasPrefix(p, "id=") {
			idIdx = i
			idProp = strings.TrimPrefix(p, "id=")
			continue
		}
		if p == "parent" {
			parentIdx = i
			continue
		}
		if p == "sub" {
			subIdx = i
			continue
		}
		if p == "thumbnail" {
			thumbnailIdx = i
			continue
		}
		propFor[i] = p
	}
	if nameIdx == -1 && idIdx == -1 {
		return nil, fmt.Errorf("neither 'name' nor 'id' field exists in %q sheet", sheet)
	}
	if nameIdx != -1 && idIdx != -1 {
		return nil, fmt.Errorf("should not use both 'name' and 'id' field at a same time in %q sheet", sheet)
	}
	if parentIdx == -1 {
		return nil, fmt.Errorf("'parent' field not found in %q sheet", sheet)
	}
	// To check each ancestor in the db only once.
	valueRows := rows[1:]
	for n, cols := range valueRows {
		if len(cols) == 0 {
			// The length can be zero when the row is entirely empty
			continue
		}
		row := n + 1 // Label row removed.
		vis, err := xlr.GetRowVisible(sheet, row+1)
		if err != nil {
			return nil, err
		}
		if !vis {
			continue
		}
		// Create the entry.
		parent := cols[parentIdx]
		if parent == "" {
			return nil, fmt.Errorf("row %s of %q field empty in %q sheet", strconv.Itoa(row+1), "parent", sheet)
		}
		if !path.IsAbs(parent) {
			return nil, fmt.Errorf("row %s of %q field should be abs path in %q sheet: got %v", strconv.Itoa(row+1), "parent", sheet, parent)
		}
		parent = path.Clean(parent)
		if parent == "/" {
			// It's uncommon to create a child of root from a bulk update.
			// When it happens by mistake, it is very hard to restore.
			// This may not be enough to prevent a disaster, but it is better than nothing.
			return nil, fmt.Errorf("cannot create a direct child of root from bulk update")
		}
		entPath := ""
		if nameIdx != -1 {
			name := cols[nameIdx]
			if name == "" {
				return nil, fmt.Errorf("row %s of 'name' field empty in %q sheet", strconv.Itoa(row+1), sheet)
			}
			entPath = path.Clean(path.Join(parent, name))
		} else {
			// idIdx should not be -1.
			id := cols[idIdx]
			if id == "" {
				return nil, fmt.Errorf("row %s of 'id' field empty in %q sheet", strconv.Itoa(row+1), sheet)
			}
			ents, err := sqlite.SearchEntries(h.db, ctx, forge.EntrySearcher{SearchRoot: parent, Keywords: strings.Fields(idProp + "=" + id)})
			if err != nil {
				return nil, fmt.Errorf("searching %q from %q in %q sheet: %v", idProp+"="+id, parent, sheet, err)
			}
			if len(ents) == 0 {
				return nil, fmt.Errorf("searching %q from %q in %q sheet: not found entry", idProp+"="+id, parent, sheet)
			}
			if len(ents) > 1 {
				return nil, fmt.Errorf("searching %q from %q in %q sheet: found multiple entries", idProp+"="+id, parent, sheet)
			}
			entPath = ents[0].Path
		}
		if subIdx != -1 {
			sub := cols[subIdx]
			entPath = path.Join(entPath, sub)
		}
		ent, err := sqlite.GetEntry(h.db, ctx, entPath)
		if err != nil {
			e := &forge.NotFoundError{}
			if !errors.As(err, &e) {
				return nil, err
			}
			if addMode {
				err := sqlite.AddEntry(h.db, ctx, &forge.Entry{Path: entPath, Type: ""})
				if err != nil {
					return nil, err
				}
			} else {
				return nil, fmt.Errorf("add a new entry is not allowed in update mode: %s", entPath)
			}
			// To check entry type, need to get the entry.
			ent, err = sqlite.GetEntry(h.db, ctx, entPath)
			if err != nil {
				return nil, err
			}
		}
		// Update the entry's thumbnail.
		if thumbnailIdx != -1 {
			err := func() error {
				// Excel coordinate starts from 1.
				thumbCell, err := excelize.CoordinatesToCellName(thumbnailIdx+1, row+1)
				if err != nil {
					return err
				}
				thumbs, err := xlr.GetPictures(sheet, thumbCell)
				if err != nil {
					return err
				}
				if len(thumbs) == 0 {
					return nil
				}
				thumb := thumbs[0]
				r := bytes.NewBuffer(thumb.File)
				img, _, err := image.Decode(r)
				if err != nil {
					// An error on thumbnail parsing shouldn't interrupt the whole update.
					// This is a TEMPORARY fix.
					// TODO: think of a better way to handle these errors
					log.Printf("failed to decode image on %v: %v\n", entPath, err)
					return nil
				}
				if ent.HasThumbnail {
					orig, err := sqlite.GetThumbnail(h.db, ctx, entPath)
					if err != nil {
						return err
					}
					if bytes.Equal(thumb.File, orig.Data) {
						return nil
					}
				}
				data, tiny, err := makeThumbnails(img)
				if err != nil {
					return err
				}
				if ent.HasThumbnail {
					return sqlite.UpdateThumbnail(h.db, ctx, forge.ThumbnailUpdater{EntryPath: entPath, Data: data, Tiny: tiny})
				}
				return sqlite.AddThumbnail(h.db, ctx, &forge.Thumbnail{EntryPath: entPath, Data: data, Tiny: tiny})
			}()
			if err != nil {
				return nil, err
			}
		}
		// Update the entry's properties.
		defs, err := sqlite.Defaults(h.db, ctx, ent.Type)
		if err != nil {
			return nil, err
		}
		defaultProp := make(map[string]bool)
		for _, d := range defs {
			if d.Category != "property" {
				continue
			}
			defaultProp[d.Name] = true
		}
		props := make([]string, 0)
		propValue := make(map[string]string)
		upds := make([]forge.PropertyUpdater, 0)
		for i, val := range cols {
			p := propFor[i]
			if p == "" {
				// empty or non-prop label like 'name'
				continue
			}
			plus := false
			if strings.HasSuffix(p, "+") {
				plus = true
				p = p[:len(p)-1]
			}
			if !defaultProp[p] {
				continue
			}
			v := strings.TrimSpace(val)
			if plus && v == "" {
				// nothing to add to the current value
				continue
			}
			oldv, seen := propValue[p]
			if !seen {
				props = append(props, p)
				if plus {
					old, err := sqlite.GetProperty(h.db, ctx, entPath, p)
					if err != nil {
						return nil, err
					}
					if old.ValueError != nil {
						return nil, fmt.Errorf("cannot evaluate the previous value: %v.%v", entPath, p)
					}
					oldv = old.Value
				}
			}
			if plus {
				propValue[p] = oldv + "\n" + v
			} else {
				if seen {
					return nil, fmt.Errorf("got label %q more than once, use %q if you want to combine them", p, p+"+")
				}
				propValue[p] = v
			}
		}
		for _, p := range props {
			v := strings.TrimSpace(propValue[p])
			upds = append(upds, forge.PropertyUpdater{
				EntryPath: entPath,
				Name:      p,
				Value:     &v,
			})

		}
		err = sqlite.UpdateProperties(h.db, ctx, upds)
		if err != nil {
			return nil, err
		}
	}
	return nil, nil
}

// handleRevert reverts the property and environ updates made in a context.
// With path, ctg and name, it reverts only that item.
// With non-empty "dryrun", it checks the revert without saving it.
// It returns the number of entries and the names of the items it reverts.
func (h *apiHandler) handleRevert(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	rev := forge.Reverter{
		ContextID: r.FormValue("ctx_id"),
		EntryPath: r.FormValue("path"),
		Category:  r.FormValue("ctg"),
		Name:      r.FormValue("name"),
	}
	dryRun := r.FormValue("dryrun") != ""
	return sqlite.Revert(h.db, ctx, rev, dryRun)
}

// handleHasUnseenChanges tells whether the user has unseen changes on the
// assigned page.
func (h *apiHandler) handleHasUnseenChanges(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
	user := forge.UserNameFromContext(ctx)
	find, err := assignedFinder(h.db, ctx, user)
	if err != nil {
		return nil, err
	}
	find.After, err = sqlite.SeenMark(h.db, ctx, user)
	if err != nil {
		return nil, err
	}
	find.Limit = 1
	page, err := sqlite.AssignedChanges(h.db, ctx, find)
	if err != nil {
		return nil, err
	}
	return len(page.Changes) != 0, nil
}
