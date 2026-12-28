package main

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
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
		endpoint := net.JoinHostPort(ips[0].Unmap().String(), o.port)
		transport := &http.Transport{
			DialContext: func(c context.Context, _, _ string) (net.Conn, error) {
				return e.dial(c, "tcp", endpoint)
			},
			TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: e.roots},
			DisableKeepAlives:      true,
			DisableCompression:     true,
			MaxResponseHeaderBytes: 32 * 1024,
		}
		defer transport.CloseIdleConnections()
		client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.url.String(), nil)
		if err != nil {
			return 0, err
		}
		req.Header.Set("Range", "bytes=0-16777215")
		res, err := client.Do(req)
		if err != nil {
			return 0, err
		}
		defer func() { result = errors.Join(result, res.Body.Close()) }()
		if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusPartialContent {
			return 0, errors.New("load endpoint did not return a download")
		}
		started()
		return io.CopyN(io.Discard, res.Body, loadByteLimit)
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
		if errors.Is(err, io.EOF) {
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
