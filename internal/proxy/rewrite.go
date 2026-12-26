package proxy

import (
	"bytes"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"strings"

	"github.com/gabriel/tetherrev/internal/adblock"
)

// rewriteRoundTripper applies the optional response transforms.
type rewriteRoundTripper struct {
	base   http.RoundTripper
	opts   Options
	server *Server
}

func (rt *rewriteRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if rt.opts.Adblock && adblock.Blocked(req.URL.Hostname()) {
		return &http.Response{
			StatusCode: http.StatusNoContent,
			Status:     "204 No Content",
			Header:     make(http.Header),
			Body:       io.NopCloser(bytes.NewReader(nil)),
			Request:    req,
		}, nil
	}
	resp, err := rt.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if !rt.opts.Rewrite && rt.opts.MaxImage <= 0 {
		return resp, nil
	}
	ct := resp.Header.Get("Content-Type")
	if !wantedContentType(ct) {
		return resp, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	if err != nil {
		return resp, nil
	}
	if rt.opts.MaxImage > 0 && strings.HasPrefix(strings.ToLower(ct), "image/") {
		origLen := len(body)
		origCT := ct
		body, ct = imageLimit(ct, body, rt.opts.MaxImage)
		if len(body) != origLen || ct != origCT {
			if rt.server != nil {
				rt.server.resized.Add(1)
				rt.server.logf("RESIZE %s (%s %dB -> %s %dB)", req.URL, origCT, origLen, ct, len(body))
			}
		}
		resp.Header.Set("Content-Type", ct)
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	resp.Header.Set("Content-Length", itoa(len(body)))
	return resp, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

var _ = image.Decode
var _ = jpeg.Encode
