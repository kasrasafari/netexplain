# Changelog

## v0.1.0 — Unreleased

Initial release candidate for a standalone HTTP and HTTPS diagnostic CLI.

- Require Go 1.26.12 and scan source and binaries for all five release targets.
- Trace resolver, TCP, TLS and HTTP stages for a single destination, with separate IPv4 and IPv6 results.
- Retain failed address attempts while reporting successful fallback and partial connectivity.
- Distinguish application responses such as 401, 429 and 500 from transport failures.
- Report certificate validity, hostname checks, response timing and suggested next steps in text or JSON v1.
- Bound diagnostic work and prevent automatic redirect traversal, implicit proxying and unverified TLS fallback.
