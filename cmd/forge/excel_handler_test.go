package main

import (
	"image"
	"slices"
	"testing"

	"github.com/imagvfx/forge"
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
