package netexplain

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"testing"
)

func benchmarkServer(b *testing.B, h http.Handler) *httptest.Server {
	b.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		b.Skipf("BLOCKED: native loopback: %v", err)
	}
	s := &httptest.Server{Listener: l, Config: &http.Server{Handler: h, ReadHeaderTimeout: fixtureTimeout}}
	s.Start()
	b.Cleanup(s.Close)
	return s
}

func loopbackOrigin(addr string) (string, error) {
	ap, err := netip.ParseAddrPort(addr)
	if err != nil || !ap.Addr().IsLoopback() || ap.Addr().Zone() != "" || ap.Port() == 0 {
		return "", fmt.Errorf("expected a loopback listener")
	}
	return "http://" + ap.String(), nil
}

// The Make target builds this binary immediately before computing its digest.
// Neither arguments nor the executable path are taken from CLI input.
func benchmarkCommand(b *testing.B, s *httptest.Server, jsonOutput bool) func(context.Context) *exec.Cmd {
	b.Helper()
	origin, err := loopbackOrigin(s.Listener.Addr().String())
	if err != nil || origin != s.URL {
		b.Fatal("unexpected benchmark URL")
	}
	const path = "../../.local/bin/netexplain"
	for _, name := range []string{"../../.local", "../../.local/bin", path} {
		info, err := os.Lstat(name)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0022 != 0 || name == path && !info.Mode().IsRegular() {
			b.Fatal("unsafe benchmark path")
		}
	}
	data, err := os.ReadFile(path)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != os.Getenv("NETEXPLAIN_BENCH_SHA256") {
		b.Fatal("benchmark binary differs from the project build")
	}
	return func(ctx context.Context) *exec.Cmd {
		// #nosec G204 -- fixed digest-checked local executable, numeric loopback listener only, no shell.
		cmd := exec.CommandContext(ctx, path, "check", origin)
		if jsonOutput {
			cmd.Args = append(cmd.Args, "--json")
		}
		return cmd
	}
}

func TestBenchmarkOrigin(t *testing.T) {
	for _, s := range []string{"localhost:80", "192.0.2.1:80", "127.0.0.1:0", "127.0.0.1:80/", "127.0.0.1:80;id", "[::1%eth0]:80"} {
		if _, err := loopbackOrigin(s); err == nil {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"127.0.0.1:8080", "[::1]:8080"} {
		if origin, err := loopbackOrigin(s); err != nil || origin != "http://"+s {
			t.Fatal(s)
		}
	}
}

func BenchmarkPipeHTTP(b *testing.B) {
	p := &pipeListener{incoming: make(chan net.Conn), closed: make(chan struct{})}
	s := &httptest.Server{Listener: p, Config: &http.Server{Handler: http.NotFoundHandler(), ReadHeaderTimeout: fixtureTimeout}}
	s.Start()
	defer s.Close()
	e := engine{dial: p.dial}
	o := mustOptions(b, s.URL)
	for b.Loop() {
		if e.check(b.Context(), o).Status != "PASS" {
			b.Fatal("in-memory HTTP failed")
		}
	}
}
