package netexplain

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"
)

const evidenceDomain = "example.com."

type evidencePlan struct {
	First     string `json:"first"`
	Second    string `json:"second"`
	Duration  string `json:"duration"`
	a, b      netip.Addr
	budget    time.Duration
	maxRounds int
}

func parseEvidencePlan(first, second, duration string) (evidencePlan, error) {
	var p evidencePlan
	for i, raw := range []string{first, second} {
		endpoint, err := literalEndpoint(raw)
		if err != nil {
			return p, err
		}
		host, _, err := net.SplitHostPort(endpoint)
		if err != nil {
			return p, err
		}
		ip, err := pingAddress(host)
		if err != nil {
			return p, err
		}
		if i == 0 {
			p.First, p.a = endpoint, ip
		} else {
			p.Second, p.b = endpoint, ip
		}
	}
	if p.a == p.b {
		return p, errors.New("two different authorized IPv4 addresses are required")
	}
	p.Duration = duration
	switch duration {
	case "trial":
		p.budget, p.maxRounds = 90*time.Second, 8
	case "1":
		p.budget, p.maxRounds = time.Minute, 20
	case "5":
		p.budget, p.maxRounds = 5*time.Minute, 100
	case "15":
		p.budget, p.maxRounds = 15*time.Minute, 300
	case "60":
		p.budget, p.maxRounds = time.Hour, 1200
	default:
		return p, errors.New("unsupported session duration")
	}
	return p, nil
}

type evidenceRound struct {
	At         time.Time  `json:"at"`
	Finished   time.Time  `json:"finished"`
	Gateway    echoResult `json:"gateway"`
	EchoA      echoResult `json:"echo_a"`
	EchoB      echoResult `json:"echo_b"`
	TCPA       stage      `json:"tcp_a"`
	TCPB       stage      `json:"tcp_b"`
	DNS        stage      `json:"dns"`
	Finding    string     `json:"finding"`
	ThresholdA *float64   `json:"threshold_a_ms,omitempty"`
	ThresholdB *float64   `json:"threshold_b_ms,omitempty"`
}

// Only the fixed public reference name is queried, through the system resolver.
// Local-only tests deliberately skip DNS rather than send outside the machine.
func measureEvidence(ctx context.Context, e engine, p evidencePlan) evidenceRound {
	return evidenceRoundWith(ctx, p, func(c context.Context) pathSnapshot {
		return samplePaths(c, p.a, p.b, bestHop, nativePing)
	}, tcpOperation(e, p.First), tcpOperation(e, p.Second), evidenceDNSOperation(e))
}

func evidenceDNSOperation(e engine) func(context.Context) error {
	return func(c context.Context) error {
		addrs, err := e.lookup(c, "ip4", evidenceDomain)
		if err == nil && len(addrs) == 0 {
			return errors.New("no IPv4 answers")
		}
		return err
	}
}

func evidenceRoundWith(ctx context.Context, p evidencePlan, path func(context.Context) pathSnapshot, a, b, dns func(context.Context) error) evidenceRound {
	r := evidenceRound{At: time.Now().UTC()}
	// Four bounded operations run concurrently: paired TCP, DNS, and the
	// sequential ICMP path observations. No unbounded goroutine fan-out.
	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		s := path(ctx)
		r.Gateway, r.EchoA, r.EchoB = s.Gateway, s.A, s.B
	}()
	go func() {
		defer wg.Done()
		r.TCPA = measure(ctx, 2*time.Second, a)
	}()
	go func() {
		defer wg.Done()
		r.TCPB = measure(ctx, 2*time.Second, b)
	}()
	go func() {
		defer wg.Done()
		if p.a.IsLoopback() && p.b.IsLoopback() {
			r.DNS.Status = "SKIPPED"
		} else {
			r.DNS = measure(ctx, 2*time.Second, dns)
		}
	}()
	wg.Wait()
	r.Finished = time.Now().UTC()
	return r
}

func tcpObservedFailure(s stage) bool {
	return s.MS != nil && (s.Status == "TIMEOUT" || s.Status == "UNREACHABLE" || s.Status == "REFUSED")
}

func dnsObservedFailure(s stage) bool {
	return s.MS != nil && (s.Status == "TIMEOUT" || s.Status == "NOT_FOUND" || s.Status == "TEMPORARY" || s.Status == "RESOLUTION_FAILED" || s.Status == "FAILED")
}

