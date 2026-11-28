//go:build windows

package desktop

import (
	"image"
	"image/color"
)

func makeTrayImage() *image.RGBA {
	const size = 32
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	fillIcon(img, 0, 0, size, size, color.RGBA{R: 31, G: 38, B: 54, A: 255})
	note := color.RGBA{R: 245, G: 190, B: 45, A: 255}
	fillIcon(img, 18, 5, 23, 23, note)
	fillIcon(img, 8, 18, 20, 23, note)
	fillIcon(img, 6, 20, 11, 27, note)
	fillIcon(img, 18, 20, 23, 26, note)
	return img
}

func fillIcon(img *image.RGBA, x0, y0, x1, y1 int, c color.Color) {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			img.Set(x, y, c)
		}
	}
}
