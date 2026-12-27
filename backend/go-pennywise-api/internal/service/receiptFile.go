package service

import (
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/photo"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/receipt"
)

// MaxReceiptPages is how many pages of one bill are read (cipher's limit).
const MaxReceiptPages = receipt.MaxPages

// receiptFile is the one file a bill is kept as: the file itself, or a PDF of
// several photos.
func receiptFile(files []ScanPage) (data []byte, mimeType, ext string, err error) {
	refuse := func(format string, args ...any) ([]byte, string, string, error) {
		return nil, "", "", errs.New(errs.CodeInvalidArgument, format, args...)
	}
	if len(files) == 0 {
		return refuse("Choose a photo or PDF of the bill.")
	}
	if len(files) > MaxReceiptPages {
		return refuse("A bill can have up to %d pages.", MaxReceiptPages)
	}
	for _, f := range files {
		if len(f.Data) == 0 {
			return refuse("%s is empty.", f.Name)
		}
		mimeType = detectMimeType(f.Data[:min(len(f.Data), 512)], f.Name)
		switch {
		case mimeType == "image/heic":
			return refuse("HEIC photos can't be read yet. Use a JPEG, PNG or PDF.")
		case allowedDocumentMimeTypes[mimeType] == "":
			return refuse("Bills can be a JPEG, PNG, WebP or PDF.")
		case len(files) > 1 && mimeType == "application/pdf":
			return refuse("Add a PDF on its own, not with other files.")
		case len(files) > 1 && mimeType == "image/webp":
			return refuse("WebP photos can only be added one at a time.")
		case int64(len(f.Data)) > MaxDocumentSizeBytes:
			return refuse("Each file can be up to %d MB.", MaxDocumentSizeBytes>>20)
		}
	}
	if len(files) == 1 {
		if mimeType != "application/pdf" && photo.TooLarge(files[0].Data) {
			return refuse("This photo is too large to read. Add a smaller one.")
		}
		return files[0].Data, mimeType, allowedDocumentMimeTypes[mimeType], nil
	}
	data, err = buildScannedPDF(files)
	if err != nil {
		return refuse("Can't assemble these photos: %v.", err)
	}
	return data, "application/pdf", ".pdf", nil
}
