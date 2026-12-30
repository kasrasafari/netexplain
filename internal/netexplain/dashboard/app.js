'use strict';
const el = id => document.getElementById(id);
const token = location.hash.slice(1);
history.replaceState(null, '', '/');
const configs = {
  diagnose: ['Website troubleshooting', 'Compare the affected site against a separate, working control in two rounds.', 'Affected website', 'Control website', 'Enter two different authorized hosts. Direct HTTP(S) only; redirects are not followed.'],
  'dns-benchmark': ['DNS benchmark', 'Compare the system resolver against a resolver you explicitly choose.', 'Domain', 'Resolver IP:53', 'The domain is disclosed to both resolvers. IPv4 lookups only; cached results may differ.'],
  latency: ['Latency & stability', 'Measure ten bounded TCP connect-and-close operations to one endpoint.', 'Numeric IP:port', '', 'Use an authorized endpoint. This is not game RTT or packet loss.'],
  'udp-echo': ['UDP echo', 'Measure round-trip responses from an authorized UDP echo service.', 'Echo server IP:port', '', 'Requires a compatible echo service. Do not send probes to arbitrary game servers.'],
  monitor: ['Connection monitor', 'Collect up to 30 TCP samples to identify intermittent connection failures.', 'Numeric IP:port', '', 'One operation, then a one-second pause. Monitoring ends automatically.'],
  vpn: ['VPN comparison', 'Compare the same numeric endpoint before and after you manually change VPN state.', 'Numeric IP:port', '', 'Set the initial VPN state before starting. The app does not change or detect VPN state.'],
  'load-test': ['Automatic load test', 'Measure baseline connection time and then sample while one authorized download is active.', 'Numeric latency IP:port', 'Authorized HTTPS file URL', 'One download, at most 16 MiB and 12 seconds. A fast transfer may end too soon; no saturation claim. Only use a file server you own or have permission to test.'],
  load: ['Latency under load', 'Compare idle latency with latency during your own authorized network load.', 'Numeric IP:port', '', 'Start idle, then manually start your own upload/download. No traffic generator is included; congestion is not proven.']
};
let mode = 'diagnose', controller = null, baseline = null, latest = null;
const historyItems = [];
const examples = {diagnose:['https://example.com','https://example.org'], 'dns-benchmark':['example.com','1.1.1.1:53'], latency:['1.1.1.1:443',''], monitor:['1.1.1.1:443',''], vpn:['1.1.1.1:443',''], load:['1.1.1.1:443',''], 'load-test':['192.0.2.1:443','https://your-authorized-server.example/test.bin'], 'udp-echo':['192.0.2.1:7000','']};
function selectMode(next) {
  if (controller) return;
  mode = next; baseline = null;
  const [title, description, first, second, hint] = configs[mode];
  el('title').textContent = title; el('description').textContent = description;
  el('first-label').textContent = first; el('second-label').textContent = second;
  el('first').value = ''; el('second').value = '';
  el('first').placeholder = examples[mode][0]; el('second').placeholder = examples[mode][1]; el('second-field').hidden = !second;
  el('second').required = Boolean(second); el('hint').textContent = hint;
  el('consent').checked = false; el('start').textContent = 'Run diagnostic'; el('status').textContent = 'Ready';
  el('output').hidden = true;
  document.querySelectorAll('nav button').forEach(button => button.classList.toggle('active', button.dataset.mode === mode));
}
function metric(label, value) {
  const card = document.createElement('div'); card.className = 'metric';
  const name = document.createElement('span'); name.textContent = label;
  const number = document.createElement('strong'); number.textContent = value;
  card.append(name, number); el('summary').append(card);
}
function evidence(value) {
  const row = document.createElement('div'); row.className = 'evidence'; row.textContent = value; el('details').append(row);
}
function ms(value) { return Number.isFinite(value) ? `${value.toFixed(1)} ms` : 'Not measured'; }
function summary(s, prefix = '') {
  metric(prefix + 'Median', ms(s.median_ms)); metric(prefix + 'P95', ms(s.p95_ms));
  metric(prefix + 'Variation', ms(s.mean_adjacent_variation_ms)); metric(prefix + 'Success', `${s.succeeded}/${s.attempted}`);
  evidence(prefix + `${s.failed} failed operations; ${(s.samples || []).length} recorded observations.`);
}
function timeline(samples) {
  const maximum = Math.max(1, ...samples.filter(s => s.status === 'PASS').map(s => s.duration_ms || 0));
  samples.forEach((s, i) => {
    const row = document.createElement('div'); row.className = 'sample-row';
    const index = document.createElement('span'); index.textContent = `#${i + 1}`;
    const track = document.createElement('div');
    if (s.status === 'PASS' && Number.isFinite(s.duration_ms)) {
      const bar = document.createElement('progress'); bar.max = maximum; bar.value = s.duration_ms;
      bar.setAttribute('aria-label', `Sample ${i + 1}: ${ms(s.duration_ms)}`); track.append(bar);
    } else { track.textContent = s.status; track.className = 'sample-failed'; }
    const value = document.createElement('span'); value.textContent = ms(s.duration_ms);
    row.append(index, track, value); el('details').append(row);
  });
}
function render(data) {
  latest = data; el('output').hidden = false; el('summary').replaceChildren(); el('details').replaceChildren();
  el('raw').textContent = JSON.stringify(data, null, 2);
  el('conclusion').textContent = ''; el('limitation').textContent = '';
  if (data.diagnosis) {
    const d = data.diagnosis;
    metric('Finding', d.code.replaceAll('_', ' ')); metric('Evidence', d.evidence_strength);
    el('conclusion').textContent = d.next_step; d.evidence.forEach(evidence);
    for (const [label, reports] of [['Subject', data.subject], ['Control', data.control]]) {
      reports.forEach((r, i) => evidence(`${label} ${i + 1}: DNS ${r.dns.status} · IPv4 ${r.ipv4.status} · IPv6 ${r.ipv6.status}`));
    }
    el('limitation').textContent = d.limitation;
  } else if (data.system) {
    summary(data.system, 'System '); summary(data.direct, 'Direct ');
    el('conclusion').textContent = 'Compare successful lookups and latency together. A fast resolver with failed lookups may not be usable.';
    el('limitation').textContent = data.limitation;
  } else if (data.baseline && data.loaded) {
    summary(data.baseline, 'Baseline '); summary(data.loaded, 'Loaded ');
    metric('Downloaded', `${(data.download_bytes / 1048576).toFixed(2)} MiB`);
    metric('Download status', data.load_status);
    el('conclusion').textContent = Number.isFinite(data.median_change_ms) ? `Observed median change: ${data.median_change_ms.toFixed(1)} ms` : 'Not enough overlapping successful samples. A short transfer cannot establish latency under sustained load.';
    el('limitation').textContent = data.limitation; timeline(data.loaded.samples || []);
  } else if (data.before && data.after) {
    summary(data.before.summary, 'Before '); summary(data.after.summary, 'After ');
    const a = data.before.summary, b = data.after.summary;
    const enough = a.succeeded >= 8 && b.succeeded >= 8 && Number.isFinite(a.median_ms) && Number.isFinite(b.median_ms);
    el('conclusion').textContent = enough ? `Observed median change: ${(b.median_ms - a.median_ms).toFixed(1)} ms. Compare P95 and failures too.` : 'Insufficient successful observations to compare latency reliably.';
    el('limitation').textContent = 'User-labeled sequential windows, same endpoint. Other network changes may confound this comparison; no causal or saturation claim.';
  } else {
    summary(data.summary); el('conclusion').textContent = data.metric; el('limitation').textContent = data.limitation;
    timeline(data.summary.samples);
  }
}
function busy(value) {
  el('start').disabled = value; el('cancel').disabled = !value;
  el('first').disabled = value || baseline !== null; el('second').disabled = value; el('consent').disabled = value;
  document.querySelectorAll('nav button').forEach(button => { button.disabled = value; });
}
function remember(data) {
  historyItems.unshift({mode, date: new Date().toLocaleTimeString(), data});
  if (historyItems.length > 20) historyItems.pop();
  updateHistory();
}
function updateHistory() {
  const list = el('history'); list.replaceChildren(); el('history-panel').hidden = historyItems.length === 0;
  historyItems.forEach(item => {
    const button = document.createElement('button'); button.type = 'button'; button.className = 'history-entry';
    button.textContent = `${item.date} · ${configs[item.mode][0]}`;
    button.addEventListener('click', () => { if (!controller) render(item.data); }); list.append(button);
  });
}
async function probe(event) {
  event.preventDefault(); if (controller) return;
  if (!/^[a-f0-9]{64}$/.test(token)) { el('status').textContent = 'Invalid session. Reopen the link printed by NetExplain.'; return; }
  const comparing = mode === 'vpn' || mode === 'load';
  const args = [comparing ? 'latency' : mode, el('first').value.trim()];
  if (!el('second-field').hidden) args.push(el('second').value.trim());
  controller = new AbortController(); busy(true); el('status').textContent = 'Measuring…';
  try {
    const response = await fetch('/api/probe', {method:'POST', headers:{'Content-Type':'application/json','X-NetExplain-Session':token}, body:JSON.stringify(args), signal:controller.signal, cache:'no-store'});
    if (!response.ok) throw new Error(await response.text());
    const data = await response.json();
    if (comparing && !baseline) {
      baseline = data; render(data); el('start').textContent = 'Measure second window';
      el('consent').checked = false;
      el('status').textContent = mode === 'vpn' ? 'Change VPN state manually, then measure again.' : 'Start your own network load, then measure again.';
    } else if (comparing) {
      const comparison = {before:baseline, after:data}; render(comparison); remember(comparison); baseline = null; el('start').textContent = 'Run diagnostic'; el('status').textContent = 'Finished';
    } else { render(data); remember(data); el('status').textContent = 'Finished'; }
  } catch (error) { el('status').textContent = error.name === 'AbortError' ? 'Canceled' : error.message.slice(0, 350); }
  finally { controller = null; busy(false); }
}
document.querySelectorAll('nav button').forEach(button => button.addEventListener('click', () => selectMode(button.dataset.mode)));
el('probe').addEventListener('submit', probe); el('cancel').addEventListener('click', () => controller?.abort());
el('clear').addEventListener('click', () => { if (!controller) selectMode(mode); });
el('erase').addEventListener('click', () => { historyItems.length = 0; updateHistory(); });
el('export').addEventListener('click', () => {
  if (!latest || controller) return;
  const url = URL.createObjectURL(new Blob([JSON.stringify(latest, null, 2) + '\n'], {type:'application/json'}));
  const a = document.createElement('a'); a.href = url; a.download = 'netexplain-evidence.json'; a.click(); setTimeout(() => URL.revokeObjectURL(url), 1000);
});
selectMode(mode);
