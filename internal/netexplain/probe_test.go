package netexplain

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"

	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func localEngine() engine {
	d := net.Dialer{}
	return engine{dial: d.DialContext}
}

func synthetic(ips []netip.Addr, err error) engine {
	return engine{lookup: func(context.Context, string, string) ([]netip.Addr, error) {
		return ips, err
	}}
}

func TestResolver(t *testing.T) {
	o := mustOptions(t, "example.test")
	public := netip.MustParseAddr("192.0.2.3")
	for _, tc := range []struct {
		e    engine
		want string
	}{
		{synthetic(nil, &net.DNSError{IsNotFound: true}), "NOT_FOUND"},
		{synthetic(nil, context.DeadlineExceeded), "TIMEOUT"},
		{synthetic(nil, nil), "NO_ADDRESSES"},
		{synthetic(make([]netip.Addr, 65), nil), "ADDRESS_LIMIT"},
		{synthetic([]netip.Addr{public, netip.MustParseAddr("::ffff:127.0.0.1")}, nil), "POLICY_BLOCKED"},
	} {
		r := tc.e.check(t.Context(), o)
		if r.DNS.Status != tc.want && r.Policy != tc.want || r.V4.Status != "SKIPPED" || len(r.Errors) == 0 {
			t.Fatal(r)
		}
	}
	e := synthetic([]netip.Addr{public, public}, nil)
	e.dial = func(_ context.Context, _, addr string) (net.Conn, error) {
		if addr != "192.0.2.3:443" {
			t.Error(addr)
		}
		return nil, syscall.ECONNREFUSED
	}
	r := e.check(t.Context(), o)
	if len(r.V4.Addresses) != 1 || r.V4.Status != "REFUSED" || r.V4.Attempts[0].TLS.Status != "SKIPPED" || r.V6.Status != "MISSING" {
		t.Fatal(r)
	}
}

func TestDualStack(t *testing.T) {
	s := newFixture(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Host != "example.test:8080" {
			t.Error(req.Host)
		}
		w.WriteHeader(204)
	}), true)
	defer s.Close()
	e := synthetic([]netip.Addr{netip.MustParseAddr("192.0.2.5"), netip.MustParseAddr("2001:db8::5")}, nil)
	e.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr == "192.0.2.5:8080" {
			return s.dial(ctx, network, s.Listener.Addr().String())
		}
		return nil, context.DeadlineExceeded
	}
	var out bytes.Buffer
	if run(t.Context(), []string{"check", "http://example.test:8080", "--verbose"}, &out, io.Discard, false, e) != 3 || !strings.Contains(out.String(), "TIMEOUT") {
		t.Fatal(out.String())
	}
}

func TestHTTP(t *testing.T) {
	for _, code := range []int{200, 302, 401, 403, 404, 405, 500, 501} {
		var calls atomic.Int32
		s := newFixture(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			calls.Add(1)
			if req.Method == "GET" {
				if req.Header.Get("Range") != "bytes=0-0" {
					t.Error("missing range")
				}
				w.WriteHeader(206)
				return
			}
			if code == 302 {
				w.Header().Set("Location", "https://example.test/secret?token=secret")
			}
			w.Header().Set("Set-Cookie", "session=secret")
			w.WriteHeader(code)
		}), true)
		r := engine{dial: s.dial}.check(t.Context(), mustOptions(t, s.URL+"/secret?token=secret"))
		s.Close()
		a := r.V4.Attempts[0]
		want := int32(1)
		if code == 405 || code == 501 {
			want++
			if len(r.V4.Attempts) != 2 || r.V4.Attempts[1].Code != 206 {
				t.Fatal(r)
			}
		}
		data, err := json.Marshal(r)
		if err != nil || bytes.Contains(data, []byte("secret")) || calls.Load() != want || a.Code != code || a.First == nil || r.Status != "PASS" {
			t.Fatal(r)
		}
		if code == 302 && a.Location != "https://example.test" {
			t.Fatal(a)
		}
	}
}

func TestHTTPFailures(t *testing.T) {
	for _, mode := range []string{"slow", "oversize", "interrupted"} {
		s := newFixture(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			switch mode {
			case "oversize":
				w.Header().Set("X-Test", strings.Repeat("x", 40000))
			case "slow":
				<-req.Context().Done()
			case "interrupted":
				panic(http.ErrAbortHandler)
			}
		}), true)
		r := engine{dial: s.dial}.check(t.Context(), mustOptions(t, s.URL, "--timeout=250ms"))
		s.Close()
		if mode == "slow" && r.Status != "TIMEOUT" || mode != "slow" && r.Status != "FAIL" {
			t.Fatal(mode, r)
		}
	}
}

