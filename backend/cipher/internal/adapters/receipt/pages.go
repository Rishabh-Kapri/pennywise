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
	"github.com/Rishabh-Kapri/pennywise/backend/shared/receipt"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	// maxPages keeps the pictures inside the model's context window.
	maxPages = receipt.MaxPages
	// maxPixels is about what a model still gains from; a phone photo has 12
	// million and would only cost time.
	maxPixels = 2_400_000
	// Bound the raster itself before asking Poppler to render it.
	pdfMaxSide = 2200
)

// Renderer implements ports.ReceiptPages and ports.BillPages.
type Renderer struct{}

// Pages turns attached files into upright pictures of a size a model reads
// well, in order. A PDF gives one a page. Its errors are written for the user.
func (Renderer) Pages(ctx context.Context, files [][]byte) ([][]byte, error) {
	// Count the entire batch before any decoding or rendering. A PDF
	// reserves its worst-case raster size in the same budget as photos.
	var budget photo.PixelBudget
	pdfCounts := make([]int, len(files))
	count := 0
	for i, file := range files {
		if bytes.HasPrefix(file, []byte("%PDF-")) {
			n, err := statementpdf.PageCount(ctx, file)
			if errs.HasCode(err, errs.CodeStatementPasswordRequired) {
				return nil, lockedPDF()
			}
			if err != nil {
				return nil, err
			}
			pdfCounts[i] = n
			if n > maxPages-count {
				return nil, tooManyPages()
			}
			for range n {
				if !budget.Add(image.Config{Width: pdfMaxSide, Height: pdfMaxSide}) {
					return nil, tooLarge()
				}
			}
			count += n
		} else {
			if count >= maxPages {
				return nil, tooManyPages()
			}
			if _, err := checkPhoto(file, &budget); err != nil {
				return nil, err
			}
			count++
		}
	}

	pages := make([][]byte, 0, count)
	for i, file := range files {
		if n := pdfCounts[i]; n > 0 {
			rendered, err := pdfPages(ctx, file, n)
			if err != nil {
				return nil, err
			}
			if len(rendered) != n {
				return nil, errs.New(errs.CodeInvalidArgument, "Some PDF pages couldn't be read. Check the file and attach it again.")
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
	return pages, nil
}

func tooManyPages() error {
	return errs.New(errs.CodeInvalidArgument, "A receipt can have at most %d pages. Attach only the pages with the items and the total.", maxPages)
}

func lockedPDF() error {
	return errs.New(errs.CodeInvalidArgument, "This PDF is locked with a password. Attach an unlocked copy or a photo.")
}

func tooLarge() error {
	return errs.New(errs.CodeInvalidArgument, "This receipt is too large to read. Attach smaller photos.")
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

// pdfPages gives a picture for each page, up to last.
func pdfPages(ctx context.Context, pdf []byte, last int) ([][]byte, error) {
	dir, err := os.MkdirTemp("", "receipt-pages-*")
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "could not stage receipt", err)
	}
	defer os.RemoveAll(dir)
	paths, err := statementpdf.RenderBounded(ctx, dir, pdf, last, pdfMaxSide)
	if errs.HasCode(err, errs.CodeStatementPasswordRequired) {
		return nil, lockedPDF()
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

func checkPhoto(file []byte, budget *photo.PixelBudget) (image.Config, error) {
	size, _, err := image.DecodeConfig(bytes.NewReader(file))
	if err != nil {
		return size, errs.New(errs.CodeInvalidArgument, "This kind of photo can't be read yet. Attach it as a JPEG, PNG or PDF.")
	}
	if !budget.Add(size) {
		return size, tooLarge()
	}
	return size, nil
}

// upright turns a photo the way it was held, shrinks it and saves it as a
// JPEG. Phones store a photo sideways with a note saying how to turn it, which
// models don't look at: they misread prices on a sideways receipt.
func upright(file []byte) ([]byte, error) {
	size, err := checkPhoto(file, &photo.PixelBudget{})
	if err != nil {
		return nil, err
	}
	src, _, err := image.Decode(bytes.NewReader(file))
	if err != nil {
		return nil, errs.New(errs.CodeInvalidArgument, "This photo looks damaged. Attach it again.")
	}

	scale := min(1, math.Sqrt(maxPixels/float64(size.Width*size.Height)))
	small := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(size.Width)*scale)), max(1, int(float64(size.Height)*scale))))
	draw.Draw(small, small.Bounds(), image.White, image.Point{}, draw.Src) // for a see-through PNG
	// ApproxBiLinear scales directly into the output. CatmullRom needs
	// a width-by-source-height buffer of four float64 values per pixel.
	xdraw.ApproxBiLinear.Scale(small, small.Bounds(), src, src.Bounds(), xdraw.Over, nil)

	var out bytes.Buffer
	if err := jpeg.Encode(&out, photo.Turn(small, photo.Orientation(file)), &jpeg.Options{Quality: 88}); err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "could not prepare page", err)
	}
	return out.Bytes(), nil
}
