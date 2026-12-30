# Architecture and JSON v1

`main.go` is the small executable entry point. The application in `internal/netexplain/` builds one process that checks one target at a time. `app.go` handles arguments, interrupts and output delivery. `target.go` parses the target and enforces address policy. `probe.go` owns connections and timing. `report.go` interprets the evidence and renders text.

Windows interactive launches without arguments open the loopback graphical dashboard; `menu` explicitly opens `menu.go`. The dashboard embeds assets, requires an exact Host and Origin plus a session credential for diagnostic requests, accepts one active diagnostic at a time, and retains history only in browser session memory. It reuses the parser, engine and report functions for each independently bounded target, with no background probes or retained history. Focused views filter presentation rather than altering the probe sequence. Explicit JSON export creates a new file only after consent.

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
