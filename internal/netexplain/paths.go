package netexplain

import (
	"context"
	"errors"
	"net/netip"
	"time"
)

type echoResult struct {
	Status string   `json:"status"`
	RTT    *float64 `json:"rtt_ms,omitempty"`
}

type routeHop struct {
	ip    netip.Addr
	index uint32
}

type pathSnapshot struct {
	Timestamp  time.Time  `json:"timestamp"`
	First      string     `json:"first"`
	Second     string     `json:"second"`
	Gateway    echoResult `json:"gateway"`
	A          echoResult `json:"a"`
	B          echoResult `json:"b"`
	Finding    string     `json:"finding"`
	Limitation string     `json:"limitation"`
}

const pathLimitation = "IPv4 ICMP echo only. Routers and destinations may suppress echo replies. A missing reply is not proof of packet loss, an ISP fault or a failed application. Gateway is the shared private next hop selected by Windows, which may be a VPN."

func pingAddress(raw string) (netip.Addr, error) {
	ip, err := netip.ParseAddr(raw)
	if err != nil || !ip.Is4() || !allowed(ip, true) {
		return netip.Addr{}, errors.New("use an authorized numeric IPv4 address")
	}
	return ip, nil
}

func localHop(h routeHop) bool {
	return h.index != 0 && h.ip.Is4() && allowed(h.ip, true) && (h.ip.IsPrivate() || carrierSpace.Contains(h.ip))
}

func networkNonresponse(r echoResult) bool {
	return r.Status == "NO_REPLY" || r.Status == "UNREACHABLE"
}

func pathFinding(gateway, a, b echoResult) string {
	switch {
	case a.Status == "REPLY" && b.Status == "REPLY":
		return "BOTH_RESPOND"
	case a.Status == "REPLY" && networkNonresponse(b), b.Status == "REPLY" && networkNonresponse(a):
		return "DESTINATION_DIFFERENCE"
	case networkNonresponse(a) && networkNonresponse(b):
		if gateway.Status == "REPLY" {
			return "BEYOND_NEXT_HOP_SYMPTOM"
		}
		if networkNonresponse(gateway) {
			return "SHARED_NONRESPONSE"
		}
	}
	return "INCONCLUSIVE"
}

// One observation; no network discovery, port scan, or unbounded background work.
// Samples are sequential and can span up to roughly three seconds.
func samplePaths(ctx context.Context, a, b netip.Addr, route func(netip.Addr) routeHop, ping func(context.Context, netip.Addr) echoResult) pathSnapshot {
	r := pathSnapshot{
		Timestamp: time.Now().UTC(), First: a.String(), Second: b.String(),
		Gateway: echoResult{Status: "SKIPPED"}, A: echoResult{Status: "CANCELED"}, B: echoResult{Status: "CANCELED"},
		Limitation: pathLimitation,
	}
	if ctx.Err() == nil {
		first, second := route(a), route(b)
		if first == second && localHop(first) && first.ip != a && first.ip != b {
			r.Gateway = ping(ctx, first.ip)
		}
	}
	if ctx.Err() == nil {
		r.A = ping(ctx, a)
	}
	if ctx.Err() == nil {
		r.B = ping(ctx, b)
	}
	r.Finding = pathFinding(r.Gateway, r.A, r.B)
	return r
}

type healthResult struct {
	Paths pathSnapshot     `json:"paths"`
	Web   diagnosticResult `json:"web"`
}
