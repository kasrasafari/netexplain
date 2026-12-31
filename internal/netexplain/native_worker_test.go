package netexplain

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestNativeWorkerProtocol(t *testing.T) {
	input := strings.Join([]string{
		"",
		`{"method":"unknown","args":["a","b"]}`,
		`{"method":"probe","args":["latency","not-an-ip"]}`,
		`{"method":"recorder","args":["status","0","0"]}`,
		`{"method":"probe","args":["latency","127.0.0.1:80"],"unknown":true}`,
		`{"method":"probe","args":["latency","127.0.0.1:80"]} {}`,
	}, "\n")
	var output bytes.Buffer
	if err := nativeWorker(t.Context(), strings.NewReader(input), &output, engine{}); err != nil {
		t.Fatal(err)
	}
	d := json.NewDecoder(&output)
	for _, want := range []int{400, 400, 404, 400, 400} {
		var got nativeReply
		if err := d.Decode(&got); err != nil || got.Status != want || got.Data != nil {
			t.Fatal(got.Status, want, err)
		}
	}
	if d.More() {
		t.Fatal("unexpected response")
	}
	if err := nativeWorker(t.Context(), strings.NewReader(strings.Repeat("x", nativeMaxRequest+1)), &output, engine{}); err == nil {
		t.Fatal("oversized request accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := nativeWorker(ctx, strings.NewReader("{}"), &output, engine{}); err == nil {
		t.Fatal("canceled worker continued")
	}
}

func TestNativeWorkerInProcessDispatch(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "native.invalid" || r.Header.Get("X-NetExplain-Session") != "in-process" || r.URL.Path != "/api/probe" {
			t.Fatal("unexpected dispatch")
		}
		if _, err := w.Write([]byte(`{"answer":42}`)); err != nil {
			t.Fatal(err)
		}
	})
	got := nativeCall(t.Context(), h, []byte(`{"method":"probe","args":["x","y"]}`))
	if got.Status != 200 || string(got.Data) != `{"answer":42}` {
		t.Fatal(got)
	}
	w := &nativeWriter{}
	if _, err := w.Write(make([]byte, nativeMaxReply+1)); err == nil || w.status != 413 {
		t.Fatal("reply limit failed")
	}
}

func TestNativeCommand(t *testing.T) {
	var out bytes.Buffer
	if code := runNativeCommand(t.Context(), []string{"--version"}, strings.NewReader(""), &out, engine{}); code != 0 || !strings.Contains(out.String(), version) {
		t.Fatal(code, out.String())
	}
	for _, args := range [][]string{nil, {"desktop"}, {"dashboard"}, {"check", "example.com"}} {
		if code := runNativeCommand(t.Context(), args, strings.NewReader(""), &out, engine{}); code != 2 {
			t.Fatal(code, args)
		}
	}
	if code := runNativeCommand(t.Context(), []string{"native-worker"}, strings.NewReader(""), &out, engine{}); code != 0 {
		t.Fatal(code)
	}
}
