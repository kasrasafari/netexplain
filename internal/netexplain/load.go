package netexplain

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

const loadByteLimit = 16 * 1024 * 1024
const loadDuration = 12 * time.Second

type loadResult struct {
	Baseline   sampleSummary `json:"baseline"`
	Loaded     sampleSummary `json:"loaded"`
	Bytes      int64         `json:"download_bytes"`
	LoadMS     float64       `json:"load_duration_ms"`
	LoadStatus string        `json:"load_status"`
	Delta      *float64      `json:"median_change_ms"`
	Limitation string        `json:"limitation"`
}

// A single authorized download, pinned to a verified numeric address. No
// redirects, proxy, decompression or retries; bound both bytes and time.
func downloadOperation(e engine, o options) func(context.Context, func()) (int64, error) {
	return func(ctx context.Context, started func()) (n int64, result error) {
		ctx, cancel := context.WithTimeout(ctx, loadDuration)
		defer cancel()
		host := o.url.Hostname()
		ip, err := netip.ParseAddr(host)
		literal := err == nil
		ips := []netip.Addr{ip}
		if !literal {
			ips, err = e.lookup(ctx, "ip", host)
			if err != nil {
				return 0, err
			}
		}
		if len(ips) == 0 || len(ips) > 64 {
			return 0, errors.New("unusable address set")
		}
		for _, addr := range ips {
			if !allowed(addr, literal) {
				return 0, errors.New("load destination blocked")
			}
		}
		// Pin the peer before any request is written. Like the HTTP diagnostic,
		// use one socket rather than an HTTP client's redirect/dial machinery.
		endpoint := net.JoinHostPort(ips[0].Unmap().String(), o.port)
		conn, err := e.dial(ctx, "tcp", endpoint)
		if err != nil {
			return 0, err
		}
		if conn == nil {
			return 0, errors.New("no socket returned")
		}
		closeSocket := sync.OnceValue(conn.Close)
		defer func() {
			result = errors.Join(result, ctx.Err(), closeSocket())
		}()
		stop := context.AfterFunc(ctx, func() { _ = closeSocket() })
		defer stop()
		deadline, _ := ctx.Deadline()
		if err := conn.SetDeadline(deadline); err != nil {
			return 0, err
		}
		if o.url.Scheme == "https" {
			client := tls.Client(conn, &tls.Config{ServerName: host, RootCAs: e.roots, MinVersion: tls.VersionTLS12})
			if err := client.HandshakeContext(ctx); err != nil {
				return 0, err
			}
			conn = client
		}
		req := &http.Request{Method: http.MethodGet, URL: o.url, Host: o.url.Host, Header: make(http.Header), Close: true}
		req.Header.Set("Range", "bytes=0-16777215")
		req.Header.Set("User-Agent", "NetExplain/"+version)
		if err := req.Write(conn); err != nil {
			return 0, err
		}
		// Read at most 32 KiB while parsing headers; then allow a bounded
		// payload plus a small framing allowance for chunked responses.
		limited := &io.LimitedReader{R: conn, N: 32 * 1024}
		reader := bufio.NewReader(limited)
		res, err := http.ReadResponse(reader, req)
		if err != nil {
			return 0, err
		}
		defer func() {
			// Close the socket before closing the body so Close cannot drain
			// an untrusted, oversized response from the network.
			_ = closeSocket()
			_ = res.Body.Close()
		}()
		if res.ProtoMajor != 1 || (res.StatusCode != http.StatusOK && res.StatusCode != http.StatusPartialContent) {
			return 0, errors.New("load endpoint did not return a download")
		}
		limited.N = loadByteLimit + 32*1024
		started()
		n, err = io.CopyN(io.Discard, res.Body, loadByteLimit)
		if limited.N == 0 && n < loadByteLimit {
			return n, io.ErrUnexpectedEOF
		}
		return n, err
	}
}

func parseLoadTarget(raw string) (options, error) {
	o, err := target(options{}, raw)
	if err != nil {
		return o, err
	}
	ip, _ := netip.ParseAddr(o.url.Hostname())
	if o.url.RawQuery != "" || o.url.ForceQuery || (o.url.Scheme != "https" && !ip.IsLoopback()) {
		return options{}, errors.New("use an authorized HTTPS download URL without a query; HTTP is allowed only on loopback")
	}
	return o, nil
}

func measureLoad(ctx context.Context, probe func(context.Context) error, download func(context.Context, func()) (int64, error), interval time.Duration) loadResult {
	r := loadResult{Limitation: "Download capped at 16 MiB and 12 seconds. Observed latency during this transfer only; no proof of link saturation, upstream bufferbloat or game RTT."}
	r.Baseline = sampleWindow(ctx, 6, interval, probe)
	r.Loaded = summarize([]stage{})
	if ctx.Err() != nil {
		r.LoadStatus = "CANCELED"
		return r
	}
	loadCtx, cancel := context.WithTimeout(ctx, loadDuration)
	defer cancel()
	started, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		defer cancel()
		var start time.Time
		n, err := download(loadCtx, func() { start = time.Now(); close(started) })
		r.Bytes = n
		if !start.IsZero() {
			r.LoadMS = float64(time.Since(start)) / float64(time.Millisecond)
		}
		if loadCtx.Err() != nil {
			err = loadCtx.Err()
		} else if errors.Is(err, io.EOF) {
			err = nil
		}
		r.LoadStatus = classify(err)
	}()
	select {
	case <-started:
		r.Loaded = sampleWindow(loadCtx, 6, interval, probe)
	case <-done:
	case <-ctx.Done():
	}
	<-done
	if r.Baseline.Succeeded >= 4 && r.Loaded.Succeeded >= 4 && r.Bytes > 0 && r.LoadMS >= 3000 {
		delta := *r.Loaded.Median - *r.Baseline.Median
		r.Delta = &delta
	}
	return r
}
