package main

import (
	"bytes"
	"image"
	_ "image/jpeg"
	"image/png"
	"testing"

	"github.com/imagvfx/forge"
	"golang.org/x/image/draw"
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
	if format != "webp" || cfg.Width != 512 || cfg.Height != 128 {
		t.Fatalf("got %v %vx%v, want webp 512x128", format, cfg.Width, cfg.Height)
	}
	cfg, format, err = image.DecodeConfig(bytes.NewReader(tiny))
	if err != nil {
		t.Fatal(err)
	}
	if format != "jpeg" || cfg.Width != 192 || cfg.Height != 48 {
		t.Fatalf("tiny: got %v %vx%v, want jpeg 192x48", format, cfg.Width, cfg.Height)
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
		if format != "jpeg" || cfg.Width != 192 || cfg.Height != 48 {
			t.Fatalf("got %v %vx%v, want jpeg 192x48", format, cfg.Width, cfg.Height)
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

func TestResizeImage(t *testing.T) {
	cases := []struct {
		w, h         int
		wantW, wantH int
	}{
		{1920, 1080, 512, 288},
		{400, 100, 512, 128},
		{1080, 1920, 162, 288},
		{4, 4, 288, 288},
		{10000, 1, 512, 1},
	}
	for _, c := range cases {
		got := resizeImage(image.NewRGBA(image.Rect(0, 0, c.w, c.h)), 512, 288, draw.ApproxBiLinear).Bounds()
		if got.Dx() != c.wantW || got.Dy() != c.wantH {
			t.Errorf("%vx%v: got %vx%v, want %vx%v", c.w, c.h, got.Dx(), got.Dy(), c.wantW, c.wantH)
		}
	}
}

func TestTinyThumbnailTransparent(t *testing.T) {
	data, err := tinyThumbnail(image.NewRGBA(image.Rect(0, 0, 160, 90)))
	if err != nil {
		t.Fatal(err)
	}
	out, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := out.At(96, 54).RGBA()
	if r>>8 < 250 || g>>8 < 250 || b>>8 < 250 {
		t.Fatalf("got %v %v %v, want white", r>>8, g>>8, b>>8)
	}
}
