'use strict';
const el = id => document.getElementById(id);
const token = location.hash.slice(1);
history.replaceState(null, '', '/');
// Pasting the private link again in the same tab can be a same-document
// fragment navigation. Reload only for a valid-looking credential fragment;
// the new document reads it, removes it from the address, and makes no probes.
window.addEventListener('hashchange',()=>{
  if (/^#[a-f0-9]{64}$/.test(location.hash)) location.reload();
});

const modes = {
  health: {
    title: 'Connection health', description: 'Check the main layers of your connection and get practical next steps.',
    fields: ['Website A', 'Website B'], values: ['https://example.com', 'https://www.google.com'],
    hint: 'Two direct web checks in two rounds, plus IPv4 ICMP to Cloudflare (1.1.1.1), Google (8.8.8.8) and the shared private next hop if available. No changes to your settings.',
    estimate: 'Up to 50 seconds', action: 'Check my connection'
  },
  recorder: {
    title: 'Incident recorder', description: 'Capture what happened when an intermittent problem occurred, even while the browser is in the background.',
    fields: ['Target A · IPv4:port', 'Target B · IPv4:port'], values: ['1.1.1.1:443', '8.8.8.8:443'],
    hint: 'Runs one bounded observation round at a time: ICMP to both targets and the shared private next hop, TCP connect to both ports, and an IPv4 system lookup of example.com. Three-second pause after each round. The local process keeps sampling after the browser is closed, up to 60 minutes; stop explicitly or close NetExplain to end it. Use authorized targets only.',
    estimate: '1–60 minutes', action: 'Start incident recorder'
  },
  proof: {
    title: 'Verify a network change', description: 'Compare the same reference measurements before a change, after it, and after returning to the original state.',
    fields: ['Target A · IPv4:port', 'Target B · IPv4:port'], values: ['1.1.1.1:443', '8.8.8.8:443'],
    hint: 'A/B/A: change only one setting or connection (VPN, DNS, Ethernet vs Wi-Fi) manually, if safe and permitted. NetExplain does not change settings or detect VPN state. Eight bounded rounds per phase, same ICMP/TCP targets and system lookup of example.com. A temporary or unstable change is not a verified improvement. If restoring the original setting is unsafe, do not run this experiment.',
    estimate: 'Three short windows', action: 'Measure original state (A)'
  },
  watch: {
    title: 'Live stability monitor', description: 'Catch intermittent disconnects and latency spikes across two paths. Compare them with your local next hop.',
    fields: ['Target A · IPv4', 'Target B · IPv4'], values: ['1.1.1.1', '8.8.8.8'],
    hint: 'One ICMP echo to each target and the shared private next hop per round, then a five-second pause. Keep this page open. Echo may be filtered; missing replies do not prove packet loss.',
    estimate: '1–15 minutes', action: 'Start monitoring'
  },
  gaming: {
    title: 'Gaming & calls', description: 'Measure real IPv4 ICMP round-trip time, delay variation and missing echo replies before or during a game or call.',
    fields: ['Target A · game or control IPv4', 'Target B · control IPv4'], values: ['1.1.1.1', '8.8.8.8'],
    hint: 'Optional: replace Target A with an IPv4 address you have permission to ping. The default tests public reference destinations, not your actual game or call protocol. Compare with in-game network statistics.',
    estimate: '1–15 minutes', action: 'Measure connection stability'
  },
  diagnose: {
    title: 'Website not opening', description: 'Compare the affected site against a separate control in two rounds to identify the failing layer.',
    fields: ['Affected website', 'Control website'], values: ['', 'https://example.com'], placeholders: ['https://your-site.example', 'https://example.com'],
    hint: 'Enter two different authorized hosts. Direct HTTP(S) only; redirects are not followed. Your browser may use different proxy or VPN settings.',
    estimate: 'Up to 45 seconds', action: 'Troubleshoot website'
  },
  'dns-rank': {
    title: 'Compare DNS', description: 'Compare system DNS, Cloudflare, Google and Quad9 for successful lookups and measured latency.',
    fields: ['Public domain to look up'], values: ['example.com'],
    hint: 'Three IPv4 lookups per resolver. The domain is disclosed to the system resolver, 1.1.1.1, 8.8.8.8 and 9.9.9.9 over ordinary DNS. Use a public, non-sensitive domain. No DNS settings are changed.',
    estimate: 'Up to 24 seconds', action: 'Compare four resolvers'
  },
  vpn: {
    title: 'VPN comparison', description: 'Compare the same TCP endpoint before and after manually changing VPN state.',
    fields: ['Numeric IP:port'], values: ['1.1.1.1:443'],
    hint: 'Set your initial VPN state before starting. After the first window, change VPN state manually and run the second. NetExplain does not change or detect VPN state.',
    estimate: 'Two measurement windows', action: 'Measure first window'
  },
  load: {
    title: 'Latency under load', description: 'See whether your own upload or download coincides with higher connection times.',
    fields: ['Numeric IP:port'], values: ['1.1.1.1:443'],
    hint: 'First measure while idle, then start your own authorized transfer and repeat. TCP connect time is not raw packet RTT; no saturation or bufferbloat grade is claimed.',
    estimate: 'Two measurement windows', action: 'Measure idle connection'
  },
  latency: {
    title: 'TCP connect time', description: 'Measure ten bounded TCP connect-and-close operations.',
    fields: ['Numeric IP:port'], values: ['1.1.1.1:443'],
    hint: 'Use an authorized endpoint. This is connection establishment time, not ICMP RTT or raw packet loss.',
    estimate: '10 samples', action: 'Measure TCP'
  },
  monitor: {
    title: 'TCP sample window', description: 'Collect up to 30 TCP samples to identify intermittent connection failures.',
    fields: ['Numeric IP:port'], values: ['1.1.1.1:443'],
    hint: 'One operation, then a one-second pause. A failed connection may indicate filtering, service refusal or other causes.',
    estimate: 'Up to 90 seconds', action: 'Start TCP sample window'
  },
  'udp-echo': {
    title: 'UDP echo', description: 'Measure round-trip responses from an authorized UDP echo service.',
    fields: ['Echo server IP:port'], values: [''], placeholders: ['192.0.2.1:7000'],
    hint: 'Requires a compatible echo service. Do not send probes to arbitrary game servers.',
    estimate: '10 samples', action: 'Measure UDP echo'
  },
  'dns-benchmark': {
    title: 'Custom DNS resolver', description: 'Compare the system resolver against a resolver you explicitly choose.',
    fields: ['Public domain', 'Resolver IP:53'], values: ['example.com', '1.1.1.1:53'],
    hint: 'The domain is disclosed to both resolvers. IPv4 lookups only; cached results may differ.',
    estimate: '10 lookups', action: 'Compare resolvers'
  },
  'load-test': {
    title: 'Authorized download test', description: 'Compare baseline TCP connect time with samples during one authorized download.',
    fields: ['Numeric latency IP:port', 'Authorized HTTPS file URL'], values: ['', ''],
    placeholders: ['192.0.2.1:443', 'https://your-authorized-server.example/test.bin'],
    hint: 'One download, at most 16 MiB and 12 seconds. A fast transfer may end too soon; no saturation claim. Only use a file server you own or have permission to test.',
    estimate: 'Bounded transfer', action: 'Measure under load'
  }
};
let mode = 'health', controller = null, baseline = null, latest = null;
const historyItems = [];
const isWatch = () => mode === 'watch' || mode === 'gaming';
const isEvidenceMode = () => mode==='recorder'||mode==='proof';
let liveRecorderID=null, proofWindows=[];

function selectMode(next) {
  if (controller || !Object.hasOwn(modes, next)) return;
  mode = next; baseline = null; latest = null; proofWindows=[]; liveRecorderID=null;
  const cfg = modes[mode];
  el('title').textContent = cfg.title; el('description').textContent = cfg.description;
  el('first-label').textContent = cfg.fields[0]; el('second-label').textContent = cfg.fields[1] || '';
  el('first').value = cfg.values[0]; el('second').value = cfg.values[1] || '';
  el('first').placeholder = cfg.placeholders?.[0] || ''; el('second').placeholder = cfg.placeholders?.[1] || '';
  el('second-field').hidden = cfg.fields.length < 2; el('second').required = cfg.fields.length === 2;
  el('duration-field').hidden = !isWatch()&&mode!=='recorder'; el('long-duration').hidden=mode!=='recorder'; el('duration').value = mode === 'gaming' ? '1' : '5';
  el('proof-steps').hidden=mode!=='proof'; updateProofSteps();
  el('mark-incident').hidden=true; el('reconnect-recorder').hidden=mode!=='recorder';
  el('quick').hidden = mode !== 'health';
  el('hint').textContent = cfg.hint; el('estimate').textContent = cfg.estimate;
  el('consent').checked = false; el('start').textContent = cfg.action;
  el('status').textContent = /^[a-f0-9]{64}$/.test(token) ? 'Ready' : 'Invalid session. Reopen the private link printed by NetExplain.';
  el('first').disabled=false; el('second').disabled=false;
  el('output').hidden = true; el('raw').textContent = ''; el('details').replaceChildren(); el('recent').replaceChildren();
  document.querySelectorAll('nav button').forEach(button => {
    const active = button.dataset.mode === mode;
    button.classList.toggle('active', active);
    if (active) button.setAttribute('aria-current', 'page'); else button.removeAttribute('aria-current');
  });
}
function updateProofSteps() {
  const box=el('proof-steps'); box.replaceChildren();
  for(const [i,label] of ['A · Original','B · One change','A · Restored'].entries()) {
    const node=document.createElement('div');node.className='proof-step'+(i<proofWindows.length?' done':i===proofWindows.length?' current':'');
    const strong=document.createElement('strong');strong.textContent=label;
    const sub=document.createElement('span');sub.textContent=i<proofWindows.length?'Measured':i===proofWindows.length?'Next measurement':'Waiting';
    node.append(strong,sub);box.append(node);
  }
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
function summary(s, prefix = '') {
  metric(prefix + 'Median', ms(s.median_ms)); metric(prefix + 'P95', ms(s.p95_ms));
  metric(prefix + 'Variation', ms(s.mean_adjacent_variation_ms)); metric(prefix + 'Success', s.succeeded + '/' + s.attempted);
  evidence(prefix + s.failed + ' failed operations; ' + (s.samples || []).length + ' recorded observations.');
}
function timeline(samples) {
  const maximum = Math.max(1, ...samples.filter(s => s.status === 'PASS').map(s => s.duration_ms || 0));
  samples.forEach((s, i) => {
    const row = document.createElement('div'); row.className = 'sample-row';
    const index = document.createElement('span'); index.textContent = '#' + (i + 1);
    const track = document.createElement('div');
    if (s.status === 'PASS' && Number.isFinite(s.duration_ms)) {
      const bar = document.createElement('progress'); bar.max = maximum; bar.value = s.duration_ms;
      bar.setAttribute('aria-label', 'Sample ' + (i + 1) + ': ' + ms(s.duration_ms)); track.append(bar);
    } else { track.textContent = s.status; track.className = 'sample-failed'; }
    const value = document.createElement('span'); value.textContent = ms(s.duration_ms);
    row.append(index, track, value); el('details').append(row);
  });
}
function describePath(code) {
  switch (code) {
    case 'BOTH_RESPOND': return 'Both reference targets responded to IPv4 echo. This confirms reachability only for these probes.';
    case 'DESTINATION_DIFFERENCE': return 'One target responded and the other did not. Compare the affected destination, its ICMP policy and its route.';
    case 'BEYOND_NEXT_HOP_SYMPTOM': return 'The selected private next hop responded but both external targets did not. Investigate beyond that hop, while allowing for ICMP filtering.';
    case 'SHARED_NONRESPONSE': return 'The next hop and both targets did not respond. Check the local link and router; echo filtering is also possible.';
    default: return 'There is not enough ICMP evidence to locate the symptom. Try the website check or another authorized target.';
  }
}
function showWeb(data) {
  const d = data.diagnosis;
  metric('Web finding', readable(d.code)); metric('Web evidence', d.evidence_strength);
  el('conclusion').textContent += (el('conclusion').textContent ? '\n\n' : '') + d.next_step;
  for (const [label, reports] of [['Website A', data.subject], ['Website B', data.control]]) {
    reports.forEach((r, i) => {
      evidence(label + ' · Round ' + (i + 1) + ': DNS ' + r.dns.status + ' · IPv4 ' + r.ipv4.status + ' · IPv6 ' + r.ipv6.status + ' · Overall ' + r.overall_status);
      for (const [family,f] of [['IPv4',r.ipv4],['IPv6',r.ipv6]]) {
        const last=f.attempts?.at(-1);
        if (last) evidence(family+' final attempt: TCP '+last.tcp.status+' · TLS '+last.tls.status+' · HTTP '+last.http.status+(last.status_code?' '+last.status_code:''));
      }
    });
  }
  el('limitation').textContent += (el('limitation').textContent ? ' ' : '') + d.limitation;
}
function pathTable(snapshots) {
  const table = document.createElement('table');
  const head = document.createElement('thead'); const heading = document.createElement('tr');
  for (const label of ['Time (local)','Next hop','Target A','Target B']) {
    const th = document.createElement('th'); th.scope = 'col'; th.textContent = label; heading.append(th);
  }
  head.append(heading); table.append(head);
  const body = document.createElement('tbody');
  for (const s of snapshots.slice(-16).reverse()) {
    const row = document.createElement('tr'); const t = document.createElement('td'); t.textContent = new Date(s.timestamp).toLocaleTimeString(); row.append(t);
    for (const [key] of pathKeys) {
      const item = s[key], td = document.createElement('td'); td.textContent = echoText(item);
      if (item.status === 'REPLY') td.className = 'good';
      if (item.status === 'NO_REPLY' || item.status === 'UNREACHABLE') td.className = 'fail';
      row.append(td);
    }
    body.append(row);
  }
  table.append(body); el('recent').replaceChildren(table);
}
function drawChart(snapshots) {
  const canvas = el('chart'), ctx = canvas.getContext('2d');
  if (!ctx) return;
  const w = canvas.width, h = canvas.height, left = 62, right = w-22, top = 20, bottom = h-38;
  const values = snapshots.flatMap(s => pathKeys.map(([key]) => s[key].rtt_ms)).filter(Number.isFinite);
  const maxY = Math.max(20, ...values);
  const times = snapshots.map(s => Date.parse(s.timestamp));
  const first = times[0] || 0, span = Math.max(1, (times[times.length-1] || first)-first);
  const x = t => left + (t-first)/span*(right-left);
  const y = v => bottom - v/maxY*(bottom-top);
  ctx.clearRect(0,0,w,h); ctx.font = '15px Segoe UI, sans-serif'; ctx.textAlign = 'right'; ctx.textBaseline = 'middle';
  for (let i=0;i<=4;i++) {
    const v=maxY*i/4, py=y(v); ctx.fillStyle='#a2b3c8'; ctx.fillText(v.toFixed(0), left-8, py);
    ctx.strokeStyle='#29394d'; ctx.lineWidth=1; ctx.beginPath(); ctx.moveTo(left,py); ctx.lineTo(right,py); ctx.stroke();
  }
  ctx.textAlign='left'; ctx.fillStyle='#a2b3c8'; ctx.fillText('0 s',left,bottom+23);
  ctx.textAlign='right'; ctx.fillText(Math.round(span/1000)+' s',right,bottom+23);
  for (const [key,,color] of pathKeys) {
    ctx.strokeStyle=color; ctx.fillStyle=color; ctx.lineWidth=2.5;
    let previous=null;
    snapshots.forEach((s,i) => {
      const r=s[key], time=times[i];
      if (r.status!=='REPLY' || !Number.isFinite(r.rtt_ms) || !Number.isFinite(time)) { previous=null; return; }
      const px=x(time), py=y(r.rtt_ms);
      if (previous && time-previous.time <= 12000 && time>=previous.time) {
        ctx.beginPath(); ctx.moveTo(previous.x,previous.y); ctx.lineTo(px,py); ctx.stroke();
      }
      ctx.beginPath(); ctx.arc(px,py,3,0,Math.PI*2); ctx.fill(); previous={x:px,y:py,time};
    });
  }
}
function replyRatio(s) { return s.replies+s.missed ? s.replies+'/'+(s.replies+s.missed) : 'Not measured'; }
function showWatch(data) {
  const samples = data.snapshots;
  const remoteA = pingStats(samples,'a'), remoteB = pingStats(samples,'b'), local = pingStats(samples,'gateway');
  metric('Completed rounds', String(samples.length));
  metric('Target A median', ms(remoteA.median)); metric('Target A P95', ms(remoteA.p95)); metric('Target A variation', ms(remoteA.variation));
  metric('Target B median', ms(remoteB.median)); metric('Target A replies', replyRatio(remoteA));
  metric('Target B replies', replyRatio(remoteB));
  metric('Next hop replies', replyRatio(local));
  const beyond = samples.filter(s=>s.finding==='BEYOND_NEXT_HOP_SYMPTOM').length;
  const shared = samples.filter(s=>s.finding==='SHARED_NONRESPONSE').length;
  const diff = samples.filter(s=>s.finding==='DESTINATION_DIFFERENCE').length;
  const both = samples.filter(s=>s.finding==='BOTH_RESPOND').length;
  el('conclusion').textContent = 'Session: '+readable(data.state)+'. '+(beyond > 0 ? 'Some rounds had a responding next hop but neither remote target replied. Compare those timestamps with the problem you experienced.' : shared > 0 ? 'Some rounds had nonresponses from the next hop and both targets. Inspect the local link and router; echo may also be filtered.' : diff > 0 ? 'The targets behaved differently in some rounds. Inspect the affected destination or its route.' : both > 0 ? 'Both targets responded in some rounds. Review individual timestamps and delay variation.' : 'No sufficient paired responses yet.');
  el('limitation').textContent = 'ICMP echo only; reply gaps are not a raw packet-loss measurement. Samples are sequential, not simultaneous. The browser may delay background timers or sleep; the chart breaks across long gaps. A private next hop may be a VPN.';
  evidence('Target A: '+data.first+' · Target B: '+data.second);
  evidence('Both replied: '+both+' · beyond-next-hop symptoms: '+beyond+' · shared nonresponses: '+shared+' · target differences: '+diff);
  for (const [label,s] of [['Target A',remoteA],['Target B',remoteB],['Next hop',local]]) {
    evidence(label+': '+s.missed+' nonresponses, '+s.unavailable+' skipped/unavailable, P95 '+ms(s.p95)+', adjacent variation '+ms(s.variation));
  }
  el('chart-panel').hidden = false; pathTable(samples); drawChart(samples);
}
function evidenceFindingText(code) {
  switch(code) {
    case 'DNS_ONLY_SYMPTOM': return 'Both numeric TCP controls connected, but the system lookup failed. Check resolver behavior; repeat with Compare DNS.';
    case 'SHARED_TCP_GATEWAY_REPLIED': return 'Both TCP controls failed while the selected private next hop answered. Investigate beyond that hop or shared filtering; this does not prove an ISP fault.';
    case 'SHARED_TCP_GATEWAY_NO_REPLY': return 'Both TCP controls and the private next-hop echo failed. Check local link/router state; the router may also filter echo.';
    case 'SHARED_TCP_NO_GATEWAY_EVIDENCE': return 'Both TCP controls failed without usable next-hop evidence. Inspect local connectivity, routing and service policy.';
    case 'TARGET_A_TCP_SYMPTOM': case 'TARGET_B_TCP_SYMPTOM': return 'One TCP control connected and the other failed. Inspect the affected destination, port, path or filtering.';
    case 'BOTH_TCP_DELAY_SPIKE': return 'Both TCP connection times exceeded their initial-session thresholds. Check concurrent transfers and compare another link.';
    case 'TARGET_A_TCP_DELAY_SPIKE': case 'TARGET_B_TCP_DELAY_SPIKE': return 'One TCP control exceeded its initial-session threshold. Repeat before attributing the change.';
    case 'TCP_OK_ECHO_NONRESPONSE': return 'Both TCP connections succeeded despite missing ICMP replies. Do not treat echo nonresponse alone as an application outage.';
    case 'REFERENCE_OK': return 'The selected TCP controls and reference DNS check succeeded; this does not guarantee every application works.';
    default: return 'There is not enough measured evidence to classify this round.';
  }
}
function recorderTable(rounds) {
  const table=document.createElement('table'),head=document.createElement('thead'),hr=document.createElement('tr');
  for(const label of ['Time (local)','TCP A','TCP B','DNS','Observed pattern']) {
    const th=document.createElement('th');th.scope='col';th.textContent=label;hr.append(th);
  }
  head.append(hr);table.append(head);const body=document.createElement('tbody');
  for(const r of rounds.slice(-20).reverse()) {
    const tr=document.createElement('tr');
    for(const val of [new Date(r.at).toLocaleTimeString(),evidenceText(r.tcp_a),evidenceText(r.tcp_b),evidenceText(r.dns),readable(r.finding)]) {
      const td=document.createElement('td');td.textContent=val;tr.append(td);
    }
    body.append(tr);
  }
  table.append(body);el('recent').replaceChildren(table);
}
function showRecorder(data) {
  const rounds=data.rounds, incidents=data.incidents||[], marks=data.marks||[];
  metric('Completed rounds',String(rounds.length));metric('Repeated incident groups',String(incidents.filter(i=>i.rounds>=2).length));
  const A=evidenceStats(rounds,'tcp_a'),B=evidenceStats(rounds,'tcp_b'),D=evidenceStats(rounds,'dns');
  const ratio=x=>x.success+x.failed?x.success+'/'+(x.success+x.failed):'Not measured';
  metric('TCP A connected',ratio(A));metric('TCP B connected',ratio(B));
  metric('DNS lookups',ratio(D));metric('User markers',String(marks.length));
  const last=rounds.at(-1);
  el('conclusion').textContent=last?evidenceFindingText(last.finding):'Waiting for the first complete observation.';
  el('limitation').textContent='Sampled reference TCP/DNS/IPv4 ICMP only. First 12 paired successful rounds establish a frozen descriptive TCP delay baseline. Short gaps between probes may be missed. Group times are observed samples, not exact outage boundaries. DNS may cache; no ISP or game-protocol proof.';
  if(last) evidence('Latest pattern: '+readable(last.finding)+' · initial-session TCP thresholds: '+ms(last.threshold_a_ms)+' / '+ms(last.threshold_b_ms));
  for(const i of incidents.slice(-12).reverse()) {
    evidence((i.rounds>=2?'Repeated':'Isolated')+' · '+new Date(i.first_observed).toLocaleTimeString()+' – '+new Date(i.last_observed).toLocaleTimeString()+' · '+i.rounds+' round(s) · '+evidenceFindingText(i.finding));
  }
  for(const m of marks.slice(-12).reverse()) {
    const match=matchMarker(m,rounds);
    evidence('You marked '+new Date(m).toLocaleTimeString()+' · '+(match?readable(match.finding)+' ('+(match.distance/1000).toFixed(1)+' s from observed round)':'no round within 10 seconds'));
  }
  el('chart-panel').hidden=!rounds.length;
  const recent=rounds.slice(-180).map(r=>({timestamp:r.at,gateway:r.gateway,a:r.echo_a,b:r.echo_b}));
  recorderTable(rounds);if(recent.length)drawChart(recent);
}
function showProof(data) {
  const result=evaluateProof(data.trial_windows);
  metric('Completed phases',data.trial_windows.length+'/3');
  metric('Observed outcome',readable(result.verdict));
  const messages={
    OBSERVED_IMPROVEMENT:'At least one metric improved in B relative to both original-state windows. This supports a repeatable observed improvement; it is not proof of cause.',
    OBSERVED_DEGRADATION:'At least one metric worsened in B relative to both original-state windows.',
    TRADE_OFF:'Some measured metrics improved while others worsened. Review each metric before choosing a setting.',
    NO_CLEAR_CHANGE:'No measured metric showed a clear reversible improvement or degradation. This is not proof of equivalence.',
    INSUFFICIENT:'The completed windows did not supply enough valid measurements.',
    INCOMPLETE_OR_MISMATCHED:'Complete all three matching phases to evaluate reversibility.'
  };
  el('conclusion').textContent=messages[result.verdict];
  el('limitation').textContent='User-labeled sequential A/B/A trial. Response improvements require at least two more successes out of eight than both A windows. Delay comparisons require eight valid successes in every window, stable A medians, and at least 5 ms and 20% changes. Not randomized, not a significance test, and no causal or game-protocol guarantee.';
  for(const m of result.metrics) {
    evidence(m.label+' · '+readable(m.verdict)+' · '+m.stats.map((s,i)=>['A original','B change','A restored'][i]+': '+s.success+'/8, median '+ms(s.median)).join(' | '));
  }
  if(!result.metrics.length) {
    data.trial_windows.forEach((w,i)=>evidence(['A original','B change','A restored'][i]+' · '+w.rounds.length+' completed rounds'));
  }
}

function render(data, title = modes[mode].title) {
  latest = data; el('results-title').textContent = title+' · results';
  el('output').hidden = false; el('chart-panel').hidden = true;
  el('summary').replaceChildren(); el('details').replaceChildren();
  el('raw').textContent = data.recorder&&(data.state==='running'||data.state==='stopping')?'Full raw observations will be available when recording stops.':JSON.stringify(data, null, 2);
  el('conclusion').textContent = ''; el('limitation').textContent = '';
  if (data.trial_windows) {
    showProof(data);
  } else if (data.recorder) {
    showRecorder(data);
  } else if (data.snapshots) {
    showWatch(data);
  } else if (data.paths && data.web) {
    const p = data.paths;
    metric('Next hop',echoText(p.gateway)); metric('Target A · ICMP',echoText(p.a)); metric('Target B · ICMP',echoText(p.b));
    el('conclusion').textContent=describePath(p.finding); el('limitation').textContent=p.limitation;
    showWeb(data.web);
  } else if (data.diagnosis) {
    showWeb(data);
  } else if (data.results) {
    const usable=data.results.filter(r=>r.summary.succeeded===3 && Number.isFinite(r.summary.median_ms)).sort((a,b)=>a.summary.median_ms-b.summary.median_ms);
    for (const r of data.results) {
      metric(r.name,ms(r.summary.median_ms));
      evidence(r.name+': '+r.summary.succeeded+'/'+r.summary.attempted+' successful lookups · P95 '+ms(r.summary.p95_ms));
    }
    el('conclusion').textContent=usable.length ? usable[0].name+' had the lowest observed median among resolvers that answered all three queries. Repeat before changing DNS; differences may be cache-related.' : 'No resolver completed all three lookups. Investigate connectivity and repeat.';
    el('limitation').textContent=data.limitation;
  } else if (data.system) {
    summary(data.system, 'System '); summary(data.direct, 'Direct ');
    el('conclusion').textContent = 'Compare successful lookups and latency together. A fast resolver with failed lookups may not be usable.';
    el('limitation').textContent = data.limitation;
  } else if (data.baseline && data.loaded) {
    summary(data.baseline, 'Baseline '); summary(data.loaded, 'Loaded ');
    metric('Downloaded', (data.download_bytes / 1048576).toFixed(2)+' MiB'); metric('Download status', data.load_status);
    el('conclusion').textContent = Number.isFinite(data.median_change_ms) ? 'Observed median change: '+ms(data.median_change_ms) : 'Not enough overlapping successful samples. A short transfer cannot establish latency under sustained load.';
    el('limitation').textContent = data.limitation; timeline(data.loaded.samples || []);
  } else if (data.before && data.after) {
    summary(data.before.summary, 'Before '); summary(data.after.summary, 'After ');
    const a = data.before.summary, b = data.after.summary;
    const enough = a.succeeded >= 8 && b.succeeded >= 8 && Number.isFinite(a.median_ms) && Number.isFinite(b.median_ms);
    el('conclusion').textContent = enough ? 'Observed median change: '+ms(b.median_ms-a.median_ms)+'. Compare P95 and failures too.' : 'Insufficient successful observations to compare latency reliably.';
    el('limitation').textContent = 'User-labeled sequential windows, same endpoint. Other network changes may confound this comparison; no causal or saturation claim.';
  } else {
    summary(data.summary); el('conclusion').textContent = data.metric; el('limitation').textContent = data.limitation;
    timeline(data.summary.samples || []);
  }
}
function busy(value) {
  el('start').disabled = value; el('cancel').disabled = !value;
  el('first').disabled = value || baseline !== null || (mode==='proof'&&proofWindows.length>0&&proofWindows.length<3); el('second').disabled = value || (mode==='proof'&&proofWindows.length>0&&proofWindows.length<3); el('consent').disabled = value; el('duration').disabled = value;
  el('export').disabled = value; el('share').disabled = value; el('clear').disabled=value;
  el('reconnect-recorder').disabled=value; el('mark-incident').hidden=!(value&&mode==='recorder'&&liveRecorderID!==null);
  document.querySelectorAll('nav button,[data-shortcut]').forEach(button => { button.disabled = value; });
}
function remember(data) {
  historyItems.unshift({mode, date: new Date().toLocaleTimeString(), data});
  while(historyItems.length>20 || (historyItems.length>1&&historyItems.reduce((n,item)=>n+(item.data.recorder?item.data.rounds.length:0),0)>2400)) historyItems.pop();
  updateHistory();
}
function updateHistory() {
  const list = el('history'); list.replaceChildren(); el('history-panel').hidden = historyItems.length === 0;
  historyItems.forEach(item => {
    const button = document.createElement('button'); button.type = 'button'; button.className = 'history-entry';
    button.textContent = item.date+' · '+modes[item.mode].title;
    button.addEventListener('click', () => { if (!controller) render(item.data,modes[item.mode].title+' · '+item.date); }); list.append(button);
  });
}
async function request(args, signal, endpoint='/api/probe') {
  const response = await fetch(endpoint,{method:'POST',headers:{'Content-Type':'application/json','X-NetExplain-Session':token},body:JSON.stringify(args),signal,cache:'no-store'});
  if (!response.ok) throw new Error(await response.text());
  return response.json();
}
function pause(delay, signal) {
  return new Promise(resolve => {
    if (signal.aborted) { resolve(); return; }
    const finish = () => { clearTimeout(timer); signal.removeEventListener('abort',finish); resolve(); };
    const timer=setTimeout(finish,delay); signal.addEventListener('abort',finish,{once:true});
  });
}
async function watch(signal, first, second, minutes) {
  const deadline=performance.now()+minutes*60000;
  const data={first,second,started_at:new Date().toISOString(),state:'running',snapshots:[]};
  try {
    while (!signal.aborted && performance.now()<deadline && data.snapshots.length<180) {
      const snapshot=await request(['path-sample',first,second],signal);
      data.snapshots.push(snapshot); render(data);
      const remaining=Math.max(0,deadline-performance.now());
      el('status').textContent='Monitoring · '+data.snapshots.length+' rounds · '+Math.ceil(remaining/1000)+' s remaining';
      await pause(Math.min(5000,remaining),signal);
    }
    data.state=signal.aborted?'stopped':'finished';
  } catch (error) {
    data.state=signal.aborted?'stopped':'interrupted';
    if (!signal.aborted) el('status').textContent=error.message.slice(0,350);
  }
  if (data.snapshots.length) { render(data); remember(data); }
  if (data.state!=='interrupted') el('status').textContent=data.state==='stopped'?'Stopped · partial results preserved':'Finished';
}
async function recorderRequest(args,signal) { return request(args,signal,'/api/recorder'); }
function recorderData(view,previous) {
  const rounds=previous?previous.rounds:[];
  if(view.from!==rounds.length||view.count!==rounds.length+(view.rounds||[]).length||previous&&view.id!==previous.id) throw new Error('Recording cursor changed. Reconnect to the current session.');
  return {...view,recorder:true,rounds:rounds.concat(view.rounds||[]),incidents:view.incidents||[],marks:view.marks||[]};
}
async function followRecorder(view,signal) {
  let data=recorderData(view,null);liveRecorderID=data.id;
  el('cancel').disabled=false;el('mark-incident').hidden=mode!=='recorder'||data.state!=='running';
  render(data);
  while(data.state==='running'||data.state==='stopping') {
    el('status').textContent='Recording · '+data.rounds.length+' complete rounds · '+readable(data.state);
    await pause(2500,signal); if(signal.aborted)throw new DOMException('Canceled','AbortError');
    const next=await recorderRequest(['status',String(data.id),String(data.rounds.length)],signal);
    data=recorderData(next,data);render(data);
  }
  liveRecorderID=null;el('mark-incident').hidden=true;
  return data;
}
async function runEvidence(first,second,signal) {
  if(mode==='proof'&&proofWindows.length===3) {
    proofWindows=[];updateProofSteps();
  }
  const trial=mode==='proof';
  const duration=trial?'trial':el('duration').value;
  if(!['1','5','15','60','trial'].includes(duration))throw new Error('Invalid recorder duration');
  if(trial&&proofWindows.length) {
    first=proofWindows[0].plan.first;second=proofWindows[0].plan.second;
  }
  el('cancel').disabled=true;
  const view=await recorderRequest(['start',first,second,duration],signal);
  const data=await followRecorder(view,signal);
  if(!trial) {
    remember(data);el('status').textContent=data.state==='finished'?'Finished':'Stopped · partial results preserved';return;
  }
  if(data.state!=='finished'||data.rounds.length!==8) {
    remember(data);el('status').textContent='Phase incomplete; repeat this phase in the same state.';return;
  }
  proofWindows.push(data);updateProofSteps();
  const report={trial_windows:proofWindows.slice()};render(report);
  if(proofWindows.length===3) {
    remember(report);el('status').textContent='Finished · reversible comparison';el('start').textContent='Start a new A/B/A experiment';
    el('first').disabled=false;el('second').disabled=false;
  } else {
    el('consent').checked=false;
    el('start').textContent=proofWindows.length===1?'Measure changed state (B)':'Measure restored state (A)';
    el('status').textContent=proofWindows.length===1?'Change just one setting manually, if safe. Wait at least 3 seconds, re-authorize, then measure B.':'Restore the original setting only if safe. Wait at least 3 seconds, re-authorize, then measure A again.';
  }
}
async function reconnectRecorder() {
  if(controller||mode!=='recorder')return;
  if(!/^[a-f0-9]{64}$/.test(token)){el('status').textContent='Invalid session. Reopen the private link printed by NetExplain.';return;}
  controller=new AbortController();busy(true);el('cancel').disabled=true;el('status').textContent='Connecting to the local recorder…';
  try {
    const view=await recorderRequest(['status','0','0'],controller.signal);
    const data=await followRecorder(view,controller.signal);remember(data);
    el('status').textContent='Recording '+readable(data.state);
  } catch(error) {
    el('status').textContent='Could not reconnect: '+error.message.slice(0,170);
  } finally {controller=null;liveRecorderID=null;busy(false);}
}
async function stopActive() {
  if(liveRecorderID!==null) {
    try {
      el('cancel').disabled=true;await recorderRequest(['stop',String(liveRecorderID)]);el('status').textContent='Stopping after the bounded in-flight round…';
    } catch(error) {el('cancel').disabled=false;el('status').textContent='Stop request failed. Retry or close the NetExplain process.';}
  } else controller?.abort();
}
async function markActive() {
  if(liveRecorderID===null)return;
  try {await recorderRequest(['mark',String(liveRecorderID)]);el('status').textContent='Problem marked locally; matching nearby observations…';}
  catch(error) {el('status').textContent='Marker not saved: '+error.message.slice(0,130);}
}

async function probe(event) {
  event.preventDefault(); if (controller) return;
  if (!/^[a-f0-9]{64}$/.test(token)) { el('status').textContent = 'Invalid session. Reopen the private link printed by NetExplain.'; return; }
  const comparing = mode === 'vpn' || mode === 'load';
  const first = el('first').value.trim(), second=el('second').value.trim();
  const args = [comparing ? 'latency' : mode, first];
  if (!el('second-field').hidden) args.push(second);
  const minutes=Number(el('duration').value);
  controller = new AbortController(); busy(true); el('status').textContent = 'Measuring…';
  if (!baseline) { el('output').hidden=true; latest=null; }
  try {
    if (isEvidenceMode()) {
      await runEvidence(first,second,controller.signal);
    } else if (isWatch()) {
      if (![1,5,15].includes(minutes)) throw new Error('Invalid monitoring duration');
      await watch(controller.signal,first,second,minutes);
    } else {
      const data = await request(args,controller.signal);
      if (comparing && !baseline) {
        baseline = data; render(data); el('start').textContent = 'Measure second window';
        el('consent').checked = false;
        el('status').textContent = mode === 'vpn' ? 'Change VPN state manually, then measure again.' : 'Start your own network load, then measure again.';
      } else if (comparing) {
        const comparison = {before:baseline, after:data}; render(comparison); remember(comparison); baseline = null; el('start').textContent = modes[mode].action; el('status').textContent = 'Finished';
      } else { render(data); remember(data); el('status').textContent = 'Finished'; }
    }
  } catch (error) { el('status').textContent = error.name === 'AbortError' ? 'Canceled' : (isEvidenceMode()?'Recorder: reconnect in Incident recorder if the session is still active; ':'')+error.message.slice(0,250); }
  finally { controller = null; liveRecorderID=null; busy(false); }
}

function download(content, name, type) {
  const url=URL.createObjectURL(new Blob([content],{type}));
  const a=document.createElement('a'); a.href=url; a.download=name; a.click(); setTimeout(()=>URL.revokeObjectURL(url),1000);
}
document.querySelectorAll('nav button').forEach(button => button.addEventListener('click',()=>selectMode(button.dataset.mode)));
document.querySelectorAll('[data-shortcut]').forEach(button=>button.addEventListener('click',()=>{selectMode(button.dataset.shortcut);el('first').focus();}));
el('probe').addEventListener('submit',probe); el('cancel').addEventListener('click',stopActive);
el('mark-incident').addEventListener('click',markActive);
el('reconnect-recorder').addEventListener('click',reconnectRecorder);
el('clear').addEventListener('click',async()=>{if(!controller) {if(latest?.recorder&&latest.state!=='running'&&latest.state!=='stopping') {try {await recorderRequest(['clear',String(latest.id)]);} catch { /* Older history item or session replaced. */ }} selectMode(mode);}});
el('erase').addEventListener('click',()=>{historyItems.length=0;updateHistory();});
el('export').addEventListener('click',()=>{
  if (!latest || controller) return;
  if (window.confirm('Full JSON may include addresses, domains, certificate details and timestamps. Save it locally?')) download(JSON.stringify(latest,null,2)+'\n','netexplain-evidence.json','application/json');
});
el('share').addEventListener('click',()=>{
  if (!latest || controller) return;
  download(privateReport(latest),'netexplain-redacted-report.txt','text/plain;charset=utf-8');
});
window.addEventListener('pagehide',()=>controller?.abort());
selectMode(mode);
