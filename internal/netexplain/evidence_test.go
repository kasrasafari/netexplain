package netexplain

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestEvidencePlan(t *testing.T) {
	for _, duration := range []string{"trial", "1", "5", "15", "60"} {
		p, err := parseEvidencePlan("1.1.1.1:443", "8.8.8.8:443", duration)
		if err != nil || p.maxRounds <= 0 || p.budget <= 0 || p.a.String() != "1.1.1.1" {
			t.Fatal(p, err)
		}
	}
	for _, values := range [][3]string{
		{"1.1.1.1", "8.8.8.8:443", "1"},
		{"1.1.1.1:443", "1.1.1.1:53", "1"},
		{"[::1]:443", "8.8.8.8:443", "1"},
		{"169.254.169.254:443", "8.8.8.8:443", "1"},
		{"1.1.1.1:443", "8.8.8.8:443", "61"},
	} {
		if _, err := parseEvidencePlan(values[0], values[1], values[2]); err == nil {
			t.Fatal("accepted", values)
		}
	}
}

func evidenceStage(status string, ms float64) stage {
	return stage{Status: status, MS: &ms}
}

func TestEvidenceFindings(t *testing.T) {
	ok := evidenceStage("PASS", 10)
	fail := evidenceStage("TIMEOUT", 2000)
	refused := evidenceStage("REFUSED", 1)
	no := echoResult{Status: "NO_REPLY"}
	reply := echoResult{Status: "REPLY"}
	for _, tc := range []struct {
		a, b, dns stage
		gateway   echoResult
		echoA     echoResult
		want      string
	}{
		{ok, ok, ok, reply, reply, "REFERENCE_OK"},
		{ok, ok, ok, no, no, "TCP_OK_ECHO_NONRESPONSE"},
		{ok, ok, evidenceStage("NOT_FOUND", 1), reply, no, "DNS_ONLY_SYMPTOM"},
		{fail, refused, fail, reply, no, "SHARED_TCP_GATEWAY_REPLIED"},
		{fail, fail, fail, no, no, "SHARED_TCP_GATEWAY_NO_REPLY"},
		{fail, fail, fail, echoResult{Status: "SKIPPED"}, no, "SHARED_TCP_NO_GATEWAY_EVIDENCE"},
		{fail, ok, ok, reply, reply, "TARGET_A_TCP_SYMPTOM"},
		{ok, refused, ok, reply, reply, "TARGET_B_TCP_SYMPTOM"},
		{stage{Status: "CANCELED"}, ok, ok, no, no, "INSUFFICIENT"},
		{ok, ok, stage{Status: "PERMISSION_DENIED"}, reply, reply, "INSUFFICIENT"},
		{ok, ok, stage{Status: "SKIPPED"}, reply, reply, "REFERENCE_OK"},
	} {
		var baseline evidenceBaseline
		r := evidenceRound{TCPA: tc.a, TCPB: tc.b, DNS: tc.dns, Gateway: tc.gateway, EchoA: tc.echoA, EchoB: reply}
		baseline.classify(&r)
		if r.Finding != tc.want {
			t.Fatal(r.Finding, tc.want)
		}
	}
}

