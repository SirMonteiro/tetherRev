package dnssrv

import (
	"bytes"
	"net"
	"strings"
	"testing"
	"time"
)

func TestConfiguredResolvers(t *testing.T) {
	input := strings.NewReader("search test\nnameserver 127.0.0.53\nnameserver ::1\nnameserver 10.43.0.1\n")
	got, err := resolvers(input, "10.43.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "127.0.0.53:53,[::1]:53" {
		t.Fatalf("wrong upstreams: %v", got)
	}
}

func TestForwardDNSOverUDPAndTCP(t *testing.T) {
	query := []byte{0xbc, 0xd0, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 'a', 0, 0, 1, 0, 1}
	response := append([]byte(nil), query...)
	response[2] |= 0x80
	upstream, err := listen("127.0.0.1:0", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	go func() {
		buf := make([]byte, 512)
		n, peer, err := upstream.udp.ReadFromUDP(buf)
		if err == nil && bytes.Equal(buf[:n], query) {
			upstream.udp.WriteToUDP(response, peer)
		}
	}()
	go func() {
		conn, err := upstream.tcp.Accept()
		if err == nil {
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(time.Second))
			if msg, err := readTCP(conn); err == nil && bytes.Equal(msg, query) {
				sendTCP(conn, response)
			}
		}
	}()
	dns, err := listen("127.0.0.1:0", []string{upstream.tcp.Addr().String()})
	if err != nil {
		t.Fatal(err)
	}
	defer dns.Close()
	go dns.Serve()
	for _, network := range []string{"udp", "tcp"} {
		t.Run(network, func(t *testing.T) {
			conn, err := net.Dial(network, dns.tcp.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(time.Second))
			got, err := exchange(conn, network, query)
			if err != nil || !bytes.Equal(got, response) {
				t.Fatalf("DNS response = %x, %v", got, err)
			}
		})
	}
}
