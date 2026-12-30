package netexplain

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A small external timer launches the CLI directly. Measuring the child of
// the Go benchmark process itself can include the harness's pre-exec RSS.
func BenchmarkLinuxResidentMemory(b *testing.B) {
	if os.Getenv("NETEXPLAIN_BENCH_BINARY") != "1" {
		b.Skip("use make benchmark to measure the local executable")
	}
	if _, err := os.Stat("/usr/bin/time"); err != nil {
		b.Skipf("BLOCKED: GNU time unavailable: %v", err)
	}
	s := benchmarkServer(b, http.NotFoundHandler())
	command := benchmarkCommand(b, s, false)
	var sum, peak int64
	for b.Loop() {
		ctx, cancel := context.WithTimeout(b.Context(), 5*time.Second)
		child := command(ctx)
		timer := exec.CommandContext(ctx, "/usr/bin/time", "-f", "%M", "--")
		timer.Args = append(timer.Args, child.Args...)
		var output bytes.Buffer
		timer.Stderr = &output
		err := timer.Run()
		cancel()
		if err != nil {
			b.Fatal(err)
		}
		rss, err := strconv.ParseInt(strings.TrimSpace(output.String()), 10, 64)
		if err != nil || rss <= 0 {
			b.Fatalf("invalid GNU time RSS %q", output.String())
		}
		sum += rss
		peak = max(peak, rss)
	}
	b.ReportMetric(float64(sum)/float64(b.N), "mean-peak-KiB")
	b.ReportMetric(float64(peak), "max-peak-KiB")
}
