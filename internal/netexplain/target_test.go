package netexplain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"syscall"
	"testing"
	"time"
)

func mustOptions(t testing.TB, args ...string) options {
	t.Helper()
	o, err := parse(args)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestInputs(t *testing.T) {
	for _, raw := range []string{"example.org", "localhost", "a-b.test.", "192.0.2.1", "::1", "[::1]:8443", "https://[2001:db8::1]/a%20b", "xn--bcher-kva.example"} {
		o := mustOptions(t, raw, "--timeout", "2s", "--ipv4", "--verbose", "--no-color")
		if o.url.Scheme != "https" || o.timeout != 2*time.Second || o.family != "ipv4" || !o.verbose || !o.plain {
			t.Fatal(raw)
		}
	}
	for _, raw := range []string{"", " ", "https://", "ftp://example.org", "https://a:b@host", "host:", "host:01", "host:65536", "host:0", "[host]", "999.1.1.1", "127.1", "0x7f000001", "::zz", "a..b", "-a", "a-", "a\tb", "a/%00", "[::ffff:127.0.0.1%25zone]", "http://[::1]:65536/", "a/%0d%0a", "a?x=%1b", "a#frag", "a\\b", "bücher.example", "a/%zz", "a?%zz", "a/\u202e", strings.Repeat("a", 64), strings.Repeat("a.", 128), strings.Repeat("x", 4097)} {
		if _, err := parse([]string{raw}); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
	for _, args := range [][]string{{}, {"a", "b"}, {"a", "--ipv4", "--ipv6"}, {"a", "--timeout"}, {"a", "--timeout=0s"}, {"a", "--timeout=2m"}, {"a", "--bad"}, {"a", "--json", "--json"}} {
		if _, err := parse(args); err == nil {
			t.Fatal(args)
		}
	}
}

func TestPolicy(t *testing.T) {
	for _, raw := range []string{"169.254.169.254", "::ffff:169.254.169.254", "fd00:ec2::254", "100.100.100.200", "168.63.129.16", "fe80::1", "::", "0.0.0.0", "224.1.1.1", "64:ff9b::a9fe:a9fe"} {
		if allowed(netip.MustParseAddr(raw), true) {
			t.Fatal(raw)
		}
	}
	for _, raw := range []string{"127.0.0.1", "::1", "::ffff:10.0.0.1", "fd01::5"} {
		ip := netip.MustParseAddr(raw)
		if allowed(ip, false) || !allowed(ip, true) {
			t.Fatal(raw)
		}
	}
}

func TestClassification(t *testing.T) {
	for err, want := range map[error]string{
		context.Canceled:                    "CANCELED",
		context.DeadlineExceeded:            "TIMEOUT",
		syscall.ECONNREFUSED:                "REFUSED",
		syscall.ENETUNREACH:                 "UNREACHABLE",
		syscall.EAFNOSUPPORT:                "LOCAL_UNAVAILABLE",
		&net.DNSError{IsNotFound: true}:     "NOT_FOUND",
		&net.DNSError{IsTemporary: true}:    "TEMPORARY",
		&net.DNSError{IsTimeout: true}:      "TIMEOUT",
		errors.New("private error details"): "FAILED",
	} {
		if got := classify(&net.OpError{Op: "dial", Err: err}); got != want {
			t.Errorf("%s != %s", got, want)
		}
	}
}

func TestCLI(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}, {"version"}, {"--version"}, {"--help"}, {"check", "--help"}} {
		var buf bytes.Buffer
		if run(t.Context(), args, &buf, io.Discard, false, engine{}) != 0 || buf.Len() == 0 {
			t.Fatal(args)
		}
	}
	for _, tc := range []struct {
		raw  string
		code int
	}{{"https://secret@a", 2}, {"https://example.test/secret?token=secret", 5}, {"http://169.254.169.254", 1}} {
		ctx, cancel := context.WithCancel(t.Context())
		if tc.code == 5 {
			cancel()
		}
		var out, stderr bytes.Buffer
		got := run(ctx, []string{"check", tc.raw, "--json"}, &out, &stderr, true, engine{})
		cancel()
		if got != tc.code || !json.Valid(out.Bytes()) || strings.Contains(out.String(), "secret") || strings.Contains(out.String(), `\u001b`) || stderr.Len() > 0 {
			t.Fatal(got, out.String())
		}
	}
	if safe("a\x1b\n\u202eb") != "a???b" || len(safe(strings.Repeat("a", 400))) != 256 {
		t.Fatal("terminal sanitation")
	}
}

func FuzzTarget(f *testing.F) {
	for _, seed := range []string{"[::1]:80", "example.test", "a\r\n", "https://foo/?secret=x", "127.1"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		if unsafeText(safe(raw)) {
			t.Fatal("unsafe output")
		}
		o, err := target(options{}, raw)
		if err == nil {
			if o.url.User != nil || o.url.Hostname() == "" || unsafeText(o.url.Host) {
				t.Fatal("unsafe target")
			}
			if parsed, err := target(options{}, o.url.String()); len(o.url.String()) <= 4096 && (err != nil || parsed.url.Host != o.url.Host || parsed.port != o.port) {
				t.Fatal("unstable normalized authority")
			}
		}
	})
}

func BenchmarkParse(b *testing.B) {
	for b.Loop() {
		_, err := parse([]string{"https://example.test:8443/path?a=b", "--timeout=2s"})
		if err != nil {
			b.Fatal(err)
		}
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}

func TestOutputFailures(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"version"}, {"check"}, {"check", "--json"}} {
		if got := run(t.Context(), args, failingWriter{}, failingWriter{}, false, engine{}); got != 6 {
			t.Errorf("%v returned %d for a closed output stream", args, got)
		}
	}
}

func TestVersionContract(t *testing.T) {
	var out bytes.Buffer
	if code := run(t.Context(), []string{"--version"}, &out, io.Discard, false, engine{}); code != 0 || out.String() != "NetExplain "+version+"\n" || newReport().Version != version {
		t.Fatal(code, out.String())
	}
}
