package dhcpsrv

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"time"
)

const leaseTime = 2 * time.Minute

var (
	cookie    = [4]byte{0x63, 0x82, 0x53, 0x63}
	broadcast = netip.AddrFrom4([4]byte{255, 255, 255, 255})
)

type Server struct {
	conn    *net.UDPConn
	control []byte
	gateway netip.Addr
	lease   netip.Addr
	owner   [6]byte
	expires time.Time
}

func New(iface string, gateway, lease netip.Addr) (*Server, error) {
	if iface == "" || !gateway.Is4() || !lease.Is4() || gateway == lease ||
		!netip.PrefixFrom(gateway, 24).Contains(lease) {
		return nil, fmt.Errorf("DHCP requires an interface and distinct IPv4 addresses on one /24 subnet")
	}
	conn, control, err := listen(iface, gateway)
	if err != nil {
		return nil, fmt.Errorf("DHCP listen on %s: %w", iface, err)
	}
	return &Server{conn: conn, control: control, gateway: gateway, lease: lease}, nil
}

func (s *Server) Close() error {
	return s.conn.Close()
}

func (s *Server) Serve() error {
	buf := make([]byte, 1500)
	for {
		n, addr, err := s.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			return err
		}
		if addr.Port() != 68 {
			continue
		}
		reply, dst := s.reply(buf[:n], time.Now())
		if reply == nil {
			continue
		}
		if _, _, err := s.conn.WriteMsgUDPAddrPort(reply, s.control, netip.AddrPortFrom(dst, 68)); err != nil {
			return fmt.Errorf("DHCP reply: %w", err)
		}
	}
}

type request struct {
	kind      byte
	server    netip.Addr
	requested netip.Addr
	clientID  []byte
}

func parseOptions(buf []byte) (request, bool) {
	var req request
	for len(buf) > 0 {
		code := buf[0]
		buf = buf[1:]
		switch code {
		case 0:
			continue
		case 255:
			return req, req.kind != 0
		}
		if len(buf) == 0 || len(buf) <= int(buf[0]) {
			return req, false
		}
		value := buf[1 : 1+int(buf[0])]
		buf = buf[1+len(value):]
		switch code {
		case 50, 54:
			if len(value) != 4 {
				return req, false
			}
			addr := netip.AddrFrom4([4]byte(value))
			if code == 50 {
				req.requested = addr
			} else {
				req.server = addr
			}
		case 53:
			if len(value) != 1 || req.kind != 0 {
				return req, false
			}
			req.kind = value[0]
		case 61:
			if len(value) < 2 || len(req.clientID) != 0 {
				return req, false
			}
			req.clientID = append([]byte(nil), value...)
		}
	}
	return req, false
}

func (s *Server) reply(packet []byte, now time.Time) ([]byte, netip.Addr) {
	if len(packet) < 240 || packet[0] != 1 || packet[1] != 1 || packet[2] != 6 ||
		!bytes.Equal(packet[236:240], cookie[:]) || binary.BigEndian.Uint32(packet[24:28]) != 0 {
		return nil, netip.Addr{}
	}
	req, ok := parseOptions(packet[240:])
	if !ok || (req.server.IsValid() && req.server != s.gateway) {
		return nil, netip.Addr{}
	}
	client := [6]byte(packet[28:34])
	currentIP := netip.AddrFrom4([4]byte(packet[12:16]))
	if now.Before(s.expires) && client != s.owner {
		return nil, netip.Addr{}
	}

	var kind byte
	dst := broadcast
	switch req.kind {
	case 1:
		kind = 2
	case 3:
		requested := req.requested
		if !requested.IsValid() {
			requested = currentIP
		}
		if requested.IsUnspecified() {
			return nil, netip.Addr{}
		}
		if requested != s.lease {
			kind = 6
		} else {
			kind = 5
			s.owner, s.expires = client, now.Add(leaseTime)
			if currentIP == s.lease {
				dst = currentIP
			}
		}
	case 7:
		if client == s.owner && currentIP == s.lease {
			s.expires = time.Time{}
		}
		return nil, netip.Addr{}
	case 8:
		if currentIP != s.lease {
			return nil, netip.Addr{}
		}
		kind = 5
		dst = currentIP
	default:
		return nil, netip.Addr{}
	}

	reply := make([]byte, 240, 320)
	reply[0], reply[1], reply[2] = 2, 1, 6
	copy(reply[4:12], packet[4:12])
	copy(reply[28:44], packet[28:44])
	copy(reply[236:240], cookie[:])
	reply = append(reply, 53, 1, kind, 54, 4)
	reply = append(reply, s.gateway.AsSlice()...)
	if kind != 6 {
		if req.kind != 8 {
			copy(reply[16:20], s.lease.AsSlice())
		}
		if currentIP == s.lease {
			copy(reply[12:16], currentIP.AsSlice())
		}
		bcast := s.gateway.As4()
		bcast[3] = 255
		reply = append(reply, 1, 4, 255, 255, 255, 0, 28, 4, bcast[0], bcast[1], bcast[2], bcast[3], 3, 4)
		reply = append(reply, s.gateway.AsSlice()...)
		reply = append(reply, 6, 4)
		reply = append(reply, s.gateway.AsSlice()...)
		if req.kind != 8 {
			reply = append(reply, 51, 4)
			reply = binary.BigEndian.AppendUint32(reply, uint32(leaseTime/time.Second))
		}
	}
	if len(req.clientID) > 0 {
		reply = append(reply, 61, byte(len(req.clientID)))
		reply = append(reply, req.clientID...)
	}
	reply = append(reply, 255)
	if len(reply) < 300 {
		reply = append(reply, make([]byte, 300-len(reply))...)
	}
	return reply, dst
}
