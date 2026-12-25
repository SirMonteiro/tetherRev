package dnssrv

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"time"
)

const (
	headerSize = 12
	timeout    = 2 * time.Second
)

type Server struct {
	udp       *net.UDPConn
	tcp       net.Listener
	upstreams []string
	workers   chan struct{}
}

func New(bindIP string, upstreams []string) (*Server, error) {
	if len(upstreams) == 0 {
		config, err := os.Open("/etc/resolv.conf")
		if err != nil {
			return nil, err
		}
		defer config.Close()
		upstreams, err = resolvers(config, bindIP)
		if err != nil {
			return nil, err
		}
	}
	return listen(net.JoinHostPort(bindIP, "53"), upstreams)
}

func resolvers(config io.Reader, bindIP string) ([]string, error) {
	var upstreams []string
	lines := bufio.NewScanner(config)
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		if len(fields) < 2 || fields[0] != "nameserver" {
			continue
		}
		ip, err := netip.ParseAddr(fields[1])
		if err == nil && !ip.IsUnspecified() && ip.Unmap().String() != bindIP {
			upstreams = append(upstreams, net.JoinHostPort(fields[1], "53"))
		}
	}
	if err := lines.Err(); err != nil {
		return nil, err
	}
	if len(upstreams) == 0 {
		return nil, errors.New("no usable nameserver in /etc/resolv.conf")
	}
	return upstreams, nil
}

func listen(address string, upstreams []string) (*Server, error) {
	tcp, err := net.Listen("tcp4", address)
	if err != nil {
		return nil, fmt.Errorf("TCP listen: %w", err)
	}
	addr := tcp.Addr().(*net.TCPAddr)
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: addr.IP, Port: addr.Port})
	if err != nil {
		tcp.Close()
		return nil, fmt.Errorf("UDP listen: %w", err)
	}
	return &Server{udp: udp, tcp: tcp, upstreams: upstreams, workers: make(chan struct{}, 64)}, nil
}

func (s *Server) Close() error {
	return errors.Join(s.udp.Close(), s.tcp.Close())
}

func (s *Server) Serve() error {
	errs := make(chan error, 2)
	go func() { errs <- s.serveTCP() }()
	go func() { errs <- s.serveUDP() }()
	return <-errs
}

func (s *Server) serveTCP() error {
	for {
		conn, err := s.tcp.Accept()
		if err != nil {
			return err
		}
		select {
		case s.workers <- struct{}{}:
			go s.handleTCP(conn)
		default:
			conn.Close()
		}
	}
}

func (s *Server) handleTCP(conn net.Conn) {
	defer conn.Close()
	defer func() { <-s.workers }()
	for {
		conn.SetDeadline(time.Now().Add(3 * timeout))
		query, err := readTCP(conn)
		if err != nil || !isQuery(query) {
			return
		}
		response := s.forward("tcp", query)
		if len(response) == 0 || sendTCP(conn, response) != nil {
			return
		}
	}
}

func (s *Server) serveUDP() error {
	buf := make([]byte, 65535)
	for {
		n, peer, err := s.udp.ReadFromUDP(buf)
		if err != nil {
			return err
		}
		if !isQuery(buf[:n]) {
			continue
		}
		select {
		case s.workers <- struct{}{}:
			query := append([]byte(nil), buf[:n]...)
			go func() {
				defer func() { <-s.workers }()
				if response := s.forward("udp", query); len(response) > 0 {
					s.udp.WriteToUDP(response, peer)
				}
			}()
		default:
		}
	}
}

func isQuery(msg []byte) bool {
	return len(msg) >= headerSize && msg[2]&0x80 == 0
}

func (s *Server) forward(network string, query []byte) []byte {
	for _, upstream := range s.upstreams {
		conn, err := net.DialTimeout(network, upstream, timeout)
		if err != nil {
			continue
		}
		conn.SetDeadline(time.Now().Add(timeout))
		response, err := exchange(conn, network, query)
		conn.Close()
		if err == nil && len(response) >= headerSize && response[0] == query[0] &&
			response[1] == query[1] && response[2]&0x80 != 0 {
			return response
		}
	}
	return nil
}

func exchange(conn net.Conn, network string, query []byte) ([]byte, error) {
	if network == "tcp" {
		if err := sendTCP(conn, query); err != nil {
			return nil, err
		}
		return readTCP(conn)
	}
	if _, err := conn.Write(query); err != nil {
		return nil, err
	}
	response := make([]byte, 65535)
	n, err := conn.Read(response)
	return response[:n], err
}

func readTCP(conn io.Reader) ([]byte, error) {
	var size [2]byte
	if _, err := io.ReadFull(conn, size[:]); err != nil {
		return nil, err
	}
	message := make([]byte, binary.BigEndian.Uint16(size[:]))
	_, err := io.ReadFull(conn, message)
	return message, err
}

func sendTCP(conn io.Writer, message []byte) error {
	frame := binary.BigEndian.AppendUint16(nil, uint16(len(message)))
	_, err := conn.Write(append(frame, message...))
	return err
}
