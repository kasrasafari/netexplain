//go:build !windows

package netexplain

import (
	"context"
	"net/netip"
)

func bestHop(netip.Addr) routeHop { return routeHop{} }

func nativePing(context.Context, netip.Addr) echoResult {
	return echoResult{Status: "UNAVAILABLE"}
}
