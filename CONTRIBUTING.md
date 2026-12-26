# Contributing to NetExplain

Start with a small, reproducible example. For a diagnostic error, describe the expected stage, actual finding and address family. Redact internal addresses and credentials. Use the [private reporting process](SECURITY.md) for security issues.

1. Work from a trusted checkout using a maintained Go version that supports Go 1.26.12.
2. Keep the CLI portable and the runtime standard-library only. Preserve verified TLS, bounded requests, origin-only reporting and the [JSON v1 contract](docs/architecture.md).
3. Add a regression test that fails for the original bug. Use injected resolvers, in-memory streams or loopback servers. Ordinary tests must work without public internet access.
4. Format changed Go files and run the [verification workflow](docs/testing.md). Include the results and any unavailable platform checks in your pull request.
5. Explain changes to exit codes, diagnostic evidence, performance or platform behavior. Update documentation and the changelog when user-visible behavior changes.

Do not submit generated binaries, credentials, private fixtures or machine-specific files. Write project content in English.
