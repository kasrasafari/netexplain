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

## Evidence recorder (v1.2.0)

The authenticated recorder endpoint follows the same exact Host, Origin, random session token, JSON media and bounded-body checks as other diagnostics. Only one recording can run, sharing the existing single-diagnostic lock. It accepts two different validated numeric IPv4:port targets and a fixed duration allowlist (1/5/15/60 minutes, or an eight-round trial); no arbitrary commands, scans, payloads, custom background intervals or remote storage. A start is opt-in. The service schedules at most 1200 rounds, waiting three seconds after each completed round. TCP operations connect and close with separate two-second deadlines; ICMP calls retain existing one-second bounds per target, and reference DNS is a bounded system IPv4 lookup to example.com (not sent for two loopback targets). The same explicit consent discloses all traffic.

One recording remains in memory under a mutex; status polls return a bounded cursor-based delta of observations, alongside incident groups. Markers are capped at 100. Stop cancels the recording and releases admission after in-flight work completes; process cancellation also ends it. Browser closure alone intentionally does not end an explicitly started recording. Reconnect using the original private link, stop through the dashboard, or close the process. No session is persisted automatically. Status and control require authentication even for reconnection. New recordings replace the previous server-side record; browser session history and redacted exports are separate. Evidence Lab's change experiment does not run shell commands or alter configuration.

## Windows ICMP and opt-in monitoring

The Windows IP Helper library is loaded from the system directory returned by Windows, not the current directory or user environment. Native calls use fixed-size buffers, bounded one-second ICMP echo timeouts and closed handles. The route query is read-only. The only automatically selected next hop is a validated private or carrier-grade address shared by both selected routes; the gateway address and interface index are not included in the exported observation. No raw socket, driver, privileged network setting changes or LAN enumeration is used. The existing destination policy also applies to the two IPv4 literals.

The dashboard permits only one active diagnostic or recorder and enforces a three-second cooldown after each path/health result or completed recorder. A monitor waits at least five seconds after each completed round and caps sessions at 15 minutes and 180 rounds. A lost session, user cancellation or closed page stops UI scheduling; one outstanding native call may complete within its timeout. Direct public DNS comparison sends the authorized domain to the listed resolvers. Never use a confidential domain.

The redacted support report is constructed from selected status codes, time measurements and timestamps, not raw reports. It omits target identifiers, certificate details and free-form evidence. It is not anonymous: timestamps and network behavior themselves may be sensitive. Full JSON is a separate, explicitly confirmed download.

## Trust boundaries

Routing, transparent proxies, OS resolver configuration, trust stores and provider-specific metadata endpoints are outside NetExplain's control. Use separate network controls for enforced isolation. See the [threat model](threat-model.md).
