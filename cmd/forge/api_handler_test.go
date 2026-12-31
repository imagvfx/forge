package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/imagvfx/forge"
	"github.com/imagvfx/forge/service/sqlite"
	"github.com/xuri/excelize/v2"
)

// TestHandleGetPropertiesGenerous checks that missing properties fail by default
// and are skipped when generous is set.
func TestHandleGetPropertiesGenerous(t *testing.T) {
	db, err := testDB(t)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	err = sqlite.AddUser(db, adminContext(), &forge.User{Name: "admin@imagvfx.com"})
	if err != nil {
		t.Fatal(err)
	}
	err = sqlite.AddEntryType(db, adminContext(), "show")
	if err != nil {
		t.Fatal(err)
	}
	err = sqlite.AddEntryType(db, adminContext(), "shot")
	if err != nil {
		t.Fatal(err)
	}
	err = sqlite.AddEntryType(db, adminContext(), "asset")
	if err != nil {
		t.Fatal(err)
	}
	err = sqlite.AddDefault(db, adminContext(), &forge.Default{EntryType: "shot", Category: "property", Name: "plate", Type: "text", Value: ""})
	if err != nil {
		t.Fatal(err)
	}
	err = sqlite.AddEntry(db, adminContext(), &forge.Entry{Path: "/proj", Type: "show"})
	if err != nil {
		t.Fatal(err)
	}
	err = sqlite.AddEntry(db, adminContext(), &forge.Entry{Path: "/proj/s01", Type: "shot"})
	if err != nil {
		t.Fatal(err)
	}
	err = sqlite.AddEntry(db, adminContext(), &forge.Entry{Path: "/proj/a01", Type: "asset"})
	if err != nil {
		t.Fatal(err)
	}
	plate := "ok"
	err = sqlite.UpdateProperty(db, adminContext(), forge.PropertyUpdater{EntryPath: "/proj/s01", Name: "plate", Value: &plate})
	if err != nil {
		t.Fatal(err)
	}
	api := &apiHandler{db: db}
	newReq := func(generous bool) *http.Request {
		form := url.Values{
			"path": {"/proj/s01", "/proj/a01"},
			"name": {"plate", "plate"},
		}
		if generous {
			form.Set("generous", "1")
		}
		req, err := http.NewRequest(http.MethodPost, "/api/get-properties", strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return req
	}
	_, err = api.handleGetProperties(adminContext(), nil, newReq(false))
	var notFound *forge.NotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("want NotFoundError, got %v", err)
	}
	got, err := api.handleGetProperties(adminContext(), nil, newReq(true))
	if err != nil {
		t.Fatal(err)
	}
	ps := got.([]*forge.Property)
	if len(ps) != 1 {
		t.Fatalf("want 1 property, got %d", len(ps))
	}
	if ps[0].EntryPath != "/proj/s01" || ps[0].Eval != "ok" {
		t.Fatalf("got %+v", ps[0])
	}
}

