package providers

import "strings"

// imageType tells a base64 picture's type from its first bytes.
func imageType(image string) string {
	switch {
	case strings.HasPrefix(image, "iVBOR"):
		return "image/png"
	case strings.HasPrefix(image, "UklGR"):
		return "image/webp"
	default:
		return "image/jpeg"
	}
}

func imageURL(image string) string { return "data:" + imageType(image) + ";base64," + image }