func TestIPv6(t *testing.T) {
	l, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		if os.Getenv("NETEXPLAIN_REQUIRE_LOOPBACK") == "1" {
			t.Fatal(err)
		}
		t.Skipf("IPv6 loopback unavailable: %v", err)
	}
	s := &httptest.Server{Listener: l, Config: &http.Server{Handler: http.NotFoundHandler(), ReadHeaderTimeout: fixtureTimeout}}
	s.Start()
	defer s.Close()
	r := localEngine().check(t.Context(), mustOptions(t, s.URL, "--ipv6"))
	if r.V6.Status != "PASS" || r.V4.Status != "EXCLUDED" {
		t.Fatal(r)
	}
}

func TestCertificates(t *testing.T) {
	for _, want := range []string{"PASS", "EXPIRED", "NOT_YET_VALID", "HOSTNAME_MISMATCH", "UNTRUSTED"} {
		t.Run(want, func(t *testing.T) {
			pub, key, err := ed25519.GenerateKey(rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			cert := &x509.Certificate{
				SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test"},
				DNSNames: []string{"example.test"}, KeyUsage: x509.KeyUsageDigitalSignature,
				NotBefore: now.Add(-2 * time.Hour), NotAfter: now.Add(time.Hour),
			}
			switch want {
			case "EXPIRED":
				cert.NotAfter = now.Add(-time.Hour)
			case "NOT_YET_VALID":
				cert.NotBefore = now.Add(time.Minute)
			case "HOSTNAME_MISMATCH":
				cert.DNSNames = []string{"other.test"}
			}
			der, err := x509.CreateCertificate(rand.Reader, cert, cert, pub, key)
			if err != nil {
				t.Fatal(err)
			}
			s := newFixture(t, http.NotFoundHandler(), false)
			s.Config.ErrorLog = log.New(io.Discard, "", 0)
			s.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
			s.StartTLS()
			defer s.Close()
			e := synthetic([]netip.Addr{netip.MustParseAddr("192.0.2.9"), netip.MustParseAddr("192.0.2.10")}, nil)
			e.roots = x509.NewCertPool()
			if want != "UNTRUSTED" {
				e.roots.AddCert(s.Certificate())
			}
			e.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
				return s.dial(ctx, network, s.Listener.Addr().String())
			}
			r := e.check(t.Context(), mustOptions(t, "example.test"))
			a := r.V4.Attempts[0]
			if len(r.V4.Attempts) != 1 || a.TLS.Status != want || a.Cert == nil || a.Cert.Trusted != (want == "PASS") {
				t.Fatal(a)
			}
			if want != "PASS" && a.HTTP.Status != "SKIPPED" {
				t.Fatal(a)
			}
		})
	}
}

func TestCancellationCleanup(t *testing.T) {
	start := runtime.NumGoroutine()
	for range 20 {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		e := engine{dial: func(context.Context, string, string) (net.Conn, error) {
			client, server := net.Pipe()
			go func() {
				defer close(done)
				defer checkClose(t, server)
				defer cancel()
				if err := server.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
					t.Error(err)
					return
				}
				if _, err := server.Read(make([]byte, 1024)); err != nil {
					t.Error(err)
					return
				}
				cancel()
				if n, err := io.CopyN(io.Discard, server, 4096); err != io.EOF {
					t.Errorf("expected bounded EOF, got %d bytes and %v", n, err)
				}
			}()
			return client, nil
		}}
		r := e.check(ctx, mustOptions(t, "http://127.0.0.1"))
		cancel()
		if r.Status != "CANCELED" {
			t.Fatal(r)
		}
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("connection leak")
		}
	}
	if runtime.NumGoroutine() > start+5 {
		t.Fatal("unexpected goroutine growth")
	}
}

func BenchmarkLoopback(b *testing.B) {
	s := benchmarkServer(b, http.NotFoundHandler())
	defer s.Close()
	o := mustOptions(b, s.URL)
	for b.Loop() {
		if localEngine().check(b.Context(), o).Status != "PASS" {
			b.Fatal("loopback failed")
		}
	}
}

