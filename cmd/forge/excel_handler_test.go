package main

import (
	"image"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/imagvfx/forge"
	"github.com/imagvfx/forge/service/sqlite"
	"github.com/xuri/excelize/v2"
)

func TestAddTypeSheet(t *testing.T) {
	xl := excelize.NewFile()
	for i, typ := range []string{"shot", "part"} {
		sheet, err := addTypeSheet(xl, typ, i == 0)
		if err != nil {
			t.Fatal(err)
		}
		err = sheet.Flush()
		if err != nil {
			t.Fatal(err)
		}
	}
	got := xl.GetSheetList()
	if !slices.Equal(got, []string{"shot", "part"}) {
		t.Fatalf("got %v", got)
	}
}

// TestTinyThumbnails checks that only the tiny jpegs made on the spot are
// kept to be stored.
func TestTinyThumbnails(t *testing.T) {
	data, tinyData, err := makeThumbnails(image.NewRGBA(image.Rect(0, 0, 400, 100)))
	if err != nil {
		t.Fatal(err)
	}
	xl := excelize.NewFile()
	sheet, err := addTypeSheet(xl, "shot", true)
	if err != nil {
		t.Fatal(err)
	}
	old := &forge.Thumbnail{Data: data}
	tiny := &tinyThumbnails{}
	thumbs := []*forge.Thumbnail{nil, {Data: data, Tiny: tinyData}, old}
	for i, thumb := range thumbs {
		err := tiny.add(xl, "shot", i+2, thumb)
		if err != nil {
			t.Fatal(err)
		}
	}
	err = sheet.Flush()
	if err != nil {
		t.Fatal(err)
	}
	if len(tiny.made) != 1 || tiny.made[0] != old || old.Tiny == nil {
		t.Fatalf("got %v", tiny.made)
	}
}

// TestHandleBackupAsExcel checks that a backup has every entry under the root
// that the user can read.
func TestHandleBackupAsExcel(t *testing.T) {
	db, err := testDB(t)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := adminContext()
	for _, name := range []string{"admin@imagvfx.com", "reader@imagvfx.com"} {
		err = sqlite.AddUser(db, ctx, &forge.User{Name: name})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, typ := range []string{"show", "shot", "part"} {
		err = sqlite.AddEntryType(db, ctx, typ)
		if err != nil {
			t.Fatal(err)
		}
	}
	ents := []*forge.Entry{
		{Path: "/p", Type: "show"},
		{Path: "/p/s1", Type: "shot"},
		{Path: "/p/s1/comp", Type: "part"},
		{Path: "/p/s2", Type: "shot"},
		{Path: "/p2", Type: "show"},
	}
	for _, e := range ents {
		err = sqlite.AddEntry(db, ctx, e)
		if err != nil {
			t.Fatal(err)
		}
	}
	err = sqlite.ArchiveEntry(db, ctx, "/p")
	if err != nil {
		t.Fatal(err)
	}
	err = sqlite.AddAccess(db, ctx, &forge.Access{EntryPath: "/p", Name: "reader@imagvfx.com", Value: "r"})
	if err != nil {
		t.Fatal(err)
	}
	page := &pageHandler{db: db}
	cases := []struct {
		user string
		root string
		want []string
	}{
		{"admin@imagvfx.com", "/p", []string{"/p", "/p/s1", "/p/s1/comp", "/p/s2"}},
		{"admin@imagvfx.com", "/p/s1/comp", []string{"/p/s1/comp"}},
		{"admin@imagvfx.com", "/", []string{"/", "/p", "/p/s1", "/p/s1/comp", "/p/s2", "/p2"}},
		{"reader@imagvfx.com", "/", []string{"/", "/p", "/p/s1", "/p/s1/comp", "/p/s2"}},
	}
	for _, c := range cases {
		form := url.Values{"root": {c.root}}
		req := httptest.NewRequest(http.MethodPost, "/backup-as-excel", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		err := page.handleBackupAsExcel(userContext(c.user), w, req)
		if err != nil {
			t.Fatalf("%v %v: %v", c.user, c.root, err)
		}
		xl, err := excelize.OpenReader(w.Body)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0)
		for _, sheet := range xl.GetSheetList() {
			rows, err := xl.GetRows(sheet)
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range rows[1:] {
				got = append(got, row[1])
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Fatalf("%v %v: got %v, want %v", c.user, c.root, got, c.want)
		}
	}
}

// TestHandleDownloadAsExcelTooManyPaths checks that a download with too many
// entries tells the limit.
func TestHandleDownloadAsExcelTooManyPaths(t *testing.T) {
	db, err := testDB(t)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	err = sqlite.AddUser(db, adminContext(), &forge.User{Name: "admin@imagvfx.com"})
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("--XX\r\nContent-Disposition: form-data; name=\"paths\"\r\n\r\n/a\r\n", 10001) + "--XX--\r\n"
	req := httptest.NewRequest(http.MethodPost, "/download-as-excel", strings.NewReader(body))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=XX")
	page := &pageHandler{db: db}
	err = page.handleDownloadAsExcel(adminContext(), httptest.NewRecorder(), req)
	if err == nil || !strings.Contains(err.Error(), "too many form fields: limited to 10000") {
		t.Fatalf("got error %v", err)
	}
}
