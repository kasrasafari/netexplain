# Architecture and JSON v1

`main.go` is the small executable entry point. The application in `internal/netexplain/` builds one process that checks one target at a time. `app.go` handles arguments, interrupts and output delivery. `target.go` parses the target and enforces address policy. `probe.go` owns connections and timing. `report.go` interprets the evidence and renders text.

Windows interactive launches without arguments open the loopback graphical dashboard; `menu` explicitly opens `menu.go`. The dashboard embeds assets, requires an exact Host and Origin plus a session credential for diagnostic requests, accepts one active diagnostic at a time, and retains history only in browser session memory. It reuses the parser, engine and report functions for each independently bounded target, with no automatic probes or persisted history. Focused views filter presentation rather than altering the probe sequence. Explicit full JSON export requires consent; the separately generated redacted text report uses an allowlist of measurement fields.

## Evidence Lab

`evidence.go` independently bounds a pair of TCP connect-and-close operations, a system IPv4 lookup for a fixed public reference name, and the existing path sample. It uses four bounded goroutines per round, waits for completion and stores status/timing separately; a missing/denied operation is not a failed remote observation. No arbitrary remote payloads are sent. The frozen paired baseline, cross-layer pattern classifier and incident grouping are deterministic and locally evaluated.

`evidence_recorder.go` is an explicitly started, mutex-protected session, with a fixed maximum 60-minute budget and 1200 rounds, three-second pauses and existing single-diagnostic admission. It uses the service context rather than an individual HTTP request lifetime. The authenticated loopback POST endpoint supports start, delta status, mark, stop and clear; a monotonically increasing session ID prevents stale tabs from controlling another recording. There is one server-side retained session; no disk writes. All data is bounded. Trial windows are limited to eight rounds, with a 90-second cap. The pure browser-side A/B/A evaluator refuses partial, mismatched or stale windows and constructs the redacted report using selected fields only.

## Windows stability monitoring

`paths_windows.go` obtains the best IPv4 route for each user-selected target and samples the shared private next hop when one exists. It uses synchronous native ICMP calls with one-second maximum timeouts and retains only a timestamp, response status and native RTT when a matching reply succeeds. An ICMP timeout or unreachable response is distinct from an unavailable operation. IPv6 and ICMP on non-Windows platforms are not implemented. `paths.go` classifies only observed combinations, and never assigns causal probabilities.

The browser schedules one authorized path observation at a time, then waits five seconds. It keeps at most 180 observations, with a one-, five- or fifteen-minute session budget. The browser's scheduling may be delayed; completed sample timestamps are preserved. The server independently applies cooldown, single-request admission and destination policy. Statistics use successful echo replies, and absent observations are not zero-valued latency samples. Delay variation excludes adjacent observations more than 12 seconds apart or in reversed wall-clock order. The dashboard hosts no remote service.

`dns_rank.go` rotates four resolver operations across three rounds, measuring successful lookup durations separately from failures. Existing web diagnostics remain independently bounded.

## Diagnostic flow

1. Validate input and normalize the origin. A literal IP skips resolution. A hostname goes through the default Go resolver once. This can involve hosts files, caching, search suffixes and multiple DNS exchanges.
2. Refuse more than 64 raw answers. Apply [destination policy](security.md) and deduplicate normalized addresses before dialing.
3. Run at most one worker for each selected family. Try up to three addresses per family in resolver order. TCP failure or a failed HEAD with no response byte can advance to another address. Cancellation, denied TCP access, a TLS failure or receipt of response data stops address fallback.
4. Each attempt uses one socket for TCP, optional TLS and HTTP/1.1. A completed HEAD with status 405 or 501 permits one GET with `Range: bytes=0-0` on a fresh socket to the same address. No redirects are followed. At most eight connections are attempted across the two families.
5. Read at most 32 KiB through the response reader and parse up to five header blocks including informational responses. Parse headers using HEAD framing so body cleanup cannot drain a GET payload. Close the underlying socket once, including on cancellation.
6. Join the workers, retain earlier failures and generate findings in family order. A successful alternative can recover an address failure. A failed GET following a reachable HEAD produces PARTIAL unless canceled.

## Timing

The per-stage timeout defaults to 5 seconds. The overall budget is five times the chosen timeout, including retries. Monotonic stage durations are individual measurements. HTTP starts after connection setup and ends when headers are processed. Time to first byte (TTFB) begins before writing the request and includes any interim response. Total diagnostic duration includes parallel work and analysis but excludes CLI parsing and rendering. Do not add concurrent durations.

The longest completed stage triggers a timing advisory at the smaller of one second and 80% of the stage timeout. This heuristic does not establish persistent slowness. A verified leaf with 14 days or less remaining receives a renewal warning.

## JSON contract

Check the integer `schema_version`. Ignore unknown fields within version 1. Breaking changes require a new version. Use finding IDs and status fields for automation because display text can change.

| Field | Meaning |
| --- | --- |
| `application_version`, `target`, `timestamp` | CLI version, origin and UTC RFC 3339 start time. Invalid usage can have an empty target. |
| `duration_ms`, `overall_status` | Elapsed diagnostic milliseconds and overall transport outcome. Invalid usage has no diagnostic run. |
| `dns`, `destination_policy` | Resolver stage and separate policy decision. A policy rejection does not convert DNS success into DNS failure. |
| `ipv4`, `ipv6` | Family status, numeric address list, TCP-level `network_connectivity` and ordered `attempts`. MISSING means no address was available. EXCLUDED means the family was not selected. |
| `attempts[]` | Address, method, TCP/TLS/HTTP stage objects, optional certificate, response code, protocol, redirect origin, `ttfb_ms` and `service_assessment`. |
| `findings`, `errors` | Structured observations with evidence and recommendations, plus error identifiers or safe usage messages. |

Stage durations and TTFB are nullable. SKIPPED indicates an unmet prerequisite or inapplicable stage. Certificate details can include validity times, signed remaining seconds, leaf hostname match, verification result, issuer, subject, negotiated version and cipher. Leaf data from a failed handshake is untrusted.

A family can have TCP PASS and still fail TLS. A completed HTTP exchange can have a service assessment of SERVER_ERROR. Inspect the final method and status code alongside the [exit code](usage.md#exit-codes).
