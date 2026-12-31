using System;
using System.Collections;
using System.Collections.Generic;
using System.Globalization;
using System.Linq;
using System.Net.NetworkInformation;
using System.Text;
using System.Text.RegularExpressions;

namespace NetExplain.Desktop
{
    internal static class Evidence
    {
        internal static Dictionary<string, object> Map(object x) { return x as Dictionary<string, object> ?? new Dictionary<string, object>(); }
        internal static object Get(Dictionary<string, object> d, string key) { object v; return d.TryGetValue(key, out v) ? v : null; }
        internal static string Str(Dictionary<string, object> d, string key) { return Convert.ToString(Get(d, key), CultureInfo.InvariantCulture) ?? ""; }
        internal static List<Dictionary<string, object>> Rows(object x)
        {
            var a = x as IEnumerable;
            return a == null || x is string || x is IDictionary ? new List<Dictionary<string, object>>() :
                a.Cast<object>().OfType<Dictionary<string, object>>().ToList();
        }
        internal static double? Number(object x)
        {
            if (!(x is int || x is long || x is double || x is decimal)) return null;
            double n = Convert.ToDouble(x, CultureInfo.InvariantCulture);
            return Double.IsNaN(n) || Double.IsInfinity(n) || n < 0 ? (double?)null : n;
        }
        internal static string Ms(double? x) { return x.HasValue ? x.Value.ToString("0.0", CultureInfo.InvariantCulture) + " ms" : "Not measured"; }
        internal static string Code(object x)
        {
            string s = x as string ?? "";
            return Regex.IsMatch(s, @"^[A-Z_][A-Z_0-9]{0,59}$") ? s : "UNAVAILABLE";
        }
        internal static string Time(object x)
        {
            DateTimeOffset t;
            return DateTimeOffset.TryParse(x as string, CultureInfo.InvariantCulture, DateTimeStyles.AssumeUniversal, out t) ?
                t.UtcDateTime.ToString("yyyy-MM-dd HH:mm:ss 'UTC'", CultureInfo.InvariantCulture) : "Unavailable";
        }
        internal static readonly string[] Keys = { "tcp_a", "tcp_b", "dns", "echo_a", "echo_b" };
        internal static readonly string[] Labels = { "TCP A", "TCP B", "System DNS", "ICMP A", "ICMP B" };
        internal sealed class Stats
        {
            internal int Success, Failed, Unavailable;
            internal double? Median, P95;
            internal string Text { get { return Success + " successful / " + Failed + " failed / " + Unavailable + " unavailable · median " + Ms(Median) + " · P95 " + Ms(P95); } }
        }
        internal static Stats Measure(IEnumerable<Dictionary<string, object>> rounds, string key)
        {
            var s = new Stats(); var v = new List<double>();
            bool echo = key == "gateway" || key == "a" || key == "b" || key.StartsWith("echo_", StringComparison.Ordinal);
            var failures = echo ? new[] { "NO_REPLY", "UNREACHABLE" } : key == "dns" ?
                new[] { "TIMEOUT", "NOT_FOUND", "TEMPORARY", "RESOLUTION_FAILED", "FAILED" } :
                new[] { "TIMEOUT", "UNREACHABLE", "REFUSED" };
            foreach (var r in rounds)
            {
                var stage = Map(Get(r, key)); string status = Str(stage, "status");
                double? n = Number(Get(stage, echo ? "rtt_ms" : "duration_ms"));
                if (status == (echo ? "REPLY" : "PASS") && n.HasValue) v.Add(n.Value);
                else if (failures.Contains(status) && (echo || n.HasValue)) s.Failed++;
                else s.Unavailable++;
            }
            v.Sort(); s.Success = v.Count;
            if (v.Count > 0) { s.Median = (v[(v.Count - 1) / 2] + v[v.Count / 2]) / 2; s.P95 = v[(int)Math.Ceiling(v.Count * .95) - 1]; }
            return s;
        }

        internal static string Compare(Stats a, Stats b, Stats restored)
        {
            var all = new[] { a, b, restored };
            if (all.Any(s => s.Unavailable != 0 || s.Success + s.Failed != 8)) return "INSUFFICIENT";
            if (Math.Abs(a.Success - restored.Success) > 1) return "UNSTABLE_BASELINE";
            if (b.Success >= a.Success + 2 && b.Success >= restored.Success + 2) return "IMPROVED_RESPONSES";
            if (b.Success <= a.Success - 2 && b.Success <= restored.Success - 2) return "WORSE_RESPONSES";
            if (all.All(s => s.Success == 8 && s.Median.HasValue))
            {
                double x = a.Median.Value, y = b.Median.Value, z = restored.Median.Value;
                if (Math.Abs(x - z) > Math.Max(5, Math.Max(x, z) * .2)) return "UNSTABLE_BASELINE";
                if (x - y >= Math.Max(5, x * .2) && z - y >= Math.Max(5, z * .2)) return "IMPROVED_DELAY";
                if (y - x >= Math.Max(5, x * .2) && y - z >= Math.Max(5, z * .2)) return "WORSE_DELAY";
            }
            return "NO_CLEAR_CHANGE";
        }

