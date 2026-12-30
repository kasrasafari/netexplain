package netexplain

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"time"
)

const diagnosticsUsage = `Additional diagnostics (JSON output; authorized endpoints only):
  netexplain dashboard
  netexplain health SUBJECT CONTROL
  netexplain path-sample IPV4_A IPV4_B
  netexplain dns-rank DOMAIN
  netexplain diagnose SUBJECT CONTROL
  netexplain latency IP:PORT
  netexplain monitor IP:PORT
  netexplain udp-echo IP:PORT
  netexplain dns-benchmark DOMAIN RESOLVER_IP:53
  netexplain load-test IP:PORT HTTPS_DOWNLOAD_URL

Health also samples IPv4 ICMP to 1.1.1.1, 8.8.8.8 and the selected shared private next hop (Windows).
DNS rank queries system DNS, Cloudflare, Google and Quad9.
TCP latency is connect-and-close time, not ICMP RTT or packet loss.
UDP echo requires an authorized echo service; missing echoes are round-trip nonresponses.
DNS benchmark shares the supplied domain with the explicitly selected resolver.
Monitor runs once per second after each TCP attempt, for at most 30 attempts.`

type measurementResult struct {
	Metric     string        `json:"metric"`
	Endpoint   string        `json:"endpoint"`
	Limitation string        `json:"limitation"`
	Summary    sampleSummary `json:"summary"`
}

type dnsComparison struct {
	Domain     string        `json:"domain"`
	Resolver   string        `json:"resolver"`
	System     sampleSummary `json:"system"`
	Direct     sampleSummary `json:"direct"`
	Limitation string        `json:"limitation"`
}

func udpOperation(e engine, endpoint string) func(context.Context) error {
	return func(ctx context.Context) (result error) {
		var token [24]byte
		if _, err := rand.Read(token[:]); err != nil {
			return err
		}
		conn, err := e.dial(ctx, "udp", endpoint)
		if err != nil {
			return err
		}
		if conn == nil {
			return errors.New("no socket returned")
		}
		defer func() { result = errors.Join(result, conn.Close()) }()
		deadline, ok := ctx.Deadline()
		if !ok {
			return errors.New("echo requires a deadline")
		}
		if err := conn.SetDeadline(deadline); err != nil {
			return err
		}
		if n, err := conn.Write(token[:]); err != nil || n != len(token) {
			return errors.Join(err, io.ErrShortWrite)
		}
		var reply [25]byte
		n, err := conn.Read(reply[:])
		if err != nil {
			return err
		}
		if n != len(token) || string(reply[:n]) != string(token[:]) {
			return errors.New("invalid echo response")
		}
		return nil
	}
}

func compareDNS(ctx context.Context, name, endpoint string, system, direct func(context.Context) error) dnsComparison {
	r := dnsComparison{Domain: name, Resolver: endpoint, Limitation: "IPv4 lookup time (including local caching and retries); different answers and cache states are possible. No privacy or security ranking."}
	a, b := []stage{}, []stage{}
	for i := 0; i < 5 && ctx.Err() == nil; i++ {
		if i%2 == 0 {
			a = append(a, measure(ctx, 2*time.Second, system))
			b = append(b, measure(ctx, 2*time.Second, direct))
		} else {
			b = append(b, measure(ctx, 2*time.Second, direct))
			a = append(a, measure(ctx, 2*time.Second, system))
		}
	}
	r.System, r.Direct = summarize(a), summarize(b)
	return r
}

func runDiagnostic(ctx context.Context, args []string, out, stderr io.Writer, e engine) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	var result any
	bad := func(message string) (int, bool) {
		if _, err := io.WriteString(stderr, message+"\n"+diagnosticsUsage+"\n"); err != nil {
			return 6, true
		}
		return 2, true
	}
	switch args[0] {
	case "diagnose", "health":
		if len(args) != 3 {
			return bad("Two distinct authorized targets are required.")
		}
		a, errA := target(options{timeout: 2 * time.Second}, args[1])
		b, errB := target(options{timeout: 2 * time.Second}, args[2])
		if errA != nil || errB != nil || strings.EqualFold(strings.TrimSuffix(a.url.Hostname(), "."), strings.TrimSuffix(b.url.Hostname(), ".")) {
			return bad("Invalid or identical targets.")
		}
		if args[0] == "health" {
			paths := samplePaths(ctx, netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("8.8.8.8"), bestHop, nativePing)
			result = healthResult{paths, diagnose(ctx, e, a, b)}
		} else {
			result = diagnose(ctx, e, a, b)
		}
	case "path-sample":
		if len(args) != 3 {
			return bad("Two distinct authorized numeric IPv4 addresses are required.")
		}
		a, errA := pingAddress(args[1])
		b, errB := pingAddress(args[2])
		if errA != nil || errB != nil || a == b {
			return bad("Invalid or identical IPv4 addresses.")
		}
		result = samplePaths(ctx, a, b, bestHop, nativePing)
	case "dns-rank":
		if len(args) != 2 {
			return bad("One authorized domain is required.")
		}
		name, err := publicDNSName(args[1])
		if err != nil {
			return bad("Invalid or local domain; enter a public non-sensitive name.")
		}
		result = publicDNSRanking(ctx, e, name)
	case "latency", "monitor", "udp-echo":
		if len(args) != 2 {
			return bad("One authorized numeric endpoint is required.")
		}
		endpoint, err := literalEndpoint(args[1])
		if err != nil {
			return bad(err.Error())
		}
		count := 10
		metric := "TCP connect-and-close time"
		limitation := "Not game-protocol RTT, ICMP loss or raw packet loss. Failed connections have multiple possible causes."
		operation := tcpOperation(e, endpoint)
		if args[0] == "monitor" {
			count = 30
		}
		if args[0] == "udp-echo" {
			metric = "UDP echo operation time"
			limitation = "Authorized echo server only; nonresponses may be due to server behavior, filtering or loss in either direction. Not a game protocol."
			operation = udpOperation(e, endpoint)
		}
		result = measurementResult{metric, endpoint, limitation, sampleWindow(ctx, count, time.Second, operation)}
	case "load-test":
		if len(args) != 3 {
			return bad("A numeric latency endpoint and authorized HTTPS download URL are required.")
		}
		endpoint, err := literalEndpoint(args[1])
		o, targetErr := parseLoadTarget(args[2])
		if err != nil || targetErr != nil {
			return bad("Invalid latency or load endpoint.")
		}
		result = measureLoad(ctx, tcpOperation(e, endpoint), downloadOperation(e, o), time.Second)
	case "dns-benchmark":
		if len(args) != 3 {
			return bad("Domain and authorized numeric resolver endpoint are required.")
		}
		name, nameErr := dnsName(args[1])
		endpoint, endpointErr := literalEndpoint(args[2])
		_, port, err := net.SplitHostPort(endpoint)
		if nameErr != nil || endpointErr != nil || err != nil || port != "53" {
			return bad("Invalid domain or DNS port (must be 53).")
		}
		resolver := &net.Resolver{PreferGo: true, Dial: func(c context.Context, network, _ string) (net.Conn, error) {
			return e.dial(c, network, endpoint)
		}}
		result = compareDNS(ctx, name, endpoint, resolverOperation(net.DefaultResolver, name), resolverOperation(resolver, name))
	default:
		return 0, false
	}
	if err := json.NewEncoder(out).Encode(result); err != nil {
		return 6, true
	}
	if ctx.Err() != nil {
		return 5, true
	}
	return 0, true
}
