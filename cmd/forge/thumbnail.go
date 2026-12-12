package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"

	"golang.org/x/image/draw"
)

// thumbnailPNG resizes an image to the thumbnail size and encodes it as png.
func thumbnailPNG(img image.Image) ([]byte, error) {
	if img == nil {
		return nil, fmt.Errorf("thumbnail image not specified")
	}
	thumb := resizeImage(img, 192, 108)
	buf := new(bytes.Buffer)
	err := png.Encode(buf, thumb)
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// resizeImage fits an image into the given size, keeping its aspect ratio.
// The margins are left transparent.
func resizeImage(img image.Image, width, height int) image.Image {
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
	draw.CatmullRom.Scale(thumb, thumbBounds, img, img.Bounds(), draw.Over, nil)
	return thumb
}
