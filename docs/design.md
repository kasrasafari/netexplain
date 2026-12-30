# NetExplain design — evidence before attribution

Design and methodology record for the v1.0.0 release and v1.1.0 development preview. Source and embedded dashboard are organized under `internal/netexplain/`. The v0.2.0 CLI contract remains available. This document distinguishes automated checks from remaining manual and research validation.

## Prior work and product differentiation

- [MTR](https://github.com/traviscross/mtr) combines path and repeated probe observations. Hop nonresponses may be caused by router control-plane rate limiting; they do not prove downstream loss.
- [SmokePing](https://github.com/oetiker/SmokePing) specializes in latency time series and monitoring. NetExplain's initial monitoring is a finite foreground session, not a daemon.
- [DNS-OARC dnsperf](https://www.dns-oarc.net/tools/dnsperf) measures DNS performance at controlled load. Our comparison is a small client lookup experiment, not a throughput or cache-controlled benchmark.
- [Flent RRUL](https://flent.org/tests.html) measures latency while generating controlled concurrent traffic. Our user-labeled idle/load windows do not certify link saturation or bufferbloat.
- Kreibich et al., [Netalyzr, IMC 2010](https://conferences.sigcomm.org/imc/2010/papers/p246.pdf), demonstrates complementary edge-network tests; many require measurement-specific servers.
- Aggarwal et al., [NetPrints, NSDI 2009](https://www.usenix.org/conference/nsdi-09/netprints-diagnosing-home-network-misconfigurations-using-shared-knowledge), demonstrates diagnosis using good/bad configurations and shared knowledge. Our comparison is local and does not upload configuration snapshots.
- [RFC 7680](https://www.rfc-editor.org/rfc/rfc7680.html) defines one-way loss with explicit packet and threshold context. TCP connection failures and UDP round-trip nonresponses are not that metric.
- [Wails platform requirements](https://wails.io/quick-start/installation/) show native GUI feasibility but introduce distinct OS toolchains and webview dependencies. This stage uses a dependency-free loopback dashboard with a real backend, not a native desktop executable. A separately built and audited native GUI is a later gate.

The proposed differentiation is operational, not a claim of academic novelty: a support workflow that compares a failing service against a user-selected control, repeats both, reports evidence and limitations, and proposes the next discriminating measurement. Do not advertise superior accuracy until evaluated independently.

## Evidence Lab (v1.2.0): differentiated workflow

The need is not hypothetical: users report [very short recurring outages](https://www.reddit.com/r/HomeNetworking/comments/1np2h15), [gateway still reachable when remote traffic vanishes](https://www.reddit.com/r/HomeNetworking/comments/1kfoxau), and uncertainty about whether [changing DNS](https://www.reddit.com/r/HomeNetworking/comments/1fdmm4a) or [VPN](https://www.reddit.com/r/techsupport/comments/1e3mwec) affects actual connectivity. These are qualitative public examples, not representative market sizing. [PingPlotter Cloud Insights](https://pair.pingplotter.com/cloud/manual/insights/) already performs incident analysis, and [NetPrints](https://www.usenix.org/conference/nsdi-09/netprints-diagnosing-home-network-misconfigurations-using-shared-knowledge) studies working and failing configurations. We do not claim first-to-market or academic novelty for these concepts.

Our designed product gap is the combination of no-cost, portable, local-first observation and a user-guided reversible experiment. A speed test or a single before/after number does not resolve temporal confounding. The recorder samples TCP controls, system DNS and IPv4 ICMP in bounded concurrent tasks, groups recurring symptom signatures, and matches explicit user problem markers to observations within ten seconds. An echo-only nonresponse while both TCP connections succeed is not counted as an outage. A fixed reference DNS lookup can be cached and cannot prove DNS security or browser behavior. TCP samples connect and close without sending application data.

The delay baseline is frozen after twelve paired successful TCP rounds with usable DNS. For each endpoint threshold = median + max(20 ms, 0.5 × median, 4.4478 × median absolute deviation). This is a conservative descriptive heuristic rather than a validated anomaly classifier or significance test. Initial baseline may already be degraded. Same-pattern rounds at most 15 seconds apart group together; first and last times are observations, not exact outage boundaries. A single round is isolated evidence; two or more are repeated. The system never assigns causal probabilities or automatically blames the ISP.

The change experiment is a simple A/B/A reversal design: original state, one manually applied safe change, restored original state. Each window must contain exactly eight completed rounds, identical normalized selected endpoints, and start within 30 minutes of the previous phase ending. Measurements remain separate by protocol and endpoint. Response comparisons need eight measured outcomes in each window and a difference of at least two successes relative to both original windows, with original success counts agreeing within one. Delay comparisons require eight successful observations in each window to avoid survivor bias, original medians within max(5 ms, 20% of their larger magnitude), and improvement or deterioration of at least max(5 ms, 20% of each original median) relative to both. Conflicting protocol findings produce a trade-off; missing, drifting and inconclusive observations are not proof of no effect. This is a user-labeled sequential comparison, not a randomized or causal experiment. Do not restore an unsafe setting. Public controls are not necessarily the actual game server.

For diagnostic validation, exercise synthetic contrasting outcomes (including no improvement, unstable baseline, mixed and incomplete trials), native Windows loopback/API/browser tests and race detection. Field validation against labeled real incidents is still needed. The design is available without a custom measurement service, cloud storage, account, paid API, telemetry, admin rights or a native driver.

## User needs and the v1.1.0 product direction

This qualitative survey combines public community discussions, established products and research articles. It is not representative market sizing, a complete crawl of the web, or proof of novelty. Search engines returned substantive Reddit and Hacker News discussions; accessible X results were insufficient to substantiate an X-derived finding.

| Observed need | Design decision |
| --- | --- |
| [Micro outages disrupting calls and games](https://www.reddit.com/r/HomeNetworking/comments/1np2h15) and [brief disconnections requiring ISP evidence](https://www.reddit.com/r/HomeNetworking/comments/1643vkq) | Use time-stamped live rounds, two reference targets and the shared private next hop, export an evidence report without target addresses by default. |
| [Gateway ping still works while Internet traffic times out](https://www.reddit.com/r/HomeNetworking/comments/1kfoxau) | Report separate observations, never automatically blame the ISP. |
| [Gaming jitter despite a good bufferbloat grade](https://www.reddit.com/r/cs2/comments/1qq1h5f/) and [Cloudflare's discussion of Internet quality](https://blog.cloudflare.com/how-does-cloudflares-speed-test-really-work/) | Measure native ICMP RTT and variation separately from load comparison; do not claim a game-specific RTT, raw loss or link saturation. |
| [WinMTR](https://github.com/WinMTR/WinMTR-Official) and [PingPlotter](https://www.pingplotter.com/desktop/) emphasize path evidence and visual reports | Provide a guided local, portable workflow aimed at nontechnical users. Do not copy their interfaces or claim equivalent hop-by-hop tracing. |
| [Blip discussion on latency vs loss](https://news.ycombinator.com/item?id=33445178) and [Netalyzr](https://www.icir.org/vern/papers/netalyzr.imc2010.pdf) | Separate measurement protocols and missing data, use complementary observations, expose limitations. |

The initial high-value scope is Windows-only, portable, no paid backend, no external runtime dependencies, and opt-in bounded probes. Default controls are disclosed before running. Additions deliberately avoid automatic registry/DNS/router changes, an arbitrary score claiming overall Internet quality, and indiscriminate LAN scans. Later work should prioritize longer OS-native monitoring, route tracing with hop-rate-limit interpretation, upload/download loaded-latency measurement with controlled authorized infrastructure, IPv6 ICMP, independent labeled field validation, and a genuinely native window if its dependency and packaging costs are justified.

## Audit of the inherited code

The existing parser rejects credentials/control characters, resolves once per HTTP probe, validates all returned addresses, pins numeric peers, prohibits redirects/proxy use, verifies TLS, limits HTTP headers and stage/total time, sanitizes displayed certificate identities, and does not persist reports without explicit menu consent. The existing code lacks multiple-target comparisons, sample distributions, DNS resolver comparisons, UDP trials, and historical comparison. A transport `PASS` is not proof of application success; the new evidence engine distinguishes HTTP responses from successful/redirect responses. The legacy HTTP/1.1 direct-probe limitations remain. The v1.0 release scope is Windows x64; the 90% coverage threshold and security gates remain.

## Architecture and budgets

`diagnose.go`: conservative evidence classification, two subject/control rounds, statistics, validated endpoints. `diagnostics_cli.go`: JSON interface, bounded transport operations, explicit resolver selection. `dashboard.go` and `dashboard/`: embedded local-only web UI, shared diagnostic backend; no external resources, no database, no telemetry. One active dashboard diagnostic. Random session credential in URL fragment, stripped after load, never transmitted in a URL to server; POST requires exact Host and Origin plus session header, no permissive CORS. Treat local processes and same-browser compromises as outside this boundary. Do not share the session URL. Refresh requires reopening the original URL. The shell still sees the link.

| Mode | Budget / methodology | Not claimed |
| --- | --- | --- |
| Health | One IPv4 path round plus two bounded website rounds | Overall Internet quality or causal attribution |
| Live ICMP | 1/5/15-minute foreground session, at most 180 sequential rounds, 1s per echo, 5s pause, shared private hop if available | Game RTT, raw packet loss, hop-by-hop route or ISP fault |
| Multi-resolver DNS | System, Cloudflare, Google, Quad9; three IPv4 lookup measurements per resolver, rotating order | Uncached performance, privacy/security rank |
| Website | Two rounds, 45s overall, 2s per stage, existing bounded address policy | Browser behavior, ISP responsibility |
| TCP stability / monitor | 10 / 30 operations, 2s deadline each, 1s pause between, one explicit numeric peer | ICMP RTT, game UDP latency, raw loss |
| UDP echo | 10 operations, 24-byte random challenge, exact response required, 2s deadline | One-way loss, arbitrary game-server compatibility |
| DNS | 5 system / 5 explicit resolver lookups, alternating order, 2s per operation, A records, explicit port 53 | Uncached performance, privacy/security rank, answer equivalence |
| VPN / load comparison | Two user-labeled TCP windows, fixed endpoint, no automatic network changes | VPN detection, causation, saturation |

Median computed over successes, P95 nearest rank, variation mean absolute difference of adjacent successful operation times (failed samples break adjacency). Counts distinguish failures and incomplete/canceled measurements. P95 with ten samples equals maximum; sample size is displayed. The comparison UI refuses a latency conclusion with fewer than eight successful samples in either window. No percentage confidence is invented. UDP echo requires an existing authorized echo endpoint; no public echo service is supplied.

## Validation and release gates

1. Full Windows-scoped CI (two native Windows jobs, analysis, vulnerabilities, release gate, preview build and exact-artifact Windows smoke), plus test cases for labeled evidence patterns, missing/canceled observations, endpoint policy, token/origin/host checks, concurrency and cancellation. Synthetic scenarios are not real-world accuracy.
2. Native UDP echo and DNS success fixtures are included in the passing hosted Windows CI suite. Future research: add DNS failure fixtures, comparison reproducibility and an independent fault-injection dataset with per-class precision/recall, false positive and abstention rates. Use isolated local containers or lab machines, not uninvolved public services.
3. GUI functional/keyboard accessibility and native Explorer double-click tests, controlled load measurement (only opt-in with authorized endpoints, explicit byte/time caps and proof of saturation or state), improve monitoring time series, and verify actual Windows desktop behavior. Hosted execution of the published portable artifact, embedded assets, session authorization and loopback measurement passed; physical Explorer launch remains unverified. Other platforms are deferred. Wails decision after a native dependency/toolchain/security review.
4. The v1.0.0 Windows x64 release passed seven Verify jobs and a fresh official online source/binary vulnerability scan. The published artifact was byte-identical to the Windows-tested executable. Independent security review and performance budgets on representative hardware remain follow-up work; no release or tag changes without maintainer approval.

## Portable preview distribution

The development and main branches' Verify workflow packages a Windows x64 ZIP after the five prerequisite jobs succeed. A seventh job downloads and exercises the exact verified ZIP contents on Windows. It repeats source and binary vulnerability checks and verifies SHA256. These are short-lived GitHub Actions artifacts, not tagged releases. Login to GitHub may be required to download them. Preview executables are unsigned; do not disable endpoint security or run files with mismatched hashes.

Windows: extract the ZIP, double-click `NetExplain-Windows-x64.exe`; the default browser opens a private local dashboard. Keep the console open and close it when done. If automatic open fails, copy the private link from the console. `menu` remains available explicitly. No native WebView or Wails window is claimed. Native Explorer/browser-launch smoke testing remains a manual gate.

Automatic load: opt in with a numeric authorized latency endpoint and an explicitly authorized HTTPS file URL. The client pins a validated resolved address, verifies TLS, disables redirects/proxy/compression and reads at most 16 MiB of payload within 12 seconds. It starts measurements after download headers arrive and stops sampling when the transfer ends; very short transfers cannot provide a reliable comparison. HTTP is allowed only on numeric loopback for lab tests. Measured payload is not total wire bytes, and the download may not saturate a fast link. No upload is generated. The dashboard also retains up to 20 results in volatile session memory and exports JSON only on user action. No history is sent to services or persisted automatically.
