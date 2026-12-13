package main

import (
	"bytes"
	"image"
	_ "image/jpeg"
	"image/png"
	"testing"
)

func TestThumbnailWebP(t *testing.T) {
	data, err := thumbnailWebP(image.NewRGBA(image.Rect(0, 0, 400, 100)))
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
}

func TestExcelThumbnail(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 400, 100))
	webpData, err := thumbnailWebP(img)
	if err != nil {
		t.Fatal(err)
	}
	pngBuf := new(bytes.Buffer)
	err = png.Encode(pngBuf, img)
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range [][]byte{webpData, pngBuf.Bytes()} {
		data, err := excelThumbnail(in)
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
	_, err = excelThumbnail([]byte("not an image"))
	if err == nil {
		t.Fatal("want error")
	}
}
