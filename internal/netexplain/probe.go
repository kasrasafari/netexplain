package netexplain

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"syscall"
	"time"
)

type stage struct {
	Status string   `json:"status"`
	MS     *float64 `json:"duration_ms"`
}

type certificate struct {
	Version   string    `json:"version"`
	Cipher    string    `json:"cipher"`
	Subject   string    `json:"subject"`
	Issuer    string    `json:"issuer"`
	From      time.Time `json:"valid_from"`
	Until     time.Time `json:"valid_until"`
	Remaining int64     `json:"remaining_seconds"`
	Hostname  bool      `json:"hostname_valid"`
	Trusted   bool      `json:"verified"`
}

type attempt struct {
	Service  string       `json:"service_assessment"`
	Address  string       `json:"address"`
	TCP      stage        `json:"tcp"`
	TLS      stage        `json:"tls"`
	Cert     *certificate `json:"certificate"`
	HTTP     stage        `json:"http"`
	Method   string       `json:"method"`
	First    *float64     `json:"ttfb_ms"`
	Code     int          `json:"status_code,omitempty"`
	Protocol string       `json:"protocol,omitempty"`
	Redirect bool         `json:"redirect"`
	Location string       `json:"redirect_origin,omitempty"`
}

type family struct {
	Network   string    `json:"network_connectivity"`
	Status    string    `json:"status"`
	Addresses []string  `json:"addresses"`
	Attempts  []attempt `json:"attempts"`
}

type report struct {
	budget    time.Duration
	Schema    int       `json:"schema_version"`
	Version   string    `json:"application_version"`
	Target    string    `json:"target"`
	Timestamp time.Time `json:"timestamp"`
	Duration  float64   `json:"duration_ms"`
	Status    string    `json:"overall_status"`
	Policy    string    `json:"destination_policy"`
	DNS       stage     `json:"dns"`
	V4        family    `json:"ipv4"`
	V6        family    `json:"ipv6"`
	Findings  []finding `json:"findings"`
	Errors    []string  `json:"errors"`
}

type engine struct {
	lookup func(context.Context, string, string) ([]netip.Addr, error)
	dial   func(context.Context, string, string) (net.Conn, error)
	roots  *x509.CertPool
}

func elapsed(start time.Time) *float64 {
	ms := float64(time.Since(start)) / float64(time.Millisecond)
	return &ms
}

func classify(err error) string {
	var invalid x509.CertificateInvalidError
	var mismatch x509.HostnameError
	var trust x509.UnknownAuthorityError
	var ne net.Error
	var dns *net.DNSError
	switch {
	case err == nil:
		return "PASS"
	case errors.Is(err, context.Canceled):
		return "CANCELED"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		return "TIMEOUT"
	case errors.As(err, &mismatch):
		return "HOSTNAME_MISMATCH"
	case errors.As(err, &trust):
		return "UNTRUSTED"
	case errors.As(err, &invalid):
		if invalid.Reason == x509.Expired && invalid.Cert != nil {
			if time.Now().Before(invalid.Cert.NotBefore) {
				return "NOT_YET_VALID"
			}
			return "EXPIRED"
		}
		return "INVALID_CERTIFICATE"
	case errors.Is(err, syscall.EPERM), errors.Is(err, syscall.EACCES):
		return "PERMISSION_DENIED"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "REFUSED"
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH):
		return "UNREACHABLE"
	case errors.Is(err, syscall.EAFNOSUPPORT), errors.Is(err, syscall.EADDRNOTAVAIL):
		return "LOCAL_UNAVAILABLE"
	case errors.As(err, &dns):
		if dns.IsNotFound {
			return "NOT_FOUND"
		}
		if dns.IsTemporary {
			return "TEMPORARY"
		}
		return "RESOLUTION_FAILED"
	default:
		return "FAILED"
	}
}

func measure(ctx context.Context, d time.Duration, fn func(context.Context) error) stage {
	start := time.Now()
	child, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	if err := child.Err(); err != nil {
		return stage{Status: classify(err)}
	}
	err := fn(child)
	if child.Err() != nil {
		err = child.Err()
	}
	return stage{classify(err), elapsed(start)}
}

