package proxy

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestProxyHTTPAdblockAndImageResize(t *testing.T) {
	// Create a 200x100 PNG upstream response.
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			img.Set(x, y, color.RGBA{R: 20, G: 120, B: 220, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/img" {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBuf.Bytes())
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "hello-from-upstream")
	}))
	defer upstream.Close()

	srv := New(Options{
		Addr:     "127.0.0.1:0",
		Adblock:  true,
		MaxImage: 64,
	})
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	proxyURL, err := url.Parse("http://" + srv.Addr())
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}

	// 1. Normal HTTP proxy pass-through.
	resp, err := client.Get(upstream.URL + "/ok")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "hello-from-upstream" {
		t.Fatalf("plain proxy = %d %q", resp.StatusCode, string(body))
	}

	// 2. Oversized PNG resized and converted to JPEG <= 64px.
	resp, err = client.Get(upstream.URL + "/img")
	if err != nil {
		t.Fatal(err)
	}
	imgBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("expected image/jpeg, got %q", resp.Header.Get("Content-Type"))
	}
	decoded, _, err := image.Decode(bytes.NewReader(imgBody))
	if err != nil {
		t.Fatalf("decode resized image: %v", err)
	}
	if decoded.Bounds().Dx() > 64 || decoded.Bounds().Dy() > 64 {
		t.Fatalf("resized image too large: %v", decoded.Bounds())
	}

	// 3. Adblock returns 204 for blocked domains without dialing upstream.
	resp, err = client.Get("http://ads.doubleclick.net/pixel.js")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 for blocked domain, got %d", resp.StatusCode)
	}

	stats := srv.Stats()
	if stats.Requests != 3 || stats.Blocked != 1 || stats.ResizedImages != 1 {
		t.Fatalf("unexpected proxy stats: %+v", stats)
	}
}
