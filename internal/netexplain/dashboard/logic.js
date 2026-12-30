'use strict';
function ms(value) { return Number.isFinite(value) ? value.toFixed(1) + ' ms' : 'Not measured'; }
function readable(code) { return String(code).replaceAll('_', ' ').toLowerCase(); }

function echoText(r) { return r.status === 'REPLY' ? ms(r.rtt_ms) : readable(r.status); }
function pingStats(snapshots, key) {
  let prev = null, prevTime = null, delta = 0, pairs = 0, missed = 0, unavailable = 0;
  const values = [];
  for (const s of snapshots) {
    const r = s[key], time = Date.parse(s.timestamp);
    if (r.status === 'REPLY' && Number.isFinite(r.rtt_ms)) {
      values.push(r.rtt_ms);
      if (prev !== null && Number.isFinite(time) && Number.isFinite(prevTime) && time >= prevTime && time-prevTime <= 12000) { delta += Math.abs(r.rtt_ms - prev); pairs++; }
      prev = r.rtt_ms; prevTime = time;
    } else {
      prev = null; prevTime = null;
      if (r.status === 'NO_REPLY' || r.status === 'UNREACHABLE') missed++; else unavailable++;
    }
  }
  values.sort((a,b) => a-b);
  const mid = Math.floor(values.length / 2);
  const median = values.length ? (values.length % 2 ? values[mid] : (values[mid-1] + values[mid])/2) : null;
  return {median, p95: values.length ? values[Math.ceil(values.length * .95)-1] : null, variation: pairs ? delta/pairs : null, replies: values.length, missed, unavailable};
}
const pathKeys = [['gateway','Next hop','#69e8c1'],['a','Target A','#85b7ff'],['b','Target B','#f7c37d']];

// Build the shareable report from allowlisted fields, never from raw reports,
// target identifiers, certificates, URLs, DNS names, or free-form messages.
function privateReport(data) {
  const lines=['NetExplain — redacted diagnostic report','Generated (UTC): '+new Date().toISOString(),'Review timestamps and results before sharing. Targets are intentionally omitted.'];
  function addSummary(label,s) {
    lines.push(label+': '+s.succeeded+'/'+s.attempted+' successful, '+s.failed+' failed, median '+ms(s.median_ms)+', P95 '+ms(s.p95_ms)+', variation '+ms(s.mean_adjacent_variation_ms));
  }
  function addWeb(d) {
    lines.push('Web diagnosis: '+d.diagnosis.code+' ('+d.diagnosis.evidence_strength+')');
    for (const [label,reports] of [['Website A',d.subject],['Website B',d.control]]) {
      reports.forEach((r,i)=>lines.push(label+' round '+(i+1)+': DNS '+r.dns.status+', IPv4 '+r.ipv4.status+', IPv6 '+r.ipv6.status+', overall '+r.overall_status));
    }
    lines.push('Limit: selected direct web observations; no proof of ISP or browser behavior.');
  }
  function addPath(s) {
    lines.push(s.timestamp+' | next hop '+echoText(s.gateway)+' | A '+echoText(s.a)+' | B '+echoText(s.b)+' | '+s.finding);
  }
  if (data.snapshots) {
    lines.push('IPv4 ICMP monitoring: '+data.state+', '+data.snapshots.length+' completed rounds');
    for (const [key,label] of pathKeys) {
      const s=pingStats(data.snapshots,key);
      lines.push(label+': '+s.replies+' replies, '+s.missed+' nonresponses, '+s.unavailable+' unavailable, median '+ms(s.median)+', P95 '+ms(s.p95)+', variation '+ms(s.variation));
    }
    data.snapshots.forEach(addPath);
    lines.push('Limit: ICMP filtering, sequential sampling and browser scheduling can affect observations; no proof of ISP fault or packet loss.');
  } else if (data.paths && data.web) {
    addPath(data.paths); addWeb(data.web);
    lines.push('Limit: ICMP echo is not a measurement of every application or protocol.');
  } else if (data.diagnosis) addWeb(data);
  else if (data.results) { data.results.forEach((r,i)=>addSummary('Resolver '+(i+1),r.summary)); lines.push('Limit: small IPv4 DNS sample, caching may differ.'); }
  else if (data.system) { addSummary('System DNS',data.system); addSummary('Direct DNS',data.direct); }
  else if (data.baseline && data.loaded) { addSummary('TCP baseline',data.baseline); addSummary('TCP under load',data.loaded); lines.push('Downloaded bytes: '+data.download_bytes+'; no saturation claim.'); }
  else if (data.before && data.after) { addSummary('Before',data.before.summary); addSummary('After',data.after.summary); lines.push('Sequential windows; other changes may confound comparison.'); }
  else if (data.summary) { addSummary('Selected operation',data.summary); lines.push('Selected endpoint and protocol only; no raw packet-loss claim.'); }
  return lines.join('\n')+'\n';
}

if (typeof module !== 'undefined' && module.exports) {
  module.exports = {pingStats,privateReport,echoText};
}
