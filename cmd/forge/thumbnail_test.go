package main

import (
	"bytes"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"testing"

	"github.com/imagvfx/forge"
)

func TestMakeThumbnails(t *testing.T) {
	data, tiny, err := makeThumbnails(image.NewRGBA(image.Rect(0, 0, 400, 100)))
	if err != nil {
		t.Fatal(err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if format != "webp" || cfg.Width != 512 || cfg.Height != 288 {
		t.Fatalf("got %v %vx%v, want webp 512x288", format, cfg.Width, cfg.Height)
	}
	cfg, format, err = image.DecodeConfig(bytes.NewReader(tiny))
	if err != nil {
		t.Fatal(err)
	}
	if format != "jpeg" || cfg.Width != 192 || cfg.Height != 108 {
		t.Fatalf("tiny: got %v %vx%v, want jpeg 192x108", format, cfg.Width, cfg.Height)
	}
}

func TestExcelThumbnail(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 400, 100))
	webpData, _, err := makeThumbnails(img)
	if err != nil {
		t.Fatal(err)
	}
	pngBuf := new(bytes.Buffer)
	err = png.Encode(pngBuf, img)
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range [][]byte{webpData, pngBuf.Bytes()} {
		data, err := excelThumbnail(&forge.Thumbnail{Data: in})
		if err != nil {
			t.Fatal(err)
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if format != "jpeg" || cfg.Width != 192 || cfg.Height != 108 {
			t.Fatalf("got %v %vx%v, want jpeg 192x108", format, cfg.Width, cfg.Height)
		}
	}
	data, err := excelThumbnail(&forge.Thumbnail{Data: []byte("not an image"), Tiny: []byte("tiny")})
	if err != nil || string(data) != "tiny" {
		t.Fatalf("with tiny: got %q, %v", data, err)
	}
	_, err = excelThumbnail(&forge.Thumbnail{Data: []byte("not an image")})
	if err == nil {
		t.Fatal("want error")
	}
}

func TestTinyThumbnailMargin(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 400, 100))
	for y := range 100 {
		for x := range 400 {
			img.Set(x, y, color.RGBA{255, 0, 0, 255})
		}
	}
	data, err := tinyThumbnail(img)
	if err != nil {
		t.Fatal(err)
	}
	out, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := out.At(96, 0).RGBA()
	if r>>8 < 250 || g>>8 < 250 || b>>8 < 250 {
		t.Fatalf("margin: got %v %v %v, want white", r>>8, g>>8, b>>8)
	}
	r, g, b, _ = out.At(96, 54).RGBA()
	if r>>8 < 200 || g>>8 > 50 || b>>8 > 50 {
		t.Fatalf("center: got %v %v %v, want red", r>>8, g>>8, b>>8)
	}
}
