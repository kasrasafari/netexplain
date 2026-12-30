package netexplain

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"syscall"
	"testing"
	"time"
)

const fixtureTimeout = 5 * time.Second

// Use the same HTTP handlers and TLS server over a pipe when the host
// forbids socket creation. This tests protocol behavior only.
type pipeListener struct {
	incoming chan net.Conn
	closed   chan struct{}
	once     sync.Once
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.incoming:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}
func (l *pipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}
func (l *pipeListener) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080} }

type fixture struct {
	*httptest.Server
	dial func(context.Context, string, string) (net.Conn, error)
}

func newFixture(t testing.TB, h http.Handler, start bool) *fixture {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	dial := localEngine().dial
	if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
		if os.Getenv("NETEXPLAIN_REQUIRE_LOOPBACK") == "1" {
			t.Fatal(err)
		}
		t.Log("BLOCKED: native socket permission. Exercising protocol over net.Pipe")
		p := &pipeListener{incoming: make(chan net.Conn), closed: make(chan struct{})}
		l = p
		dial = p.dial
	} else if err != nil {
		t.Fatal(err)
	}
	s := &fixture{&httptest.Server{Listener: l, Config: &http.Server{Handler: h, ReadHeaderTimeout: fixtureTimeout}}, dial}
	if start {
		s.Start()
	}
	t.Cleanup(s.Close)
	return s
}

func TestNativeIPv4(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
		if os.Getenv("NETEXPLAIN_REQUIRE_LOOPBACK") == "1" {
			t.Fatal(err)
		}
		t.Skipf("BLOCKED: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	s := &httptest.Server{Listener: l, Config: &http.Server{Handler: http.NotFoundHandler(), ReadHeaderTimeout: fixtureTimeout}}
	s.Start()
	defer s.Close()
	if r := localEngine().check(t.Context(), mustOptions(t, s.URL)); r.Status != "PASS" {
		t.Fatal(r)
	}
}

func (p *pipeListener) dial(ctx context.Context, _, addr string) (net.Conn, error) {
	if addr != p.Addr().String() {
		return nil, errors.New("unexpected fixture address")
	}
	client, server := net.Pipe()
	select {
	case p.incoming <- server:
		return client, nil
	case <-ctx.Done():
	case <-p.closed:
	}
	return nil, errors.Join(net.ErrClosed, client.Close(), server.Close())
}
