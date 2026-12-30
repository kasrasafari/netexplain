package netexplain

import (
	"context"
	"encoding/binary"
	"net/netip"
	"testing"
	"time"
)

func TestWindowsEchoDecode(t *testing.T) {
	ip := netip.MustParseAddr("127.0.0.1")
	var reply [16]byte
	binary.LittleEndian.PutUint32(reply[:4], nativeAddress(ip))
	binary.LittleEndian.PutUint32(reply[8:12], 17)
	if got := decodeEcho(reply[:], ip); got.Status != "REPLY" || got.RTT == nil || *got.RTT != 17 {
		t.Fatal(got)
	}
	for _, tc := range []struct {
		code uint32
		want string
	}{{11010, "NO_REPLY"}, {11003, "UNREACHABLE"}, {11001, "UNAVAILABLE"}} {
		binary.LittleEndian.PutUint32(reply[4:8], tc.code)
		if got := decodeEcho(reply[:], ip); got.Status != tc.want || got.RTT != nil {
			t.Fatal(got, tc.want)
		}
	}
	binary.LittleEndian.PutUint32(reply[4:8], 0)
	if got := decodeEcho(reply[:], netip.MustParseAddr("127.0.0.2")); got.Status != "UNAVAILABLE" {
		t.Fatal(got)
	}
	if got := decodeEcho(reply[:8], ip); got.Status != "UNAVAILABLE" {
		t.Fatal(got)
	}
}

func TestWindowsNativeEcho(t *testing.T) {
	ip := netip.MustParseAddr("127.0.0.1")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	r := nativePing(ctx, ip)
	if r.Status != "REPLY" || r.RTT == nil || *r.RTT < 0 {
		t.Fatal("Windows IPv4 loopback ICMP failed", r)
	}
	// Routing observation is read-only and performs no network request.
	_ = bestHop(ip)
	if got := nativePing(ctx, netip.MustParseAddr("169.254.169.254")); got.Status != "UNAVAILABLE" {
		t.Fatal(got)
	}
	cancel()
	if got := nativePing(ctx, ip); got.Status != "CANCELED" {
		t.Fatal(got)
	}
}
