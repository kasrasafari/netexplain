# NetExplain

Windows x64 native desktop network diagnostics. The desktop uses WPF and an isolated Go measurement worker communicating over private pipes. No external browser, localhost web dashboard, subscription, admin rights or network configuration changes.

**Version 2.0.1** · [GitHub Releases](https://github.com/kasrasafari/netexplain/releases). Download the matching version's ZIP and checksum manifest; older release files use a different architecture.

## Windows package

Download NetExplain-Windows-x64.zip and SHA256SUMS from the same release. Verify the archive using PowerShell:

```powershell
$line = (Get-Content .\SHA256SUMS -Raw).Trim()
if ($line -notmatch '^([0-9a-f]{64})  NetExplain-Windows-x64\.zip$') { throw 'Invalid checksum manifest' }
if ((Get-FileHash .\NetExplain-Windows-x64.zip -Algorithm SHA256).Hash -ne $Matches[1]) { throw 'SHA256 mismatch' }
Expand-Archive .\NetExplain-Windows-x64.zip -DestinationPath .\NetExplain
```

Open NetExplain.exe from the extracted directory. Keep NetExplain.Engine.exe alongside it. No browser is opened and no listener is required. Windows 10/11 x64 with .NET Framework 4.8 or newer and current security updates is the target. The executables are unsigned; do not disable endpoint security.

## Diagnostics

Each desktop mode includes a short **What this checks**, **How to use** and **How to read results** guide. The guides describe inputs, authorization, measurement steps and limitations before a diagnostic starts.

- Connection health and website diagnosis: DNS, IPv4/IPv6, TCP, TLS and bounded HTTP comparisons.
- Incident recorder with dual TCP/ICMP controls, reference DNS, adaptive delay thresholds, user markers and grouped symptoms.
- Reversible network change verification (A/B/A), with conservative abstention and separate protocol measurements.
- Local adapter configuration drift evidence: link status, addresses, gateway and DNS change categories; no automatic settings changes.
- Gaming/calls and live ICMP stability, DNS resolver comparisons, TCP and authorized UDP echo, manual VPN and load comparisons, bounded download test.
- Local session history and redacted reports. Full technical JSON explicitly saved by the user.

ICMP nonresponse is not necessarily packet loss or game-protocol RTT; sampled evidence cannot establish ISP fault. A/B/A observations are not causal proof. Download tests do not establish link saturation or upload bufferbloat. No telemetry or automatically saved history.

## Source and development

- Go: internal/netexplain, cmd/netexplain-engine. Existing source CLI is preserved.
- WPF: desktop, native Windows UI and local evidence comparison.
- Build: from a Windows developer terminal with Go 1.26.12, Visual Studio MSBuild and .NET Framework 4.8 developer pack, run scripts/build-desktop.ps1.
- [Native architecture, security and testing](docs/native-desktop.md) · [Measurement methodology](docs/design.md) · [Security policy](SECURITY.md) · [Changelog](CHANGELOG.md)

Created by Kasra Sharj Safari. MIT License.
