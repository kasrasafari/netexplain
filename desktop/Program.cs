using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Linq;
using System.Net.NetworkInformation;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Automation;
using System.Windows.Controls;
using System.Windows.Media;
using System.Windows.Shapes;
using Microsoft.Win32;

namespace NetExplain.Desktop
{
    internal static class Program
    {
        [DllImport("kernel32.dll", SetLastError = true)]
        [return: MarshalAs(UnmanagedType.Bool)]
        private static extern bool SetDefaultDllDirectories(uint flags);

        [STAThread]
        private static void Main()
        {
            // Search system libraries only instead of the current directory.
            if (!SetDefaultDllDirectories(0x00000800))
            {
                MessageBox.Show("Could not establish a safe DLL search policy.", "NetExplain");
                return;
            }
            var app = new Application { ShutdownMode = ShutdownMode.OnMainWindowClose };
            app.Run(new Workspace());
        }
    }

    internal sealed class Mode
    {
        internal readonly string Key, Title, Description, LabelA, ValueA, LabelB, ValueB;
        internal Mode(string key, string title, string desc, string la, string a, string lb = "", string b = "")
        { Key = key; Title = title; Description = desc; LabelA = la; ValueA = a; LabelB = lb; ValueB = b; }
    }

    internal sealed class Workspace : Window
    {
        private static readonly Brush BackgroundBrush = ColorBrush("#0C1220");
        private static readonly Brush Panel = ColorBrush("#151E2E");
        private static readonly Brush Line = ColorBrush("#29374C");
        private static readonly Brush White = ColorBrush("#EAF0F8");
        private static readonly Brush Muted = ColorBrush("#AAB9CD");
        private static readonly Brush Accent = ColorBrush("#63E6BE");
        private static readonly Brush Ink = ColorBrush("#102724");
        private static readonly Brush Blue = ColorBrush("#8BB8FF");
        private static readonly Brush Amber = ColorBrush("#F4C177");

        private readonly Mode[] modes = {
            new Mode("health","Connection health","Compare two websites and independent IPv4 controls. DNS, TCP, TLS and HTTP observations.","Website A","https://example.com","Website B","https://www.google.com"),
            new Mode("recorder","Incident recorder","Detect sampled interruptions across two numeric TCP controls, IPv4 echo and system DNS. Mark the moment an issue occurs.","Target A · IPv4:port","1.1.1.1:443","Target B · IPv4:port","8.8.8.8:443"),
            new Mode("proof","Verify a network change","Measure A, one manual change B, and restored A; eight rounds each. Restore only if safe. This is not a causal proof.","Target A · IPv4:port","1.1.1.1:443","Target B · IPv4:port","8.8.8.8:443"),
            new Mode("watch","Live stability","Native IPv4 echo to two references and shared private next hop. Measures reply time, not raw packet loss.","IPv4 A","1.1.1.1","IPv4 B","8.8.8.8"),
            new Mode("gaming","Gaming & calls","Watch reference ICMP delay, variation and nonresponses alongside actual in-game or call statistics.","IPv4 A","1.1.1.1","IPv4 B","8.8.8.8"),
            new Mode("diagnose","Website diagnosis","Compare an affected website against an authorized reference. TLS validation and bounded HTTP; no redirect traversal.","Affected website","","Control website","https://example.com"),
            new Mode("dns-rank","Compare DNS","Compare system, Cloudflare, Google and Quad9 for a public domain. Caching can affect results.","Public domain","example.com"),
            new Mode("vpn","VPN comparison","Measure TCP before and after a user-controlled VPN change. No automatic changes; use the reversible experiment for stronger evidence.","IPv4:port","1.1.1.1:443"),
            new Mode("load","Manual load comparison","Measure TCP idle and under a user-controlled load. Does not prove saturation.","IPv4:port","1.1.1.1:443"),
            new Mode("load-test","Bounded download test","Compare latency during an authorized HTTPS download capped at 16 MiB and 12 seconds. No upload or saturation claim.","IPv4:port","1.1.1.1:443","Authorized HTTPS file URL",""),
            new Mode("latency","TCP connect time","Ten bounded TCP connect-and-close operations.","Numeric IP:port","1.1.1.1:443"),
            new Mode("monitor","TCP stability","Thirty bounded TCP connections; median, P95, adjacent variation and failures.","Numeric IP:port","1.1.1.1:443"),
            new Mode("udp-echo","UDP echo","Authorized compatible echo service only. Not a game protocol or one-way loss measurement.","Numeric IP:port",""),
            new Mode("dns-benchmark","Custom DNS resolver","Compare system lookup against an explicitly authorized IPv4/IPv6 resolver on port 53.","Public domain","example.com","Resolver IP:53","1.1.1.1:53"),
            new Mode("inventory","Adapter change evidence","Compare local adapter status, addresses, gateways and DNS configuration. No traffic or system changes.","","","","")
        };