func (e engine) check(parent context.Context, o options) report {
	start := time.Now()
	ctx, cancel := context.WithTimeout(parent, 5*o.timeout)
	defer cancel()
	r := newReport()
	r.Timestamp = start.UTC()
	r.budget = o.timeout
	r.Target = o.url.Scheme + "://" + o.url.Host
	host := o.url.Hostname()
	ip, err := netip.ParseAddr(host)
	literal := err == nil
	ips := []netip.Addr{ip}
	if !literal {
		r.DNS = measure(ctx, o.timeout, func(c context.Context) error {
			var err error
			ips, err = e.lookup(c, "ip", host)
			return err
		})
		if r.DNS.Status != "PASS" {
			ips = nil
		} else if len(ips) == 0 {
			r.DNS.Status = "NO_ADDRESSES"
		} else if len(ips) > 64 {
			r.DNS.Status = "ADDRESS_LIMIT"
			ips = nil
		}
	}
	seen := make(map[netip.Addr]bool)
	for _, addr := range ips {
		if !allowed(addr, literal) {
			r.Policy = "POLICY_BLOCKED"
			break
		}
		addr = addr.Unmap()
		if seen[addr] {
			continue
		}
		seen[addr] = true
		f := &r.V6
		if addr.Is4() {
			f = &r.V4
		}
		f.Addresses = append(f.Addresses, addr.String())
	}
	if r.Policy != "POLICY_BLOCKED" && (r.DNS.Status == "PASS" || r.DNS.Status == "SKIPPED") {
		r.Policy = "PASS"
		done := make(chan struct{}, 2)
		pending := 0
		for i, f := range []*family{&r.V4, &r.V6} {
			if o.family != "" && o.family != []string{"ipv4", "ipv6"}[i] {
				f.Status = "EXCLUDED"
				continue
			}
			if len(f.Addresses) == 0 {
				f.Status = "MISSING"
				continue
			}
			go func() {
				e.connect(ctx, o, f)
				done <- struct{}{}
			}()
			pending++
		}
		for range pending {
			<-done
		}
	}
	r.analyze()
	if parent.Err() == context.Canceled && r.Status != "CANCELED" {
		r.Status = "CANCELED"
		r.add("CANCELED", "error", "Check canceled.", "The parent context was canceled.",
			"The check was interrupted.", "Run again if needed.")
	}
	r.Duration = *elapsed(start)
	return r
}

const maxFamilyAddresses = 3

func (e engine) connect(ctx context.Context, o options, f *family) {
	for _, ip := range f.Addresses[:min(maxFamilyAddresses, len(f.Addresses))] {
		if err := ctx.Err(); err != nil {
			f.Status = classify(err)
			return
		}
		a := e.request(ctx, o, ip, "HEAD")
		f.record(a)
		if a.TCP.Status == "CANCELED" || a.TCP.Status == "PERMISSION_DENIED" {
			return
		}
		if a.TCP.Status != "PASS" {
			continue
		}
		// Never hide a TLS failure by selecting another certificate.
		if a.TLS.Status != "SKIPPED" && a.TLS.Status != "PASS" {
			return
		}
		if a.HTTP.Status != "PASS" {
			if a.HTTP.Status == "CANCELED" || a.First != nil {
				return
			}
			continue
		}
		if a.Code == 405 || a.Code == 501 {
			if err := ctx.Err(); err != nil {
				f.Status = classify(err)
				return
			}
			f.record(e.request(ctx, o, ip, "GET"))
		}
		return
	}
}

func (f *family) record(a attempt) {
	a.Service = assess(a.Code)
	f.Attempts = append(f.Attempts, a)
	if a.TCP.Status == "PASS" {
		f.Network = "PASS"
	} else if f.Network != "PASS" {
		f.Network = a.TCP.Status
	}
	for _, step := range []stage{a.TCP, a.TLS, a.HTTP} {
		if step.Status != "SKIPPED" {
			f.Status = step.Status
		}
	}
}