// TestHandleRenderInfoValues checks that each category renders its value
// and that paths without the info are skipped.
func TestHandleRenderInfoValues(t *testing.T) {
	db, err := testDB(t)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	err = sqlite.AddUser(db, adminContext(), &forge.User{Name: "admin@imagvfx.com"})
	if err != nil {
		t.Fatal(err)
	}
	for _, typ := range []string{"show", "shot", "asset"} {
		err = sqlite.AddEntryType(db, adminContext(), typ)
		if err != nil {
			t.Fatal(err)
		}
	}
	err = sqlite.AddDefault(db, adminContext(), &forge.Default{EntryType: "shot", Category: "property", Name: "plate", Type: "text", Value: ""})
	if err != nil {
		t.Fatal(err)
	}
	err = sqlite.AddEntry(db, adminContext(), &forge.Entry{Path: "/proj", Type: "show"})
	if err != nil {
		t.Fatal(err)
	}
	err = sqlite.AddEntry(db, adminContext(), &forge.Entry{Path: "/proj/s01", Type: "shot"})
	if err != nil {
		t.Fatal(err)
	}
	err = sqlite.AddEntry(db, adminContext(), &forge.Entry{Path: "/proj/a01", Type: "asset"})
	if err != nil {
		t.Fatal(err)
	}
	plate := "/plate/path"
	err = sqlite.UpdateProperty(db, adminContext(), forge.PropertyUpdater{EntryPath: "/proj/s01", Name: "plate", Value: &plate})
	if err != nil {
		t.Fatal(err)
	}
	err = sqlite.AddEnviron(db, adminContext(), &forge.Property{EntryPath: "/proj", Name: "ROOT", Type: "text", Value: "a<b"})
	if err != nil {
		t.Fatal(err)
	}
	err = sqlite.AddAccess(db, adminContext(), &forge.Access{EntryPath: "/proj", Name: "admin@imagvfx.com", Value: "rw"})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		ctg   string
		name  string
		paths []string
		want  []string
	}{
		{"property", "plate", []string{"/proj/s01", "/proj/a01"}, []string{"<div class='infoValue'><div class='infoLine pathText'>/plate/path</div></div>"}},
		{"environ", "ROOT", []string{"/proj"}, []string{"<div class='infoValue'><div class='infoLine'>a&lt;b</div></div>"}},
		{"access", "admin@imagvfx.com", []string{"/proj"}, []string{`<div class="infoValue">rw</div>`}},
	}
	api := &apiHandler{db: db}
	for _, c := range cases {
		form := url.Values{"path": c.paths, "category": {c.ctg}, "name": {c.name}}
		req, err := http.NewRequest(http.MethodPost, "/api/render-info-values", strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		got, err := api.handleRenderInfoValues(adminContext(), nil, req)
		if err != nil {
			t.Fatalf("%s: %v", c.ctg, err)
		}
		vals := got.([]infoValue)
		if len(vals) != len(c.want) {
			t.Fatalf("%s: want %d values, got %d", c.ctg, len(c.want), len(vals))
		}
		for i, v := range vals {
			if v.HTML != c.want[i] {
				t.Errorf("%s: want %s, got %s", c.ctg, c.want[i], v.HTML)
			}
		}
	}
}

// TestWriteResponse checks that every response is JSON, and only a large
// response is compressed when the client accepts gzip.
func TestWriteResponse(t *testing.T) {
	cases := []struct {
		msg  string
		gzip bool
	}{
		{"small", false},
		{strings.Repeat("large", 1000), true},
	}
	api := &apiHandler{}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodPost, "/api/test", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		api.WriteResponse(rec, req, c.msg, nil)
		body := io.Reader(rec.Body)
		ct := rec.Header().Get("Content-Type")
		if ct != "application/json" {
			t.Errorf("%d bytes: content type %q", len(c.msg), ct)
		}
		gotGzip := rec.Header().Get("Content-Encoding") == "gzip"
		if gotGzip != c.gzip {
			t.Fatalf("%d bytes: want gzip %v, got %v", len(c.msg), c.gzip, gotGzip)
		}
		if gotGzip {
			gz, err := gzip.NewReader(rec.Body)
			if err != nil {
				t.Fatal(err)
			}
			body = gz
		}
		var resp forge.APIResponse
		err := json.NewDecoder(body).Decode(&resp)
		if err != nil {
			t.Fatal(err)
		}
		if resp.Msg != c.msg {
			t.Errorf("%d bytes: message changed", len(c.msg))
		}
	}
}

func TestSameOrigin(t *testing.T) {
	cases := []struct {
		origin string
		want   bool
	}{
		{origin: "", want: true},
		{origin: "https://forge.example.com", want: true},
		{origin: "https://evil.example.com", want: false},
		{origin: "http://forge.example.com:8000", want: false},
		{origin: "null", want: false},
	}
	for _, c := range cases {
		r := httptest.NewRequest("POST", "https://forge.example.com/api/get-entry", nil)
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		got := sameOrigin(r)
		if got != c.want {
			t.Errorf("%q: got %v, want %v", c.origin, got, c.want)
		}
	}
}

// TestHandlerNeedsUser checks that only app-login runs without a session user.
func TestHandlerNeedsUser(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"/api/get-all-users", false},
		{"/api/app-login", true},
	}
	for _, c := range cases {
		called := false
		api := &apiHandler{}
		handle := api.Handler(func(ctx context.Context, w http.ResponseWriter, r *http.Request) (any, error) {
			called = true
			return nil, nil
		})
		req := httptest.NewRequest(http.MethodPost, c.path, nil)
		handle(httptest.NewRecorder(), req)
		if called != c.want {
			t.Errorf("%v: called %v, want %v", c.path, called, c.want)
		}
	}
}

