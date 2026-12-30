package netexplain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"
)

func observedReport(host, layer string) report {
	r := newReport()
	r.Target = host
	r.Policy, r.DNS.Status = "PASS", "PASS"
	a := attempt{TCP: stage{Status: "PASS"}, TLS: stage{Status: "PASS"}, HTTP: stage{Status: "PASS"}, Code: 204}
	switch layer {
	case "INCONCLUSIVE":
		r.Policy = "POLICY_BLOCKED"
	case "DNS":
		r.DNS.Status = "NOT_FOUND"
	case "TCP":
		a.TCP.Status = "TIMEOUT"
	case "TLS":
		a.TLS.Status = "UNTRUSTED"
	case "HTTP":
		a.HTTP.Status = "TIMEOUT"
	case "HTTP_RESPONSE":
		a.Code = 503
	}
	r.V4.Attempts = []attempt{a}
	return r
}

func repeatedReports(host, layer string) []report {
	return []report{observedReport(host, layer), observedReport(host, layer)}
}

func TestEvidenceScenarios(t *testing.T) {
	cases := []struct{ subject, control, expected string }{
		{"REACHABLE", "REACHABLE", "BOTH_REACHABLE"},
		{"DNS", "REACHABLE", "SUBJECT_DNS"},
		{"TCP", "REACHABLE", "SUBJECT_TCP"},
		{"TLS", "REACHABLE", "SUBJECT_TLS"},
		{"HTTP", "REACHABLE", "SUBJECT_HTTP"},
		{"HTTP_RESPONSE", "REACHABLE", "SUBJECT_HTTP_RESPONSE"},
		{"DNS", "DNS", "SHARED_DNS"},
		{"TCP", "TCP", "SHARED_TCP"},
		{"TLS", "DNS", "DIFFERENT_SYMPTOMS"},
		{"INCONCLUSIVE", "REACHABLE", "INCONCLUSIVE"},
		{"REACHABLE", "INCONCLUSIVE", "INCONCLUSIVE"},
	}
	matches := 0
	for _, tc := range cases {
		d := inferDiagnosis(repeatedReports("subject.test", tc.subject), repeatedReports("control.test", tc.control))
		if d.Code != tc.expected || len(d.Evidence) != 4 || d.Next == "" || d.Limitation == "" {
			t.Errorf("%+v: %+v", tc, d)
		} else {
			matches++
		}
	}
	t.Logf("Synthetic labeled scenarios: %d/%d matched; not real-world causal accuracy", matches, len(cases))
	if d := inferDiagnosis(nil, nil); d.Code != "INCONCLUSIVE" {
		t.Fatal(d)
	}
	if d := inferDiagnosis(repeatedReports("same", "DNS"), repeatedReports("same", "REACHABLE")); d.Code != "INCONCLUSIVE" {
		t.Fatal(d)
	}
	changed := repeatedReports("subject", "DNS")
	changed[1] = observedReport("subject", "TCP")
	if d := inferDiagnosis(changed, repeatedReports("control", "REACHABLE")); d.Code != "INCONCLUSIVE" {
		t.Fatal(d)
	}
}

func TestEvidenceAbstentionAndFamilies(t *testing.T) {
	r := observedReport("subject", "TCP")
	r.V6 = observedReport("subject", "REACHABLE").V4
	if observedLayer(r) != "REACHABLE" {
		t.Fatal(r)
	}
	r.V6.Attempts = nil
	for _, status := range []string{"CANCELED", "PERMISSION_DENIED", "LOCAL_UNAVAILABLE"} {
		r.V4.Attempts[0].TCP.Status = status
		if observedLayer(r) != "INCONCLUSIVE" {
			t.Fatal(status)
		}
	}
	r = observedReport("subject", "REACHABLE")
	r.DNS.Status = "ADDRESS_LIMIT"
	if observedLayer(r) != "INCONCLUSIVE" {
		t.Fatal(r)
	}
}

