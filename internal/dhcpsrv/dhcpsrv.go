package dhcpsrv

import (
	"encoding/binary"
	"fmt"
	"net"
	"sync"
	"time"
)

// Server is a minimal DHCPv4 server with a single fixed lease.
type Server struct {
	Conn     *net.UDPConn
	ServerIP net.IP
	DeviceIP net.IP
	Mask     net.IP
	Router   net.IP
	DNS      []net.IP
	Lease    time.Duration
	mtx      sync.Mutex
	stop     chan struct{}
}

// New binds 0.0.0.0:67 and returns a server. Call Serve.
func New(bindIP, serverIP, deviceIP, mask, router net.IP, dns []net.IP) (*Server, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 67})
	if err != nil {
		return nil, fmt.Errorf("dhcp listen: %w", err)
	}
	return &Server{
		Conn:     conn,
		ServerIP: serverIP.To4(),
		DeviceIP: deviceIP.To4(),
		Mask:     mask.To4(),
		Router:   router.To4(),
		DNS:      dns,
		Lease:    24 * time.Hour,
		stop:     make(chan struct{}),
	}, nil
}

func (s *Server) Close() error {
	if s.Conn != nil {
		return s.Conn.Close()
	}
	return nil
}

// Serve loops until the socket is closed.
func (s *Server) Serve() error {
	buf := make([]byte, 1500)
	for {
		n, addr, err := s.Conn.ReadFromUDP(buf)
		if err != nil {
			return err
		}
		req := append([]byte(nil), buf[:n]...)
		resp := s.handle(req)
		if resp == nil {
			continue
		}
		dst := &net.UDPAddr{IP: net.IPv4bcast, Port: 68}
		if binary.BigEndian.Uint16(resp[10:12])&0x8000 != 0 {
			dst = addr
		}
		_, _ = s.Conn.WriteToUDP(resp, dst)
	}
}

func (s *Server) handle(req []byte) []byte {
	if len(req) < 240 || req[0] != 1 {
		return nil
	}
	op, htype, hlen := req[0], req[1], req[2]
	_ = op
	xid := req[4:8]
	flags := binary.BigEndian.Uint16(req[10:12])
	ciaddr := net.IP(req[12:16])
	chaddr := req[28:44]

	// Parse the options we care about.
	var msgType byte = 1
	var requested net.IP
	for i := 240; i < len(req); {
		code := req[i]
		if code == 255 {
			break
		}
		if i+1 >= len(req) {
			break
		}
		l := int(req[i+1])
		if i+2+l > len(req) {
			break
		}
		val := req[i+2 : i+2+l]
		switch code {
		case 53:
			if l >= 1 {
				msgType = val[0]
			}
		case 50:
			if l == 4 {
				requested = net.IP(val).To4()
			}
		}
		i += 2 + l
	}
	_ = requested
	if ciaddr.To4() != nil && !ciaddr.Equal(net.IPv4zero) && !ciaddr.Equal(s.ServerIP) {
		// A client that already has an address; we still answer renewals for
		// the fixed lease.
	}

	resp := make([]byte, 240)
	resp[0] = 2 // BOOTREPLY
	resp[1] = htype
	resp[2] = hlen
	copy(resp[4:8], xid)
	resp[10] = byte(flags >> 8)
	resp[11] = byte(flags)
	copy(resp[16:20], s.DeviceIP) // yiaddr
	copy(resp[20:24], s.ServerIP) // siaddr
	copy(resp[28:44], chaddr)
	copy(resp[236:240], []byte{0x63, 0x82, 0x53, 0x63})

	opts := []byte{53, 1, 2} // OFFER
	switch msgType {
	case 1: // DISCOVER
		opts = []byte{53, 1, 2}
	case 3: // REQUEST
		opts = []byte{53, 1, 5}
	case 4: // DECLINE
		return nil
	case 7: // RELEASE
		return nil
	case 8: // INFORM
		opts = []byte{53, 1, 5}
	}

	opts = append(opts, 1, 4)
	opts = append(opts, s.Mask...)
	opts = append(opts, 3, 4)
	opts = append(opts, s.Router...)
	opts = append(opts, 6, byte(4*len(s.DNS)))
	for _, d := range s.DNS {
		opts = append(opts, d.To4()...)
	}
	opts = append(opts, 51, 4)
	var lease [4]byte
	binary.BigEndian.PutUint32(lease[:], uint32(s.Lease/time.Second))
	opts = append(opts, lease[:]...)
	opts = append(opts, 54, 4)
	opts = append(opts, s.ServerIP...)
	opts = append(opts, 255)

	resp = append(resp, opts...)
	return resp
}
