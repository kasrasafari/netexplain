using System;
using System.Collections.Generic;
using System.Linq;

namespace NetExplain.Desktop
{
    internal static class Tests
    {
        private static void Check(bool condition, string message) { if (!condition) throw new InvalidOperationException(message); }
        private static Evidence.Stats Stats(int successes, double median)
        { return new Evidence.Stats { Success = successes, Failed = 8 - successes, Median = median }; }
        private static int Main()
        {
            Check(Evidence.Compare(Stats(8,50), Stats(8,20), Stats(8,52)) == "IMPROVED_DELAY", "reversible delay");
            Check(Evidence.Compare(Stats(8,20), Stats(8,50), Stats(8,21)) == "WORSE_DELAY", "degradation");
            Check(Evidence.Compare(Stats(8,20), Stats(8,10), Stats(8,60)) == "UNSTABLE_BASELINE", "unstable A");
            Check(Evidence.Compare(Stats(5,20), Stats(8,20), Stats(6,20)) == "IMPROVED_RESPONSES", "response improvement");
            Check(Evidence.Compare(Stats(8,20), Stats(5,20), Stats(8,20)) == "WORSE_RESPONSES", "response deterioration");
            var unavailable = Stats(7,20); unavailable.Unavailable = 1;
            Check(Evidence.Compare(Stats(8,20), unavailable, Stats(8,20)) == "INSUFFICIENT", "missing evidence");
            var data = new Dictionary<string, object> { { "target","private.invalid" }, { "summary", new Dictionary<string, object> { { "succeeded", 7 }, { "median_ms", 31.5d }, { "secret", "10.0.0.1" } } } };
            string redacted = String.Join("\n", Evidence.Summary(data));
            Check(redacted.Contains("31.5") && !redacted.Contains("private.invalid") && !redacted.Contains("10.0.0.1"), "redaction");
            var a = new SortedDictionary<string,string> { { "private-adapter-id", "192.168.10.1" } };
            var b = new SortedDictionary<string,string> { { "private-adapter-id", "192.168.10.2" } };
            string drift = Evidence.Drift(a,b);
            Check(drift.Contains("1 changed") && !drift.Contains("192.168") && !drift.Contains("private-adapter"), "configuration drift");
            Check(Evidence.Drift(a,a) == "", "no drift");
            Check(Evidence.Trial(new List<Dictionary<string,object>>()).Count == 1, "incomplete trial");
            var round = new Dictionary<string,object> { { "at", "2026-12-31T12:00:00Z" }, { "finding", "CONTROL_FAILURE" }, { "tcp_a", new Dictionary<string,object> { { "status", "PASS" }, { "duration_ms", 21 }, { "target", "198.51.100.1" } } } };
            var recording = new Dictionary<string,object> { { "rounds", new[] { round } }, { "marks", new[] { "2026-12-31T12:00:00Z" } }, { "target", "secret.invalid" } };
            string summary = String.Join("\n", Evidence.Summary(recording));
            Check(summary.Contains("Completed observations: 1") && summary.Contains("21.0 ms") && summary.Contains("User marked") && !summary.Contains("198.51.100.1") && !summary.Contains("secret.invalid"), "recorder evidence timeline and redaction");
            var modes = ModeCatalog.All();
            Check(modes.Length == 15 && modes.Select(m => m.Key).Distinct().Count() == 15, "all fifteen mode keys");
            Check(modes.All(m => !String.IsNullOrWhiteSpace(m.Purpose) && !String.IsNullOrWhiteSpace(m.Steps) && !String.IsNullOrWhiteSpace(m.Interpretation)), "purpose, steps and interpretation for each mode");
            Check(modes.Select(m => m.Steps).Distinct().Count() == 15 && modes.Select(m => m.Interpretation).Distinct().Count() == 15, "mode-specific guidance");
            Check(modes.Single(m => m.Key == "inventory").Steps.Contains("without switching") && modes.Single(m => m.Key == "proof").Steps.Contains("only if safe") && modes.Single(m => m.Key == "udp-echo").Steps.Contains("permission"), "critical guidance");
            Console.WriteLine("PASS: all 15 mode guides are complete and distinct");
            Console.WriteLine("PASS: native desktop comparison, abstention, redaction and local configuration drift");
            return 0;
        }
    }
}