func TestDiagnosticRounds(t *testing.T) {
	e := engine{lookup: func(context.Context, string, string) ([]netip.Addr, error) {
		return nil, &net.DNSError{IsNotFound: true}
	}}
	a, b := mustOptions(t, "subject.test"), mustOptions(t, "control.test")
	r := diagnose(t.Context(), e, a, b)
	if r.Diagnosis.Code != "SHARED_DNS" || len(r.Subject) != 2 || len(r.Control) != 2 {
		t.Fatal(r)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r := diagnose(ctx, e, a, b); r.Diagnosis.Code != "INCONCLUSIVE" || len(r.Subject) != 0 {
		t.Fatal(r)
	}
}

func sampleAt(status string, ms float64) stage { return stage{Status: status, MS: &ms} }

func TestSampleStatistics(t *testing.T) {
	s := summarize([]stage{sampleAt("PASS", 10), sampleAt("PASS", 20), sampleAt("TIMEOUT", 2000), sampleAt("PASS", 40), sampleAt("PASS", 50), {Status: "SKIPPED"}, sampleAt("CANCELED", 1)})
	if s.Attempted != 5 || s.Succeeded != 4 || s.Failed != 1 || *s.Median != 30 || *s.P95 != 50 || *s.Variation != 10 {
		t.Fatal(s)
	}
	for _, samples := range [][]stage{nil, {sampleAt("FAILED", 2)}} {
		s := summarize(samples)
		if s.Median != nil || s.P95 != nil || s.Variation != nil {
			t.Fatal(s)
		}
	}
	s = summarize([]stage{sampleAt("PASS", 1)})
	if *s.Median != 1 || *s.P95 != 1 || s.Variation != nil {
		t.Fatal(s)
	}
}

func TestSamplingCancellation(t *testing.T) {
	calls := 0
	fn := func(context.Context) error { calls++; return nil }
	if s := sampleWindow(t.Context(), 3, 0, fn); s.Succeeded != 3 || calls != 3 {
		t.Fatal(s, calls)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if s := sampleWindow(ctx, 10, time.Hour, fn); s.Attempted != 0 || calls != 3 {
		t.Fatal(s, calls)
	}
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	if s := sampleWindow(ctx, 10, time.Hour, func(context.Context) error { cancel(); return nil }); s.Attempted != 0 || len(s.Samples) != 1 {
		t.Fatal(s)
	}
}

func TestDiagnosticEndpointPolicy(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:8080", "[::1]:443", "1.1.1.1:53"} {
		if got, err := literalEndpoint(addr); err != nil || got != addr {
			t.Fatal(addr, got, err)
		}
	}
	for _, addr := range []string{"", "example.test:80", "127.0.0.1", "127.0.0.1:80/", "127.0.0.1:80?", "169.254.169.254:80", "[::]:80", "user@127.0.0.1:80"} {
		if _, err := literalEndpoint(addr); err == nil {
			t.Fatal(addr)
		}
	}
	for _, name := range []string{"example.test", "example.test."} {
		if got, err := dnsName(name); err != nil || got != "example.test." {
			t.Fatal(name, got, err)
		}
	}
	for _, name := range []string{"", "localhost", "127.0.0.1", "example.test:53", "example.test/a", "a b.test"} {
		if _, err := dnsName(name); err == nil {
			t.Fatal(name)
		}
	}
}

func TestTCPOperation(t *testing.T) {
	for _, dial := range []func(context.Context, string, string) (net.Conn, error){
		func(context.Context, string, string) (net.Conn, error) { return nil, io.ErrClosedPipe },
		func(context.Context, string, string) (net.Conn, error) { return nil, nil },
	} {
		if err := tcpOperation(engine{dial: dial}, "127.0.0.1:80")(t.Context()); err == nil {
			t.Fatal("expected failure")
		}
	}
	client, server := net.Pipe()
	defer checkClose(t, server)
	e := engine{dial: func(_ context.Context, network, addr string) (net.Conn, error) {
		if network != "tcp" || addr != "127.0.0.1:80" {
			t.Fatal(network, addr)
		}
		return client, nil
	}}
	if err := tcpOperation(e, "127.0.0.1:80")(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestUDPEchoOperation(t *testing.T) {
	for _, wrong := range []bool{false, true} {
		client, server := net.Pipe()
		done := make(chan error, 1)
		go func() {
			var payload [24]byte
			_, err := io.ReadFull(server, payload[:])
			if err == nil {
				if wrong {
					payload[0] ^= 1
				}
				_, err = server.Write(payload[:])
			}
			done <- errors.Join(err, server.Close())
		}()
		e := engine{dial: func(context.Context, string, string) (net.Conn, error) { return client, nil }}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		err := udpOperation(e, "127.0.0.1:7")(ctx)
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if (err != nil) != wrong {
			t.Fatal(wrong, err)
		}
	}
}

func TestDNSComparison(t *testing.T) {
	order := ""
	a := func(context.Context) error { order += "A"; return nil }
	b := func(context.Context) error { order += "B"; return io.ErrClosedPipe }
	r := compareDNS(t.Context(), "example.test.", "127.0.0.1:53", a, b)
	if r.System.Succeeded != 5 || r.Direct.Failed != 5 || order != "ABBAABBAAB" {
		t.Fatal(r, order)
	}
}

func TestDiagnosticCLI(t *testing.T) {
	for _, args := range [][]string{{"health"}, {"health", "A.test", "a.test."}, {"path-sample"}, {"path-sample", "1.1.1.1", "1.1.1.1"}, {"path-sample", "::1", "1.1.1.1"}, {"dns-rank"}, {"dns-rank", "invalid"}, {"diagnose"}, {"diagnose", "A.test", "a.test."}, {"diagnose", "x", "https://bad@x"}, {"latency"}, {"monitor", "invalid"}, {"udp-echo", "invalid"}, {"dns-benchmark"}, {"dns-benchmark", "example.test", "127.0.0.1:54"}} {
		if code, handled := runDiagnostic(t.Context(), args, io.Discard, io.Discard, engine{}); code != 2 || !handled {
			t.Fatal(args, code, handled)
		}
	}
	if code, _ := runDiagnostic(t.Context(), []string{"diagnose"}, io.Discard, failingWriter{}, engine{}); code != 6 {
		t.Fatal(code)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, args := range [][]string{{"health", "subject.test", "control.test"}, {"path-sample", "127.0.0.1", "127.0.0.2"}, {"dns-rank", "example.test"}, {"latency", "127.0.0.1:80"}, {"monitor", "127.0.0.1:80"}, {"udp-echo", "127.0.0.1:7"}, {"dns-benchmark", "example.test", "127.0.0.1:53"}, {"diagnose", "subject.test", "control.test"}} {
		var out bytes.Buffer
		if code, handled := runDiagnostic(ctx, args, &out, io.Discard, engine{}); code != 5 || !handled || !json.Valid(out.Bytes()) {
			t.Fatal(args, code, handled, out.String())
		}
		if code, _ := runDiagnostic(ctx, args, failingWriter{}, io.Discard, engine{}); code != 6 {
			t.Fatal(args, code)
		}
	}
}