// Baseline is frozen after twelve reference successes; early samples may
// already be degraded. The threshold is descriptive, not a significance test.
type evidenceBaseline struct {
	a, b []float64
}

func medianValue(values []float64) float64 {
	v := slices.Clone(values)
	slices.Sort(v)
	i := len(v) / 2
	if len(v)%2 == 0 {
		return (v[i-1] + v[i]) / 2
	}
	return v[i]
}

func baselineThreshold(values []float64) *float64 {
	if len(values) != 12 {
		return nil
	}
	m := medianValue(values)
	deviations := make([]float64, len(values))
	for i, v := range values {
		deviations[i] = max(v-m, m-v)
	}
	t := m + max(20, m*.5, 4.4478*medianValue(deviations))
	return &t
}

func exceeds(s stage, threshold *float64) bool {
	return s.Status == "PASS" && s.MS != nil && threshold != nil && *s.MS > *threshold
}

func (b *evidenceBaseline) classify(r *evidenceRound) {
	r.ThresholdA, r.ThresholdB = baselineThreshold(b.a), baselineThreshold(b.b)
	a, c := r.TCPA.Status == "PASS", r.TCPB.Status == "PASS"
	failA, failB := tcpObservedFailure(r.TCPA), tcpObservedFailure(r.TCPB)
	switch {
	case a && c && dnsObservedFailure(r.DNS):
		r.Finding = "DNS_ONLY_SYMPTOM"
	case failA && failB && r.Gateway.Status == "REPLY":
		r.Finding = "SHARED_TCP_GATEWAY_REPLIED"
	case failA && failB && networkNonresponse(r.Gateway):
		r.Finding = "SHARED_TCP_GATEWAY_NO_REPLY"
	case failA && failB:
		r.Finding = "SHARED_TCP_NO_GATEWAY_EVIDENCE"
	case failA && c:
		r.Finding = "TARGET_A_TCP_SYMPTOM"
	case a && failB:
		r.Finding = "TARGET_B_TCP_SYMPTOM"
	case a && c && (r.DNS.Status == "PASS" || r.DNS.Status == "SKIPPED"):
		switch {
		case exceeds(r.TCPA, r.ThresholdA) && exceeds(r.TCPB, r.ThresholdB):
			r.Finding = "BOTH_TCP_DELAY_SPIKE"
		case exceeds(r.TCPA, r.ThresholdA):
			r.Finding = "TARGET_A_TCP_DELAY_SPIKE"
		case exceeds(r.TCPB, r.ThresholdB):
			r.Finding = "TARGET_B_TCP_DELAY_SPIKE"
		case networkNonresponse(r.EchoA) || networkNonresponse(r.EchoB):
			r.Finding = "TCP_OK_ECHO_NONRESPONSE"
		default:
			r.Finding = "REFERENCE_OK"
		}
	default:
		r.Finding = "INSUFFICIENT"
	}
	// Collect only successful paired TCP rounds, with usable reference DNS.
	if a && c && (r.DNS.Status == "PASS" || r.DNS.Status == "SKIPPED") && r.TCPA.MS != nil && r.TCPB.MS != nil && len(b.a) < 12 {
		b.a = append(b.a, *r.TCPA.MS)
		b.b = append(b.b, *r.TCPB.MS)
	}
}

type evidenceIncident struct {
	Finding string    `json:"finding"`
	First   time.Time `json:"first_observed"`
	Last    time.Time `json:"last_observed"`
	Rounds  int       `json:"rounds"`
}

func incidentFinding(code string) bool {
	switch code {
	case "REFERENCE_OK", "TCP_OK_ECHO_NONRESPONSE", "INSUFFICIENT":
		return false
	default:
		return true
	}
}

// A gap, changed symptom or healthy/insufficient observation closes a group.
// First/last refer to sampled observations, not exact outage onset/recovery.
func appendEvidenceIncident(incidents []evidenceIncident, r evidenceRound, previous *evidenceRound) []evidenceIncident {
	if !incidentFinding(r.Finding) {
		return incidents
	}
	if len(incidents) > 0 && previous != nil && previous.Finding == r.Finding && !r.At.Before(previous.At) && r.At.Sub(previous.At) <= 15*time.Second {
		last := &incidents[len(incidents)-1]
		last.Last, last.Rounds = r.At, last.Rounds+1
		return incidents
	}
	return append(incidents, evidenceIncident{r.Finding, r.At, r.At, 1})
}
