"""Regression tests for the fail-closed CodeQL gate."""
import copy
import importlib.util
import unittest
from pathlib import Path

spec = importlib.util.spec_from_file_location("sarif_gate", Path(__file__).with_name("check-codeql-sarif.py"))
gate = importlib.util.module_from_spec(spec)
spec.loader.exec_module(gate)


class GateTests(unittest.TestCase):
    def setUp(self):
        self.report = {"version": "2.1.0", "runs": [{
            "tool": {"driver": {"name": "CodeQL", "rules": []},
                     "extensions": [{"name": "codeql/csharp-queries",
                                     "rules": [{"id": name} for name in sorted(gate.REQUIRED)]}]},
            "results": [], "invocations": [{"executionSuccessful": True}],
        }]}
        self.run = self.report["runs"][0]

    def test_grouped_rules(self):
        self.assertEqual(gate.inspect(self.report), len(gate.REQUIRED))

    def test_legacy_driver_rules(self):
        self.run["tool"]["driver"]["rules"] = self.run["tool"].pop("extensions")[0]["rules"]
        self.assertEqual(gate.inspect(self.report), len(gate.REQUIRED))

    def test_any_finding_fails_even_suppressed_or_note(self):
        for result in [{"ruleId": "cs/redos", "level": "note", "suppressions": [{"kind": "inSource"}]},
                       {"ruleId": "other-rule"}, {}]:
            with self.subTest(result=result), self.assertRaises(ValueError):
                self.run["results"] = [result]
                gate.inspect(self.report)

    def test_missing_results_and_rules(self):
        for field in ("results", "tool"):
            report = copy.deepcopy(self.report)
            del report["runs"][0][field]
            with self.subTest(field=field), self.assertRaises(ValueError):
                gate.inspect(report)
        self.run["tool"]["extensions"][0]["rules"].pop()
        with self.assertRaises(ValueError):
            gate.inspect(self.report)

    def test_failed_or_error_notification(self):
        for invocation in [{"executionSuccessful": False},
                           {"toolExecutionNotifications": [{"level": "error"}]}]:
            with self.subTest(invocation=invocation), self.assertRaises(ValueError):
                self.run["invocations"] = [invocation]
                gate.inspect(self.report)

    def test_invalid_empty_or_other_scanner(self):
        for report in [{}, {"version": "2.1.0", "runs": []}, {"version": "2.0", "runs": []}]:
            with self.subTest(report=report), self.assertRaises(ValueError):
                gate.inspect(report)
        self.run["tool"]["driver"]["name"] = "Other"
        with self.assertRaises(ValueError):
            gate.inspect(self.report)

    def test_duplicate_keys(self):
        with self.assertRaises(ValueError):
            gate.unique_object([("results", []), ("results", [])])


if __name__ == "__main__":
    unittest.main()
