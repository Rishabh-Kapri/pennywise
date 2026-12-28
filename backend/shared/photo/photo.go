// Package photo turns pictures the way they were held. Phones store a photo
// sideways with an EXIF note saying how to turn it, which models and PDF
// writers don't look at.
package photo

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png"
)

// Allow a typical 12 MP phone photo, or four of them together. During
// rotation the decoder and two RGBA buffers can be live at once. The side
// limit also bounds row and resampling buffers for extremely thin pictures.
const (
	MaxPixels      = 16_000_000
	MaxBatchPixels = 50_000_000
	maxSide        = 16_384
)

// PixelBudget checks a batch of headers before any pixels are unpacked.
type PixelBudget struct{ used int }

func (b *PixelBudget) Add(size image.Config) bool {
	if size.Width <= 0 || size.Height <= 0 || size.Width > maxSide || size.Height > maxSide {
		return false
	}
	pixels := size.Width * size.Height
	if pixels > MaxPixels || b.used+pixels > MaxBatchPixels {
		return false
	}
	b.used += pixels
	return true
}

// TooLarge checks the dimensions without decoding pixel data. The caller
// handles unreadable files separately.
func TooLarge(file []byte) bool {
	size, _, err := image.DecodeConfig(bytes.NewReader(file))
	var budget PixelBudget
	return err == nil && !budget.Add(size)
}

// Upright returns a JPEG whose EXIF note says to turn it as one that needs no
// turning. Any other file, or one that can't be read, comes back as it is.
func Upright(file []byte) []byte {
	turned := Orientation(file)
	if turned < 2 || turned > 8 {
		return file
	}
	size, err := jpeg.DecodeConfig(bytes.NewReader(file))
	var budget PixelBudget
	if err != nil || !budget.Add(size) {
		return file
	}
	src, err := jpeg.Decode(bytes.NewReader(file))
	if err != nil {
		return file
	}
	rgba := image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
	draw.Draw(rgba, rgba.Bounds(), src, src.Bounds().Min, draw.Src)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, Turn(rgba, turned), &jpeg.Options{Quality: 90}); err != nil {
		return file
	}
	return out.Bytes()
}

// Turn undoes an EXIF orientation: 1 is upright, 2 to 8 are the other ways a
// picture can be turned and mirrored.
func Turn(src *image.RGBA, orientation int) *image.RGBA {
	if orientation < 2 || orientation > 8 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	bounds := image.Rect(0, 0, w, h)
	if orientation >= 5 {
		bounds = image.Rect(0, 0, h, w)
	}
	dst := image.NewRGBA(bounds)
	for y := range h {
		for x := range w {
			dx, dy := x, y
			switch orientation {
			case 2:
				dx = w - 1 - x
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dy = h - 1 - y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			dst.SetRGBA(dx, dy, src.RGBAAt(x, y))
		}
	}
	return dst
}

// Orientation reads a JPEG's EXIF orientation tag, 1 when it has none.
func Orientation(file []byte) int {
	if len(file) < 4 || file[0] != 0xFF || file[1] != 0xD8 {
		return 1
	}
	for at := 2; at+4 <= len(file) && file[at] == 0xFF; {
		marker, size := file[at+1], int(binary.BigEndian.Uint16(file[at+2:]))
		end := at + 2 + size
		if size < 2 || end > len(file) || marker == 0xDA { // picture data starts
			return 1
		}
		if body := file[at+4 : end]; marker == 0xE1 && bytes.HasPrefix(body, []byte("Exif\x00\x00")) {
			return tiffOrientation(body[6:])
		}
		at = end
	}
	return 1
}

func tiffOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.LittleEndian
	if tiff[0] == 'M' {
		order = binary.BigEndian
	}
	at := int(order.Uint32(tiff[4:]))
	if at < 8 || at+2 > len(tiff) {
		return 1
	}
	count := int(order.Uint16(tiff[at:]))
	for i := range count {
		entry := at + 2 + i*12
		if entry+12 > len(tiff) {
			return 1
		}
		if order.Uint16(tiff[entry:]) == 0x0112 {
			return int(order.Uint16(tiff[entry+8:]))
		}
	}
	return 1
}
