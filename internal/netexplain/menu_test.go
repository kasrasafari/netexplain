package netexplain

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMenuSelection(t *testing.T) {
	for _, tc := range []struct {
		args     []string
		terminal bool
		want     bool
	}{
		{nil, true, true},
		{nil, false, false},
		{[]string{"menu"}, true, true},
		{[]string{"menu"}, false, false},
		{[]string{"check", "example.test"}, true, false},
		{[]string{"--help"}, true, false},
	} {
		if got := menuRequested(tc.args, tc.terminal); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}

func TestMenuWorkflow(t *testing.T) {
	s := newFixture(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(204)
	}), true)
	e := engine{dial: s.dial}
	for _, color := range []bool{false, true} {
		var out bytes.Buffer
		input := "bad\n11\n10\n0s\n10\n1s\n10\n\n1\n\n2\nhttps://user:pass@example.test\n"
		// A target ending in 09 must not be mistaken for an export menu choice.
		target := s.URL + "/09"
		for _, option := range []string{"01", "02", "03", "04", "05", "06", "07", "08"} {
			input += option + "\n" + target + "\n"
		}
		for _, answer := range []string{"no", "YES", "YES"} {
			input += "09\n" + target + "\n" + answer + "\n"
		}
		input += "00\n"
		saved := 0
		code := menu(t.Context(), strings.NewReader(input), &out, color, e, func(r report) (string, error) {
			if r.Status != "PASS" || r.Schema != 1 {
				t.Fatal(r)
			}
			saved++
			if saved == 2 {
				return "", io.ErrClosedPipe
			}
			return "test-report.json", nil
		})
		if code != 0 || saved != 2 || strings.Contains(out.String(), "user:pass") {
			t.Fatal(code, saved, out.String())
		}
		for _, want := range []string{"Invalid option", "Invalid timeout", "Timeout updated: 1s", "Invalid target", "DNS:", "TCP:", "TLS:", "HTTP:", "Report not saved.", "Saved: test-report.json", "Could not save report.", "Goodbye"} {
			if !strings.Contains(out.String(), want) {
				t.Fatal(want)
			}
		}
		if strings.Contains(out.String(), "\033[") != color {
			t.Fatal("unexpected color mode")
		}
	}
}

func TestMenuInputLimits(t *testing.T) {
	for _, tc := range []struct {
		input string
		code  int
		want  string
	}{
		{"", 0, "Select an option"},
		{"10\n", 0, "Stage timeout"},
		{"1\n", 0, "Target"},
		{"9\nhttp://[::]\n", 0, "Save JSON"},
		{"\033[31m\n01\n\033[31m\n00\n", 0, "Invalid input"},
		{strings.Repeat("x", 4096) + "\n00\n", 0, "Invalid option"},
		{strings.Repeat("x", 8192) + "\n", 2, "Input too long"},
	} {
		var out bytes.Buffer
		if got := menu(t.Context(), strings.NewReader(tc.input), &out, false, engine{}, nil); got != tc.code || !strings.Contains(out.String(), tc.want) {
			t.Fatal(got, tc.want, out.String())
		}
		if strings.Contains(out.String(), "\033[") {
			t.Fatal("control sequence echoed")
		}
	}
	if code := menu(t.Context(), strings.NewReader("1\nexample.test\n"), failingWriter{}, false, engine{}, nil); code != 6 {
		t.Fatal(code)
	}
	if code := menu(t.Context(), strings.NewReader("1\nexample.test\n"), new(partialWriter), false, engine{}, nil); code != 6 {
		t.Fatal(code)
	}
}

func TestFocusedReport(t *testing.T) {
	r := newReport()
	r.Status = "PASS"
	r.V4 = family{Status: "PASS", Attempts: []attempt{{
		Address: "192.0.2.1", Method: "HEAD", Code: 302, Location: "https://example.test",
		Cert: &certificate{Version: "TLS 1.3", Subject: "example.test", Trusted: true},
	}}}
	r.add("TEST", "info", "Observed", "evidence", "possible", "Review")
	for option, want := range map[string]string{"2": "DNS:", "3": "TCP:", "4": "Subject example.test", "5": "Redirect origin https://example.test"} {
		var out bytes.Buffer
		m := &menuOutput{w: &out}
		renderFocus(m, r, option)
		if m.err != nil || !strings.Contains(out.String(), want) || !strings.Contains(out.String(), "Observed Review") {
			t.Fatal(option, m.err, out.String())
		}
	}
}

func TestMenuSaveReport(t *testing.T) {
	dir := t.TempDir()
	r := newReport()
	first, err := saveReport(dir, r)
	if err != nil {
		t.Fatal(err)
	}
	second, err := saveReport(dir, r)
	if err != nil || first == second {
		t.Fatal(first, second, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer checkClose(t, root)
	raw, err := root.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	var decoded report
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded.Schema != 1 || decoded.Version != version {
		t.Fatal(decoded, err)
	}
	if _, err := saveReport(filepath.Join(dir, "missing"), r); err == nil {
		t.Fatal("unexpected save success")
	}
}

type menuShortWriter struct{}

func (menuShortWriter) Write([]byte) (int, error) { return 0, nil }

func TestMenuShortWrites(t *testing.T) {
	m := &menuOutput{w: menuShortWriter{}}
	if _, err := m.Write([]byte("test")); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal(err)
	}
	if _, err := m.Write([]byte("again")); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal(err)
	}
}