        internal static List<string> Trial(List<Dictionary<string, object>> windows)
        {
            var result = new List<string>();
            DateTimeOffset previous = DateTimeOffset.MinValue;
            var plan = windows.Count == 0 ? Map(null) : Map(Get(windows[0], "plan"));
            foreach (var w in windows)
            {
                DateTimeOffset start, end;
                var p = Map(Get(w, "plan"));
                if (Str(w, "state") != "finished" || Rows(Get(w, "rounds")).Count != 8 || Str(p, "duration") != "trial" ||
                    Str(p, "first") != Str(plan, "first") || Str(p, "second") != Str(plan, "second") ||
                    !DateTimeOffset.TryParse(Str(w, "started_at"), out start) || !DateTimeOffset.TryParse(Str(w, "ended_at"), out end) ||
                    end < start || (previous != DateTimeOffset.MinValue && (start < previous || start - previous > TimeSpan.FromMinutes(30))))
                    return new List<string> { "Incomplete or mismatched comparison; no inference." };
                previous = end;
            }
            if (windows.Count != 3) return new List<string> { "Complete all three matching phases." };
            bool up = false, down = false, adequate = false;
            for (int i = 0; i < Keys.Length; i++)
            {
                var stats = windows.Select(w => Measure(Rows(Get(w, "rounds")), Keys[i])).ToArray();
                string v = Compare(stats[0], stats[1], stats[2]);
                adequate |= v != "INSUFFICIENT" && v != "UNSTABLE_BASELINE";
                up |= v.StartsWith("IMPROVED", StringComparison.Ordinal); down |= v.StartsWith("WORSE", StringComparison.Ordinal);
                result.Add(Labels[i] + " · " + v.Replace('_', ' ') + "\nA " + stats[0].Text + "\nB " + stats[1].Text + "\nRestored " + stats[2].Text);
            }
            result.Insert(0, up && down ? "Trade-off: some metrics improved, others worsened." : up ? "Observed improvement in at least one metric." : down ? "Observed degradation in at least one metric." : adequate ? "No clear reversible change established." : "Insufficient or unstable evidence; no comparison conclusion.");
            result.Add("Sequential, user-labeled comparison. Not causal proof; DNS may cache.");
            return result;
        }

        // Redacted export is constructed from strictly selected numeric and
        // enumerated fields. No raw target, certificate, URL or free text.
        internal static List<string> Summary(Dictionary<string, object> d)
        {
            var lines = new List<string>();
            var windows = Rows(Get(d, "trial_windows"));
            if (windows.Count > 0) return Trial(windows);
            var rounds = Rows(Get(d, "rounds"));
            if (d.ContainsKey("rounds"))
            {
                lines.Add("Completed observations: " + rounds.Count);
                for (int i = 0; i < Keys.Length; i++) lines.Add(Labels[i] + " · " + Measure(rounds, Keys[i]).Text);
                foreach (var x in Rows(Get(d, "incidents")).Take(1200))
                    lines.Add(Time(Get(x, "first_observed")) + " — " + Time(Get(x, "last_observed")) + " · " + Code(Get(x, "finding")) + " · " + Number(Get(x, "rounds")));
                var markers = Get(d, "marks") as IEnumerable;
                if (markers != null) foreach (var m in markers)
                {
                    DateTimeOffset mark;
                    double closest = 10001; string finding = "No observation within 10 seconds";
                    if (DateTimeOffset.TryParse(m as string, out mark))
                    {
                        foreach (var round in rounds)
                        {
                            DateTimeOffset start, end;
                            if (!DateTimeOffset.TryParse(Str(round,"at"), out start) || !DateTimeOffset.TryParse(Str(round,"finished"),out end) || end < start) continue;
                            double delta = mark < start ? (start-mark).TotalMilliseconds : mark > end ? (mark-end).TotalMilliseconds : 0;
                            if (delta <= 10000 && delta < closest) { closest = delta; finding = Code(Get(round,"finding")) + " · " + (delta/1000).ToString("0.0",CultureInfo.InvariantCulture) + " s from observation"; }
                        }
                    }
                    lines.Add("User marked " + Time(m) + " · " + finding);
                }
                lines.Add("Reference observations only; no proof of ISP fault or exact outage duration.");
                foreach (var row in rounds.Take(1200))
                    lines.Add(Time(Get(row, "at")) + " · " + Code(Get(row, "finding")) + " · " + String.Join(" / ", Keys.Select((key,i) => Labels[i] + " " + Code(Get(Map(Get(row,key)), "status")) + " " + Ms(Number(Get(Map(Get(row,key)), key.StartsWith("echo_", StringComparison.Ordinal) ? "rtt_ms" : "duration_ms"))))));
                return lines;
            }
            var paths = Rows(Get(d, "snapshots"));
            if (d.ContainsKey("snapshots"))
            {
                lines.Add("Completed ICMP rounds: " + paths.Count);
                foreach (string k in new[] { "gateway", "a", "b" }) lines.Add(k + " · " + Measure(paths, k).Text);
                lines.Add("Echo nonresponses are not necessarily packet loss.");
                return lines;
            }
            Walk(d, "", lines, 0);
            if (lines.Count == 0) lines.Add("No measured values available; review the explicit technical result.");
            return lines.Take(400).ToList();
        }

