package proxy

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gabriel/tetherrev/internal/adblock"
)

// Options controls the optional host-side HTTP proxy. It is off by default;
// the base TetherRev path does not need it.
type Options struct {
	Addr       string
	Rewrite    bool
	Adblock    bool
	MaxImage   int
	UpstreamCA string
	Verbose    bool
}

type Stats struct {
	Requests      int64 `json:"requests"`
	Connects      int64 `json:"connects"`
	Blocked       int64 `json:"blocked"`
	ResizedImages int64 `json:"resized_images"`
}

type Server struct {
	opts    Options
	srv     *http.Server
	ln      net.Listener
	reqs    atomic.Int64
	conns   atomic.Int64
	blocked atomic.Int64
	resized atomic.Int64
}

func New(opts Options) *Server {
	if opts.Addr == "" {
		opts.Addr = "10.42.0.1:8080"
	}
	return &Server{opts: opts}
}

func (s *Server) Addr() string {
	if s.ln != nil {
		return s.ln.Addr().String()
	}
	return s.opts.Addr
}

func (s *Server) Stats() Stats {
	return Stats{
		Requests:      s.reqs.Load(),
		Connects:      s.conns.Load(),
		Blocked:       s.blocked.Load(),
		ResizedImages: s.resized.Load(),
	}
}

func (s *Server) logf(format string, args ...any) {
	if s.opts.Verbose {
		fmt.Printf("[proxy] "+format+"\n", args...)
	}
}

func (s *Server) Start() error {
	base := &http.Transport{
		Proxy: nil,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSClientConfig:   &tls.Config{MinVersion: tls.VersionTLS12},
		ForceAttemptHTTP2: true,
	}
	rp := &httputil.ReverseProxy{
		Director: func(req *http.Request) {
			req.RequestURI = ""
			if s.opts.Rewrite || s.opts.MaxImage > 0 {
				req.Header.Del("Accept-Encoding")
			}
		},
		Transport: &rewriteRoundTripper{base: base, opts: s.opts, server: s},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			s.logf("ERROR %s %s: %v", r.Method, r.URL, err)
			http.Error(w, "TetherRev proxy: "+err.Error(), http.StatusBadGateway)
		},
	}
	h := &handler{server: s, opts: s.opts, rp: rp}
	s.srv = &http.Server{
		Addr:              s.opts.Addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
	}
	ln, err := net.Listen("tcp", s.opts.Addr)
	if err != nil {
		return fmt.Errorf("proxy listen: %w", err)
	}
	s.ln = ln
	go s.srv.Serve(ln)
	return nil
}

func (s *Server) Close() error {
	if s.srv != nil {
		return s.srv.Close()
	}
	return nil
}

type handler struct {
	server *Server
	opts   Options
	rp     *httputil.ReverseProxy
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		h.handleConnect(w, r)
		return
	}
	if !r.URL.IsAbs() {
		if r.URL.Path == "/" {
			fmt.Fprintln(w, "TetherRev optional proxy is running.")
			return
		}
		http.Error(w, "TetherRev proxy: absolute URL required", http.StatusBadRequest)
		return
	}
	h.server.reqs.Add(1)
	if h.opts.Adblock && adblock.Blocked(r.URL.Hostname()) {
		h.server.blocked.Add(1)
		h.server.logf("ADBLOCK %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	h.server.logf("%s %s", r.Method, r.URL)
	h.rp.ServeHTTP(w, r)
}

func (h *handler) handleConnect(w http.ResponseWriter, r *http.Request) {
	dest := r.Host
	host, _, err := net.SplitHostPort(dest)
	if err != nil {
		host = dest
		dest += ":443"
	}
	h.server.conns.Add(1)
	if h.opts.Adblock && adblock.Blocked(host) {
		h.server.blocked.Add(1)
		h.server.logf("ADBLOCK CONNECT %s", dest)
		http.Error(w, "TetherRev proxy: blocked host", http.StatusForbidden)
		return
	}
	h.server.logf("CONNECT %s", dest)
	up, err := net.DialTimeout("tcp", dest, 10*time.Second)
	if err != nil {
		http.Error(w, "TetherRev proxy: "+err.Error(), http.StatusBadGateway)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		up.Close()
		http.Error(w, "hijacking not supported", http.StatusInternalServerError)
		return
	}
	client, _, err := hj.Hijack()
	if err != nil {
		up.Close()
		return
	}
	_, _ = client.Write([]byte("HTTP/1.1 200 Connection established\r\n\r\n"))
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _, _ = io.Copy(up, client) }()
	go func() { defer wg.Done(); _, _ = io.Copy(client, up) }()
	wg.Wait()
	_ = up.Close()
	_ = client.Close()
}

// StatusHandler serves a tiny JSON status document.
func StatusHandler(state func() map[string]any) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(state())
	})
	return mux
}
