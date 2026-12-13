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

// makeThumbnails resizes an image to 512x288 lossy webp, and to a tiny jpeg.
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

// tinyThumbnail resizes an image to 192x108 and encodes it as jpeg.
// Excel cannot show webp, and its picture scale is set for this size.
// Jpeg encodes faster than png, and has no alpha, so the margins are white.
// ApproxBiLinear is much faster than CatmullRom and looks the same at this size.
func tinyThumbnail(img image.Image) ([]byte, error) {
	thumb := image.NewRGBA(image.Rect(0, 0, 192, 108))
	draw.Draw(thumb, thumb.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(thumb, thumb.Bounds(), resizeImage(img, 192, 108, draw.ApproxBiLinear), image.Point{}, draw.Over)
	buf := new(bytes.Buffer)
	err := jpeg.Encode(buf, thumb, &jpeg.Options{Quality: 90})
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// resizeImage fits an image into the given size, keeping its aspect ratio.
// The margins are left transparent.
func resizeImage(img image.Image, width, height int, scaler draw.Scaler) image.Image {
	thumb := image.NewRGBA(image.Rect(0, 0, width, height))
	thumbBounds := thumb.Bounds()
	imgWidth := float64(img.Bounds().Dx())
	imgHeight := float64(img.Bounds().Dy())
	xs := imgWidth / float64(width)
	ys := imgHeight / float64(height)
	if xs > ys {
		scaledHeight := int(imgHeight / xs)
		marginY := (height - scaledHeight) / 2
		thumbBounds.Min.Y += marginY
		thumbBounds.Max.Y -= marginY
	} else {
		scaledWidth := int(imgWidth / ys)
		marginX := (width - scaledWidth) / 2
		thumbBounds.Min.X += marginX
		thumbBounds.Max.X -= marginX
	}
	scaler.Scale(thumb, thumbBounds, img, img.Bounds(), draw.Over, nil)
	return thumb
}
