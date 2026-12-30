package netexplain

import (
	"errors"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type options struct {
	url     *url.URL
	port    string
	family  string
	timeout time.Duration
	json    bool
	verbose bool
	plain   bool
}

func parse(args []string) (options, error) {
	o := options{timeout: 5 * time.Second}
	var raw string
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") {
			if raw != "" || arg == "" {
				return o, errors.New("provide exactly one target")
			}
			raw = arg
			continue
		}
		key, value, assigned := strings.Cut(arg, "=")
		if seen[key] || assigned && key != "--timeout" {
			return o, errors.New("invalid or duplicate option")
		}
		seen[key] = true
		switch key {
		case "--json":
			o.json = true
		case "--verbose":
			o.verbose = true
		case "--no-color":
			o.plain = true
		case "--ipv4", "--ipv6":
			if o.family != "" {
				return o, errors.New("select only one address family")
			}
			o.family = key[2:]
		case "--timeout":
			if !assigned && i+1 < len(args) {
				i++
				value = args[i]
			}
			d, err := time.ParseDuration(value)
			if err != nil || d < time.Millisecond || d > time.Minute {
				return o, errors.New("timeout must be between 1ms and 1m")
			}
			o.timeout = d
		default:
			return o, errors.New("unknown option")
		}
	}
	return target(o, raw)
}

var label = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)
var numeric = regexp.MustCompile(`(?i)^(0x[0-9a-f]+|[0-9]+)$`)

func unsafeText(s string) bool {
	return !utf8.ValidString(s) || strings.IndexFunc(s, func(r rune) bool {
		return unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	}) >= 0
}

func target(o options, raw string) (options, error) {
	bad := errors.New("invalid target: use an ASCII host, IP or HTTP(S) URL without credentials or fragments")
	if len(raw) == 0 || len(raw) > 4096 || unsafeText(raw) || strings.ContainsAny(raw, "#\\") || strings.IndexFunc(raw, unicode.IsSpace) >= 0 {
		return o, bad
	}
	if ip, err := netip.ParseAddr(raw); err == nil && ip.Is6() {
		raw = "[" + raw + "]"
	}
	if !strings.HasPrefix(strings.ToLower(raw), "https://") && !strings.HasPrefix(strings.ToLower(raw), "http://") {
		if prefix, _, ok := strings.Cut(raw, "://"); ok && !strings.ContainsAny(prefix, "/?") {
			return o, bad
		}
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Host == "" || u.Opaque != "" || strings.HasSuffix(u.Host, ":") {
		return o, bad
	}
	switch u.Scheme {
	case "https":
		o.port = "443"
	case "http":
		o.port = "80"
	default:
		return o, bad
	}
	query, err := url.QueryUnescape(u.RawQuery)
	if err != nil || unsafeText(query) || unsafeText(u.Path) {
		return o, bad
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != p {
			return o, errors.New("port must be a decimal integer from 1 to 65535")
		}
		o.port = p
	}
	host := u.Hostname()
	ip, err := netip.ParseAddr(host)
	if err == nil {
		if ip.Zone() != "" || ip.Is6() != strings.HasPrefix(u.Host, "[") {
			return o, bad
		}
	} else {
		name := strings.TrimSuffix(host, ".")
		if len(name) > 253 || strings.ContainsAny(u.Host, "[]") {
			return o, bad
		}
		allNumbers := true
		for _, part := range strings.Split(name, ".") {
			if !label.MatchString(part) {
				return o, bad
			}
			allNumbers = allNumbers && numeric.MatchString(part)
		}
		if allNumbers {
			return o, bad
		}
	}
	o.url = u
	return o, nil
}

var deniedRanges = [...]netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("100.100.100.200/32"),
	netip.MustParsePrefix("168.63.129.16/32"),
	netip.MustParsePrefix("fd00:ec2::254/128"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("::/96"),
}

var carrierSpace = netip.MustParsePrefix("100.64.0.0/10")

// Permit explicit local diagnostics. DNS names may not pivot to local addresses.
func allowed(ip netip.Addr, literal bool) bool {
	if ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
		return false
	}
	if ip.IsLoopback() {
		return literal
	}
	for _, block := range deniedRanges {
		if block.Contains(ip) {
			return false
		}
	}
	return literal || !ip.IsPrivate() && !carrierSpace.Contains(ip)
}