        private static readonly HashSet<string> Fields = new HashSet<string>(new[] {
            "status","overall_status","code","evidence_strength","network","duration_ms","rtt_ms","median_ms","p95_ms",
            "mean_adjacent_variation_ms","minimum_ms","maximum_ms","attempted","succeeded","failed","download_bytes","http_status","status_code",
            "total_ms","ttfb_ms","trusted","hostname_verified","rounds","count"
        }, StringComparer.Ordinal);
        private static readonly HashSet<string> Containers = new HashSet<string>(new[] {
            "summary","diagnosis","subject","control","dns","ipv4","ipv6","tcp","tls","http","attempts","results",
            "baseline","loaded","before","after","system","direct","paths","web","gateway","a","b","findings"
        }, StringComparer.Ordinal);
        private static void Walk(Dictionary<string, object> d, string prefix, List<string> lines, int depth)
        {
            if (depth > 8 || lines.Count > 400) return;
            foreach (var item in d)
            {
                string key = item.Key;
                if (Fields.Contains(key))
                {
                    var n = Number(item.Value);
                    if (n.HasValue) lines.Add(prefix + key + ": " + n.Value.ToString("0.##", CultureInfo.InvariantCulture));
                    else if (item.Value is bool) lines.Add(prefix + key + ": " + item.Value);
                    else if (key == "evidence_strength") lines.Add(prefix + key + ": " + (String.Equals(item.Value as string, "repeated observation", StringComparison.Ordinal) ? "repeated observation" : "insufficient"));
                    else if (key == "status" || key == "overall_status" || key == "code" || key == "network") lines.Add(prefix + key + ": " + Code(item.Value));
                }
                else if (Containers.Contains(key))
                {
                    var child = item.Value as Dictionary<string, object>;
                    if (child != null) Walk(child, prefix + key + " · ", lines, depth + 1);
                    else { int i = 0; foreach (var row in Rows(item.Value).Take(64)) Walk(row, prefix + key + " " + (++i) + " · ", lines, depth + 1); }
                }
            }
        }

        // Read-only, local adapter configuration snapshot. Raw addresses are
        // kept in memory only for equality checks, never in redacted reports.
        internal static SortedDictionary<string, string> Configuration()
        {
            var result = new SortedDictionary<string, string>(StringComparer.Ordinal);
            foreach (var nic in NetworkInterface.GetAllNetworkInterfaces().Take(128))
            {
                var p = nic.GetIPProperties();
                result[nic.Id] = nic.OperationalStatus + "|" + nic.NetworkInterfaceType + "|" +
                    String.Join(",", p.UnicastAddresses.Select(x => x.Address.ToString()).OrderBy(x => x, StringComparer.Ordinal)) + "|" +
                    String.Join(",", p.GatewayAddresses.Select(x => x.Address.ToString()).OrderBy(x => x, StringComparer.Ordinal)) + "|" +
                    String.Join(",", p.DnsAddresses.Select(x => x.ToString()).OrderBy(x => x, StringComparer.Ordinal));
            }
            return result;
        }
        internal static string Drift(SortedDictionary<string, string> a, SortedDictionary<string, string> b)
        {
            int added = b.Keys.Except(a.Keys).Count(), removed = a.Keys.Except(b.Keys).Count();
            int changed = 0, link = 0, address = 0, gateway = 0, dns = 0;
            foreach (string key in a.Keys.Intersect(b.Keys))
            {
                if (a[key] == b[key]) continue;
                changed++;
                string[] before = a[key].Split('|'), after = b[key].Split('|');
                if (before.Length != 5 || after.Length != 5) continue;
                if (before[0] != after[0] || before[1] != after[1]) link++;
                if (before[2] != after[2]) address++;
                if (before[3] != after[3]) gateway++;
                if (before[4] != after[4]) dns++;
            }
            return added + removed + changed == 0 ? "" : "Adapter configuration changed · " + added + " added, " + removed + " removed, " + changed + " changed; link " + link + ", addresses " + address + ", gateway " + gateway + ", DNS " + dns + ". Temporal association only.";
        }
    }
}
