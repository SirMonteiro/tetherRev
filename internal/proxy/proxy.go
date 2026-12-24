package proxy

import (
	"bufio"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Options controls the optional host-side HTTP proxy. It is off by default;
// the base TetherRev path does not need it.
type Options struct {
	Addr       string
	Rewrite    bool
	Adblock    bool
	MaxImage   int
	UpstreamCA string
}

type Server struct {
	opts Options
	srv  *http.Server
}

func New(opts Options) *Server {
	if opts.Addr == "" {
		opts.Addr = "10.43.0.1:8080"
	}
	return &Server{opts: opts}
}

func (s *Server) Start() error {
	handler := &handler{opts: s.opts, rp: &httputil.ReverseProxy{
		Director: func(req *http.Request) {
			req.URL.Scheme = "http"
			if req.URL.Port() == "443" || req.URL.Scheme == "https" {
				req.URL.Scheme = "https"
			}
		},
		Transport: &http.Transport{
			Proxy: nil,
			DialContext: (&net.Dialer{
				Timeout:   10 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			TLSClientConfig:   &tls.Config{MinVersion: tls.VersionTLS12},
			ForceAttemptHTTP2: true,
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "TetherRev proxy: "+err.Error(), http.StatusBadGateway)
		},
	}}
	s.srv = &http.Server{
		Addr:              s.opts.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	ln, err := net.Listen("tcp", s.opts.Addr)
	if err != nil {
		return fmt.Errorf("proxy listen: %w", err)
	}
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
	opts Options
	rp   *httputil.ReverseProxy
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		h.handleConnect(w, r)
		return
	}
	if !r.URL.IsAbs() {
		// A proxy request must be absolute; a direct hit gets a small status
		// page instead of a confusing error.
		if r.URL.Path == "/" {
			fmt.Fprintln(w, "TetherRev optional proxy is running.")
			return
		}
		http.Error(w, "TetherRev proxy: absolute URL required", http.StatusBadRequest)
		return
	}
	h.rp.ServeHTTP(w, r)
}

func (h *handler) handleConnect(w http.ResponseWriter, r *http.Request) {
	dest := r.Host
	if !strings.Contains(dest, ":") {
		dest += ":443"
	}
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

// ServeStatus is a tiny diagnostic listener bound to the host-side address.
func StatusHandler(state func() map[string]any) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "{")
		first := true
		for k, v := range state() {
			if !first {
				_, _ = io.WriteString(w, ",")
			}
			first = false
			fmt.Fprintf(w, "%q:%q", k, fmt.Sprint(v))
		}
		_, _ = io.WriteString(w, "}\n")
	})
	return mux
}

// HopHeaders returns the hop-by-hop header list used when relaying.
func HopHeaders() []string {
	return []string{"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade"}
}

var _ = bufio.NewReader
var _ = url.URL{}
