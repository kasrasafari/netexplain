package netexplain

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"os"
	"syscall"
	"testing"
	"time"
)

func udpFixture(t *testing.T) net.PacketConn {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
		if os.Getenv("NETEXPLAIN_REQUIRE_LOOPBACK") == "1" {
			t.Fatal(err)
		}
		t.Skipf("BLOCKED: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { checkClose(t, conn) })
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestNativeUDPEcho(t *testing.T) {
	server := udpFixture(t)
	done := make(chan error, 1)
	go func() {
		var buf [64]byte
		n, peer, err := server.ReadFrom(buf[:])
		if err == nil {
			_, err = server.WriteTo(buf[:n], peer)
		}
		done <- err
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := udpOperation(localEngine(), server.LocalAddr().String())(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// A minimal positive A reply, preserving the transaction ID and question.
// This is test-only data, not a general DNS protocol implementation.
func fixtureDNSAnswer(query []byte) ([]byte, error) {
	if len(query) < 17 || binary.BigEndian.Uint16(query[4:6]) != 1 {
		return nil, errors.New("invalid fixture query")
	}
	i := 12
	for i < len(query) && query[i] != 0 {
		i += int(query[i]) + 1
	}
	if i+5 > len(query) {
		return nil, errors.New("truncated fixture question")
	}
	answer := []byte{query[0], query[1], 0x81, 0x80, 0, 1, 0, 1, 0, 0, 0, 0}
	answer = append(answer, query[12:i+5]...)
	return append(answer, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 1, 0, 4, 192, 0, 2, 1), nil
}

func TestNativeDNSLookup(t *testing.T) {
	server := udpFixture(t)
	done := make(chan error, 1)
	go func() {
		var buf [2048]byte
		n, peer, err := server.ReadFrom(buf[:])
		if err == nil {
			var answer []byte
			answer, err = fixtureDNSAnswer(buf[:n])
			if err == nil {
				_, err = server.WriteTo(answer, peer)
			}
		}
		done <- err
	}()
	d := net.Dialer{}
	resolver := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return d.DialContext(ctx, network, server.LocalAddr().String())
	}}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := resolverOperation(resolver, "example.test.")(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