        private readonly StackPanel menu = new StackPanel();
        private readonly TextBlock heading = Text("", 29, White), description = Text("", 14, Muted), status = Text("Ready", 14, Accent);
        private readonly TextBlock labelA = Text("", 13, Muted), labelB = Text("", 13, Muted), phase = Text("", 15, Blue);
        private readonly TextBox first = Input("TargetA"), second = Input("TargetB");
        private readonly ComboBox duration = new ComboBox { MinHeight = 38, Width = 134, FontSize = 14 };
        private readonly CheckBox consent = new CheckBox { Content = "I authorize measurements to the selected destinations.", Foreground = White, FontSize = 13, Margin = new Thickness(0, 12, 0, 12) };
        private readonly Button start = Action("Run check", "Run", true), stop = Action("Stop", "Stop", false), mark = Action("Mark incident", "Mark", false);
        private readonly Button redacted = Action("Save redacted", "Redacted", false), full = Action("Save JSON", "FullReport", false), clear = Action("Clear results", "Clear", false);
        private readonly StackPanel targetA = new StackPanel(), targetB = new StackPanel(), results = new StackPanel(), history = new StackPanel();
        private readonly Canvas chart = new Canvas { Height = 162, Background = BackgroundBrush, ClipToBounds = true, Margin = new Thickness(0, 12, 0, 12) };
        private readonly TextBox raw = new TextBox { IsReadOnly = true, TextWrapping = TextWrapping.Wrap, VerticalScrollBarVisibility = ScrollBarVisibility.Auto, MaxHeight = 300, Background = BackgroundBrush, Foreground = Muted, BorderBrush = Line, FontFamily = new FontFamily("Consolas"), FontSize = 11 };
        private readonly List<Dictionary<string, object>> windows = new List<Dictionary<string, object>>();
        private readonly List<Dictionary<string, object>> archive = new List<Dictionary<string, object>>();
        private readonly List<Dictionary<string, object>> driftEvents = new List<Dictionary<string, object>>();
        private Dictionary<string, object> latest, baseline;
        private SortedDictionary<string, string> lastConfig;
        private Engine engine;
        private CancellationTokenSource active;
        private Mode mode;
        private long recordingId;
        private bool stopRequested, closing;

