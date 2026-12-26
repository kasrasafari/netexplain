# Measuring NetExplain

Measure the CLI process separately from the network and the Go test harness. A fast resolver cache, TLS session setup, server load and CPU scheduling can all affect a single run.

## Linux sample

The following measurements used Linux amd64 under WSL2, an AMD Ryzen 7 5800H and Go 1.26.8. The executable was built with cgo disabled, trimmed paths, no VCS metadata and stripped symbols.

| Quantity | Observed value | Scope |
| --- | ---: | --- |
| Executable size | 5,796,002 bytes (5.53 MiB) | Linux amd64 |
| Mean peak RSS | 5.51 MiB | 20 separate version processes, 5,408–5,724 KiB per process |
| Mean peak RSS, earlier local HTTP sample | About 10.52 MiB | Separate direct process measurements, not repeated in this run |
| Target parsing | 1,404 ns/op | Median of three Go benchmark runs |
| Finding analysis | 210.8 ns/op | Synthetic timeout report |
| JSON encoding | 1,459 ns/op | Synthetic report sent to a discard writer |
| Terminal rendering | 1,406 ns/op | Same report, verbose output |
| In-memory HTTP | 40.72 µs/op | Go HTTP server over net.Pipe, no TCP or process startup |

The process measurements are workload-specific observations. The earlier HTTP sample lacks a recorded sample count and is context only. Neither sample is a portable memory ceiling. Memory varies with OS, certificate chains, address sets and output.

## Reproduce

From the checkout root with Go, GNU Make and GNU time installed on Linux, run:

```bash
make build
wc -c < .local/bin/netexplain
for i in {1..20}; do
  /usr/bin/time -f '%M' .local/bin/netexplain version >/dev/null
done 2> .local/reports/startup-rss-kib.txt
awk '{sum += $1} END {print sum / NR / 1024, "MiB"}' .local/reports/startup-rss-kib.txt
make benchmark
```

Check that all 20 samples succeeded and contain only numeric KiB values. To profile a service you control, repeat the direct measurement with `check http://127.0.0.1:8080 --json` in place of `version` while the service is running. Record status, workload, build flags and run count.

The Linux resident-memory benchmark uses GNU time to launch the CLI and reports the mean and maximum of individual process peaks. Measuring a process forked directly by a large Go harness can include pre-exec memory and overstate the program's footprint. Do not compare those older high-water marks to direct process measurements.

For CPU and elapsed time, GNU time supports `-f 'wall=%e user=%U system=%S peak_kib=%M'`. Its short-duration resolution is limited. The executable benchmark includes process launch, a local request and JSON validation. Its allocation counts cover the harness. Its CPU metric covers the child. The CLI's own duration excludes launch and output, while individual stage durations can overlap. Never subtract unrelated timings to estimate network latency.
