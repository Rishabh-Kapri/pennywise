// Package receipt reads the items off a receipt with a model that sees
// pictures, and picks a category for each. It only copies what is printed;
// shared/receipt does the sums and decides whether the reading can be used.
package receipt

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"math"
	"os"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/statementpdf"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	// maxPages keeps the pictures inside the model's context window.
	maxPages = 8
	// maxPixels is about what a model still gains from; a phone photo has 12
	// million and would only cost time.
	maxPixels = 2_400_000
	// maxSourcePixels stops a small file that unpacks into a huge picture.
	maxSourcePixels = 80_000_000
)

// Pages turns attached files into upright pictures of a size a model reads
// well, in order. A PDF gives one a page. Its errors are written for the user.
func Pages(ctx context.Context, files [][]byte) ([][]byte, error) {
	var pages [][]byte
	for _, file := range files {
		if bytes.HasPrefix(file, []byte("%PDF-")) {
			rendered, err := pdfPages(ctx, file)
			if err != nil {
				return nil, err
			}
			pages = append(pages, rendered...)
			continue
		}
		page, err := upright(file)
		if err != nil {
			return nil, err
		}
		pages = append(pages, page)
	}
	if len(pages) > maxPages {
		return nil, errs.New(errs.CodeInvalidArgument,
			"This has %d pages, and at most %d can be read. Attach only the pages with the items and the total.", len(pages), maxPages)
	}
	return pages, nil
}

func pdfPages(ctx context.Context, pdf []byte) ([][]byte, error) {
	dir, err := os.MkdirTemp("", "receipt-pages-*")
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "could not stage receipt", err)
	}
	defer os.RemoveAll(dir)
	paths, _, err := statementpdf.Render(ctx, dir, pdf, nil)
	if errs.HasCode(err, errs.CodeStatementPasswordRequired) {
		return nil, errs.New(errs.CodeInvalidArgument, "This PDF is locked with a password. Attach an unlocked copy or a photo.")
	}
	if err != nil {
		return nil, err
	}
	pages := make([][]byte, 0, len(paths))
	for _, path := range paths {
		png, err := os.ReadFile(path)
		if err != nil {
			return nil, errs.Wrap(errs.CodeInternalError, "could not read rendered page", err)
		}
		page, err := upright(png)
		if err != nil {
			return nil, err
		}
		pages = append(pages, page)
	}
	return pages, nil
}

// upright turns a photo the way it was held, shrinks it and saves it as a
// JPEG. Phones store a photo sideways with a note saying how to turn it, which
// models don't look at: they misread prices on a sideways receipt.
func upright(file []byte) ([]byte, error) {
	size, _, err := image.DecodeConfig(bytes.NewReader(file))
	if err != nil {
		return nil, errs.New(errs.CodeInvalidArgument, "This kind of photo can't be read yet. Attach it as a JPEG, PNG or PDF.")
	}
	if size.Width*size.Height > maxSourcePixels {
		return nil, errs.New(errs.CodeInvalidArgument, "This photo is too large to read. Attach a smaller one.")
	}
	src, _, err := image.Decode(bytes.NewReader(file))
	if err != nil {
		return nil, errs.New(errs.CodeInvalidArgument, "This photo looks damaged. Attach it again.")
	}

	scale := min(1, math.Sqrt(maxPixels/float64(size.Width*size.Height)))
	small := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(size.Width)*scale)), max(1, int(float64(size.Height)*scale))))
	draw.Draw(small, small.Bounds(), image.White, image.Point{}, draw.Src) // for a see-through PNG
	xdraw.CatmullRom.Scale(small, small.Bounds(), src, src.Bounds(), xdraw.Over, nil)

	var out bytes.Buffer
	if err := jpeg.Encode(&out, turn(small, orientation(file)), &jpeg.Options{Quality: 88}); err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "could not prepare page", err)
	}
	return out.Bytes(), nil
}

// turn undoes an EXIF orientation: 1 is upright, 2 to 8 are the other ways a
// picture can be turned and mirrored.
func turn(src *image.RGBA, orientation int) *image.RGBA {
	if orientation < 2 || orientation > 8 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if orientation >= 5 {
		dst = image.NewRGBA(image.Rect(0, 0, h, w))
	}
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

// orientation reads a JPEG's EXIF orientation tag, 1 when it has none.
func orientation(file []byte) int {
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
