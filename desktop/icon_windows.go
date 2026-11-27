//go:build windows

package desktop

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
)

func makeTrayIcon() []byte {
	const size = 32
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	fill(img, 0, 0, size, size, color.RGBA{R: 31, G: 38, B: 54, A: 255})
	fill(img, 18, 5, 23, 23, color.RGBA{R: 244, G: 200, B: 74, A: 255})
	fill(img, 8, 18, 20, 23, color.RGBA{R: 244, G: 200, B: 74, A: 255})
	fill(img, 6, 20, 11, 27, color.RGBA{R: 244, G: 200, B: 74, A: 255})
	fill(img, 18, 20, 23, 26, color.RGBA{R: 244, G: 200, B: 74, A: 255})

	var pngData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		return nil
	}
	data := pngData.Bytes()
	var ico bytes.Buffer
	_ = binary.Write(&ico, binary.LittleEndian, uint16(0))
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1))
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1))
	ico.Write([]byte{size, size, 0, 0})
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1))
	_ = binary.Write(&ico, binary.LittleEndian, uint16(32))
	_ = binary.Write(&ico, binary.LittleEndian, uint32(len(data)))
	_ = binary.Write(&ico, binary.LittleEndian, uint32(22))
	ico.Write(data)
	return ico.Bytes()
}

func fill(img *image.RGBA, x0, y0, x1, y1 int, c color.Color) {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			img.Set(x, y, c)
		}
	}
}
