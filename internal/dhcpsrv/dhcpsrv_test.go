package dhcpsrv

import (
	"bytes"
	"net/netip"
	"testing"
	"time"
)

func makePacket(kind byte, mac byte, ciaddr, requested, server netip.Addr) []byte {
	pkt := make([]byte, 240)
	pkt[0], pkt[1], pkt[2] = 1, 1, 6
	pkt[4], pkt[5], pkt[6], pkt[7] = 0x11, 0x22, 0x33, 0x44
	if ciaddr.IsValid() {
		copy(pkt[12:16], ciaddr.AsSlice())
	}
	pkt[28], pkt[33] = 0x06, mac
	copy(pkt[236:240], cookie[:])
	pkt = append(pkt, 53, 1, kind)
	if requested.IsValid() {
		pkt = append(pkt, 50, 4)
		pkt = append(pkt, requested.AsSlice()...)
	}
	if server.IsValid() {
		pkt = append(pkt, 54, 4)
		pkt = append(pkt, server.AsSlice()...)
	}
	pkt = append(pkt, 61, 7, 1, 0x06, 0, 0, 0, 0, mac, 255)
	return pkt
}

func findOption(pkt []byte, want byte) []byte {
	opts := pkt[240:]
	for len(opts) > 0 {
		code := opts[0]
		opts = opts[1:]
		if code == 255 {
			return nil
		}
		if code == 0 {
			continue
		}
		n := int(opts[0])
		val := opts[1 : 1+n]
		if code == want {
			return val
		}
		opts = opts[1+n:]
	}
	return nil
}

func TestReplyLifecycle(t *testing.T) {
	gw := netip.MustParseAddr("10.42.0.1")
	lease := netip.MustParseAddr("10.42.0.2")
	srv := &Server{gateway: gw, lease: lease}
	now := time.Unix(1000, 0)

	offer, dst := srv.reply(makePacket(1, 0xaa, netip.Addr{}, netip.Addr{}, netip.Addr{}), now)
	if offer == nil || dst != broadcast {
		t.Fatalf("discover reply = (%d bytes, %v)", len(offer), dst)
	}
	if got := findOption(offer, 53); !bytes.Equal(got, []byte{2}) {
		t.Fatalf("expected OFFER, got %v", got)
	}
	if !bytes.Equal(offer[16:20], lease.AsSlice()) {
		t.Fatalf("yiaddr = %v", offer[16:20])
	}
	if !bytes.Equal(findOption(offer, 3), gw.AsSlice()) || !bytes.Equal(findOption(offer, 6), gw.AsSlice()) {
		t.Fatalf("missing router or DNS option")
	}

	ack, dst := srv.reply(makePacket(3, 0xaa, netip.Addr{}, lease, gw), now.Add(time.Second))
	if ack == nil || !bytes.Equal(findOption(ack, 53), []byte{5}) || dst != broadcast {
		t.Fatalf("expected ACK broadcast, got dst=%v opt=%v", dst, findOption(ack, 53))
	}

	// Second client cannot steal active lease.
	if other, _ := srv.reply(makePacket(1, 0xbb, netip.Addr{}, netip.Addr{}, netip.Addr{}), now.Add(2*time.Second)); other != nil {
		t.Fatalf("unexpected offer to second client")
	}

	// Renewal unicasts to ciaddr.
	renew, dst := srv.reply(makePacket(3, 0xaa, lease, netip.Addr{}, netip.Addr{}), now.Add(3*time.Second))
	if renew == nil || dst != lease || !bytes.Equal(findOption(renew, 53), []byte{5}) {
		t.Fatalf("renewal = (%v, %v)", len(renew), dst)
	}

	// Wrong requested IP returns NAK.
	nak, dst := srv.reply(makePacket(3, 0xaa, netip.Addr{}, netip.MustParseAddr("10.43.0.2"), gw), now.Add(4*time.Second))
	if nak == nil || dst != broadcast || !bytes.Equal(findOption(nak, 53), []byte{6}) {
		t.Fatalf("expected NAK, got %v", findOption(nak, 53))
	}

	// Release frees the lease for another client.
	if rel, _ := srv.reply(makePacket(7, 0xaa, lease, netip.Addr{}, gw), now.Add(5*time.Second)); rel != nil {
		t.Fatalf("release should not send a reply")
	}
	if next, _ := srv.reply(makePacket(1, 0xbb, netip.Addr{}, netip.Addr{}, netip.Addr{}), now.Add(6*time.Second)); next == nil {
		t.Fatalf("expected offer after release")
	}
}