func BenchmarkOutput(b *testing.B) {
	r := newReport()
	r.DNS.Status = "TIMEOUT"
	b.Run("analysis", func(b *testing.B) {
		for b.Loop() {
			copy := r
			copy.analyze()
		}
	})
	r.analyze()
	b.Run("json", func(b *testing.B) {
		for b.Loop() {
			if err := json.NewEncoder(io.Discard).Encode(r); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("terminal", func(b *testing.B) {
		for b.Loop() {
			if err := r.render(io.Discard, true, false); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkExecutable(b *testing.B) {
	if os.Getenv("NETEXPLAIN_BENCH_BINARY") != "1" {
		b.Skip("use make benchmark to build the local executable")
	}
	var calls atomic.Int64
	s := benchmarkServer(b, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls.Add(1)
		w.WriteHeader(204)
	}))
	defer s.Close()
	command := benchmarkCommand(b, s, true)
	var cpu int64
	for b.Loop() {
		ctx, cancel := context.WithTimeout(b.Context(), 5*time.Second)
		cmd := command(ctx)
		data, err := cmd.Output()
		cancel()
		if err != nil || !json.Valid(data) {
			b.Fatal("executable check failed", err)
		}
		cpu += (cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()).Nanoseconds()
	}
	b.ReportMetric(float64(cpu)/float64(b.N), "cpu-ns/op")
	b.ReportMetric(float64(calls.Load())/float64(b.N), "requests/op")
	if calls.Load() != int64(b.N) {
		b.Fatal("unexpected request count")
	}
}

func TestRuntimeLimits(t *testing.T) {
	e := engine{dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	var out bytes.Buffer
	got := run(t.Context(), []string{"check", "127.0.0.1", "--timeout=5ms", "--json"}, &out, io.Discard, false, e)
	var r report
	if got != 4 || json.Unmarshal(out.Bytes(), &r) != nil || r.V4.Status != "TIMEOUT" {
		t.Fatal(got, out.String())
	}
	if r.V4.Attempts[0].HTTP.MS != nil || r.DNS.MS != nil {
		t.Fatal("unobserved measurement")
	}
}

func TestPolicyPreservesDNS(t *testing.T) {
	for _, raw := range []string{"169.254.169.254", "[::ffff:169.254.169.254]"} {
		r := engine{}.check(t.Context(), mustOptions(t, raw))
		if r.DNS.Status != "SKIPPED" || r.Status != "FAIL" || r.Policy != "POLICY_BLOCKED" {
			t.Fatal(r)
		}
	}
}

func TestRedirectAndProxyIsolation(t *testing.T) {
	var unexpected atomic.Int32
	trap := newFixture(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		unexpected.Add(1)
	}), true)
	defer trap.Close()
	t.Setenv("HTTP_PROXY", trap.URL)
	t.Setenv("HTTPS_PROXY", trap.URL)
	server := newFixture(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Location", "http://user:password@169.254.169.254/secret?token=hidden")
		w.WriteHeader(302)
	}), true)
	defer server.Close()
	e := synthetic([]netip.Addr{netip.MustParseAddr("192.0.2.3")}, nil)
	var dials atomic.Int32
	e.dial = func(c context.Context, network, addr string) (net.Conn, error) {
		dials.Add(1)
		return server.dial(c, network, server.Listener.Addr().String())
	}
	r := e.check(t.Context(), mustOptions(t, "http://example.test"))
	a := r.V4.Attempts[0]
	if !a.Redirect || a.Location != "" || unexpected.Load() != 0 || dials.Load() != 1 {
		t.Fatal("redirect or proxy policy violated")
	}
}

func TestResolverDeadline(t *testing.T) {
	e := engine{lookup: func(ctx context.Context, _, _ string) ([]netip.Addr, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	r := e.check(t.Context(), mustOptions(t, "example.test", "--timeout=5ms"))
	if r.Status != "TIMEOUT" || r.DNS.Status != "TIMEOUT" || r.V6.Status != "SKIPPED" {
		t.Fatal(r)
	}
}

func TestSlowStageAndExpiry(t *testing.T) {
	ms := 1200.0
	r := newReport()
	r.V4.Status = "PASS"
	r.V4.Attempts = []attempt{{
		TCP: stage{"PASS", &ms}, TLS: stage{Status: "PASS"}, HTTP: stage{Status: "PASS"},
		Cert: &certificate{Trusted: true, Remaining: 86400},
	}}
	r.analyze()
	if r.Status != "PASS" || len(r.Findings) != 2 || r.Findings[1].ID != "SLOW_STAGE" {
		t.Fatal(r)
	}
	var out bytes.Buffer
	if err := r.render(&out, true, true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "\x1b[32mPASS") || !strings.Contains(out.String(), "EXPIRING") {
		t.Fatal(out.String())
	}
}

func TestFailedFallbackKeepsReachability(t *testing.T) {
	s := newFixture(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusMethodNotAllowed)
	}), true)
	defer s.Close()
	var calls atomic.Int32
	e := localEngine()
	e.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if calls.Add(1) == 2 {
			return nil, syscall.ECONNREFUSED
		}
		return s.dial(ctx, network, addr)
	}
	var out bytes.Buffer
	got := run(t.Context(), []string{"check", s.URL, "--json"}, &out, io.Discard, false, e)
	var r report
	if got != 3 || json.Unmarshal(out.Bytes(), &r) != nil || r.Status != "PARTIAL" || calls.Load() != 2 {
		t.Fatal(got, out.String())
	}
	if len(r.V4.Attempts) != 2 || r.V4.Attempts[0].Code != 405 || r.V4.Attempts[1].TCP.Status != "REFUSED" {
		t.Fatal(r.V4)
	}
}
