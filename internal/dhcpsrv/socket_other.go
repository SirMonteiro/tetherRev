//go:build !linux

package dhcpsrv

import (
	"errors"
	"net"
	"net/netip"
)

func listen(_ string, _ netip.Addr) (*net.UDPConn, []byte, error) {
	return nil, nil, errors.New("interface-bound DHCP is supported on Linux")
}
