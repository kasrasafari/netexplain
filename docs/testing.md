# Testing and release checks

## Run the application tests

Use a maintained Go toolchain supporting Go 1.26.12 or newer. From the module root, with the compiler installed, the default suite needs no public internet access.

```sh
go mod verify
go mod tidy -diff
go vet ./...
go test -count=1 -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
go test -race -count=1 ./...
go test -run='^$' -fuzz=FuzzTarget -fuzztime=60s -fuzzminimizetime=2s -parallel=2 ./internal/netexplain
```

The race detector requires a supported platform with cgo and a compatible C compiler. Integration tests use injected DNS answers, ephemeral certificates and loopback HTTP services. If socket creation is forbidden, protocol fixtures can use net.Pipe and native tests report skips. Set `NETEXPLAIN_REQUIRE_LOOPBACK=1` to require both native families. CI uses that setting.

The menu tests exercise every numbered choice with local fixtures, malformed and oversized input, EOF, output failures, both color modes and explicit JSON export. CLI and menu share the same security policy and diagnostic engine. Real interactive Windows console behavior should also be smoke-tested by double-clicking the release executable.

## Maintainer workflow

Run Make in a trusted, non-root Linux checkout with Bash, GNU Make, Git, Python 3, a C compiler and the tools listed below. The application has no Python dependency. The Makefile invokes scripts through their interpreters, so ZIP extraction and web upload do not require executable file modes.

| Target | Purpose |
| --- | --- |
| `make doctor` | Check workspace permissions, tools, temporary file cleanup and both native loopback families. |
| `make build` | Build development and stripped binaries locally. |
| `make local-check` | Check module consistency, publication files, formatting, vet, Staticcheck, GolangCI-Lint with Gosec, tests, at least 90% statement coverage, race and cgo-free tests. |
| `make verify` | Run local checks and require the native networking probe. |
| `make fuzz` | Exercise the target parser for 60 seconds with two workers. |
| `make benchmark` | Collect three samples per benchmark. See [measurement guidance](benchmarks.md). |
| `make cross-build` | Compile Windows x64 and verify SHA256SUMS in .local/release. |
| `make audit-offline` | Rebuild and scan the Windows x64 source and binary pair with a verified local database. |
| `make secrets` | Scan Git publication candidates, exact staged blobs and committed history with Gitleaks. |
| `make vulnerability` | Check the host source and Windows x64 source and binary against the official Go database online. |
| `make release-check` | Require verification, fuzzing, a successful vulnerability scan, a clean committed checkout, benchmarks and cross-builds. |

The full security workflow requires Git history. A source tree without Git metadata can still be built and tested with the direct Go commands. The [CI definition](../.github/workflows/ci.yml) records pinned tool versions. Gitleaks 8.16 uses detect and newer versions can use dir and git. Staticcheck and GolangCI-Lint v2 are required for linting.

## Release policy

The Verify workflow runs native Windows x64 jobs with Go 1.26.12 and stable, retaining race, coverage and cgo-free tests. Linux-hosted analysis and vulnerability jobs check source, tests, secrets, Windows builds and the official database. The release-gate requires all three groups; a gated Windows preview is then downloaded and executed on a Windows runner to check its SHA256, version, dashboard assets, session authorization and loopback diagnostics. All seven jobs must succeed on the exact release revision. No macOS or Linux executable is released. Neither Verify nor Make publishes releases.

Treat HTTP 403, unavailable databases, skipped jobs and inconclusive results as blockers. Require the exact revision to pass hosted CI and the release check. Verify the SHA256SUMS manifest again before distributing any binary. Cross-build success alone does not establish native support.

### Compiler and database controls

Put the verified Go 1.26.12 installation first on PATH. The module sets the minimum. Release scripts disable automatic toolchain switching, require the reviewed patch and inspect each executable's compiler metadata. To adopt a newer supported patch, review its provenance and security fixes, update the version checks, module, CI and documentation together, then repeat the full matrix. CI also tests stable for forward compatibility.

For an offline rehearsal, independently verify the official Go database snapshot and extract it under .local. Set NETEXPLAIN_VULN_DB to the absolute directory containing index/db.json, then run `make audit-offline`. Record the snapshot date. The result only covers known issues in that snapshot. Official release checks always use the live official database and ignore the offline setting. Only distribute artifacts from a successful release check on the approved revision.
