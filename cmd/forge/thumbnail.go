package main

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"

	"github.com/deepteams/webp"
	"github.com/imagvfx/forge"
	"github.com/xuri/excelize/v2"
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

// addExcelThumbnail puts a tiny jpeg in the center of the thumbnail cell of a row.
// The cell is 16 characters wide and 54 points high, which excelize takes as
// 118x72 pixels.
// The side that fills the cell ends at the start of the next cell, so it
// reaches the cell edge even when Excel draws the cell at another pixel size.
func addExcelThumbnail(xl *excelize.File, sheet string, row int, data []byte) error {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return err
	}
	// The sheet is streamed, so excelize does not know the cell size when it
	// places the picture, and uses the default size. Tell it the real size.
	// These only feed that calculation; the streamed sheet is written as is.
	err = xl.SetColWidth(sheet, "A", "A", 16)
	if err != nil {
		return err
	}
	err = xl.SetRowHeight(sheet, row, 54)
	if err != nil {
		return err
	}
	// excelize checks the top offset against the height of the row above.
	err = xl.SetRowHeight(sheet, row-1, 54)
	if err != nil {
		return err
	}
	// Leave 1 pixel at the left and top for the cell border.
	boxW, boxH := 117, 71
	scale := min(float64(boxW)/float64(cfg.Width), float64(boxH)/float64(cfg.Height))
	w := min(int(float64(cfg.Width)*scale+0.5), boxW)
	h := min(int(float64(cfg.Height)*scale+0.5), boxH)
	cell, err := excelize.CoordinatesToCellName(1, row)
	if err != nil {
		return err
	}
	return xl.AddPictureFromBytes(sheet, cell, &excelize.Picture{
		Extension: ".jpg",
		File:      data,
		Format: &excelize.GraphicOptions{
			OffsetX: 1 + (boxW-w)/2,
			OffsetY: 1 + (boxH-h)/2,
			// excelize truncates the scaled size, so aim at the middle of the pixel.
			ScaleX: (float64(w) + 0.5) / float64(cfg.Width),
			ScaleY: (float64(h) + 0.5) / float64(cfg.Height),
		},
	})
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
