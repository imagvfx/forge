package main

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/imagvfx/forge"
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