        internal Workspace()
        {
            Title = "NetExplain 2.0"; Width = 1230; Height = 830; MinWidth = 920; MinHeight = 650;
            WindowStartupLocation = WindowStartupLocation.CenterScreen; Background = BackgroundBrush;
            FontFamily = new FontFamily("Segoe UI"); Foreground = White;
            var grid = new Grid();
            grid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(250) });
            grid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            var sidebar = new StackPanel { Margin = new Thickness(18, 19, 16, 20) };
            sidebar.Children.Add(Text("NETEXPLAIN", 23, White, true));
            sidebar.Children.Add(Text("Windows network diagnostics", 12, Muted));
            sidebar.Children.Add(Text("DIAGNOSTICS", 11, Muted, true, 24));
            sidebar.Children.Add(menu);
            foreach (var m in modes)
            {
                var b = Action(m.Title, "Mode_" + m.Key, false); b.HorizontalContentAlignment = HorizontalAlignment.Left;
                b.HorizontalAlignment = HorizontalAlignment.Stretch; b.Margin = new Thickness(0, 2, 0, 2); b.Padding = new Thickness(9, 7, 9, 7); b.FontSize = 13;
                b.Click += delegate { Select(m); }; menu.Children.Add(b);
            }
            sidebar.Children.Add(Text("Local execution · no telemetry", 12, Muted, false, 24));
            var sideScroll = new ScrollViewer { Content = sidebar, VerticalScrollBarVisibility = ScrollBarVisibility.Auto };
            Grid.SetColumn(sideScroll, 0); grid.Children.Add(sideScroll);
            var main = new StackPanel { Margin = new Thickness(26, 22, 30, 30) };
            Grid.SetColumn(main, 1);
            main.Children.Add(heading); main.Children.Add(description);
            var setup = new StackPanel();
            setup.Children.Add(phase);
            targetA.Children.Add(labelA); targetA.Children.Add(first); targetB.Children.Add(labelB); targetB.Children.Add(second);
            var fields = new Grid { Margin = new Thickness(0, 14, 0, 0) };
            fields.ColumnDefinitions.Add(new ColumnDefinition()); fields.ColumnDefinitions.Add(new ColumnDefinition());
            targetA.Margin = new Thickness(0, 0, 8, 0); targetB.Margin = new Thickness(8, 0, 0, 0);
            fields.Children.Add(targetA); Grid.SetColumn(targetB, 1); fields.Children.Add(targetB); setup.Children.Add(fields);
            duration.ItemsSource = new[] { "1", "5", "15", "60" }; duration.SelectedIndex = 1;
            AutomationProperties.SetAutomationId(duration, "Duration");
            setup.Children.Add(duration); setup.Children.Add(consent); AutomationProperties.SetAutomationId(consent, "Consent");
            var buttons = new WrapPanel(); buttons.Children.Add(start); buttons.Children.Add(stop); buttons.Children.Add(mark); setup.Children.Add(buttons);
            setup.Children.Add(status); AutomationProperties.SetAutomationId(status, "Status");
            main.Children.Add(Card(setup));
            var resultPanel = new StackPanel(); resultPanel.Children.Add(Text("Results", 20, White, true));
            resultPanel.Children.Add(chart); resultPanel.Children.Add(results); AutomationProperties.SetAutomationId(results, "Results");
            var export = new WrapPanel(); export.Children.Add(redacted); export.Children.Add(full); export.Children.Add(clear); resultPanel.Children.Add(export);
            var expander = new Expander { Header = "Technical JSON · may contain private addresses", Foreground = Muted, Content = raw, Margin = new Thickness(0, 8, 0, 0) };
            resultPanel.Children.Add(expander); main.Children.Add(Card(resultPanel));
            var historyPanel = new StackPanel(); historyPanel.Children.Add(Text("Session history", 18, White, true)); historyPanel.Children.Add(history); main.Children.Add(Card(historyPanel));
            var scroll = new ScrollViewer { Content = main, VerticalScrollBarVisibility = ScrollBarVisibility.Auto, HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled };
            Grid.SetColumn(scroll, 1); grid.Children.Add(scroll); Content = grid;
            start.Click += async delegate { await Run(); };
            stop.Click += async delegate { await Stop(); };
            mark.Click += async delegate { await Mark(); };
            redacted.Click += delegate { Save(false); }; full.Click += delegate { Save(true); };
            clear.Click += delegate { if (active == null) { latest = null; windows.Clear(); archive.Clear(); driftEvents.Clear(); lastConfig = null; history.Children.Clear(); Select(mode); } };
            chart.SizeChanged += delegate { if (latest != null) DrawChart(latest); };
            Closing += delegate { closing = true; if (active != null) active.Cancel(); if (engine != null) engine.Dispose(); };
            Select(modes[0]);
        }

        private static Brush ColorBrush(string value) { var b = new SolidColorBrush((Color)ColorConverter.ConvertFromString(value)); b.Freeze(); return b; }
        private static TextBlock Text(string text, double size, Brush color, bool bold = false, double top = 0)
        { return new TextBlock { Text = text, FontSize = size, Foreground = color, FontWeight = bold ? FontWeights.SemiBold : FontWeights.Normal, TextWrapping = TextWrapping.Wrap, Margin = new Thickness(0, top, 0, 5) }; }
        private static TextBox Input(string id)
        {
            var b = new TextBox { Background = BackgroundBrush, Foreground = White, BorderBrush = Line, Padding = new Thickness(11, 9, 11, 9), FontSize = 14, MaxLength = 4096, Margin = new Thickness(0, 0, 0, 10), MinHeight = 41 };
            AutomationProperties.SetAutomationId(b, id); return b;
        }
        private static Button Action(string title, string id, bool primary)
        {
            var b = new Button { Content = title, FontSize = 14, FontWeight = FontWeights.SemiBold,
                Foreground = primary ? Ink : White, Background = primary ? Accent : Panel, BorderBrush = primary ? Accent : Line,
                Padding = new Thickness(14, 9, 14, 9), Margin = new Thickness(0, 3, 8, 8), Cursor = System.Windows.Input.Cursors.Hand };
            var factory = new FrameworkElementFactory(typeof(Border)); factory.SetValue(Border.CornerRadiusProperty, new CornerRadius(7));
            factory.SetBinding(Border.BackgroundProperty, new System.Windows.Data.Binding("Background") { RelativeSource = System.Windows.Data.RelativeSource.TemplatedParent });
            factory.SetBinding(Border.BorderBrushProperty, new System.Windows.Data.Binding("BorderBrush") { RelativeSource = System.Windows.Data.RelativeSource.TemplatedParent });
            factory.SetBinding(Border.BorderThicknessProperty, new System.Windows.Data.Binding("BorderThickness") { RelativeSource = System.Windows.Data.RelativeSource.TemplatedParent });
            var presenter = new FrameworkElementFactory(typeof(ContentPresenter)); presenter.SetBinding(FrameworkElement.MarginProperty, new System.Windows.Data.Binding("Padding") { RelativeSource = System.Windows.Data.RelativeSource.TemplatedParent });
            presenter.SetBinding(FrameworkElement.HorizontalAlignmentProperty, new System.Windows.Data.Binding("HorizontalContentAlignment") { RelativeSource = System.Windows.Data.RelativeSource.TemplatedParent });
            factory.AppendChild(presenter);
            var template = new ControlTemplate(typeof(Button)) { VisualTree = factory };
            var disabled = new Trigger { Property = IsEnabledProperty, Value = false }; disabled.Setters.Add(new Setter(OpacityProperty, .45)); template.Triggers.Add(disabled);
            var hover = new Trigger { Property = IsMouseOverProperty, Value = true }; hover.Setters.Add(new Setter(BorderBrushProperty, Blue)); template.Triggers.Add(hover);
            var focused = new Trigger { Property = IsKeyboardFocusedProperty, Value = true }; focused.Setters.Add(new Setter(BorderBrushProperty, Blue)); focused.Setters.Add(new Setter(BorderThicknessProperty, new Thickness(2))); template.Triggers.Add(focused);
            b.Template = template; AutomationProperties.SetAutomationId(b, id); return b;
        }
        private static Border Card(UIElement child)
        { return new Border { Background = Panel, BorderBrush = Line, BorderThickness = new Thickness(1), CornerRadius = new CornerRadius(12), Padding = new Thickness(20), Margin = new Thickness(0, 15, 0, 0), Child = child }; }

        private void Select(Mode m)
        {
            if (active != null) return;
            mode = m; baseline = null; windows.Clear(); latest = null; lastConfig = null; driftEvents.Clear();
            heading.Text = m.Title; description.Text = m.Description; phase.Text = m.Key == "proof" ? "Phase 1 / 3 · original state" : "";
            first.Text = m.ValueA; second.Text = m.ValueB; labelA.Text = m.LabelA; labelB.Text = m.LabelB;
            AutomationProperties.SetName(first, m.LabelA); AutomationProperties.SetName(second, m.LabelB);
            targetA.Visibility = m.LabelA.Length > 0 ? Visibility.Visible : Visibility.Collapsed;
            targetB.Visibility = m.LabelB.Length > 0 ? Visibility.Visible : Visibility.Collapsed;
            duration.Visibility = new[] { "recorder", "watch", "gaming" }.Contains(m.Key) ? Visibility.Visible : Visibility.Collapsed;
            duration.ItemsSource = m.Key == "recorder" ? new[] { "1", "5", "15", "60" } : new[] { "1", "5", "15" };
            duration.SelectedIndex = 1; consent.IsChecked = false; consent.Visibility = m.Key == "inventory" ? Visibility.Collapsed : Visibility.Visible;
            start.Content = m.Key == "proof" ? "Measure original state" : "Run check"; status.Text = "Ready";
            results.Children.Clear(); raw.Text = ""; chart.Children.Clear(); chart.Visibility = Visibility.Collapsed;
            foreach (Button b in menu.Children) b.BorderBrush = (string)AutomationProperties.GetAutomationId(b) == "Mode_" + m.Key ? Accent : Line;
            Busy(false);
        }

        private void Busy(bool busy)
        {
            foreach (Button b in menu.Children) b.IsEnabled = !busy;
            start.IsEnabled = !busy; stop.IsEnabled = busy; mark.IsEnabled = busy && recordingId != 0 && mode.Key == "recorder";
            first.IsEnabled = !busy && baseline == null && (windows.Count == 0 || windows.Count == 3); second.IsEnabled = first.IsEnabled;
            duration.IsEnabled = !busy; consent.IsEnabled = !busy;
            full.IsEnabled = redacted.IsEnabled = !busy && latest != null; clear.IsEnabled = !busy;
        }
        private Engine Worker { get { if (engine == null) engine = new Engine(); return engine; } }
        private string[] Targets(string command) { return mode.LabelB.Length > 0 ? new[] { command, first.Text.Trim(), second.Text.Trim() } : new[] { command, first.Text.Trim() }; }
        private void TrackConfiguration()
        {
            try
            {
                var next = Evidence.Configuration();
                if (lastConfig != null && driftEvents.Count < 1200)
                {
                    string diff = Evidence.Drift(lastConfig, next);
                    if (diff.Length > 0) driftEvents.Add(new Dictionary<string, object> { { "timestamp", DateTimeOffset.UtcNow.ToString("o") }, { "summary", diff } });
                }
                lastConfig = next;
            }
            catch (NetworkInformationException) { }
        }

        private async Task Run()
        {
            if (active != null || closing) return;
            if (mode.Key != "inventory" && consent.IsChecked != true) { status.Text = "Authorize the destinations first."; return; }
            active = new CancellationTokenSource(); stopRequested = false; Busy(true); status.Text = "Measuring…";
            try
            {
                string key = mode.Key;
                if (key != "inventory")
                {
                    if (baseline == null && (key != "proof" || windows.Count == 0 || windows.Count == 3)) { driftEvents.Clear(); lastConfig = null; }
                    TrackConfiguration();
                }
                if (key == "recorder" || key == "proof")
                {
                    if (windows.Count == 3) windows.Clear();
                    string time = key == "proof" ? "trial" : Convert.ToString(duration.SelectedItem, CultureInfo.InvariantCulture);
                    var data = await Record(time, active.Token);
                    if (key == "proof" && Evidence.Str(data, "state") == "finished" && Evidence.Rows(Evidence.Get(data, "rounds")).Count == 8)
                    {
                        windows.Add(data);
                        Render(new Dictionary<string, object> { { "trial_windows", windows.ToArray() } });
                        if (windows.Count == 3) { Remember(); phase.Text = "Comparison complete"; status.Text = "Finished"; start.Content = "Start new experiment"; }
                        else { phase.Text = windows.Count == 1 ? "Phase 2 / 3 · change one setting manually, if safe" : "Phase 3 / 3 · restore original state, if safe";
                            start.Content = windows.Count == 1 ? "Measure changed state" : "Measure restored state"; status.Text = "Wait 3 seconds, authorize again, then measure."; consent.IsChecked = false; }
                    }
                    else { Render(data); Remember(); status.Text = stopRequested ? "Stopped · partial results preserved" : "Finished"; }
                }
                else if (key == "watch" || key == "gaming") { await Watch(active.Token); Remember(); status.Text = stopRequested ? "Stopped" : "Finished"; }
                else if (key == "inventory")
                {
                    bool firstSnapshot = lastConfig == null;
                    var config = Evidence.Configuration(); string change = firstSnapshot ? "" : Evidence.Drift(lastConfig, config); lastConfig = config;
                    driftEvents.Clear();
                    if (change.Length > 0) driftEvents.Add(new Dictionary<string, object> { { "timestamp", DateTimeOffset.UtcNow.ToString("o") }, { "summary", change } });
                    Render(new Dictionary<string, object> { { "count", config.Count }, { "status", "PASS" } });
                    results.Children.Add(Text("Local adapters observed: " + config.Count + ". " + (firstSnapshot ? "Baseline captured. Repeat after changing a network connection." : change.Length > 0 ? change : "No sampled configuration change."), 14, White));
                    Remember(); status.Text = "Finished";
                }
                else if (key == "vpn" || key == "load")
                {
                    var data = await Worker.Call("probe", "latency", first.Text.Trim());
                    if (baseline == null) { baseline = data; Render(data); consent.IsChecked = false; start.Content = "Measure second state"; status.Text = "Change one setting or start your load manually, then authorize again."; }
                    else { Render(new Dictionary<string, object> { { "before", baseline }, { "after", data } }); baseline = null; Remember(); start.Content = "Run check"; status.Text = "Finished · observational comparison"; }
                }
                else { var data = await Worker.Call("probe", Targets(key)); Render(data); Remember(); status.Text = "Finished"; }
            }
            catch (Exception ex) { if (!closing) { if (stopRequested && latest != null) Remember(); status.Text = stopRequested ? "Stopped" : "Diagnostic stopped: " + SafeError(ex); } if (engine != null) { engine.Dispose(); engine = null; } }
            finally
            {
                recordingId = 0; active.Dispose(); active = null;
                if (!closing) Busy(false);
            }
        }

        private static string SafeError(Exception ex)
        {
            return ex is InvalidOperationException || ex is ArgumentException || ex is TimeoutException ? ex.Message.Split('\r', '\n')[0].Substring(0, Math.Min(ex.Message.Split('\r', '\n')[0].Length, 180)) : "The engine or Windows operation was unavailable.";
        }

        private async Task<Dictionary<string, object>> Record(string time, CancellationToken token)
        {
            var data = await Worker.Call("recorder", "start", first.Text.Trim(), second.Text.Trim(), time);
            recordingId = Convert.ToInt64(Evidence.Get(data, "id"), CultureInfo.InvariantCulture); Busy(true);
            var rounds = new List<Dictionary<string, object>>();
            while (true)
            {
                rounds.AddRange(Evidence.Rows(Evidence.Get(data, "rounds")));
                data["rounds"] = rounds.ToArray(); Render(data);
                string state = Evidence.Str(data, "state");
                if (state != "running" && state != "stopping") return data;
                status.Text = "Recording · " + rounds.Count + " rounds · " + state;
                await Task.Delay(2500, token); TrackConfiguration();
                data = await Worker.Call("recorder", "status", recordingId.ToString(CultureInfo.InvariantCulture), rounds.Count.ToString(CultureInfo.InvariantCulture));
            }
        }
        private async Task Watch(CancellationToken token)
        {
            var rounds = new List<Dictionary<string, object>>();
            var until = DateTime.UtcNow.AddMinutes(Convert.ToInt32(duration.SelectedItem, CultureInfo.InvariantCulture));
            while (!stopRequested && DateTime.UtcNow < until && rounds.Count < 180)
            {
                var data = await Worker.Call("probe", Targets("path-sample"));
                rounds.Add(data); Render(new Dictionary<string, object> { { "snapshots", rounds.ToArray() } });
                status.Text = "Monitoring · " + rounds.Count + " rounds"; TrackConfiguration();
                if (!stopRequested) await Task.Delay(5000, token);
            }
        }
        private async Task Stop()
        {
            if (active == null) return;
            stopRequested = true; stop.IsEnabled = false;
            if (recordingId != 0)
            {
                try { await Worker.Call("recorder", "stop", recordingId.ToString(CultureInfo.InvariantCulture)); status.Text = "Stopping…"; }
                catch (Exception) { status.Text = "Stop failed; close the app to terminate the engine."; stop.IsEnabled = true; }
            }
            else
            {
                active.Cancel(); if (engine != null) { engine.Dispose(); engine = null; }
            }
        }
        private async Task Mark()
        {
            if (recordingId == 0) return;
            try { await Worker.Call("recorder", "mark", recordingId.ToString(CultureInfo.InvariantCulture)); status.Text = "Problem marked."; }
            catch (Exception) { status.Text = "Could not mark this observation."; }
        }
        private void Render(Dictionary<string, object> data)
        {
            if (active != null) data["config_drift"] = driftEvents.ToArray();
            latest = data; results.Children.Clear();
            var diagnostic = Evidence.Map(Evidence.Get(data,"diagnosis"));
            if (diagnostic.Count == 0) diagnostic = Evidence.Map(Evidence.Get(Evidence.Map(Evidence.Get(data,"web")),"diagnosis"));
            string next = Evidence.Str(diagnostic,"next_step");
            if (next.Length > 0) results.Children.Add(Text("Suggested next step · " + next, 16, Accent, true));
            foreach (string row in Evidence.Summary(data).Take(100)) results.Children.Add(Text(row.Replace('_', ' '), 14, White));
            foreach (var drift in Evidence.Rows(Evidence.Get(data, "config_drift")).Take(12)) results.Children.Add(Text(Evidence.Str(drift, "timestamp") + " · " + Evidence.Str(drift, "summary"), 13, Amber));
            raw.Text = active == null ? Engine.Json().Serialize(data) : "Full technical data is available after measurement.";
            DrawChart(data);
        }
        private void DrawChart(Dictionary<string, object> data)
        {
            chart.Children.Clear(); var rows = Evidence.Rows(Evidence.Get(data, "rounds")); bool recorder = rows.Count > 0;
            if (!recorder) rows = Evidence.Rows(Evidence.Get(data, "snapshots"));
            chart.Visibility = rows.Count > 0 ? Visibility.Visible : Visibility.Collapsed;
            if (rows.Count == 0 || chart.ActualWidth < 40) return;
            rows = rows.Skip(Math.Max(0, rows.Count - 180)).ToList();
            string[] keys = recorder ? new[] { "tcp_a", "tcp_b" } : new[] { "gateway", "a", "b" };
            Brush[] colors = { Accent, Blue, Amber };
            string metric = recorder ? "duration_ms" : "rtt_ms";
            double max = Math.Max(10, rows.SelectMany(r => keys.Select(k => Evidence.Number(Evidence.Get(Evidence.Map(Evidence.Get(r,k)),metric)) ?? 0)).Max());
            chart.Children.Add(Text((recorder ? "TCP connect time" : "ICMP echo RTT") + " · scale 0–" + max.ToString("0", CultureInfo.InvariantCulture) + " ms", 12, Muted));
            for (int j = 0; j < keys.Length; j++)
            {
                Point? previous = null;
                for (int i = 0; i < rows.Count; i++)
                {
                    var stage = Evidence.Map(Evidence.Get(rows[i], keys[j])); double? n = Evidence.Number(Evidence.Get(stage, metric));
                    if (!n.HasValue || Evidence.Str(stage, "status") != (recorder ? "PASS" : "REPLY")) { previous = null; continue; }
                    var p = new Point(12 + i * (chart.ActualWidth - 24) / Math.Max(1, rows.Count - 1), 150 - 118 * n.Value / max);
                    if (previous.HasValue) chart.Children.Add(new System.Windows.Shapes.Line { X1 = previous.Value.X, Y1 = previous.Value.Y, X2 = p.X, Y2 = p.Y, Stroke = colors[j], StrokeThickness = 2 });
                    else { var dot = new Ellipse { Width = 4, Height = 4, Fill = colors[j] }; Canvas.SetLeft(dot,p.X-2); Canvas.SetTop(dot,p.Y-2); chart.Children.Add(dot); }
                    previous = p;
                }
            }
        }
        private void Remember()
        {
            if (latest == null) return;
            raw.Text = Engine.Json().Serialize(latest);
            archive.Insert(0, latest); while (archive.Count > 12) archive.RemoveAt(archive.Count - 1);
            history.Children.Clear();
            foreach (var item in archive)
            {
                var captured = item; var b = Action("View result " + (archive.IndexOf(item) + 1), "History_" + archive.IndexOf(item), false);
                b.Click += delegate { if (active == null) { Render(captured); Busy(false); } }; history.Children.Add(b);
            }
        }
        private void Save(bool all)
        {
            if (latest == null || active != null) return;
            if (all && MessageBox.Show("Full JSON may contain private addresses, domains, and timestamps. Save locally?", "NetExplain", MessageBoxButton.YesNo, MessageBoxImage.Warning) != MessageBoxResult.Yes) return;
            var dialog = new SaveFileDialog { FileName = all ? "netexplain-evidence.json" : "netexplain-redacted.txt", Filter = all ? "JSON (*.json)|*.json" : "Text (*.txt)|*.txt", AddExtension = true };
            if (dialog.ShowDialog(this) != true) return;
            try
            {
                string content = all ? Engine.Json().Serialize(latest) : "NetExplain redacted report\nReview timestamps before sharing. Targets omitted.\n" + String.Join("\n", Evidence.Summary(latest)) + "\n" + String.Join("\n", Evidence.Rows(Evidence.Get(latest, "config_drift")).Select(x => Evidence.Str(x, "timestamp") + " · " + Evidence.Str(x, "summary")));
                using (var stream = new FileStream(dialog.FileName, FileMode.CreateNew, FileAccess.Write, FileShare.None))
                using (var writer = new StreamWriter(stream, new UTF8Encoding(false))) writer.Write(content);
                status.Text = "Report saved.";
            }
            catch (Exception) { status.Text = "Report not saved. Choose a new writable file."; }
        }
    }
}
