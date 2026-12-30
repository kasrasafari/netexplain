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

On Windows, double-click the executable from File Explorer to open the local graphical dashboard, with a console to stop the service. If the browser does not open, copy the private link from the console. A plain browser reload clears the private credential: reopen the original private link in the same or a new tab to re-authorize. Reopening does not start a new measurement; use Reconnect in Incident recorder to resume viewing an existing session. Native Explorer double-click behavior has not been manually verified. Run `netexplain menu` explicitly to choose the terminal interface.

The menu includes full diagnostics, stage-focused DNS/TCP/TLS/HTTP views, IPv4-only and IPv6-only checks, dual-stack comparison, optional JSON export, timeout settings and help. Focused views run the same bounded full HTTP(S) probe; they are not isolated DNS/TCP/TLS tools. JSON export asks for confirmation and creates a new file in the current folder without overwriting existing files. Only share reports after reviewing their contents.

Colors are enabled for supported terminals (Windows Terminal on Windows); other Windows consoles and `NO_COLOR` use plain text. With redirected input/output, the no-argument invocation prints help instead of waiting for input. All existing CLI commands and exit codes remain available.


## Incident recorder and change verification (v1.2.0)

**Internet drops at unpredictable times:** select Incident recorder, authorize the two IPv4:port reference targets and choose 1, 5, 15 or 60 minutes. The recorder also measures IPv4 echo and a system lookup of the fixed public reference name example.com (skipped for two loopback targets). Each round pauses three seconds after completion; the backend runs independently of browser timers. Keep the NetExplain process running. Click **Mark a problem now** when a call, game or other application misbehaves. The results list nearby observations, grouped patterns and practical next steps. Reopen the private console link and choose **Reconnect to recording** after closing the page. Stop explicitly; the recorded data remains in memory until a new recording, clear or process exit.

**Did a change help?** choose Verify a network change. Select two authorized numeric endpoints and keep them unchanged. First measure original state A. Then manually change just one setting/link, if safe; authorize and measure B. Restore the original state only if safe, and authorize and measure A again. Eight rounds in each phase; wait at least three seconds between phases. The tool reports observed response/delay improvements, deterioration, mixed results or unstable/insufficient evidence by metric. No automatic changes are made; the tool cannot verify which setting you changed. It cannot prove a game's actual performance or causality. If restoring the original setting is unsafe, do not run the experiment.

Save a redacted report before changing sessions or closing the process. It contains timestamps, status codes, latency measures, incident groups and voluntary markers, omitting target identifiers. Full JSON requires a separate confirmation. Short events between probes may be missed; the local machine's sleep or suspension can interrupt collection.

## Choose the problem

- **Connection health:** start with the prefilled websites, review the targets and authorize the check. It combines independent IPv4 ICMP and repeated direct HTTP(S) observations. A responding next hop with two remote nonresponses warrants further investigation, not automatic blame.
- **Live stability monitor:** choose two different authorized IPv4 addresses and a 1/5/15-minute session. The monitor samples the shared private next hop (if Windows identifies one) and the two targets, then waits five seconds. Keep the page visible; background tab throttling and sleep can delay samples. Stop preserves completed rounds. No background service starts automatically.
- **Gaming & calls:** measure the same ICMP observations before and during play. A game server can ignore ICMP, and default reference servers are not the game's actual endpoint. Compare with in-game network statistics.
- **Compare DNS:** enter a non-sensitive public domain and authorize three IPv4 lookup measurements per resolver. The result is a short comparison of response success and latency, not a DNS security ranking. No system settings are changed.
- **VPN comparison / latency under load:** collect two sequential windows on the same endpoint, manually changing the VPN or your own transfer between windows. Never treat the result as definitive causation or a saturation test.
- **Save redacted report:** produces local text with timestamps, measurements and status codes, but without endpoint addresses, URLs, domains, certificates or raw messages. Review it before sending to support. Full JSON requires a separate confirmation and may contain private details.

CLI equivalents:

```powershell
.\NetExplain-Windows-x64.exe health https://example.com https://www.google.com
.\NetExplain-Windows-x64.exe path-sample 1.1.1.1 8.8.8.8
.\NetExplain-Windows-x64.exe dns-rank example.com
```

The live monitor is a dashboard feature; the CLI path command executes only one bounded observation.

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
