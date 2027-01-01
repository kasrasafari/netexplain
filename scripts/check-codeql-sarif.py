#!/usr/bin/env python3
"""Fail closed on missing, malformed, incomplete or non-clean C# CodeQL SARIF."""
import json
import sys
from pathlib import Path

# CodeQL Action groups rules under tool.extensions (query packs), not
# necessarily tool.driver. Require evidence of the actual C# security suite.
REQUIRED = {
    "cs/path-injection", "cs/command-line-injection",
    "cs/unsafe-deserialization-untrusted-input",
    "cs/cleartext-storage-of-sensitive-information", "cs/redos",
}
MAX_BYTES = 32 * 1024 * 1024


def obj(value, field):
    if not isinstance(value, dict):
        raise ValueError(f"{field} must be an object")
    return value


def arr(value, field):
    if not isinstance(value, list):
        raise ValueError(f"{field} must be an array")
    return value


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError(f"Duplicate SARIF key: {key}")
        result[key] = value
    return result


def inspect(report):
    report = obj(report, "SARIF")
    if report.get("version") != "2.1.0":
        raise ValueError("Unsupported SARIF version")
    runs = arr(report.get("runs"), "runs")
    if not runs:
        raise ValueError("No CodeQL runs")
    findings = []
    rules = set()
    for entry in runs:
        run = obj(entry, "run")
        tool = obj(run.get("tool"), "tool")
        driver = obj(tool.get("driver"), "tool.driver")
        if driver.get("name") != "CodeQL":
            raise ValueError("Unexpected scanner")
        components = [driver] + arr(tool.get("extensions", []), "tool.extensions")
        for value in components:
            component = obj(value, "tool component")
            for item in arr(component.get("rules", []), "component.rules"):
                rule = obj(item, "rule").get("id")
                if not isinstance(rule, str) or not rule:
                    raise ValueError("Missing query rule ID")
                if rule.startswith("cs/"):
                    rules.add(rule)
        # A CodeQL analysis can return a valid empty results array, but
        # omission is not proof of a clean scan. Never filter by severity,
        # suppression state, rule identity or location.
        for value in arr(run.get("results"), "run.results"):
            finding = obj(value, "result")
            rule = finding.get("ruleId")
            findings.append(rule if isinstance(rule, str) and rule else "(unknown rule)")
        for value in arr(run.get("invocations", []), "run.invocations"):
            invocation = obj(value, "invocation")
            if invocation.get("executionSuccessful") is False:
                raise ValueError("CodeQL invocation was unsuccessful")
            for key in ("toolExecutionNotifications", "toolConfigurationNotifications"):
                for value in arr(invocation.get(key, []), key):
                    notification = obj(value, "notification")
                    if notification.get("level") == "error":
                        raise ValueError("CodeQL reported an analysis/configuration error")
    if not REQUIRED.issubset(rules):
        raise ValueError("C# security query metadata incomplete: " + ", ".join(sorted(REQUIRED - rules)))
    if findings:
        # Rule identifiers only, no source excerpts or sensitive values.
        raise ValueError(f"CodeQL findings: {len(findings)} (" + ", ".join(sorted(set(findings))) + ")")
    return len(rules)


def main():
    if len(sys.argv) != 2:
        print("Usage: check-codeql-sarif.py csharp.sarif", file=sys.stderr)
        return 2
    try:
        path = Path(sys.argv[1])
        if path.name != "csharp.sarif" or not path.is_file() or path.stat().st_size > MAX_BYTES:
            raise ValueError("Missing or oversized C# CodeQL report")
        with path.open(encoding="utf-8-sig") as file:
            report = json.load(file, object_pairs_hook=unique_object)
        count = inspect(report)
        print(f"PASS: C# CodeQL security-extended analysis; {count} C# query IDs, no findings")
    except (OSError, ValueError, RecursionError, UnicodeError) as error:
        print(f"FAIL: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
