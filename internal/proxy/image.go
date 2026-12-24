package proxy

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"strings"

	"golang.org/x/image/draw"
)

// imageLimit reads an image response and, when MaxImage is set and the image
// is larger than that, re-encodes it as a smaller JPEG. It preserves the
// original bytes for non-images and for images that are already small enough.
func imageLimit(ct string, body []byte, max int) ([]byte, string) {
	if max <= 0 || len(body) == 0 {
		return body, ct
	}
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return body, ct
	}
	if mt != "image/jpeg" && mt != "image/png" && mt != "image/gif" {
		return body, ct
	}
	img, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return body, ct
	}
	b := img.Bounds()
	if b.Dx() <= max && b.Dy() <= max {
		return body, ct
	}
	scale := float64(max) / float64(b.Dx())
	if sy := float64(max) / float64(b.Dy()); sy < scale {
		scale = sy
	}
	w := int(float64(b.Dx()) * scale)
	h := int(float64(b.Dy()) * scale)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
	var out bytes.Buffer
	if err := jpegEncode(&out, dst); err != nil {
		return body, ct
	}
	return out.Bytes(), "image/jpeg"
}

// wantedContentType reports whether the rewrite pipeline should inspect the body.
func wantedContentType(ct string) bool {
	ct = strings.ToLower(ct)
	return strings.Contains(ct, "text/html") || strings.Contains(ct, "text/css") ||
		strings.Contains(ct, "application/javascript") || strings.HasPrefix(ct, "image/")
}

var _ = io.Copy
var _ = http.StatusOK
