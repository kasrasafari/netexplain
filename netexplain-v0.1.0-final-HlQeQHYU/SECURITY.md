# Security policy

## Report a vulnerability

Use **Security → Report a vulnerability** on the GitHub repository if private reporting is enabled. Otherwise ask the maintainer for a private channel in a public issue. Keep exploit details, raw output, private hosts, tokens and certificate names out of public issues.

Include your NetExplain version, operating system, affected stage, expected behavior, impact and a minimal reproduction against a synthetic service you control. Please avoid testing third-party systems.

## Scope

Reports about destination validation, unintended requests, credential disclosure, terminal injection, resource exhaustion or release integrity are welcome. Use the latest source when confirming a fix. No older maintenance branch is currently designated.

A release requires successful tests, a complete source and history scan, and a conclusive check against the official Go vulnerability database. Unavailable scans block publication. See the [security model](docs/security.md) and [threat model](docs/threat-model.md).

Release builds use reviewed Go 1.26.12. [Release checks](docs/testing.md) require source and executable scans for each supported target. Offline results are limited to the database snapshot date.