// TestHandleUpdateProperties checks that properties of entries are updated
// together, and that a bad request changes nothing.
func TestHandleUpdateProperties(t *testing.T) {
	db, err := testDB(t)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	err = sqlite.AddUser(db, adminContext(), &forge.User{Name: "admin@imagvfx.com"})
	if err != nil {
		t.Fatal(err)
	}
	err = sqlite.AddEntryType(db, adminContext(), "shot")
	if err != nil {
		t.Fatal(err)
	}
	for name, typ := range map[string]string{"plate": "text", "frames": "int"} {
		err = sqlite.AddDefault(db, adminContext(), &forge.Default{EntryType: "shot", Category: "property", Name: name, Type: typ})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, pth := range []string{"/s01", "/s02"} {
		err = sqlite.AddEntry(db, adminContext(), &forge.Entry{Path: pth, Type: "shot"})
		if err != nil {
			t.Fatal(err)
		}
	}
	api := &apiHandler{db: db}
	cases := []struct {
		label string
		form  url.Values
		ok    bool
	}{
		{"update", url.Values{"path": {"/s01", "/s01", "/s02"}, "name": {"plate", "frames", "plate"}, "value": {" file:///a ", "10", "/b"}}, true},
		{"no path", url.Values{"name": {"plate"}, "value": {"x"}}, false},
		{"fewer paths", url.Values{"path": {"/s01"}, "name": {"plate", "frames"}, "value": {"x", "1"}}, false},
		{"fewer names", url.Values{"path": {"/s01", "/s02"}, "name": {"plate"}, "value": {"x", "x"}}, false},
		{"fewer values", url.Values{"path": {"/s01", "/s02"}, "name": {"plate", "plate"}, "value": {"x"}}, false},
		{"bad value", url.Values{"path": {"/s01", "/s02"}, "name": {"plate", "frames"}, "value": {"x", "x"}}, false},
	}
	wants := []struct{ path, name, value string }{
		{"/s01", "plate", "/a"},
		{"/s01", "frames", "10"},
		{"/s02", "plate", "/b"},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodPost, "/api/update-properties", strings.NewReader(c.form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		_, err := api.handleUpdateProperties(adminContext(), nil, req)
		if (err == nil) != c.ok {
			t.Errorf("%v: got error %v, want ok %v", c.label, err, c.ok)
		}
		for _, want := range wants {
			p, err := sqlite.GetProperty(db, adminContext(), want.path, want.name)
			if err != nil {
				t.Fatal(err)
			}
			if p.Value != want.value {
				t.Errorf("%v: %v %v: got %q, want %q", c.label, want.path, want.name, p.Value, want.value)
			}
		}
	}
}

func TestHandleSubmitVersion(t *testing.T) {
	db, err := testDB(t)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := adminContext()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(sqlite.AddUser(db, ctx, &forge.User{Name: "admin@imagvfx.com"}))
	for _, typ := range []string{"part", "take"} {
		check(sqlite.AddEntryType(db, ctx, typ))
	}
	for _, d := range []forge.Default{
		{EntryType: "part", Name: "version", Type: "text"},
		{EntryType: "part", Name: "status", Type: "text"},
		{EntryType: "part", Name: "output", Type: "text"},
		{EntryType: "take", Name: "output", Type: "text"},
	} {
		d.Category = "property"
		check(sqlite.AddDefault(db, ctx, &d))
	}
	check(sqlite.AddGlobal(db, ctx, &forge.Global{EntryType: "part", Name: "version_type", Type: "text", Value: "take"}))
	check(sqlite.AddGlobal(db, ctx, &forge.Global{EntryType: "part", Name: "version_properties", Type: "text", Value: "output"}))
	check(sqlite.AddEntry(db, ctx, &forge.Entry{Path: "/a", Type: "part"}))
	api := &apiHandler{db: db}
	cases := []struct {
		label string
		form  url.Values
		ok    bool
	}{
		{"submit", url.Values{"path": {"/a"}, "version": {"v001"}, "name": {"output", "status"}, "value": {" file:///out ", "review"}}, true},
		{"fewer values", url.Values{"path": {"/a"}, "version": {"v002"}, "name": {"output", "status"}, "value": {"/new"}}, false},
		{"no path", url.Values{"version": {"v002"}, "name": {"output"}, "value": {"/new"}}, false},
		{"no version", url.Values{"path": {"/a"}, "name": {"output"}, "value": {"/new"}}, false},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodPost, "/api/submit-version", strings.NewReader(c.form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		_, err := api.handleSubmitVersion(ctx, nil, req)
		if (err == nil) != c.ok {
			t.Errorf("%v: got error %v, want ok %v", c.label, err, c.ok)
		}
		for _, want := range []struct{ path, name, value string }{
			{"/a", "version", "v001"},
			{"/a", "status", "review"},
			{"/a", "output", "/out"},
			{"/a/v001", "output", "/out"},
		} {
			p, err := sqlite.GetProperty(db, ctx, want.path, want.name)
			check(err)
			if p.Value != want.value {
				t.Errorf("%v: %v %v: got %q, want %q", c.label, want.path, want.name, p.Value, want.value)
			}
		}
	}
}

// TestHandleBulkUpdatePlus checks that a "+" column adds to the current value,
// and that its empty cell keeps the value.
func TestHandleBulkUpdatePlus(t *testing.T) {
	db, err := testDB(t)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := adminContext()
	err = sqlite.AddUser(db, ctx, &forge.User{Name: "admin@imagvfx.com"})
	if err != nil {
		t.Fatal(err)
	}
	err = sqlite.AddEntryType(db, ctx, "shot")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"note", "cg"} {
		err = sqlite.AddDefault(db, ctx, &forge.Default{EntryType: "shot", Category: "property", Name: name, Type: "text"})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"/proj", "/proj/s01"} {
		err = sqlite.AddEntry(db, ctx, &forge.Entry{Path: p, Type: "shot"})
		if err != nil {
			t.Fatal(err)
		}
	}
	api := &apiHandler{db: db}
	// The last column keeps the empty cells before it from being trimmed.
	cases := []struct {
		label []any
		cells []any
		want  string
	}{
		{[]any{"note+", "cg"}, []any{"", "x"}, "old"},
		{[]any{"note+", "cg"}, []any{"new", "x"}, "old\nnew"},
		{[]any{"note+", "note+", "cg"}, []any{"", "", "x"}, "old"},
		{[]any{"note+", "note+", "cg"}, []any{"", "new", "x"}, "old\nnew"},
		{[]any{"note+", "note+", "cg"}, []any{"new", "", "x"}, "old\nnew"},
		{[]any{"note", "cg"}, []any{"", "x"}, ""},
		{[]any{"note", "note+", "cg"}, []any{"base", "", "x"}, "base"},
		{[]any{"note", "note+", "cg"}, []any{"base", "new", "x"}, "base\nnew"},
		{[]any{"note", "note+", "cg"}, []any{"", "new", "x"}, "new"},
		{[]any{"note", "note+", "cg"}, []any{"", "", "x"}, ""},
		{[]any{"note+", "note", "cg"}, []any{"", "base", "x"}, "base"},
	}
	for _, c := range cases {
		old := "old"
		err := sqlite.UpdateProperty(db, ctx, forge.PropertyUpdater{EntryPath: "/proj/s01", Name: "note", Value: &old})
		if err != nil {
			t.Fatal(err)
		}
		xl := excelize.NewFile()
		label := append([]any{"parent", "name"}, c.label...)
		err = xl.SetSheetRow("Sheet1", "A1", &label)
		if err != nil {
			t.Fatal(err)
		}
		cells := append([]any{"/proj", "s01"}, c.cells...)
		err = xl.SetSheetRow("Sheet1", "A2", &cells)
		if err != nil {
			t.Fatal(err)
		}
		body := &bytes.Buffer{}
		form := multipart.NewWriter(body)
		file, err := form.CreateFormFile("file", "update.xlsx")
		if err != nil {
			t.Fatal(err)
		}
		err = xl.Write(file)
		if err != nil {
			t.Fatal(err)
		}
		err = form.Close()
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/bulk-update", body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		_, err = api.handleBulkUpdate(ctx, httptest.NewRecorder(), req)
		if err != nil {
			t.Fatalf("%v %q: %v", c.label, c.cells, err)
		}
		got, err := sqlite.GetProperty(db, ctx, "/proj/s01", "note")
		if err != nil {
			t.Fatal(err)
		}
		if got.Value != c.want {
			t.Fatalf("%v %q: got %q, want %q", c.label, c.cells, got.Value, c.want)
		}
	}
}
