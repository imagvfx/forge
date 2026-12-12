package main

import (
	"bytes"
	"image"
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