func (e engine) request(ctx context.Context, o options, ip, method string) (a attempt) {
	a = attempt{Address: ip, Method: method}
	a.TLS.Status, a.HTTP.Status = "SKIPPED", "SKIPPED"
	var conn net.Conn
	a.TCP = measure(ctx, o.timeout, func(c context.Context) error {
		var err error
		conn, err = e.dial(c, "tcp", net.JoinHostPort(ip, o.port))
		return err
	})
	var closeSocket func() error
	if conn != nil {
		// Always close the underlying socket, even after TLS wraps it. Cancellation
		// can close it early, so share exactly one close and its result.
		closeSocket = sync.OnceValue(conn.Close)
		defer func() {
			if err := closeSocket(); err != nil && a.HTTP.Status == "PASS" {
				a.HTTP.Status = "CLEANUP_FAILED"
			}
			// A prior transport error takes precedence over a secondary close error.
		}()
	}
	if conn == nil && a.TCP.Status == "PASS" {
		a.TCP.Status = "FAILED"
	}
	if a.TCP.Status != "PASS" {
		return a
	}
	if o.url.Scheme == "https" {
		host := o.url.Hostname()
		client := tls.Client(conn, &tls.Config{ServerName: host, RootCAs: e.roots, MinVersion: tls.VersionTLS12})
		a.TLS = measure(ctx, o.timeout, func(c context.Context) error {
			err := client.HandshakeContext(c)
			var failure *tls.CertificateVerificationError
			if errors.As(err, &failure) && len(failure.UnverifiedCertificates) > 0 {
				a.Cert = describe(failure.UnverifiedCertificates[0], host)
			}
			return err
		})
		if a.TLS.Status != "PASS" {
			return a
		}
		state := client.ConnectionState()
		a.Cert = describe(state.PeerCertificates[0], host)
		a.Cert.Trusted = true
		a.Cert.Version = tls.VersionName(state.Version)
		a.Cert.Cipher = tls.CipherSuiteName(state.CipherSuite)
		conn = client
	}
	a.HTTP = measure(ctx, o.timeout, func(c context.Context) error {
		return a.exchange(c, conn, closeSocket, o)
	})
	return a
}

func describe(cert *x509.Certificate, host string) *certificate {
	return &certificate{
		Subject: safe(cert.Subject.String()), Issuer: safe(cert.Issuer.String()),
		From: cert.NotBefore, Until: cert.NotAfter, Hostname: cert.VerifyHostname(host) == nil,
		Remaining: int64(time.Until(cert.NotAfter).Seconds()),
	}
}

// Use the connected socket once. The limit covers all intermediate headers.
func (a *attempt) exchange(ctx context.Context, conn net.Conn, closeSocket func() error, o options) (result error) {
	deadline, ok := ctx.Deadline()
	if !ok {
		return errors.New("HTTP exchange requires a deadline")
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	var interruptErr error
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(done)
		if err := conn.SetDeadline(time.Now()); err != nil {
			// A failed deadline update must not leave a blocked read or write.
			interruptErr = errors.Join(err, closeSocket())
		}
	})
	defer func() {
		if !stop() {
			<-done
			result = errors.Join(result, ctx.Err(), interruptErr)
		}
	}()
	req, err := http.NewRequestWithContext(ctx, a.Method, o.url.String(), nil)
	if err != nil {
		return err
	}
	req.Close = true
	req.Header.Set("User-Agent", "NetExplain/"+version)
	if a.Method == "GET" {
		req.Header.Set("Range", "bytes=0-0")
	}
	start := time.Now()
	if err := req.Write(conn); err != nil {
		return err
	}
	// We only parse headers. HEAD framing gives even a ranged GET a
	// zero-length response body, so Close cannot drain an untrusted stream.
	headerRequest := &http.Request{Method: http.MethodHead}
	reader := bufio.NewReader(io.LimitReader(conn, 32768))
	if _, err := reader.Peek(1); err != nil {
		return err
	}
	a.First = elapsed(start)
	for range 5 {
		resp, err := http.ReadResponse(reader, headerRequest)
		if err != nil {
			return err
		}
		if err := resp.Body.Close(); err != nil {
			return err
		}
		if resp.StatusCode < 100 || resp.StatusCode > 599 || resp.ProtoMajor != 1 {
			return errors.New("invalid HTTP response")
		}
		if resp.StatusCode < 200 && resp.StatusCode != 101 {
			continue
		}
		a.Code = resp.StatusCode
		a.Protocol = "HTTP/" + strconv.Itoa(resp.ProtoMajor) + "." + strconv.Itoa(resp.ProtoMinor)
		if loc := resp.Header.Get("Location"); loc != "" && assess(a.Code) == "REDIRECT" {
			a.Redirect = true
			if dest, err := o.url.Parse(loc); err == nil && dest.User == nil {
				if valid, err := target(options{}, dest.String()); err == nil {
					a.Location = valid.url.Scheme + "://" + valid.url.Host
				}
			}
		}
		return nil
	}
	return errors.New("too many interim responses")
}
