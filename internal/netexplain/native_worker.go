package netexplain

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
)

const nativeMaxRequest = 9216
const nativeMaxReply = 4 << 20

type nativeRequest struct {
	Method string   `json:"method"`
	Args   []string `json:"args"`
}

type nativeReply struct {
	Status int             `json:"status"`
	Data   json.RawMessage `json:"data,omitempty"`
}

type nativeWriter struct {
	header http.Header
	body   bytes.Buffer
	status int
}

func (w *nativeWriter) Header() http.Header { return w.header }

func (w *nativeWriter) WriteHeader(status int) { w.status = status }

func (w *nativeWriter) Write(p []byte) (int, error) {
	if w.body.Len()+len(p) > nativeMaxReply {
		w.status = http.StatusRequestEntityTooLarge
		return 0, errors.New("native reply limit")
	}
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.body.Write(p)
}

// nativeCall dispatches only two fixed routes against an in-process handler.
// There is no HTTP listener, user-controlled method, path, host or header.
func nativeCall(ctx context.Context, h http.Handler, line []byte) nativeReply {
	bad := nativeReply{Status: http.StatusBadRequest}
	var r nativeRequest
	d := json.NewDecoder(bytes.NewReader(line))
	d.DisallowUnknownFields()
	if err := d.Decode(&r); err != nil || d.Decode(new(any)) != io.EOF {
		return bad
	}
	if len(r.Args) < 2 || len(r.Args) > 4 {
		return bad
	}
	var path string
	switch r.Method {
	case "probe":
		path = "/api/probe"
	case "recorder":
		path = "/api/recorder"
	default:
		return bad
	}
	payload, err := json.Marshal(r.Args)
	if err != nil || len(payload) > nativeMaxRequest {
		return bad
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://native.invalid"+path, bytes.NewReader(payload))
	if err != nil {
		return bad
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://native.invalid")
	req.Header.Set("X-NetExplain-Session", "in-process")
	w := &nativeWriter{header: make(http.Header)}
	h.ServeHTTP(w, req)
	reply := nativeReply{Status: w.status}
	if w.status == http.StatusOK && json.Valid(w.body.Bytes()) {
		reply.Data = w.body.Bytes()
	} else if w.status == http.StatusOK {
		reply.Status = http.StatusInternalServerError
	}
	return reply
}

// A desktop parent owns the redirected input/output handles. EOF cancels
// recording; at most one synchronous diagnostic is processed at a time.
func nativeWorker(parent context.Context, in io.Reader, out io.Writer, e engine) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	h := dashboardHandlerWithRecorder(ctx, "native.invalid", "in-process", e, nil)
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 4096), nativeMaxRequest)
	writer := json.NewEncoder(out)
	for scanner.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line := scanner.Bytes()
		if strings.TrimSpace(string(line)) == "" {
			continue
		}
		if err := writer.Encode(nativeCall(ctx, h, line)); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func runNativeCommand(ctx context.Context, args []string, in io.Reader, out io.Writer, e engine) int {
	if len(args) == 1 && args[0] == "--version" {
		if _, err := fmt.Fprintln(out, "NetExplain", version); err != nil {
			return 6
		}
		return 0
	}
	if len(args) != 1 || args[0] != "native-worker" {
		return 2
	}
	if err := nativeWorker(ctx, in, out, e); err != nil {
		return 1
	}
	return 0
}

// NativeMain is the private worker executable entry point. It cannot launch
// a browser or expose a dashboard listener, including without arguments.
func NativeMain() {
	d := net.Dialer{}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := runNativeCommand(ctx, os.Args[1:], os.Stdin, os.Stdout, engine{net.DefaultResolver.LookupNetIP, d.DialContext, nil})
	stop()
	os.Exit(code)
}
