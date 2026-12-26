# Changelog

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
