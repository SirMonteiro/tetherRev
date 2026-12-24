package dnssrv

import (
	"fmt"
	"net"
	"strings"
	"time"
)

// Server is a tiny DNS forwarder. It listens on UDP and forwards to the
// host's configured resolvers.
type Server struct {
	Conn      *net.UDPConn
	Upstreams []string
}

func New(bindIP string, upstreams []string) (*Server, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(bindIP), Port: 53})
	if err != nil {
		return nil, fmt.Errorf("dns listen: %w", err)
	}
	if len(upstreams) == 0 {
		upstreams = []string{"1.1.1.1:53", "8.8.8.8:53"}
	}
	for i, u := range upstreams {
		if !strings.Contains(u, ":") {
			upstreams[i] = u + ":53"
		}
	}
	return &Server{Conn: conn, Upstreams: upstreams}, nil
}

func (s *Server) Close() error {
	if s.Conn != nil {
		return s.Conn.Close()
	}
	return nil
}

func (s *Server) Serve() error {
	buf := make([]byte, 1500)
	for {
		n, addr, err := s.Conn.ReadFromUDP(buf)
		if err != nil {
			return err
		}
		query := append([]byte(nil), buf[:n]...)
		go s.forward(query, addr)
	}
}

func (s *Server) forward(query []byte, addr *net.UDPAddr) {
	for _, up := range s.Upstreams {
		c, err := net.DialTimeout("udp", up, 2*time.Second)
		if err != nil {
			continue
		}
		_ = c.SetDeadline(time.Now().Add(2 * time.Second))
		if _, err := c.Write(query); err != nil {
			c.Close()
			continue
		}
		resp := make([]byte, 1500)
		n, err := c.Read(resp)
		c.Close()
		if err == nil && n > 0 {
			_, _ = s.Conn.WriteToUDP(resp[:n], addr)
			return
		}
	}
	// No upstream answered: return SERVFAIL with the original question.
	if len(query) >= 12 {
		resp := append([]byte(nil), query...)
		resp[2] = 0x80 | (resp[2] & 0x01)
		resp[3] = 0x02 // SERVFAIL
		_, _ = s.Conn.WriteToUDP(resp, addr)
	}
}