func TestEvidenceBaselineAndIncidents(t *testing.T) {
	var baseline evidenceBaseline
	reply := echoResult{Status: "REPLY"}
	makeRound := func(a, b float64) evidenceRound {
		return evidenceRound{TCPA: evidenceStage("PASS", a), TCPB: evidenceStage("PASS", b), DNS: evidenceStage("PASS", 1), EchoA: reply, EchoB: reply}
	}
	for range 12 {
		r := makeRound(20, 40)
		baseline.classify(&r)
		if r.ThresholdA != nil || r.Finding != "REFERENCE_OK" {
			t.Fatal(r)
		}
	}
	for _, tc := range []struct {
		a, b float64
		want string
	}{{90, 100, "BOTH_TCP_DELAY_SPIKE"}, {90, 40, "TARGET_A_TCP_DELAY_SPIKE"}, {20, 100, "TARGET_B_TCP_DELAY_SPIKE"}, {20, 40, "REFERENCE_OK"}} {
		r := makeRound(tc.a, tc.b)
		baseline.classify(&r)
		if r.ThresholdA == nil || *r.ThresholdA != 40 || *r.ThresholdB != 60 || r.Finding != tc.want {
			t.Fatal(r)
		}
	}
	if len(baseline.a) != 12 || medianValue([]float64{5, 1, 3}) != 3 {
		t.Fatal(baseline)
	}
	now := time.Now().UTC()
	first := evidenceRound{At: now, Finding: "DNS_ONLY_SYMPTOM"}
	second := evidenceRound{At: now.Add(time.Second), Finding: first.Finding}
	normal := evidenceRound{At: now.Add(2 * time.Second), Finding: "REFERENCE_OK"}
	third := evidenceRound{At: now.Add(3 * time.Second), Finding: first.Finding}
	later := evidenceRound{At: now.Add(time.Minute), Finding: first.Finding}
	groups := appendEvidenceIncident(nil, first, nil)
	groups = appendEvidenceIncident(groups, second, &first)
	groups = appendEvidenceIncident(groups, normal, &second)
	groups = appendEvidenceIncident(groups, third, &normal)
	groups = appendEvidenceIncident(groups, later, &third)
	if len(groups) != 3 || groups[0].Rounds != 2 || !groups[0].Last.Equal(second.At) {
		t.Fatal(groups)
	}
}

func TestEvidenceRoundConcurrent(t *testing.T) {
	p, err := parseEvidencePlan("1.1.1.1:443", "8.8.8.8:443", "1")
	if err != nil {
		t.Fatal(err)
	}
	ok := func(context.Context) error { return nil }
	fail := func(context.Context) error { return context.DeadlineExceeded }
	path := func(context.Context) pathSnapshot {
		return pathSnapshot{A: echoResult{Status: "REPLY"}, B: echoResult{Status: "NO_REPLY"}}
	}
	r := evidenceRoundWith(t.Context(), p, path, ok, fail, ok)
	if r.EchoA.Status != "REPLY" || r.TCPA.Status != "PASS" || r.TCPB.Status != "TIMEOUT" || r.DNS.Status != "PASS" || r.Finished.Before(r.At) {
		t.Fatal(r)
	}
	local, err := parseEvidencePlan("127.0.0.1:443", "127.0.0.2:443", "1")
	if err != nil {
		t.Fatal(err)
	}
	r = evidenceRoundWith(t.Context(), local, path, ok, ok, func(context.Context) error {
		t.Error("local test must not query public DNS")
		return nil
	})
	if r.DNS.Status != "SKIPPED" {
		t.Fatal(r)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r = evidenceRoundWith(ctx, p, path, ok, ok, ok)
	if r.TCPA.Status != "CANCELED" || r.DNS.Status != "CANCELED" {
		t.Fatal(r)
	}
}

func TestEvidenceAdapter(t *testing.T) {
	// Loopback only: exercises real native path adapter and TCP injection,
	// without an external DNS lookup.
	p, err := parseEvidencePlan("127.0.0.1:443", "127.0.0.2:443", "1")
	if err != nil {
		t.Fatal(err)
	}
	e := engine{dial: func(context.Context, string, string) (net.Conn, error) {
		return nil, io.ErrClosedPipe
	}, lookup: func(context.Context, string, string) ([]netip.Addr, error) {
		t.Error("unexpected DNS")
		return nil, errors.New("unexpected DNS")
	}}
	r := measureEvidence(t.Context(), e, p)
	if r.DNS.Status != "SKIPPED" || r.TCPA.Status != "FAILED" {
		t.Fatal(r)
	}
}

func TestEvidenceReferenceLookup(t *testing.T) {
	for _, tc := range []struct {
		addresses []netip.Addr
		err       error
		wantError bool
	}{
		{[]netip.Addr{netip.MustParseAddr("192.0.2.1")}, nil, false},
		{nil, nil, true},
		{nil, io.ErrClosedPipe, true},
	} {
		e := engine{lookup: func(_ context.Context, network, name string) ([]netip.Addr, error) {
			if network != "ip4" || name != evidenceDomain {
				t.Fatal(network, name)
			}
			return tc.addresses, tc.err
		}}
		if err := evidenceDNSOperation(e)(t.Context()); (err != nil) != tc.wantError {
			t.Fatal(err, tc)
		}
	}
}
