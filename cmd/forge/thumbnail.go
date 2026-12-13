package main

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"

	"github.com/deepteams/webp"
	"github.com/imagvfx/forge"
	"golang.org/x/image/draw"
)

// makeThumbnails resizes an image to fit in 512x288 as lossy webp, and to a tiny jpeg.
// The tiny one is made from the resized image, like excelThumbnail does.
func makeThumbnails(img image.Image) (data, tiny []byte, err error) {
	if img == nil {
		return nil, nil, fmt.Errorf("thumbnail image not specified")
	}
	thumb := resizeImage(img, 512, 288, draw.CatmullRom)
	opts := webp.DefaultOptions()
	opts.Quality = 90
	buf := new(bytes.Buffer)
	err = webp.Encode(buf, thumb, opts)
	if err != nil {
		return nil, nil, err
	}
	tiny, err = tinyThumbnail(thumb)
	if err != nil {
		return nil, nil, err
	}
	return buf.Bytes(), tiny, nil
}

// excelThumbnail returns the tiny jpeg of a thumbnail for Excel.
// Old thumbnails do not have one, so it is made from the data on the spot.
func excelThumbnail(thumb *forge.Thumbnail) ([]byte, error) {
	if thumb.Tiny != nil {
		return thumb.Tiny, nil
	}
	img, _, err := image.Decode(bytes.NewReader(thumb.Data))
	if err != nil {
		return nil, err
	}
	return tinyThumbnail(img)
}

// tinyThumbnail resizes an image to fit in 192x108 and encodes it as jpeg.
// Excel cannot show webp.
// Jpeg encodes faster than png, and has no alpha, so transparent parts are white.
// ApproxBiLinear is much faster than CatmullRom and looks the same at this size.
func tinyThumbnail(img image.Image) ([]byte, error) {
	small := resizeImage(img, 192, 108, draw.ApproxBiLinear)
	thumb := image.NewRGBA(small.Bounds())
	draw.Draw(thumb, thumb.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(thumb, thumb.Bounds(), small, image.Point{}, draw.Over)
	buf := new(bytes.Buffer)
	err := jpeg.Encode(buf, thumb, &jpeg.Options{Quality: 90})
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// resizeImage scales an image to fit in the given size, keeping its ratio.
// It has no margins, so whatever shows the image fills the rest with its
// own background.
func resizeImage(img image.Image, width, height int, scaler draw.Scaler) image.Image {
	imgWidth := float64(img.Bounds().Dx())
	imgHeight := float64(img.Bounds().Dy())
	scale := min(float64(width)/imgWidth, float64(height)/imgHeight)
	w := max(int(imgWidth*scale+0.5), 1)
	h := max(int(imgHeight*scale+0.5), 1)
	thumb := image.NewRGBA(image.Rect(0, 0, w, h))
	scaler.Scale(thumb, thumb.Bounds(), img, img.Bounds(), draw.Over, nil)
	return thumb
}
