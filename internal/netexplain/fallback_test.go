package netexplain

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func checkClose(t testing.TB, c io.Closer) {
	t.Helper()
	if err := c.Close(); err != nil {
		t.Errorf("closing test resource: %v", err)
	}
}

func addressSet() engine {
	var ips []netip.Addr
	for i := 1; i <= 4; i++ {
		ips = append(ips, netip.MustParseAddr(fmt.Sprintf("192.0.2.%d", i)))
	}
	return synthetic(ips, nil)
}

// Use an in-memory stream so this test does not need a network namespace.
func reply(t *testing.T, method string, code int) net.Conn {
	t.Helper()
	c, peer := net.Pipe()
	done := make(chan struct{})
	t.Cleanup(func() {
		checkClose(t, peer)
		<-done
	})
	go func() {
		defer close(done)
		defer checkClose(t, peer)
		if err := peer.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
			t.Error(err)
			return
		}
		req, err := http.ReadRequest(bufio.NewReader(peer))
		if err != nil {
			t.Error(err)
			return
		}
		defer checkClose(t, req.Body)
		if req.Method != method || req.Host != "example.test" {
			t.Errorf("unexpected request %s %s", req.Method, req.Host)
		}
		if method == "GET" && req.Header.Get("Range") != "bytes=0-0" {
			t.Error("unbounded GET")
		}
		if _, err := fmt.Fprintf(peer, "HTTP/1.1 %d Test\r\nContent-Length: 0\r\n\r\n", code); err != nil {
			t.Error(err)
		}
	}()
	return c
}

func TestAddressRecovery(t *testing.T) {
	e := addressSet()
	var n atomic.Int32
	e.dial = func(_ context.Context, _, addr string) (net.Conn, error) {
		i := n.Add(1)
		if i == 1 && addr == "192.0.2.1:80" {
			return nil, syscall.ECONNREFUSED
		}
		if addr != "192.0.2.2:80" || i > 3 {
			t.Error(addr, i)
			return nil, syscall.EPERM
		}
		if i == 2 {
			return reply(t, "HEAD", 405), nil
		}
		return reply(t, "GET", 500), nil
	}
	r := e.check(t.Context(), mustOptions(t, "http://example.test"))
	a := r.V4.Attempts
	if r.Status != "PASS" || r.V4.Status != "PASS" || r.V4.Network != "PASS" || len(r.Errors) != 0 || len(a) != 3 || n.Load() != 3 {
		t.Fatal(r)
	}
	if a[0].TCP.Status != "REFUSED" || a[1].Address != a[2].Address || a[2].Service != "SERVER_ERROR" || a[2].First == nil {
		t.Fatal(a)
	}
	data, err := json.Marshal(r)
	var decoded report
	if err != nil || json.Unmarshal(data, &decoded) != nil || decoded.Schema != 1 || decoded.V4.Attempts[2].Code != 500 {
		t.Fatal(string(data))
	}
}

func TestAddressLimits(t *testing.T) {
	for _, tc := range []struct {
		err    error
		count  int
		status string
	}{
		{syscall.ECONNREFUSED, 3, "FAIL"},
		{syscall.EPERM, 1, "FAIL"},
		{context.DeadlineExceeded, 3, "TIMEOUT"},
		{context.Canceled, 1, "CANCELED"},
	} {
		e := addressSet()
		e.dial = func(context.Context, string, string) (net.Conn, error) { return nil, tc.err }
		r := e.check(t.Context(), mustOptions(t, "example.test"))
		if r.Status != tc.status || len(r.V4.Attempts) != tc.count || r.V4.Attempts[0].TLS.MS != nil {
			t.Fatal(r)
		}
	}
}

func TestServiceAssessment(t *testing.T) {
	for code, want := range map[int]string{
		200: "SUCCESS", 301: "REDIRECT", 304: "OTHER_3XX", 401: "AUTH_REQUIRED",
		403: "FORBIDDEN", 404: "NOT_FOUND", 405: "METHOD_NOT_ALLOWED", 429: "RATE_LIMITED",
		500: "SERVER_ERROR", 503: "SERVER_ERROR", 0: "UNAVAILABLE",
	} {
		if got := assess(code); got != want {
			t.Errorf("%d: %s", code, got)
		}
	}
}

func TestLocalNamePolicy(t *testing.T) {
	e := synthetic([]netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	r := e.check(t.Context(), mustOptions(t, "localhost"))
	if r.Policy != "POLICY_BLOCKED" || r.DNS.Status != "PASS" || r.V4.Network != "SKIPPED" {
		t.Fatal(r)
	}
	if allowed(netip.MustParseAddr("::ffff:127.0.0.1").WithZone("test"), true) {
		t.Fatal("scoped mapped address accepted")
	}
}

func TestTimingThreshold(t *testing.T) {
	for _, ms := range []float64{79, 80} {
		r := newReport()
		r.budget = 100 * time.Millisecond
		r.DNS = stage{"PASS", &ms}
		r.V4.Status = "PASS"
		r.analyze()
		if (len(r.Findings) == 1) != (ms >= 80) {
			t.Fatal(ms, r)
		}
	}
}

func TestFallbackAfterSilentPeer(t *testing.T) {
	e := addressSet()
	e.dial = func(_ context.Context, _, addr string) (net.Conn, error) {
		if addr == "192.0.2.1:80" {
			client, peer := net.Pipe()
			checkClose(t, peer)
			return client, nil
		}
		return reply(t, "HEAD", 204), nil
	}
	r := e.check(t.Context(), mustOptions(t, "http://example.test"))
	if r.Status != "PASS" || len(r.V4.Attempts) != 2 || r.V4.Attempts[0].HTTP.Status != "FAILED" || r.V4.Attempts[1].Service != "SUCCESS" {
		t.Fatal(r)
	}
}

func TestCanceledStageHasNoMeasurement(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s := measure(ctx, time.Second, func(context.Context) error {
		t.Fatal("canceled operation invoked")
		return nil
	})
	if s.Status != "CANCELED" || s.MS != nil {
		t.Fatal(s)
	}
}
