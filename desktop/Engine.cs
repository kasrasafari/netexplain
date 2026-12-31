using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Security.Cryptography;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using System.Web.Script.Serialization;

namespace NetExplain.Desktop
{
    internal sealed class Engine : IDisposable
    {
        private const int MaxReply = 4 * 1024 * 1024 + 128;
        private readonly SemaphoreSlim gate = new SemaphoreSlim(1, 1);
        private readonly Process process;
        private readonly FileStream verifiedFile;
        private readonly StreamWriter input;
        private int disposed;

        internal Engine()
        {
            string root = AppDomain.CurrentDomain.BaseDirectory;
            string file = Path.Combine(root, "NetExplain.Engine.exe");
            if ((File.GetAttributes(file) & FileAttributes.ReparsePoint) != 0)
                throw new InvalidOperationException("The engine must be a regular file.");
            verifiedFile = new FileStream(file, FileMode.Open, FileAccess.Read, FileShare.Read);
            try
            {
                string hash;
                using (var sha = SHA256.Create())
                    hash = BitConverter.ToString(sha.ComputeHash(verifiedFile)).Replace("-", "");
                if (!String.Equals(hash, BuildIdentity.EngineSha256, StringComparison.OrdinalIgnoreCase))
                    throw new InvalidOperationException("Engine integrity check failed. Extract a verified package.");
                var start = new ProcessStartInfo
                {
                    FileName = Path.GetFullPath(file),
                    Arguments = "native-worker",
                    WorkingDirectory = root,
                    UseShellExecute = false,
                    RedirectStandardInput = true,
                    RedirectStandardOutput = true,
                    RedirectStandardError = true,
                    CreateNoWindow = true,
                    StandardOutputEncoding = new UTF8Encoding(false, true),
                    StandardErrorEncoding = Encoding.UTF8
                };
                foreach (string key in new[] { "SSLKEYLOGFILE", "GODEBUG", "GOTRACEBACK", "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY" })
                    start.EnvironmentVariables.Remove(key);
                process = new Process { StartInfo = start, EnableRaisingEvents = true };
                if (!process.Start()) throw new InvalidOperationException("Cannot start diagnostic engine.");
                // Drain stderr without storing or displaying sensitive information.
                process.ErrorDataReceived += delegate { };
                process.BeginErrorReadLine();
                input = new StreamWriter(process.StandardInput.BaseStream, new UTF8Encoding(false)) { AutoFlush = true };
            }
            catch
            {
                if (process != null)
                {
                    try { if (!process.HasExited) { process.Kill(); process.WaitForExit(3000); } } catch (Exception) { }
                    process.Dispose();
                }
                verifiedFile.Dispose(); throw;
            }
        }

        internal static JavaScriptSerializer Json()
        {
            // No type resolver: only JSON primitives, dictionaries and arrays.
            return new JavaScriptSerializer { MaxJsonLength = MaxReply, RecursionLimit = 64 };
        }

        internal async Task<Dictionary<string, object>> Call(string method, params string[] args)
        {
            if (method != "probe" && method != "recorder")
                throw new ArgumentException("Unsupported diagnostic request.");
            if (args == null || args.Length < 2 || args.Length > 4 || args.Any(x => x == null || x.Length > 4096))
                throw new ArgumentException("Invalid diagnostic arguments.");
            string line = Json().Serialize(new { method, args });
            if (Encoding.UTF8.GetByteCount(line) >= 9216)
                throw new ArgumentException("Request exceeds the permitted size.");
            await gate.WaitAsync();
            try
            {
                if (Volatile.Read(ref disposed) != 0 || process.HasExited)
                    throw new InvalidOperationException("Engine is not running.");
                await input.WriteLineAsync(line);
                Task<string> response = process.StandardOutput.ReadLineAsync();
                if (await Task.WhenAny(response, Task.Delay(TimeSpan.FromSeconds(110))) != response)
                {
                    Dispose();
                    throw new TimeoutException("Diagnostic deadline expired.");
                }
                string text = await response;
                if (text == null || text.Length > MaxReply)
                    throw new InvalidOperationException("Invalid engine response.");
                var result = Json().Deserialize<Dictionary<string, object>>(text);
                if (result == null || !result.ContainsKey("status"))
                    throw new InvalidOperationException("Invalid engine response.");
                int status = Convert.ToInt32(result["status"]);
                if (status != 200)
                {
                    if (status == 409) throw new InvalidOperationException("Another diagnostic is active.");
                    if (status == 429) throw new InvalidOperationException("Wait before starting another measurement.");
                    if (status == 404) throw new InvalidOperationException("No recording is available.");
                    throw new InvalidOperationException("Diagnostic rejected or unavailable (" + status + ").");
                }
                return result.ContainsKey("data") ? Evidence.Map(result["data"]) : new Dictionary<string, object>();
            }
            finally { gate.Release(); }
        }

        public void Dispose()
        {
            if (Interlocked.Exchange(ref disposed, 1) != 0) return;
            try { if (input != null) input.Dispose(); } catch (Exception) { }
            try { if (!process.HasExited) { process.Kill(); process.WaitForExit(3000); } } catch (Exception) { }
            process.Dispose();
            verifiedFile.Dispose();
        }
    }
}
