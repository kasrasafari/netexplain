# Security and privacy model

NetExplain runs as an ordinary user and checks one authorized target. The graphical dashboard listens only on a random IPv4 loopback port and requires an exact Host, Origin and random per-session credential for diagnostic POST requests. It has no remote backend, telemetry, automatically persisted history, cookie jar or updater. Local processes and same-browser compromises are outside the dashboard trust boundary. Do not expose it as a service for untrusted callers.

The interactive menu uses bounded lines, the same validated options and the same network engine. It does not execute shell commands. JSON reports are written only after explicit confirmation to newly created randomly named files in the current directory; no user-supplied path or overwrite is accepted. File access is governed by the operating system (Windows inherits folder ACLs). Do not choose export in shared or untrusted directories.

## Destination policy

The CLI rejects URL credentials, literal controls, malformed ports and scoped IPv6 input. It validates all returned addresses before dialing, even when a family flag excludes some results. It normalizes IPv4-mapped IPv6 addresses. A single restricted answer prevents the entire connection.

Names resolving to private, loopback or carrier-grade shared addresses are blocked. Explicit local literals are allowed within policy. For a local service use an authorized address such as `http://127.0.0.1:8080` or `http://[::1]:8080`. HTTPS certificates must cover the selected identity. Unspecified, link-local, multicast, selected reserved and translation ranges, and known metadata destinations remain restricted.

Connections use validated numeric peers. HTTP keeps the original authority. TLS uses the original DNS name or IP, requires TLS 1.2 or newer and performs normal identity and trust checks. The CLI ignores HTTP proxy environment variables and does not follow redirects. See [request bounds](architecture.md).

## Data exposure

The resolver may observe the hostname. The service receives the requested path and query, even though the report shows only the origin. Plain HTTP exposes traffic to network observers. Shell history, process listings and terminal recordings can retain arguments. Keep secrets out of targets.

Reports can disclose hostnames, addresses, timing and certificate identities. Sanitize output before sharing. Certificate strings are bounded and converted to printable ASCII. Successful TLS proves neither site safety nor the absence of every certificate problem.

## Trust boundaries

Routing, transparent proxies, OS resolver configuration, trust stores and provider-specific metadata endpoints are outside NetExplain's control. Use separate network controls for enforced isolation. See the [threat model](threat-model.md).
