package netexplain

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestDashboardBoundary(t *testing.T) {
	const host = "127.0.0.1:12345"
	const session = "test-session"
	e := engine{lookup: func(context.Context, string, string) ([]netip.Addr, error) {
		return nil, io.ErrClosedPipe
	}}
	h := dashboardHandler(host, session, e)
	for _, tc := range []struct {
		method, path, authority, origin, credential, media, body string
		status                                                   int
	}{
		{"GET", "/", host, "", "", "", "", 200},
		{"GET", "/style.css", host, "", "", "", "", 200},
		{"GET", "/app.js", host, "", "", "", "", 200},
		{"GET", "/logic.js", host, "", "", "", "", 200},
		{"GET", "/missing", host, "", "", "", "", 404},
		{"GET", "/", "attacker.test", "", "", "", "", 403},
		{"GET", "/?secret=x", host, "", "", "", "", 403},
		{"POST", "/", host, "", "", "", "", 405},
		{"GET", "/api/probe", host, "http://" + host, session, "application/json", "[]", 403},
		{"POST", "/api/probe", host, "http://attacker.test", session, "application/json", "[]", 403},
		{"POST", "/api/probe", host, "http://" + host, "wrong", "application/json", "[]", 403},
		{"POST", "/api/probe", host, "http://" + host, session, "text/plain", "[]", 415},
		{"POST", "/api/probe", host, "http://" + host, session, "application/json", "[]", 400},
		{"POST", "/api/probe", host, "http://" + host, session, "application/json", `["diagnose","a.test","b.test"] true`, 400},
		{"POST", "/api/probe", host, "http://" + host, session, "application/json", strings.Repeat("x", 10000), 400},
		{"POST", "/api/probe", host, "http://" + host, session, "application/json", `["check","a.test"]`, 400},
		{"POST", "/api/probe", host, "http://" + host, session, "application/json", `["monitor","169.254.169.254:80"]`, 400},
		{"POST", "/api/probe", host, "http://" + host, session, "application/json", `["diagnose","a.test","b.test"]`, 200},
	} {
		r := httptest.NewRequest(tc.method, "http://"+tc.authority+tc.path, strings.NewReader(tc.body))
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("X-NetExplain-Session", tc.credential)
		r.Header.Set("Content-Type", tc.media)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Fatal(tc.path, tc.status, w.Code, w.Body.String())
		}
		if tc.path == "/api/probe" && tc.status == 200 {
			var result diagnosticResult
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Diagnosis.Code != "SHARED_DNS" {
				t.Fatal(result, err)
			}
		}
	}
}

func TestDashboardCancellationAndConcurrency(t *testing.T) {
	const host = "127.0.0.1:12345"
	const session = "test-session"
	started := make(chan struct{}, 1)
	e := engine{lookup: func(ctx context.Context, _, _ string) ([]netip.Addr, error) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	h := dashboardHandler(host, session, e)
	request := func(ctx context.Context) *http.Request {
		r := httptest.NewRequestWithContext(ctx, http.MethodPost, "http://"+host+"/api/probe", strings.NewReader(`["diagnose","a.test","b.test"]`))
		r.Header.Set("Origin", "http://"+host)
		r.Header.Set("X-NetExplain-Session", session)
		r.Header.Set("Content-Type", "application/json")
		return r
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan int, 1)
	go func() {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, request(ctx))
		done <- w.Code
	}()
	<-started
	w := httptest.NewRecorder()
	h.ServeHTTP(w, request(t.Context()))
	if w.Code != http.StatusConflict {
		t.Fatal(w.Code)
	}
	cancel()
	if code := <-done; code != http.StatusServiceUnavailable {
		t.Fatal(code)
	}
}

// Verify the actual loopback listener, session bootstrap and shutdown rather
// than only testing the HTTP handler with in-memory requests.
type dashboardOutput chan string

func (d dashboardOutput) Write(p []byte) (int, error) {
	d <- string(p)
	return len(p), nil
}

func TestDashboardNativeSession(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ready := make(dashboardOutput, 1)
	done := make(chan error, 1)
	go func() { done <- serveDashboard(ctx, ready, engine{}) }()
	var link string
	select {
	case message := <-ready:
		lines := strings.Split(message, "\n")
		if len(lines) < 3 {
			t.Fatal("missing dashboard bootstrap")
		}
		link = lines[1]
	case err := <-done:
		t.Fatal("dashboard listener failed", err)
	case <-time.After(5 * time.Second):
		t.Fatal("dashboard listener did not start")
	}
	u, err := url.Parse(link)
	if err != nil || u.Hostname() != "127.0.0.1" || len(u.Fragment) != 64 || u.Scheme != "http" {
		t.Fatal("invalid private session URL")
	}
	secret := u.Fragment
	u.Fragment = ""
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal("dashboard request failed")
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 65536))
	checkClose(t, res.Body)
	if err != nil || res.StatusCode != 200 || !strings.Contains(string(body), "NetExplain") || strings.Contains(string(body), secret) {
		t.Fatal("invalid dashboard page")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal("dashboard shutdown failed", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("dashboard shutdown timed out")
	}
	if err := serveDashboard(t.Context(), failingWriter{}, engine{}); err == nil {
		t.Fatal("expected bootstrap output failure")
	}
}

func TestDashboardPathRate(t *testing.T) {
	const host = "127.0.0.1:12345"
	const session = "test-session"
	h := dashboardHandler(host, session, engine{})
	send := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "http://"+host+"/api/probe", strings.NewReader(body))
		r.Header.Set("Origin", "http://"+host)
		r.Header.Set("X-NetExplain-Session", session)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := send(`["path-sample","169.254.169.254","127.0.0.1"]`); w.Code != http.StatusBadRequest {
		t.Fatal(w.Code)
	}
	w := send(`["path-sample","127.0.0.1","127.0.0.2"]`)
	var sample pathSnapshot
	if err := json.Unmarshal(w.Body.Bytes(), &sample); w.Code != http.StatusOK || err != nil || sample.First != "127.0.0.1" {
		t.Fatal(w.Code, err, w.Body.String())
	}
	if w := send(`["path-sample","127.0.0.1","127.0.0.2"]`); w.Code != http.StatusTooManyRequests {
		t.Fatal(w.Code)
	}
}
