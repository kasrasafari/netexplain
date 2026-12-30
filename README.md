# NetExplain

[![Verify](https://github.com/kasrasafari/netexplain/actions/workflows/ci.yml/badge.svg)](https://github.com/kasrasafari/netexplain/actions/workflows/ci.yml)
[![MIT license](https://img.shields.io/badge/license-MIT-blue)](LICENSE)
[![Go 1.26.12+](https://img.shields.io/badge/Go-1.26.12%2B-00ADD8)](go.mod)
[![Windows x64](https://img.shields.io/badge/Windows-x64-0078D4)](#download)

**Understand why your connection is unstable — not just how fast it is.** A portable Windows network troubleshooter for gaming, calls, intermittent disconnects and websites that will not open. No account, install, administrator access or paid backend.

> This branch is the v1.2.0 development preview. The latest public release remains v1.0.0 until the new version is validated and approved.

## Download

[**NetExplain for Windows x64**](https://github.com/kasrasafari/netexplain/releases/latest/download/NetExplain-Windows-x64.exe) · [SHA256SUMS](https://github.com/kasrasafari/netexplain/releases/latest/download/SHA256SUMS) · [Release notes](https://github.com/kasrasafari/netexplain/releases/latest)

For the development preview, download `NetExplain-v1.2.0-Windows-x64` from a successful [Verify run on this branch](https://github.com/kasrasafari/netexplain/actions?query=branch%3Adevelopment-v5). The public v1.0.0 download below does not include preview features.

1. Download the executable and checksum manifest from the release or verified preview artifact.
2. Verify the SHA256 using the [PowerShell instructions](docs/usage.md#verify-and-open).
3. Open the executable; the dashboard runs in your existing browser over loopback. Keep the console open and use Ctrl+C to stop.

No installation, administrator access, account, Go or Python is required. The executable is unsigned. Use the private dashboard link if automatic browser launch fails.

## NetExplain Evidence Lab

**Capture the problem. Test whether a change really helped.** The recorder correlates independent numeric TCP controls, a reference DNS lookup and ICMP observations while a problem happens. Mark a real game/call interruption and find the nearest observation. The A/B/A change experiment compares the original state, one user-made change, and the restored original state on identical endpoints, separating unstable baselines, response changes, delay changes and trade-offs. Everything runs locally; no network settings are changed and no causal guarantee is claimed.

## What you can do

| Tool | What it measures |
| --- | --- |
| Incident recorder | Up to an hour of bounded background evidence, symptom grouping, personal TCP delay baseline and user incident markers |
| Verify a network change | Three reversible A/B/A measurement windows on identical targets; metric-specific support, trade-offs or insufficient evidence |
| Connection health | One-click IPv4 ICMP and repeated DNS/TCP/TLS/HTTP checks with evidence and next steps |
| Live stability monitor | Compare the selected private next hop and two IPv4 targets, live RTT, P95, variation and time-stamped response gaps |
| Gaming and calls | ICMP stability of chosen IPv4 targets; useful alongside in-game statistics |
| Website diagnosis | Compare a failing site with a control; DNS, IPv4/IPv6, TCP, TLS and HTTP evidence |
| DNS comparison | System DNS, Cloudflare, Google and Quad9, or a custom authorized resolver |
| TCP connection diagnostics | Connection establishment timings, variation and failures |
| UDP echo | Round-trip responses from an authorized echo server |
| VPN comparison | Compare two user-labeled connection states without changing network settings |
| Download-load comparison | Latency during a bounded, explicitly authorized download |
| Redacted support report | Download observations and timestamps without target addresses, domains, URLs or certificate names |

IPv4 ICMP monitoring uses the Windows IP Helper API, not a TCP latency proxy. Missing echo replies are not necessarily packet loss or an ISP fault. The original browser monitor remains a 1/5/15-minute foreground tool. The opt-in incident recorder continues in the local NetExplain process for 1, 5, 15 or 60 minutes, even if the browser closes; stop the recording or close NetExplain to end it. Data stays in memory unless explicitly exported. UDP echo requires a compatible service. Download tests are capped at 16 MiB and 12 seconds and cannot establish link saturation or upload bufferbloat. No telemetry or automatically saved history. Use only destinations you are authorized to measure.

## Build from source

With Go 1.26.12 or newer, run from the repository root in PowerShell:

```powershell
$env:CGO_ENABLED = '0'
go build -buildvcs=false -trimpath -ldflags="-s -w" -o NetExplain-Windows-x64.exe .
.\NetExplain-Windows-x64.exe --version
.\NetExplain-Windows-x64.exe
```

The existing CLI is available, for example:

```powershell
.\NetExplain-Windows-x64.exe check example.com --verbose
.\NetExplain-Windows-x64.exe menu
```

## Repository

```text
main.go                  Executable entry point
internal/netexplain/     Application, tests and embedded dashboard
docs/                    Usage, architecture, design and security
scripts/                 Build and security checks
.github/workflows/       Continuous integration
```

- [Usage and CLI reference](docs/usage.md)
- [Architecture and JSON format](docs/architecture.md)
- [Design and measurement methodology](docs/design.md)
- [Testing and release checks](docs/testing.md)
- [Security](SECURITY.md) · [Threat model](docs/threat-model.md) · [Benchmarks](docs/benchmarks.md)
- [Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md)

Windows x64 is the supported release target. The published v1.0.0 artifact passed native hosted Windows tests, including its dashboard API. The v1.2.0 preview adds native cross-layer recorder and a three-window browser verification on loopback. Physical Windows Explorer double-click and diagnostic accuracy under real ISP/VPN/game incidents require separate validation.

Created by **Kasra Sharj Safari**. [MIT License](LICENSE).
