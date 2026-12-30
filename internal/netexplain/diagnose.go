package netexplain

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"
)

// A label is an observation at an identified layer, not a causal probability.
type diagnosis struct {
	Code       string   `json:"code"`
	Strength   string   `json:"evidence_strength"`
	Evidence   []string `json:"evidence"`
	Next       string   `json:"next_step"`
	Limitation string   `json:"limitation"`
}

type diagnosticResult struct {
	Subject   []report  `json:"subject"`
	Control   []report  `json:"control"`
	Diagnosis diagnosis `json:"diagnosis"`
}

// Report only the deepest confirmed result across both address families.
// A working family does not prove that the other family works.
func observedLayer(r report) string {
	if r.Policy == "POLICY_BLOCKED" || r.Status == "CANCELED" || r.Status == "INVALID" || r.DNS.Status == "ADDRESS_LIMIT" {
		return "INCONCLUSIVE"
	}
	if r.DNS.Status != "PASS" && r.DNS.Status != "SKIPPED" {
		return "DNS"
	}
	layer := "INCONCLUSIVE"
	depth := 0
	for _, f := range []family{r.V4, r.V6} {
		for _, a := range f.Attempts {
			candidate, rank := "TCP", 1
			if a.TCP.Status == "CANCELED" || a.TCP.Status == "PERMISSION_DENIED" || a.TCP.Status == "LOCAL_UNAVAILABLE" {
				continue
			}
			if a.TCP.Status == "PASS" {
				candidate, rank = "TLS", 2
				if a.TLS.Status == "PASS" || a.TLS.Status == "SKIPPED" {
					candidate, rank = "HTTP", 3
					if a.HTTP.Status == "PASS" {
						candidate, rank = "HTTP_RESPONSE", 4
						if a.Code >= 200 && a.Code < 400 {
							candidate, rank = "REACHABLE", 5
						}
					}
				}
			}
			if rank > depth {
				layer, depth = candidate, rank
			}
		}
	}
	return layer
}

func inferDiagnosis(subject, control []report) diagnosis {
	d := diagnosis{Code: "INCONCLUSIVE", Strength: "insufficient", Evidence: []string{}, Next: "Repeat with two distinct authorized destinations.", Limitation: "Direct HTTP(S) observations only; no proof of ISP, VPN, router, censorship or browser behavior."}
	for _, reports := range [][]report{subject, control} {
		for _, r := range reports {
			d.Evidence = append(d.Evidence, r.Target+": "+observedLayer(r))
		}
	}
	if len(subject) != 2 || len(control) != 2 || subject[0].Target == control[0].Target {
		return d
	}
	s, c := observedLayer(subject[0]), observedLayer(control[0])
	if s == "INCONCLUSIVE" || c == "INCONCLUSIVE" || s != observedLayer(subject[1]) || c != observedLayer(control[1]) {
		d.Next = "Results were incomplete or changed between rounds; monitor before attributing a cause."
		return d
	}
	d.Strength = "repeated observation"
	switch {
	case s == "REACHABLE" && c == "REACHABLE":
		d.Code, d.Next = "BOTH_REACHABLE", "If the app still fails, compare its proxy, protocol, authentication and browser settings."
	case s == c:
		d.Code, d.Next = "SHARED_"+s, "Both destinations showed the same symptom; inspect shared settings and repeat on another network."
	case c == "REACHABLE":
		d.Code, d.Next = "SUBJECT_"+s, "The control responded; inspect the affected destination and its path."
		switch s {
		case "DNS":
			d.Next = "Check the domain and compare authorized DNS resolvers; the control resolved."
		case "TLS":
			d.Next = "Inspect the certificate findings and local clock; never disable verification."
		case "HTTP_RESPONSE":
			d.Next = "Review the HTTP status, credentials or application service; transport reached an HTTP peer."
		}
	default:
		d.Code, d.Next = "DIFFERENT_SYMPTOMS", "The control did not establish reachability; choose a different authorized control."
	}
	return d
}

