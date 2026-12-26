# NetExplain threat model

Protect local services, metadata, command arguments, output readers, CPU, memory, network sockets and trust settings. Boundaries include shell arguments, local resolver configuration, DNS answers, remote TLS peers, HTTP headers and CI contributions.

| Risk | Control | Residual risk |
| --- | --- | --- |
| DNS rebinding or unexpected proxy | Validate all answers, pin numeric peer, direct socket | Routing, transparent proxies, translation prefixes and custom metadata IPs remain environment dependent |
| Credential exposure | Reject user info, omit path and query in reports, no cookies | Shell history, process listings, requested service, DNS and certificate names can expose data |
| Redirect to another service | No following, origin-only display | A user may manually visit a hostile origin |
| Command or terminal injection | No shell execution, sanitized fields, structured errors | Remote names can mislead readers |
| Slow or large responses | Deadlines, bounded attempts, header limit, immediate socket close | Go resolver and certificate verification have their own memory and timing behavior |
| Side effects | HEAD first and limited GET on explicit rejection | Servers may implement unsafe behavior even for safe methods |
| Supply chain | Standard library only, pinned CI actions, read-only permissions | Toolchain and runner provenance still matter |

Use network isolation outside this application for hard destination controls. Keep the Go toolchain patched. No promise of exhaustive special-range blocking, revocation checking or vulnerability freedom.

## Multiple destinations

A hostile resolver can supply many answers. Validate the entire accepted set before dialing and refuse more than 64 raw answers. At most three addresses per family are attempted. Never move past a TLS failure. Repeating HEAD after a silent connection can still reach multiple servers, so check only authorized targets. Service assessments are observations, not availability guarantees.
