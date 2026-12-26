// Package receipt reads the items off a receipt with a model that sees
// pictures, and picks a category for each. It only copies what is printed;
// shared/receipt does the sums and decides whether the reading can be used.
package receipt

import (
	"bytes"
	"context"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"math"
	"os"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/statementpdf"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/photo"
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

// Renderer implements ports.ReceiptPages and ports.BillPages.
type Renderer struct{}

// Pages turns attached files into upright pictures of a size a model reads
// well, in order. A PDF gives one a page. Its errors are written for the user.
func (Renderer) Pages(ctx context.Context, files [][]byte) ([][]byte, error) {
	var pages [][]byte
	for _, file := range files {
		if bytes.HasPrefix(file, []byte("%PDF-")) {
			rendered, err := pdfPages(ctx, file, 0)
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

const (
	// billPages is how far into a bill the total and due date are looked for.
	billPages = 2
	// maxBillText keeps the pages' text and pictures inside the context window.
	maxBillText = 12_000
)

// BillPages implements ports.BillPages.
func (Renderer) BillPages(ctx context.Context, pdf []byte) ([][]byte, string, error) {
	pages, err := pdfPages(ctx, pdf, billPages)
	if errs.HasCode(err, errs.CodeInvalidArgument) {
		return nil, "", errs.New(errs.CodeInvalidArgument, "This bill's PDF is locked with a password. Fill it in from the bill.")
	}
	if err != nil {
		return nil, "", err
	}
	stored, _, err := statementpdf.Text(ctx, pdf, nil)
	if err != nil {
		return pages, "", nil // a scan
	}
	text := []rune(strings.TrimSpace(strings.Join(stored[:min(billPages, len(stored))], "\n")))
	return pages, string(text[:min(maxBillText, len(text))]), nil
}

// pdfPages gives a picture for each page, up to last (0: all of them).
func pdfPages(ctx context.Context, pdf []byte, last int) ([][]byte, error) {
	dir, err := os.MkdirTemp("", "receipt-pages-*")
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "could not stage receipt", err)
	}
	defer os.RemoveAll(dir)
	paths, _, err := statementpdf.RenderFirst(ctx, dir, pdf, nil, last)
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
	if err := jpeg.Encode(&out, photo.Turn(small, photo.Orientation(file)), &jpeg.Options{Quality: 88}); err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "could not prepare page", err)
	}
	return out.Bytes(), nil
}
