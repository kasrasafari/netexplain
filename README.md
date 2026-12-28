# NetExplain

[![Verify](https://github.com/kasrasafari/netexplain/actions/workflows/ci.yml/badge.svg)](https://github.com/kasrasafari/netexplain/actions/workflows/ci.yml)
[![MIT license](https://img.shields.io/badge/license-MIT-blue)](LICENSE)
[![Go 1.26.12+](https://img.shields.io/badge/Go-1.26.12%2B-00ADD8)](go.mod)
[![Build targets](https://img.shields.io/badge/targets-Linux%20%7C%20Windows%20%7C%20macOS-475569)](#platforms)

NetExplain is a local-first network diagnostic CLI. Give it one HTTP or HTTPS destination and it shows how far the request got, which stage took time, and what to check next.

```sh
netexplain check https://example.com --verbose
```

A browser may show the same error page for a missing DNS record, a closed port, and an expired certificate. NetExplain records evidence for each stage. If the server responds with HTTP 500, the connection worked and the service returned an error. You can see both results.

## NetExplain 3 development preview

This branch is experimental. Existing public releases are unchanged. Build the branch with the supported Go toolchain (`go build .`), then run `netexplain dashboard` and open the private local URL printed by the program. Keep the terminal open; Ctrl+C stops the local service. The dashboard runs only on loopback and requires a per-session credential for probes. It is not yet a native desktop window.

The new dashboard includes paired website troubleshooting, DNS resolver comparison, TCP connection timing, authorized UDP echo, finite monitoring, VPN comparison, and manual/automatic download-load comparisons. The automatic test needs an authorized download URL, consumes at most 16 MiB of payload within 12 seconds, and does not claim link saturation. The app does not configure networking or infer raw packet loss from TCP errors. Use only endpoints you are authorized to measure. See [development methodology and remaining gates](docs/v3-development.md).

**Download preview:** open the [development Verify workflow](https://github.com/kasrasafari/netexplain/actions?query=branch%3Adevelopment-v3), select a successful run and download `NetExplain-v3-Windows-x64` from Artifacts. Sign in if necessary. Unzip, verify the executable against `SHA256SUMS`, then double-click to open the local dashboard. The executable is unsigned. Artifacts expire after 30 days; this is not a permanent public release.

## What you can investigate

- Compare IPv4 and IPv6 when a site works from one environment but times out in another.
- Identify a slow resolver, TCP handshake, TLS negotiation or HTTP response.
- Check certificate identity, issuer, expiration and negotiated TLS settings before a deployment.
- Collect JSON for a support case without copying query strings, cookies or response bodies.

| Question | Tool to reach for |
| --- | --- |
| Where did this web request stop, and what should I investigate? | NetExplain combines timings, per-address outcomes and findings. |
| What does a particular DNS server return for this record type? | Use dig for a direct DNS query. NetExplain uses the local resolver. |
| How does a specific method, header, proxy or redirect chain behave? | curl gives finer request control. NetExplain uses direct, bounded requests. |
| What certificates did the peer send and how does negotiation change with different parameters? | OpenSSL s_client provides a detailed TLS session view. |
| Which network hops are involved? | Use a path diagnostic such as traceroute or mtr. NetExplain checks the endpoint. |

## Download and open the interactive menu

Download the executable for your platform and `SHA256SUMS` from the
[release page](https://github.com/kasrasafari/netexplain/releases). Compare the executable's SHA256 with the published manifest before running it.

For the existing v0.2.0 release, double-click the executable from File Explorer to open the console menu. The v3 preview opens the local graphical dashboard instead, with a console to stop the service. Run `netexplain menu` explicitly to choose the terminal interface. On Linux and macOS, make the binary executable and use `netexplain desktop` or `netexplain menu`.

The menu includes full diagnostics, stage-focused DNS/TCP/TLS/HTTP views, IPv4-only and IPv6-only checks, dual-stack comparison, optional JSON export, timeout settings and help. Focused views run the same bounded full HTTP(S) probe; they are not isolated DNS/TCP/TLS tools. JSON export asks for confirmation and creates a new file in the current folder without overwriting existing files. Only share reports after reviewing their contents.

Colors are enabled for supported terminals (Windows Terminal on Windows); other Windows consoles and `NO_COLOR` use plain text. With redirected input/output, the no-argument invocation prints help instead of waiting for input. All existing CLI commands and exit codes remain available.

## Install from source

Use a maintained [Go toolchain](https://go.dev/dl/) supporting Go 1.26.12 or newer. Open a terminal at the root of the source tree, where `go.mod` lives. These commands create a standalone executable for the current machine. No third-party Go modules, runtime service, account or administrator privileges are required.

### Linux and macOS

```sh
mkdir -p "$HOME/.local/bin"
CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-s -w" -o "$HOME/.local/bin/netexplain" .
export PATH="$HOME/.local/bin:$PATH"
netexplain version
```

### Windows PowerShell

```powershell
$bin = Join-Path $env:LOCALAPPDATA 'NetExplain'
New-Item -ItemType Directory -Force -Path $bin | Out-Null
$env:CGO_ENABLED = '0'
go build -buildvcs=false -trimpath -ldflags="-s -w" -o "$bin\netexplain.exe" .
$env:Path = "$bin;$env:Path"
netexplain version
```

These environment changes last for the current shell. You can also build in the checkout with `go build .` and run the resulting file directly. To uninstall, remove the executable you installed.

## Usage

Use only destinations you are authorized to check. A bare host or IP defaults to HTTPS on port 443. Plain HTTP defaults to port 80. Quote paths and bracket IPv6 literals in URLs.

```sh
netexplain help
netexplain check --help
netexplain check example.com
netexplain check https://example.com:8443/health --timeout 3s
netexplain check example.com --ipv4 --verbose
netexplain check --ipv6 https://example.com --json
netexplain check http://127.0.0.1:8080 --no-color
netexplain check 'http://[::1]:8080/'
```

The last two commands expect your own local service. Flags can appear before or after the target. Global aliases include `--help` and `--version`.

| Flag | Behavior |
| --- | --- |
| `--ipv4` or `--ipv6` | Select one family. By default both available families are checked independently. |
| `--timeout 5s` | Per-stage budget, from 1 ms through 1 minute. Total budget is five times this value. |
| `--verbose` | Include addresses, certificate details and finding evidence. |
| `--json` | Write one JSON v1 document without terminal styling. |
| `--no-color` | Disable color. NO_COLOR and ordinary file or pipe redirection also disable it. |

## Reading a result

Try `netexplain check 'http://[::]' --no-color` for a reproducible offline example. The IPv6 unspecified address is useful for binding a server but is rejected as a diagnostic destination. No connection is attempted. This terminal capture comes from a WSL environment.

```text
NetExplain  http://[::]

CHECK                STATUS               DURATION
DNS                  SKIPPED              -
Destination policy   POLICY_BLOCKED       -
IPv4                 SKIPPED              -
IPv6                 SKIPPED              -

Overall FAIL  (0.03 ms, transport only)
- Address rejected by destination policy. For authorized local checks use a loopback literal such as 127.0.0.1 or [::1].
- WSL environment indicated. Compare with a native Windows check.
```

The v0.1.0 command with `--json` produced the following fields in a separate run. This excerpt omits the findings and per-family arrays for readability. Timing and timestamps vary.

```json
{
  "schema_version": 1,
  "application_version": "0.1.0",
  "target": "http://[::]",
  "timestamp": "2026-12-26T14:00:16.659235306Z",
  "duration_ms": 0.035047,
  "overall_status": "FAIL",
  "destination_policy": "POLICY_BLOCKED",
  "dns": {
    "status": "SKIPPED",
    "duration_ms": null
  },
  "errors": [
    "POLICY_BLOCKED"
  ]
}
```

### Exit codes

| Code | Interpretation | Next step |
| ---: | --- | --- |
| 0 | Transport completed, or help/version succeeded | Check HTTP status and `service_assessment` before treating a service as healthy. |
| 1 | No usable connection, resolution failed or policy blocked the target | Start with the first failed stage. Verify the name, address, port and trust chain. |
| 2 | Invalid input | Check URL syntax and conflicting or repeated flags. |
| 3 | Partial connectivity or incomplete GET fallback | Compare attempts by family, address and method. |
| 4 | Timeout without a completed family | Inspect the timed-out stage and compare a second sample. |
| 5 | Canceled | Repeat if needed. |
| 6 | Output failed | Check the output file, pipe or receiving process. |

A missing IPv6 address alone does not establish a broken IPv6 route. A TCP refusal usually warrants checking the listener and port. For TLS errors, check the clock, certificate names and trust store. For HTTP 401 or 403, review access requirements. Never put passwords or tokens into the target.

## How it works

1. **DNS** resolves the host once using the default resolver. Literal IPs skip this step. The entire returned set is checked against the destination policy.
2. **IPv4 and IPv6** run independently, trying up to three validated addresses per family. **TCP** measures how long it takes to open the selected port.
3. **TLS** verifies the original identity for HTTPS even though the socket uses a numeric address. Certificate failures stop fallback for that family.
4. **HTTP** sends HEAD and records status, headers timing and time to first byte. A 405 or 501 permits one ranged GET on the same address. Redirects are reported without following them.
5. The CLI joins the results and explains the observations. Stage timings can overlap. See [architecture and JSON v1](docs/architecture.md).

## Platforms

Build targets are Linux amd64 and arm64, Windows amd64, and macOS amd64 and arm64. Cross-compilation checks that code builds. Native tests exercise the host operating system. Confirm the [workflow results](https://github.com/kasrasafari/netexplain/actions/workflows/ci.yml) for the revision you intend to use.

WSL and native Windows can use different DNS paths, IPv6 routes and certificate stores. Compare results from the affected environment before drawing conclusions.

## Performance

An earlier stripped Linux amd64 build measured **5.53 MiB**. Across 20 Linux invocations of `netexplain version`, mean peak resident memory was **5.51 MiB**. A separate earlier local HTTP workload averaged approximately **10.52 MiB** peak RSS. These are sample measurements, not memory limits. See [benchmarks and reproduction steps](docs/benchmarks.md) for scope and timing methodology.

## Security, privacy and limitations

NetExplain runs locally without telemetry or saved history. The resolver can observe the hostname and the service receives the requested path and query. Reports show the origin and can contain addresses or certificate names. Review them before sharing.

- The CLI checks a single HTTP/1.1 endpoint. It does not simulate a browser, authenticate, follow redirects or use proxy environment variables.
- Names resolving to private or loopback addresses are restricted. For authorized local checks use a permitted literal. HTTPS must still validate that IP.
- Use ASCII names or preconverted IDNA A-labels. Credentials, fragments and scoped IPs are rejected.
- One sample cannot identify the responsible network operator or guarantee future availability.

Read the [security model](docs/security.md), [threat model](docs/threat-model.md) and [private reporting guidance](SECURITY.md).

## Contribute

See [CONTRIBUTING.md](CONTRIBUTING.md) and the [testing guide](docs/testing.md). Reproducible cases using local fixtures are especially useful.

Created by **Kasra Sharj Safari**. Distributed under the [MIT License](LICENSE).
