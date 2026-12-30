package netexplain

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
)

func TestPathFinding(t *testing.T) {
	reply := echoResult{Status: "REPLY"}
	missing := echoResult{Status: "NO_REPLY"}
	unreachable := echoResult{Status: "UNREACHABLE"}
	unknown := echoResult{Status: "UNAVAILABLE"}
	for _, tc := range []struct {
		gateway, a, b echoResult
		want          string
	}{
		{unknown, reply, reply, "BOTH_RESPOND"},
		{reply, reply, missing, "DESTINATION_DIFFERENCE"},
		{reply, missing, reply, "DESTINATION_DIFFERENCE"},
		{reply, missing, unreachable, "BEYOND_NEXT_HOP_SYMPTOM"},
		{missing, unreachable, missing, "SHARED_NONRESPONSE"},
		{unknown, missing, missing, "INCONCLUSIVE"},
		{reply, unknown, missing, "INCONCLUSIVE"},
		{reply, reply, unknown, "INCONCLUSIVE"},
	} {
		if got := pathFinding(tc.gateway, tc.a, tc.b); got != tc.want {
			t.Fatal(got, tc.want)
		}
	}
}

func TestPathSampling(t *testing.T) {
	a := netip.MustParseAddr("1.1.1.1")
	b := netip.MustParseAddr("8.8.8.8")
	gateway := netip.MustParseAddr("192.168.1.1")
	for _, tc := range []struct {
		name       string
		first      routeHop
		second     routeHop
		wantProbes int
	}{
		{"shared", routeHop{gateway, 1}, routeHop{gateway, 1}, 3},
		{"different interface", routeHop{gateway, 1}, routeHop{gateway, 2}, 2},
		{"public hop", routeHop{a, 1}, routeHop{a, 1}, 2},
		{"no hop", routeHop{}, routeHop{}, 2},
		{"metadata", routeHop{netip.MustParseAddr("100.100.100.200"), 1}, routeHop{netip.MustParseAddr("100.100.100.200"), 1}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			count := 0
			r := samplePaths(t.Context(), a, b, func(ip netip.Addr) routeHop {
				if ip == a {
					return tc.first
				}
				return tc.second
			}, func(_ context.Context, ip netip.Addr) echoResult {
				count++
				if ip != a && ip != b && ip != gateway {
					t.Fatal("unexpected target", ip)
				}
				return echoResult{Status: "REPLY"}
			})
			if count != tc.wantProbes || r.Finding != "BOTH_RESPOND" {
				t.Fatal(count, r)
			}
			encoded, err := json.Marshal(r)
			if err != nil || strings.Contains(string(encoded), gateway.String()) {
				t.Fatal("private next hop leaked", err)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r := samplePaths(ctx, a, b, func(netip.Addr) routeHop {
		t.Fatal("route after cancellation")
		return routeHop{}
	}, func(context.Context, netip.Addr) echoResult {
		t.Fatal("ping after cancellation")
		return echoResult{}
	})
	if r.A.Status != "CANCELED" || r.B.Status != "CANCELED" {
		t.Fatal(r)
	}
	for _, value := range []string{"::1", "::ffff:1.1.1.1", "localhost", "0.0.0.0", "169.254.169.254", "224.0.0.1", "1.1.1.1:53"} {
		if _, err := pingAddress(value); err == nil {
			t.Fatal("accepted", value)
		}
	}
	if _, err := pingAddress("127.0.0.1"); err != nil {
		t.Fatal(err)
	}
}
