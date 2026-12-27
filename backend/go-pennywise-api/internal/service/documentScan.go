package service

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/photo"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/receipt"
	"github.com/go-pdf/fpdf"
)

const (
	// A4 portrait, the page size document scanners default to.
	pdfPageWidthMM  = 210.0
	pdfPageHeightMM = 297.0

	// MaxScanPages bounds a single scan batch.
	MaxScanPages = 20
	// MaxScanTotalBytes bounds the whole multi-page upload.
	MaxScanTotalBytes int64 = receipt.MaxBytes
)

// ScanPage is one captured page of a scan batch.
type ScanPage struct {
	Name string
	Data []byte
}

// scanPageImageTypes maps sniffed formats to the fpdf image type. Scanners hand
// back JPEG; PNG is accepted for uploads that originate elsewhere.
var scanPageImageTypes = map[string]string{
	"jpeg": "JPG",
	"png":  "PNG",
}

// buildScannedPDF places each page image on its own A4 page, scaled to fit and
// centred, preserving aspect ratio — the layout a document scanner produces.
func buildScannedPDF(pages []ScanPage) ([]byte, error) {
	if len(pages) == 0 {
		return nil, fmt.Errorf("no pages to assemble")
	}

	// Inspect the entire batch before turning a JPEG or unpacking any PNG.
	var budget photo.PixelBudget
	types := make([]string, len(pages))
	for i, page := range pages {
		cfg, format, err := image.DecodeConfig(bytes.NewReader(page.Data))
		if err != nil {
			return nil, fmt.Errorf("page %d looks damaged", i+1)
		}
		types[i] = scanPageImageTypes[format]
		if types[i] == "" {
			return nil, fmt.Errorf("page %d has unsupported image format %q", i+1, format)
		}
		if !budget.Add(cfg) {
			return nil, fmt.Errorf("the scan is too large at page %d. Use smaller photos", i+1)
		}
	}

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(0, 0, 0)
	pdf.SetAutoPageBreak(false, 0)

	var total int64
	for i, page := range pages {
		data := page.Data
		if types[i] == "PNG" {
			var err error
			if data, err = scanPNG(data); err != nil {
				return nil, fmt.Errorf("page %d looks damaged", i+1)
			}
		} else {
			data = photo.Upright(data)
		}
		total += int64(len(data))
		if total > MaxScanTotalBytes {
			return nil, fmt.Errorf("the assembled scan is too large. Use smaller photos")
		}
		opt := fpdf.ImageOptions{ImageType: types[i]}
		name := fmt.Sprintf("page-%d", i)
		info := pdf.RegisterImageOptionsReader(name, opt, bytes.NewReader(data))
		if pdf.Error() != nil {
			return nil, fmt.Errorf("page %d looks damaged", i+1)
		}
		w, h := fitWithin(info.Width(), info.Height(), pdfPageWidthMM, pdfPageHeightMM)
		pdf.AddPage()
		pdf.ImageOptions(name, (pdfPageWidthMM-w)/2, (pdfPageHeightMM-h)/2, w, h, false, opt, 0, "")
	}

	if err := pdf.Error(); err != nil {
		return nil, fmt.Errorf("error building pdf: %w", err)
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("error writing pdf: %w", err)
	}
	return buf.Bytes(), nil
}

// fpdf unpacks the entire compressed stream of a transparent PNG, even
// beyond the declared dimensions. Decode with the standard library and
// flatten on white so fpdf receives only bounded, opaque image data.
func scanPNG(data []byte) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Over)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// fitWithin scales src down to fit the bounds, keeping aspect ratio.
func fitWithin(srcW, srcH, maxW, maxH float64) (float64, float64) {
	if srcW <= 0 || srcH <= 0 {
		return maxW, maxH
	}
	scale := math.Min(maxW/srcW, maxH/srcH)
	return srcW * scale, srcH * scale
}
