package netexplain

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

//go:embed dashboard/index.html dashboard/style.css dashboard/logic.js dashboard/app.js
var dashboardAssets embed.FS

func dashboardHandler(host, session string, e engine) http.Handler {
	return dashboardHandlerWithRecorder(context.Background(), host, session, e, nil)
}

func dashboardHandlerWithRecorder(ctx context.Context, host, session string, e engine, sample func(context.Context, evidencePlan) evidenceRound) http.Handler {
	busy := make(chan struct{}, 1)
	var lastPathSample time.Time // Accessed only while holding busy.
	if sample == nil {
		sample = func(c context.Context, p evidencePlan) evidenceRound { return measureEvidence(c, e, p) }
	}
	recorder := &evidenceRecorder{
		parent: ctx, busy: busy, sample: sample, interval: 3 * time.Second,
		admit:    func() bool { return time.Since(lastPathSample) >= 3*time.Second },
		finished: func() { lastPathSample = time.Now() },
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		if r.Host != host || r.URL.RawQuery != "" {
			http.Error(w, "Invalid host or query", http.StatusForbidden)
			return
		}
		if r.URL.Path == "/api/probe" || r.URL.Path == "/api/recorder" {
			if r.Method != http.MethodPost || r.Header.Get("Origin") != "http://"+host || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-NetExplain-Session")), []byte(session)) != 1 {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			if r.Header.Get("Content-Type") != "application/json" {
				http.Error(w, "Expected JSON", http.StatusUnsupportedMediaType)
				return
			}
			if r.URL.Path == "/api/recorder" {
				recorder.serve(w, r)
				return
			}
			select {
			case busy <- struct{}{}:
				defer func() { <-busy }()
			default:
				http.Error(w, "Another diagnostic is active", http.StatusConflict)
				return
			}
			var args []string
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 9216))
			if err := decoder.Decode(&args); err != nil || len(args) < 2 || len(args) > 3 || decoder.Decode(new(any)) != io.EOF {
				http.Error(w, "Invalid diagnostic request", http.StatusBadRequest)
				return
			}
			pathProbe := args[0] == "path-sample" || args[0] == "health"
			if pathProbe && time.Since(lastPathSample) < 3*time.Second {
				http.Error(w, "Wait before starting another path measurement", http.StatusTooManyRequests)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 100*time.Second)
			defer cancel()
			var output, stderr bytes.Buffer
			code, handled := runDiagnostic(ctx, args, &output, &stderr, e)
			if pathProbe && handled && code != 2 {
				lastPathSample = time.Now()
			}
			if !handled || code == 2 {
				http.Error(w, "Invalid diagnostic or endpoint", http.StatusBadRequest)
				return
			}
			if code != 0 {
				http.Error(w, "Diagnostic interrupted", http.StatusServiceUnavailable)
				return
			}
			h.Set("Content-Type", "application/json")
			if _, err := output.WriteTo(w); err != nil {
				return // Client disconnected; no result is persisted.
			}
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var name, media string
		switch r.URL.Path {
		case "/":
			name, media = "index.html", "text/html; charset=utf-8"
		case "/style.css":
			name, media = "style.css", "text/css; charset=utf-8"
		case "/logic.js":
			name, media = "logic.js", "text/javascript; charset=utf-8"
		case "/app.js":
			name, media = "app.js", "text/javascript; charset=utf-8"
		default:
			http.NotFound(w, r)
			return
		}
		data, err := dashboardAssets.ReadFile("dashboard/" + name)
		if err != nil {
			http.Error(w, "Asset unavailable", http.StatusInternalServerError)
			return
		}
		h.Set("Content-Type", media)
		if _, err := w.Write(data); err != nil {
			return // Client disconnected.
		}
	})
}

func serveDashboard(ctx context.Context, out io.Writer, e engine) error {
	return serveDashboardWith(ctx, out, e, nil)
}

func serveDashboardWith(ctx context.Context, out io.Writer, e engine, launch func(string) error) error {
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return err
	}
	session := hex.EncodeToString(secret[:])
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	host := listener.Addr().String()
	server := &http.Server{
		Handler: dashboardHandlerWithRecorder(ctx, host, session, e, nil), ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout: 5 * time.Second, WriteTimeout: 110 * time.Second, IdleTimeout: 15 * time.Second,
		MaxHeaderBytes: 8192, BaseContext: func(net.Listener) context.Context { return ctx },
	}
	if _, err := fmt.Fprintf(out, "Open this private local dashboard link in your browser (do not share):\nhttp://%s/#%s\nPress Ctrl+C to stop.\n", host, session); err != nil {
		return errors.Join(err, listener.Close())
	}
	if launch != nil {
		if err := launch("http://" + host + "/#" + session); err != nil {
			if _, writeErr := fmt.Fprintln(out, "Automatic browser launch failed. Open the private link above manually."); writeErr != nil {
				return errors.Join(writeErr, listener.Close())
			}
		}
	}
	stop := context.AfterFunc(ctx, func() {
		// Close unblocks Serve and cancels all active HTTP request contexts.
		// Errors on shutdown cannot be sent to disconnected clients.
		_ = server.Close()
	})
	defer stop()
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