func diagnose(ctx context.Context, e engine, subject, control options) diagnosticResult {
	result := diagnosticResult{Subject: []report{}, Control: []report{}}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	for range 2 {
		if ctx.Err() != nil {
			break
		}
		result.Subject = append(result.Subject, checkedReport(ctx, e, subject))
		if ctx.Err() != nil {
			break
		}
		result.Control = append(result.Control, checkedReport(ctx, e, control))
	}
	result.Diagnosis = inferDiagnosis(result.Subject, result.Control)
	return result
}

// Each measurement is a bounded operation. Latency uses successful samples
// only. Missing observations are never converted into zero milliseconds.
type sampleSummary struct {
	Attempted int      `json:"attempted"`
	Succeeded int      `json:"succeeded"`
	Failed    int      `json:"failed"`
	Median    *float64 `json:"median_ms"`
	P95       *float64 `json:"p95_ms"`
	Variation *float64 `json:"mean_adjacent_variation_ms"`
	Samples   []stage  `json:"samples"`
}

func summarize(samples []stage) sampleSummary {
	s := sampleSummary{Samples: samples}
	values := []float64{}
	var previous *float64
	delta, pairs := 0.0, 0
	for _, sample := range samples {
		if sample.Status == "CANCELED" || sample.MS == nil {
			previous = nil
			continue
		}
		s.Attempted++
		if sample.Status != "PASS" {
			s.Failed++
			previous = nil
			continue
		}
		v := *sample.MS
		values = append(values, v)
		if previous != nil {
			// Use adjacent successful samples only, not across failed probes.
			delta += max(v-*previous, *previous-v)
			pairs++
		}
		previous = sample.MS
	}
	s.Succeeded = len(values)
	if s.Succeeded > 0 {
		slices.Sort(values)
		mid := len(values) / 2
		median := values[mid]
		if len(values)%2 == 0 {
			median = (median + values[mid-1]) / 2
		}
		p95 := values[(95*len(values)+99)/100-1]
		s.Median, s.P95 = &median, &p95
	}
	if pairs > 0 {
		variation := delta / float64(pairs)
		s.Variation = &variation
	}
	return s
}

func sampleWindow(ctx context.Context, count int, interval time.Duration, fn func(context.Context) error) sampleSummary {
	samples := []stage{}
	for i := 0; i < count; i++ {
		if ctx.Err() != nil {
			break
		}
		if i > 0 {
			timer := time.NewTimer(interval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return summarize(samples)
			case <-timer.C:
			}
		}
		samples = append(samples, measure(ctx, 2*time.Second, fn))
	}
	return summarize(samples)
}

func literalEndpoint(raw string) (string, error) {
	o, err := target(options{}, raw)
	if err != nil {
		return "", err
	}
	ip, err := netip.ParseAddr(o.url.Hostname())
	if err != nil || !allowed(ip, true) || o.url.Path != "" || o.url.RawQuery != "" || o.url.ForceQuery || o.url.Port() == "" {
		return "", errors.New("use an authorized numeric IP and explicit port, without a path or query")
	}
	return net.JoinHostPort(ip.Unmap().String(), o.port), nil
}

func tcpOperation(e engine, endpoint string) func(context.Context) error {
	return func(ctx context.Context) error {
		conn, err := e.dial(ctx, "tcp", endpoint)
		if conn != nil {
			return errors.Join(err, conn.Close())
		}
		if err == nil {
			return errors.New("no socket returned")
		}
		return err
	}
}

func dnsName(raw string) (string, error) {
	o, err := target(options{}, raw)
	if err != nil || o.url.Hostname() != raw || o.url.Host != raw || !strings.Contains(raw, ".") {
		return "", errors.New("use a fully qualified ASCII domain only")
	}
	if _, err := netip.ParseAddr(raw); err == nil {
		return "", errors.New("a DNS name is required, not an IP")
	}
	return strings.TrimSuffix(raw, ".") + ".", nil
}

// Direct resolver lookup is opt-in. The destination is a validated numeric IP;
// the Go resolver can retry with TCP when a UDP reply is truncated.
func resolverOperation(resolver *net.Resolver, name string) func(context.Context) error {
	return func(ctx context.Context) error {
		addresses, err := resolver.LookupNetIP(ctx, "ip4", name)
		if err == nil && len(addresses) == 0 {
			return errors.New("no IPv4 answers")
		}
		return err
	}
}
