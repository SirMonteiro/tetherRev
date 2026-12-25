package dhcpsrv

import (
	"context"
	"net"
	"net/netip"
	"syscall"
	"unsafe"
)

func listen(iface string, source netip.Addr) (*net.UDPConn, []byte, error) {
	config := net.ListenConfig{Control: func(_, _ string, conn syscall.RawConn) error {
		var bindErr error
		controlErr := conn.Control(func(fd uintptr) {
			bindErr = syscall.BindToDevice(int(fd), iface)
			if bindErr == nil {
				bindErr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
			}
		})
		if controlErr != nil {
			return controlErr
		}
		return bindErr
	}}
	conn, err := config.ListenPacket(context.Background(), "udp4", "0.0.0.0:67")
	if err != nil {
		return nil, nil, err
	}

	control := make([]byte, syscall.CmsgSpace(syscall.SizeofInet4Pktinfo))
	header := (*syscall.Cmsghdr)(unsafe.Pointer(&control[0]))
	header.Level = syscall.IPPROTO_IP
	header.Type = syscall.IP_PKTINFO
	header.SetLen(syscall.CmsgLen(syscall.SizeofInet4Pktinfo))
	info := (*syscall.Inet4Pktinfo)(unsafe.Pointer(&control[syscall.CmsgLen(0)]))
	info.Spec_dst = source.As4()
	return conn.(*net.UDPConn), control, nil
}
