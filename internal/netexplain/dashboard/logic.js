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

const proofMetrics = [['tcp_a','Target A TCP'],['tcp_b','Target B TCP'],['dns','System DNS'],['echo_a','Target A ICMP'],['echo_b','Target B ICMP']];
function evidenceStats(rounds,key) {
  const values=[]; let failed=0, unavailable=0;
  const echo=key.startsWith('echo_');
  const failure=echo?['NO_REPLY','UNREACHABLE']:key==='dns'?['TIMEOUT','NOT_FOUND','TEMPORARY','RESOLUTION_FAILED','FAILED']:['TIMEOUT','UNREACHABLE','REFUSED'];
  for(const round of rounds) {
    const s=round[key], n=echo?s.rtt_ms:s.duration_ms;
    if(s.status===(echo?'REPLY':'PASS')&&Number.isFinite(n)) values.push(n);
    else if(failure.includes(s.status)&&(echo||Number.isFinite(n))) failed++;
    else unavailable++;
  }
  values.sort((a,b)=>a-b);
  const mid=Math.floor(values.length/2);
  return {success:values.length,failed,unavailable,median:values.length?(values.length%2?values[mid]:(values[mid-1]+values[mid])/2):null,p95:values.length?values[Math.ceil(values.length*.95)-1]:null};
}
function proofMetric(windows,key) {
  const [a,b,a2]=windows.map(w=>evidenceStats(w.rounds,key));
  const stats=[a,b,a2];
  let verdict='NO_CLEAR_CHANGE';
  if(stats.some(s=>s.unavailable||s.success+s.failed!==8)) verdict='INSUFFICIENT';
  else if(Math.abs(a.success-a2.success)>1) verdict='UNSTABLE_BASELINE';
  else if(b.success>=a.success+2&&b.success>=a2.success+2) verdict='IMPROVED_RESPONSES';
  else if(b.success<=a.success-2&&b.success<=a2.success-2) verdict='WORSE_RESPONSES';
  else if(stats.every(s=>s.success===8)) {
    const margin=(x,y)=>Math.max(5,Math.abs(x)*.20,Math.abs(y)*.20);
    const threshold=x=>Math.max(5,Math.abs(x)*.20);
    if(Math.abs(a.median-a2.median)>margin(a.median,a2.median)) verdict='UNSTABLE_BASELINE';
    else if(a.median-b.median>=threshold(a.median)&&a2.median-b.median>=threshold(a2.median)) verdict='IMPROVED_DELAY';
    else if(b.median-a.median>=threshold(a.median)&&b.median-a2.median>=threshold(a2.median)) verdict='WORSE_DELAY';
  }
  return {key,verdict,stats};
}
function evaluateProof(windows) {
  // Identical endpoints, exactly eight completed observations per phase,
  // temporal ordering and limited pauses. No inference from partial trials.
  if(windows.length!==3||!windows.every(w=>w.state==='finished'&&w.rounds.length===8&&w.plan.duration==='trial'&&w.plan.first===windows[0].plan.first&&w.plan.second===windows[0].plan.second)||
     !windows.every((w,i)=>Number.isFinite(Date.parse(w.started_at))&&Number.isFinite(Date.parse(w.ended_at))&&Date.parse(w.ended_at)>=Date.parse(w.started_at)&&(!i||Date.parse(w.started_at)>=Date.parse(windows[i-1].ended_at)&&Date.parse(w.started_at)-Date.parse(windows[i-1].ended_at)<=30*60000))) {
    return {verdict:'INCOMPLETE_OR_MISMATCHED',metrics:[]};
  }
  const metrics=proofMetrics.map(([key,label])=>({...proofMetric(windows,key),label}));
  const good=metrics.some(m=>m.verdict.startsWith('IMPROVED')),bad=metrics.some(m=>m.verdict.startsWith('WORSE'));
  return {verdict:good&&bad?'TRADE_OFF':good?'OBSERVED_IMPROVEMENT':bad?'OBSERVED_DEGRADATION':metrics.every(m=>m.verdict==='INSUFFICIENT')?'INSUFFICIENT':'NO_CLEAR_CHANGE',metrics};
}
function matchMarker(mark,rounds) {
  const at=Date.parse(mark); if(!Number.isFinite(at)) return null;
  let best=null;
  for(const r of rounds) {
    const start=Date.parse(r.at),end=Date.parse(r.finished);
    if(!Number.isFinite(start)||!Number.isFinite(end)||end<start)continue;
    const distance=at<start?start-at:at>end?at-end:0;
    if(distance<=10000&&(!best||distance<best.distance)) best={finding:r.finding,distance,at:r.at};
  }
  return best;
}
function evidenceText(s,echo=false) {
  return s.status===(echo?'REPLY':'PASS')?ms(echo?s.rtt_ms:s.duration_ms):readable(s.status);
}
function redactedEvidenceLines(data) {
  const lines=['Evidence recorder: '+data.state+', '+data.rounds.length+' completed observations.'];
  for(const [key,label] of proofMetrics) {
    const s=evidenceStats(data.rounds,key);
    lines.push(label+': '+s.success+' successful, '+s.failed+' observed failures, '+s.unavailable+' unavailable, median '+ms(s.median)+', P95 '+ms(s.p95));
  }
  for(const incident of data.incidents||[]) lines.push(incident.first_observed+' through '+incident.last_observed+' | '+incident.finding+' | '+incident.rounds+' observed round(s)');
  for(const marker of data.marks||[]) {
    const match=matchMarker(marker,data.rounds);
    lines.push('User marked '+marker+' | '+(match?match.finding+' within '+(match.distance/1000).toFixed(1)+' seconds of an observation':'No observation within 10 seconds'));
  }
  for(const r of data.rounds) lines.push(r.at+' | '+r.finished+' | gateway '+evidenceText(r.gateway,true)+' | ICMP A '+evidenceText(r.echo_a,true)+' | ICMP B '+evidenceText(r.echo_b,true)+' | TCP A '+evidenceText(r.tcp_a)+' | TCP B '+evidenceText(r.tcp_b)+' | DNS '+evidenceText(r.dns)+' | '+r.finding);
  lines.push('Limits: selected controls only, ICMP and TCP differ, DNS may cache, symptom grouping uses observed times; no proof of provider responsibility.');
  return lines;
}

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
  if (data.trial_windows) {
    const result=evaluateProof(data.trial_windows);
    lines.push('Reversible change experiment (A/B/A): '+result.verdict);
    for(const m of result.metrics) {
      lines.push(m.label+' | '+m.verdict+' | '+m.stats.map((s,i)=>['A original','B change','A restored'][i]+': '+s.success+'/8, median '+ms(s.median)).join(' | '));
    }
    data.trial_windows.forEach((w,i)=>{lines.push('Phase '+(i+1));lines.push(...redactedEvidenceLines(w));});
    lines.push('User-labeled sequential comparison, not a causal proof or guaranteed fix.');
  } else if (data.recorder) {
    lines.push(...redactedEvidenceLines(data));
  } else if (data.snapshots) {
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
  module.exports = {pingStats,privateReport,echoText,evidenceStats,evaluateProof,matchMarker};
}
