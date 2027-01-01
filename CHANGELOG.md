# Changelog

## v2.0.1

- Explain every diagnostic in the desktop UI: what it checks, how to use it, and how to interpret the result without overstating the evidence.
- Label measurement duration, clarify export and session history, and verify all 15 guide states with native UI Automation before release.

## v2.0.0

- Native WPF Windows UI with a private Go worker; no browser, WebView or listening IPC socket in the packaged application.
- Preserve diagnostic modes, incident recording, reversible change verification and redacted reporting.
- Add read-only adapter configuration drift evidence, native evidence tests and exact-ZIP desktop UI smoke tests.

## v1.2.0

- Add Evidence Lab: an explicitly started, bounded local incident recorder and reversible A/B/A change experiment.
- Correlate paired numeric TCP, system reference DNS, IPv4 ICMP and private next-hop observations; distinguish observed failures, unavailable operations and echo-only nonresponses.
- Freeze a descriptive TCP delay threshold from 12 initial paired successful rounds; group nearby repeated symptoms; timestamp user-reported problems without collecting application contents.
- Keep one active session in memory, sample in the local backend even when the page is closed, allow reconnection, stop and redacted export.
- Compare eight completed rounds per A/B/A phase with identical targets, explicit minimum effect thresholds, stable original windows and abstention on missing or inconsistent observations.
- Preserve security gates and existing diagnostics. No new runtime libraries, administrator rights, automatic setting changes or remote backend.


## v1.1.0 (unreleased development milestone, included in v1.2.0)

- Redesign the dashboard around common user problems; prefill disclosed reference targets and preserve opt-in consent.
- Add Windows IPv4 ICMP RTT with shared private next-hop discovery via IP Helper, bounded and rate-limited.
- Add live 1/5/15-minute dual-target monitoring, response gaps, median/P95/adjacent variation and timestamped redacted reports.
- Compare four DNS resolvers in alternating rounds; retain custom DNS, website, VPN, TCP/UDP and bounded load tools.
- Add front-end statistics/redaction tests, native ICMP loopback and exact-artifact browser smoke testing. No new runtime libraries, accounts or remote backend.
- Limitations: ICMP filtering and sequential sampling cannot establish packet loss, game RTT or an ISP fault. Physical Explorer launch and field accuracy remain unverified.

## v1.0.0

- Add a local graphical dashboard with browser launch and session-only history.
- Add comparative website diagnostics with repeated evidence and explicit uncertainty.
- Add DNS resolver comparisons, TCP timing, authorized UDP echo and finite monitoring.
- Add manual VPN and load comparisons plus opt-in, byte/time-bounded download measurement.
- Preserve the CLI and existing network destination and TLS protections.
- Windows x64 only for the public v1.0 release; keep native Windows and security gates, and smoke-test the exact executable on Windows.
- Browser-based dashboard, unsigned executable; no claim of native GUI, link saturation or actual game RTT.

## v0.2.0

- Open an interactive numbered diagnostics menu when launched without arguments in a terminal, including Windows double-click.
- Preserve the existing command-line interface, report schema and exit codes.
- Add focused stage views, IP-family selection, timeout settings and explicit, non-overwriting JSON export.
- Bound interactive input and preserve the existing destination, TLS and request policy.
- Add cross-platform tests for menu selection, output, input limits and report saving.

## v0.1.0

Initial release candidate for a standalone HTTP and HTTPS diagnostic CLI.

- Require Go 1.26.12 and scan source and binaries for all five release targets.
- Trace resolver, TCP, TLS and HTTP stages for a single destination, with separate IPv4 and IPv6 results.
- Retain failed address attempts while reporting successful fallback and partial connectivity.
- Distinguish application responses such as 401, 429 and 500 from transport failures.
- Report certificate validity, hostname checks, response timing and suggested next steps in text or JSON v1.
- Bound diagnostic work and prevent automatic redirect traversal, implicit proxying and unverified TLS fallback.
