package main

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/imagvfx/forge"
	"github.com/kybin/bml"
)

// TestHandleGetPropertiesGenerous checks that missing properties fail by default
// and are skipped when generous is set.
func TestHandleGetPropertiesGenerous(t *testing.T) {
	db, server, err := testDB(t)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	err = server.AddUser(adminContext(), &forge.User{Name: "admin@imagvfx.com"})
	if err != nil {
		t.Fatal(err)
	}
	err = server.AddEntryType(adminContext(), "show")
	if err != nil {
		t.Fatal(err)
	}
	err = server.AddEntryType(adminContext(), "shot")
	if err != nil {
		t.Fatal(err)
	}
	err = server.AddEntryType(adminContext(), "asset")
	if err != nil {
		t.Fatal(err)
	}
	err = server.AddDefault(adminContext(), "shot", "property", "plate", "text", "")
	if err != nil {
		t.Fatal(err)
	}
	err = server.AddEntry(adminContext(), "/proj", "show")
	if err != nil {
		t.Fatal(err)
	}
	err = server.AddEntry(adminContext(), "/proj/s01", "shot")
	if err != nil {
		t.Fatal(err)
	}
	err = server.AddEntry(adminContext(), "/proj/a01", "asset")
	if err != nil {
		t.Fatal(err)
	}
	err = server.UpdateProperty(adminContext(), "/proj/s01", "plate", "ok")
	if err != nil {
		t.Fatal(err)
	}
	api := &apiHandler{server: server}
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

// TestHandleRenderEntryProperties checks that only the requested properties
// of each entry type are rendered.
func TestHandleRenderEntryProperties(t *testing.T) {
	Tmpl = template.Must(bml.ToHTMLTemplate(template.New("").Funcs(pageHandlerFuncs), "tmpl/*"))
	db, server, err := testDB(t)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	err = server.AddUser(adminContext(), &forge.User{Name: "admin@imagvfx.com"})
	if err != nil {
		t.Fatal(err)
	}
	for _, typ := range []string{"show", "shot"} {
		err = server.AddEntryType(adminContext(), typ)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"plate", "note"} {
		err = server.AddDefault(adminContext(), "shot", "property", name, "text", "")
		if err != nil {
			t.Fatal(err)
		}
	}
	err = server.AddEntry(adminContext(), "/proj", "show")
	if err != nil {
		t.Fatal(err)
	}
	err = server.AddEntry(adminContext(), "/proj/s01", "shot")
	if err != nil {
		t.Fatal(err)
	}
	err = server.UpdateProperty(adminContext(), "/proj/s01", "plate", "ok")
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{
		"path":       {"/proj/s01"},
		"props.shot": {"plate"},
	}
	req, err := http.NewRequest(http.MethodPost, "/api/render-entry-properties", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	api := &apiHandler{server: server}
	got, err := api.handleRenderEntryProperties(adminContext(), nil, req)
	if err != nil {
		t.Fatal(err)
	}
	html := got.(map[string]string)["/proj/s01"]
	if !strings.Contains(html, `data-name="plate"`) || !strings.Contains(html, "ok") {
		t.Fatalf("plate not rendered: %s", html)
	}
	if strings.Contains(html, `data-name="note"`) {
		t.Fatalf("note rendered: %s", html)
	}
}

// TestHandleRenderInfoValues checks that each category renders its value
// and that paths without the info are skipped.
func TestHandleRenderInfoValues(t *testing.T) {
	db, server, err := testDB(t)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	err = server.AddUser(adminContext(), &forge.User{Name: "admin@imagvfx.com"})
	if err != nil {
		t.Fatal(err)
	}
	for _, typ := range []string{"show", "shot", "asset"} {
		err = server.AddEntryType(adminContext(), typ)
		if err != nil {
			t.Fatal(err)
		}
	}
	err = server.AddDefault(adminContext(), "shot", "property", "plate", "text", "")
	if err != nil {
		t.Fatal(err)
	}
	err = server.AddEntry(adminContext(), "/proj", "show")
	if err != nil {
		t.Fatal(err)
	}
	err = server.AddEntry(adminContext(), "/proj/s01", "shot")
	if err != nil {
		t.Fatal(err)
	}
	err = server.AddEntry(adminContext(), "/proj/a01", "asset")
	if err != nil {
		t.Fatal(err)
	}
	err = server.UpdateProperty(adminContext(), "/proj/s01", "plate", "/plate/path")
	if err != nil {
		t.Fatal(err)
	}
	err = server.AddEnviron(adminContext(), "/proj", "ROOT", "text", "a<b")
	if err != nil {
		t.Fatal(err)
	}
	err = server.AddAccess(adminContext(), "/proj", "admin@imagvfx.com", "rw")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		ctg   string
		name  string
		paths []string
		want  []string
	}{
		{"property", "plate", []string{"/proj/s01", "/proj/a01"}, []string{"<div class='infoValue'><div class='pathText'>/plate/path</div></div>"}},
		{"environ", "ROOT", []string{"/proj"}, []string{"<div class='infoValue'><div>a&lt;b</div></div>"}},
		{"access", "admin@imagvfx.com", []string{"/proj"}, []string{`<div class="infoValue">rw</div>`}},
	}
	api := &apiHandler{server: server}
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

// TestWriteResponseGzip checks that only a large response is compressed
// when the client accepts gzip.
func TestWriteResponseGzip(t *testing.T) {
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
