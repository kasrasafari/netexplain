# NetExplain

[![Verify](https://github.com/kasrasafari/netexplain/actions/workflows/ci.yml/badge.svg)](https://github.com/kasrasafari/netexplain/actions/workflows/ci.yml)
[![MIT license](https://img.shields.io/badge/license-MIT-blue)](LICENSE)
[![Go 1.26.12+](https://img.shields.io/badge/Go-1.26.12%2B-00ADD8)](go.mod)
[![Windows x64](https://img.shields.io/badge/Windows-x64-0078D4)](#download)

A lightweight, local-first Windows network troubleshooter. NetExplain pairs bounded measurements with evidence and suggested next steps, instead of treating every network failure as the same error.

## Download

[**NetExplain for Windows x64**](https://github.com/kasrasafari/netexplain/releases/latest/download/NetExplain-Windows-x64.exe) · [SHA256SUMS](https://github.com/kasrasafari/netexplain/releases/latest/download/SHA256SUMS) · [Release notes](https://github.com/kasrasafari/netexplain/releases/latest)

1. Download the executable and checksum manifest from the release.
2. Verify the SHA256 using the [PowerShell instructions](docs/usage.md#verify-and-open).
3. Open the executable; the dashboard runs in your existing browser over loopback. Keep the console open and use Ctrl+C to stop.

No installation, administrator access, account, Go or Python is required. The executable is unsigned. Use the private dashboard link if automatic browser launch fails.

## Features

| Tool | What it measures |
| --- | --- |
| Website diagnosis | Compare a failing site with a control; DNS, IPv4/IPv6, TCP, TLS and HTTP evidence |
| DNS comparison | System resolver versus a user-selected resolver |
| Connection stability | TCP connection timings, variation, failures, finite monitoring |
| UDP echo | Round-trip responses from an authorized echo server |
| VPN comparison | Compare two user-labeled connection states without changing network settings |
| Download-load comparison | Latency during a bounded, explicitly authorized download |

UDP nonresponses are not raw packet loss or game RTT. Download tests are capped at 16 MiB and 12 seconds and cannot establish link saturation or upload bufferbloat. No telemetry or automatically saved history. Use only destinations you are authorized to measure.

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

Windows x64 is the supported release target. The published v1.0.0 artifact passed native hosted Windows tests, including its dashboard API. Physical Windows 10/11 Explorer/browser-launch testing and real-world diagnostic accuracy remain unverified.

Created by **Kasra Sharj Safari**. [MIT License](LICENSE).
