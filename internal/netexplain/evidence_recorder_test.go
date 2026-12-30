package netexplain

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testEvidenceRecorder(t *testing.T, sample func(context.Context, evidencePlan) evidenceRound) *evidenceRecorder {
	t.Helper()
	return &evidenceRecorder{parent: t.Context(), busy: make(chan struct{}, 1), sample: sample, admit: func() bool { return true }, finished: func() {}}
}

func testEvidenceObservation() evidenceRound {
	now := time.Now().UTC()
	return evidenceRound{At: now, Finished: now, TCPA: evidenceStage("PASS", 10), TCPB: evidenceStage("PASS", 10), DNS: evidenceStage("PASS", 2)}
}

func waitEvidence(t *testing.T, r *evidenceRecorder, id uint64) evidenceView {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		v, code := r.control("status", id, 0)
		if code == http.StatusOK && v.Ended != nil {
			return v
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("recorder did not finish")
	return evidenceView{}
}

func TestEvidenceRecorderLifecycle(t *testing.T) {
	p, err := parseEvidencePlan("127.0.0.1:443", "127.0.0.2:443", "trial")
	if err != nil {
		t.Fatal(err)
	}
	r := testEvidenceRecorder(t, func(context.Context, evidencePlan) evidenceRound { return testEvidenceObservation() })
	started, code := r.start(p)
	if code != http.StatusOK || started.ID == 0 || started.State != "running" {
		t.Fatal(started, code)
	}
	v := waitEvidence(t, r, started.ID)
	if v.State != "finished" || v.Count != 8 || len(v.Rounds) != 8 || len(r.busy) != 0 {
		t.Fatal(v)
	}
	delta, code := r.control("status", started.ID, 7)
	if code != http.StatusOK || delta.From != 7 || len(delta.Rounds) != 1 || delta.Count != 8 {
		t.Fatal(delta, code)
	}
	for _, tc := range []struct {
		cmd  string
		id   uint64
		from int
		want int
	}{
		{"status", 0, 0, 200}, {"status", started.ID + 1, 0, 409}, {"status", started.ID, 9, 400}, {"status", started.ID, -1, 400},
		{"mark", started.ID, 0, 409}, {"stop", started.ID, 0, 200}, {"unknown", started.ID, 0, 400},
		{"clear", started.ID, 0, 200}, {"status", 0, 0, 404},
	} {
		if _, code := r.control(tc.cmd, tc.id, tc.from); code != tc.want {
			t.Fatal(tc, code)
		}
	}
	r.admit = func() bool { return false }
	if _, code := r.start(p); code != 429 || len(r.busy) != 0 {
		t.Fatal(code)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r.parent = ctx
	if _, code := r.start(p); code != 503 {
		t.Fatal(code)
	}
}

func TestEvidenceRecorderStopAndMarkers(t *testing.T) {
	p, err := parseEvidencePlan("127.0.0.1:443", "127.0.0.2:443", "1")
	if err != nil {
		t.Fatal(err)
	}
	r := testEvidenceRecorder(t, func(ctx context.Context, _ evidencePlan) evidenceRound {
		<-ctx.Done()
		return testEvidenceObservation()
	})
	started, code := r.start(p)
	if code != 200 {
		t.Fatal(code)
	}
	if _, code := r.start(p); code != 409 {
		t.Fatal(code)
	}
	if _, code := r.control("clear", started.ID, 0); code != 409 {
		t.Fatal(code)
	}
	for range 100 {
		if _, code := r.control("mark", started.ID, 0); code != 200 {
			t.Fatal(code)
		}
	}
	if _, code := r.control("mark", started.ID, 0); code != 429 {
		t.Fatal(code)
	}
	v, code := r.control("stop", started.ID, 0)
	if code != 200 || v.State != "stopping" {
		t.Fatal(v, code)
	}
	v = waitEvidence(t, r, started.ID)
	if v.State != "stopped" || v.Count != 0 || len(v.Marks) != 100 || len(r.busy) != 0 {
		t.Fatal(v)
	}
}

func TestEvidenceRecorderHTTP(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	const host = "127.0.0.1:12345"
	const session = "test-session"
	h := dashboardHandlerWithRecorder(ctx, host, session, engine{}, func(c context.Context, _ evidencePlan) evidenceRound {
		<-c.Done()
		return testEvidenceObservation()
	})
	send := func(path, body, origin, credential, media string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "http://"+host+path, strings.NewReader(body))
		req.Header.Set("Origin", origin)
		req.Header.Set("X-NetExplain-Session", credential)
		req.Header.Set("Content-Type", media)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	post := func(body string) *httptest.ResponseRecorder {
		return send("/api/recorder", body, "http://"+host, session, "application/json")
	}
	for _, tc := range []struct {
		body string
		want int
	}{
		{`["status","0","0"]`, 404}, {`[]`, 400}, {`["status","bad","0"]`, 400}, {`["status","0","bad"]`, 400},
		{`["invalid","1"]`, 400}, {`["start","169.254.169.254:80","127.0.0.1:443","1"]`, 400},
		{`["start","127.0.0.1:443","127.0.0.2:443","61"]`, 400}, {`["status","0","0"] true`, 400},
	} {
		if w := post(tc.body); w.Code != tc.want {
			t.Fatal(tc, w.Code)
		}
	}
	if w := send("/api/recorder", `["status","0","0"]`, "http://"+host, "wrong", "application/json"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := send("/api/recorder", `["status","0","0"]`, "http://attacker.test", session, "application/json"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := send("/api/recorder", `["status","0","0"]`, "http://"+host, session, "text/plain"); w.Code != 415 {
		t.Fatal(w.Code)
	}
	start := post(`["start","127.0.0.1:443","127.0.0.2:443","1"]`)
	var v evidenceView
	if err := json.Unmarshal(start.Body.Bytes(), &v); start.Code != 200 || err != nil || v.ID == 0 {
		t.Fatal(start.Code, err, start.Body.String())
	}
	if w := send("/api/probe", `["latency","127.0.0.1:443"]`, "http://"+host, session, "application/json"); w.Code != 409 {
		t.Fatal(w.Code)
	}
	if w := post(fmt.Sprintf(`["stop","%d"]`, v.ID)); w.Code != 200 {
		t.Fatal(w.Code)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		w := post(fmt.Sprintf(`["status","%d","0"]`, v.ID))
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		if v.State == "stopped" {
			if w := post(`["start","127.0.0.1:443","127.0.0.2:443","1"]`); w.Code != 429 {
				t.Fatal(w.Code)
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("recorder did not stop")
}
