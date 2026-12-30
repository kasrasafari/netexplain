package netexplain

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestLoadPolicy(t *testing.T) {
	for _, raw := range []string{"http://example.test/a", "https://example.test/a?token=x", "https://user@example.test/a", "https://", "http://192.168.1.1/a"} {
		if _, err := parseLoadTarget(raw); err == nil {
			t.Fatal("accepted invalid load target")
		}
	}
	for _, raw := range []string{"https://example.test/a", "http://127.0.0.1:8080/a"} {
		if _, err := parseLoadTarget(raw); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLoadDownload(t *testing.T) {
	for _, code := range []int{200, 206, 302, 403} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.Header.Get("Range") != "bytes=0-16777215" {
				t.Error("wrong request")
			}
			w.Header().Set("Location", "http://127.0.0.1:1/")
			w.WriteHeader(code)
			if _, err := io.WriteString(w, "payload"); err != nil {
				t.Error(err)
			}
		}))
		o, err := parseLoadTarget(s.URL)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		d := net.Dialer{}
		started := false
		n, err := downloadOperation(engine{dial: d.DialContext}, o)(ctx, func() { started = true })
		cancel()
		s.Close()
		if code == 200 || code == 206 {
			if n != 7 || !errors.Is(err, io.EOF) || !started {
				t.Fatal(n, err, started)
			}
		} else if err == nil || started || n != 0 {
			t.Fatal(n, err, started)
		}
	}
}

func TestLoadBlockedResolution(t *testing.T) {
	o, err := parseLoadTarget("https://example.test/a")
	if err != nil {
		t.Fatal(err)
	}
	for _, ips := range [][]netip.Addr{nil, {netip.MustParseAddr("127.0.0.1")}, {netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("192.168.1.1")}} {
		e := engine{lookup: func(context.Context, string, string) ([]netip.Addr, error) { return ips, nil }}
		if _, err := downloadOperation(e, o)(t.Context(), func() { t.Fatal("load started") }); err == nil {
			t.Fatal("expected blocked address")
		}
	}
}

func TestLoadWindows(t *testing.T) {
	probe := func(context.Context) error { return nil }
	short := func(_ context.Context, ready func()) (int64, error) { ready(); return 500, io.EOF }
	r := measureLoad(t.Context(), probe, short, 0)
	if r.Baseline.Succeeded != 6 || r.Bytes != 500 || r.Delta != nil || r.LoadStatus != "PASS" {
		t.Fatal(r)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r = measureLoad(ctx, probe, short, 0)
	if r.LoadStatus != "CANCELED" || r.Bytes != 0 {
		t.Fatal(r)
	}
	failed := func(context.Context, func()) (int64, error) { return 0, io.ErrUnexpectedEOF }
	r = measureLoad(t.Context(), probe, failed, 0)
	if r.LoadStatus == "PASS" || r.Delta != nil {
		t.Fatal(r)
	}
}

func TestLoadComparisonAndDispatch(t *testing.T) {
	probe := func(context.Context) error { return nil }
	download := func(ctx context.Context, ready func()) (int64, error) {
		ready()
		timer := time.NewTimer(3100 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-timer.C:
			return 100, nil
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	r := measureLoad(t.Context(), probe, download, 0)
	if r.Delta == nil || r.Loaded.Succeeded != 6 || r.LoadStatus != "PASS" {
		t.Fatal(r)
	}
	for _, args := range [][]string{{"load-test"}, {"load-test", "bad", "https://example.test/a"}, {"load-test", "127.0.0.1:80", "http://example.test"}} {
		if code, handled := runDiagnostic(t.Context(), args, io.Discard, io.Discard, engine{}); code != 2 || !handled {
			t.Fatal(code, handled)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if code, handled := runDiagnostic(ctx, []string{"load-test", "127.0.0.1:80", "http://127.0.0.1:80/file"}, io.Discard, io.Discard, engine{}); code != 5 || !handled {
		t.Fatal(code, handled)
	}
}

func TestLoadTLSAndPayloadCap(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "16777217")
		// The client may close while the last bytes are being sent; expected.
		_, _ = io.Copy(w, strings.NewReader(strings.Repeat("x", loadByteLimit+1)))
	}))
	defer s.Close()
	o, err := parseLoadTarget(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(s.Certificate())
	d := net.Dialer{}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	started := false
	n, err := downloadOperation(engine{dial: d.DialContext, roots: roots}, o)(ctx, func() { started = true })
	if err != nil || n != loadByteLimit || !started {
		t.Fatal(n, err, started)
	}
	if _, err := downloadOperation(engine{dial: d.DialContext, roots: x509.NewCertPool()}, o)(ctx, func() { t.Fatal("untrusted TLS started") }); err == nil {
		t.Fatal("untrusted certificate accepted")
	}
}

func TestLoadPinnedPeerAndNoRedirect(t *testing.T) {
	calls := 0
	var reached atomic.Bool
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached.Store(true)
		w.Header().Set("Location", "https://127.0.0.1:1/")
		w.WriteHeader(http.StatusFound)
	}))
	defer s.Close()
	o, err := parseLoadTarget("https://example.com/file")
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(s.Certificate())
	d := net.Dialer{}
	e := engine{
		lookup: func(context.Context, string, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("192.0.2.1")}, nil
		},
		dial: func(ctx context.Context, network, endpoint string) (net.Conn, error) {
			calls++
			if network != "tcp" || endpoint != "192.0.2.1:443" {
				t.Fatal("unexpected dial", network, endpoint)
			}
			return d.DialContext(ctx, network, s.Listener.Addr().String())
		},
		roots: roots,
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if _, err := downloadOperation(e, o)(ctx, func() { t.Fatal("redirect began download") }); err == nil || calls != 1 || !reached.Load() {
		t.Fatal(err, calls, reached.Load())
	}
}
