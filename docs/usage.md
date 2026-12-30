# User guide and CLI reference

Use NetExplain only on authorized destinations. The public release supports Windows x64.

## Verify and open

Download `NetExplain-Windows-x64.exe` and `SHA256SUMS` from the
[release page](https://github.com/kasrasafari/netexplain/releases). Compare the executable's SHA256 with the published manifest before running it. In PowerShell, from the download directory:

```powershell
$expected = (Get-Content .\SHA256SUMS -Raw).Trim() -split '\s+'
if ($expected.Count -ne 2 -or $expected[1] -ne 'NetExplain-Windows-x64.exe' -or $expected[0] -notmatch '^[0-9a-f]{64}$') { throw 'Invalid checksum manifest' }
if ((Get-FileHash .\NetExplain-Windows-x64.exe -Algorithm SHA256).Hash -ne $expected[0]) { throw 'SHA256 mismatch — do not run' }
.\NetExplain-Windows-x64.exe
```

On Windows, double-click the executable from File Explorer to open the local graphical dashboard, with a console to stop the service. If the browser does not open, copy the private link from the console. Native Explorer double-click behavior has not been manually verified. Run `netexplain menu` explicitly to choose the terminal interface.

The menu includes full diagnostics, stage-focused DNS/TCP/TLS/HTTP views, IPv4-only and IPv6-only checks, dual-stack comparison, optional JSON export, timeout settings and help. Focused views run the same bounded full HTTP(S) probe; they are not isolated DNS/TCP/TLS tools. JSON export asks for confirmation and creates a new file in the current folder without overwriting existing files. Only share reports after reviewing their contents.

Colors are enabled for supported terminals (Windows Terminal on Windows); other Windows consoles and `NO_COLOR` use plain text. With redirected input/output, the no-argument invocation prints help instead of waiting for input. All existing CLI commands and exit codes remain available.


## Build from source

Use a maintained [Go toolchain](https://go.dev/dl/) supporting Go 1.26.12 or newer. Open a terminal at the root of the source tree, where `go.mod` lives. These commands create a standalone executable for the current machine. No third-party Go modules, runtime service, account or administrator privileges are required.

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


## Diagnostic commands

Use only authorized numeric endpoints for latency and monitor, an authorized echo server for UDP, an explicitly selected DNS resolver on port 53, and an authorized HTTPS download URL for load measurement. Run `netexplain help` for current syntax. See [design](design.md) for limitations.

1. **DNS** resolves the host once using the default resolver. Literal IPs skip this step. The entire returned set is checked against the destination policy.
2. **IPv4 and IPv6** run independently, trying up to three validated addresses per family. **TCP** measures how long it takes to open the selected port.
3. **TLS** verifies the original identity for HTTPS even though the socket uses a numeric address. Certificate failures stop fallback for that family.
4. **HTTP** sends HEAD and records status, headers timing and time to first byte. A 405 or 501 permits one ranged GET on the same address. Redirects are reported without following them.
5. The CLI joins the results and explains the observations. Stage timings can overlap. See [architecture and JSON v1](architecture.md).


NetExplain runs locally without telemetry or saved history. The resolver can observe the hostname and the service receives the requested path and query. Reports show the origin and can contain addresses or certificate names. Review them before sharing.

- The CLI checks a single HTTP/1.1 endpoint. It does not simulate a browser, authenticate, follow redirects or use proxy environment variables.
- Names resolving to private or loopback addresses are restricted. For authorized local checks use a permitted literal. HTTPS must still validate that IP.
- Use ASCII names or preconverted IDNA A-labels. Credentials, fragments and scoped IPs are rejected.
- One sample cannot identify the responsible network operator or guarantee future availability.

Read the [security model](security.md), [threat model](threat-model.md) and [private reporting guidance](../SECURITY.md).
