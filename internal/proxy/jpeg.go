package proxy

import (
	"image"
	"image/jpeg"
	"io"
)

// jpegEncode is split out so tests can swap or inspect quality if needed.
func jpegEncode(w io.Writer, img image.Image) error {
	return jpeg.Encode(w, img, &jpeg.Options{Quality: 80})
}
