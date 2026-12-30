package netexplain

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"
)

type resolverTrial struct {
	Name    string        `json:"name"`
	Summary sampleSummary `json:"summary"`
}

type resolverRanking struct {
	Domain     string          `json:"domain"`
	Results    []resolverTrial `json:"results"`
	Limitation string          `json:"limitation"`
}

// Known local-use suffixes are never sent to the public resolver presets.
// DNS names outside these suffixes can still be confidential; consent is required.
func publicDNSName(raw string) (string, error) {
	name, err := dnsName(raw)
	if err != nil {
		return "", err
	}
	lower := strings.ToLower(name)
	for _, suffix := range []string{".local.", ".localhost.", ".lan.", ".internal.", ".home.arpa."} {
		if lower == strings.TrimPrefix(suffix, ".") || strings.HasSuffix(lower, suffix) {
			return "", errors.New("local-use DNS name")
		}
	}
	return name, nil
}

func rankResolvers(ctx context.Context, domain string, names []string, operations []func(context.Context) error) resolverRanking {
	result := resolverRanking{Domain: domain, Results: []resolverTrial{}, Limitation: "Three IPv4 lookups per resolver; cache states and answers can differ. This is a latency and availability sample, not a privacy, security or DNS quality ranking."}
	samples := make([][]stage, len(operations))
	for round := 0; round < 3 && ctx.Err() == nil; round++ {
		for offset := range operations {
			if ctx.Err() != nil {
				break
			}
			i := (offset + round) % len(operations)
			samples[i] = append(samples[i], measure(ctx, 2*time.Second, operations[i]))
		}
	}
	for i, op := range samples {
		result.Results = append(result.Results, resolverTrial{names[i], summarize(op)})
	}
	return result
}

func publicDNSRanking(ctx context.Context, e engine, domain string) resolverRanking {
	names := []string{"System DNS", "Cloudflare (1.1.1.1)", "Google (8.8.8.8)", "Quad9 (9.9.9.9)"}
	ops := []func(context.Context) error{resolverOperation(net.DefaultResolver, domain)}
	for _, endpoint := range []string{"1.1.1.1:53", "8.8.8.8:53", "9.9.9.9:53"} {
		resolver := &net.Resolver{PreferGo: true, Dial: func(c context.Context, network, _ string) (net.Conn, error) {
			return e.dial(c, network, endpoint)
		}}
		ops = append(ops, resolverOperation(resolver, domain))
	}
	return rankResolvers(ctx, domain, names, ops)
}
