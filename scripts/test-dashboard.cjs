'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const {pingStats,privateReport,echoText,evidenceStats,evaluateProof,matchMarker} = require('../internal/netexplain/dashboard/logic.js');

const reply = rtt_ms => ({status:'REPLY',rtt_ms});
const missing = {status:'NO_REPLY'};
const skipped = {status:'SKIPPED'};
const sample = (a,i) => ({a,timestamp:new Date(i*5000).toISOString()});
test('successful RTT statistics exclude unavailable and missing observations',()=>{
  const results=pingStats([reply(0),reply(10),missing,reply(100),reply(110),skipped].map(sample),'a');
  assert.deepEqual(results,{median:55,p95:110,variation:10,replies:4,missed:1,unavailable:1});
  assert.equal(echoText(reply(0)),'0.0 ms');
  assert.deepEqual(pingStats([missing,skipped].map(sample),'a'),{median:null,p95:null,variation:null,replies:0,missed:1,unavailable:1});
});
test('long scheduling gaps do not count as adjacent latency variation',()=>{
  const a=sample(reply(1),0), b=sample(reply(1000),8);
  assert.equal(pingStats([a,b],'a').variation,null);
});
test('redacted watch reports retain evidence but not targets or addresses',()=>{
  const data={first:'203.0.113.123',second:'198.51.100.123',state:'finished',snapshots:[{
    timestamp:'2026-12-30T00:00:00Z',gateway:reply(1),a:missing,b:reply(16),finding:'DESTINATION_DIFFERENCE',
    first:'203.0.113.123',second:'198.51.100.123',private:'192.168.11.1'
  }]};
  const text=privateReport(data);
  for(const secret of ['203.0.113.123','198.51.100.123','192.168.11.1']) assert.ok(!text.includes(secret));
  assert.match(text,/2026-12-30T00:00:00Z/);
  assert.match(text,/DESTINATION_DIFFERENCE/);
  assert.match(text,/nonresponses/);
});
test('redacted web reports omit private target, path, certificate and diagnostic messages',()=>{
  const row={target:'https://private.example/path?secret=123',dns:{status:'PASS'},ipv4:{status:'PASS'},ipv6:{status:'SKIPPED'},overall_status:'PASS',certificate:'secret-certificate'};
  const d={diagnosis:{code:'BOTH_REACHABLE',evidence_strength:'repeated observation',next_step:'secret-text',evidence:['private.example']},subject:[row],control:[row]};
  const text=privateReport(d);
  for(const secret of ['private.example','secret=123','secret-certificate','secret-text']) assert.ok(!text.includes(secret));
  assert.match(text,/BOTH_REACHABLE/);
  assert.match(text,/IPv4 PASS/);
  assert.match(text,/overall PASS/);
});

function proofWindow(n, value, options={}) {
  const started=Date.UTC(2026,11,30,0,n*2);
  const rounds=Array.from({length:8},(_,i)=>{
    const at=new Date(started+i*3000).toISOString();
    const st={status:'PASS',duration_ms:value};
    return {at,finished:new Date(Date.parse(at)+100).toISOString(),tcp_a:st,tcp_b:st,dns:st,echo_a:{status:'REPLY',rtt_ms:value},echo_b:{status:'REPLY',rtt_ms:value},gateway:{status:'SKIPPED'},finding:'REFERENCE_OK'};
  });
  return {id:n+1,recorder:true,plan:{first:'203.0.113.1:443',second:'198.51.100.1:443',duration:'trial'},state:'finished',started_at:new Date(started).toISOString(),ended_at:new Date(started+24000).toISOString(),rounds,incidents:[],marks:[],...options};
}
test('A/B/A delay effect must reverse against both stable original phases',()=>{
  let result=evaluateProof([proofWindow(0,100),proofWindow(1,60),proofWindow(2,95)]);
  assert.equal(result.verdict,'OBSERVED_IMPROVEMENT');
  assert.ok(result.metrics.every(m=>m.verdict==='IMPROVED_DELAY'));
  result=evaluateProof([proofWindow(0,100),proofWindow(1,60),proofWindow(2,55)]);
  assert.equal(result.verdict,'NO_CLEAR_CHANGE');
  assert.equal(result.metrics[0].verdict,'UNSTABLE_BASELINE');
  assert.equal(evaluateProof([proofWindow(0,30),proofWindow(1,60),proofWindow(2,32)]).verdict,'OBSERVED_DEGRADATION');
  assert.equal(evaluateProof([proofWindow(0,10),proofWindow(1,9),proofWindow(2,10)]).verdict,'NO_CLEAR_CHANGE');
});
test('response counts, unavailable observations and mixed trial results are separate',()=>{
  const a=proofWindow(0,100),b=proofWindow(1,60),a2=proofWindow(2,100);
  for(const w of [a,a2]) for(let i=0;i<3;i++) w.rounds[i].tcp_a={status:'TIMEOUT',duration_ms:2000};
  for(let i=0;i<3;i++) b.rounds[i].tcp_b={status:'TIMEOUT',duration_ms:2000};
  for(const w of [a,b,a2]) w.rounds[0].dns={status:'SKIPPED'};
  const result=evaluateProof([a,b,a2]);
  assert.equal(result.verdict,'TRADE_OFF');
  assert.equal(result.metrics[0].verdict,'IMPROVED_RESPONSES');
  assert.equal(result.metrics[1].verdict,'WORSE_RESPONSES');
  assert.equal(result.metrics[2].verdict,'INSUFFICIENT');
  assert.equal(evidenceStats(a.rounds,'tcp_a').failed,3);
  assert.equal(evidenceStats(a.rounds,'dns').unavailable,1);
});
test('partial, mismatched and stale experiments abstain',()=>{
  assert.equal(evaluateProof([proofWindow(0,10)]).verdict,'INCOMPLETE_OR_MISMATCHED');
  assert.equal(evaluateProof([proofWindow(0,10),proofWindow(1,10,{state:'stopped'}),proofWindow(2,10)]).verdict,'INCOMPLETE_OR_MISMATCHED');
  const a=proofWindow(0,10),b=proofWindow(1,10),a2=proofWindow(2,10);b.plan.first='192.0.2.3:443';
  assert.equal(evaluateProof([a,b,a2]).verdict,'INCOMPLETE_OR_MISMATCHED');
  assert.equal(evaluateProof([proofWindow(0,10),proofWindow(1,10),proofWindow(30,10)]).verdict,'INCOMPLETE_OR_MISMATCHED');
});
test('user markers match only nearby observations and redacted reports omit addresses',()=>{
  const data=proofWindow(0,10);
  const mark=data.rounds[0].at;data.marks=[mark];
  assert.equal(matchMarker(mark,data.rounds).distance,0);
  assert.equal(matchMarker(new Date(Date.parse(mark)-20000).toISOString(),data.rounds),null);
  const text=privateReport(data);
  assert.ok(text.includes('User marked'));
  assert.ok(text.includes('REFERENCE_OK'));
  assert.ok(!text.includes(data.plan.first));
  const proof=privateReport({trial_windows:[data,proofWindow(1,8),proofWindow(2,10)]});
  assert.ok(proof.includes('A/B/A'));
  assert.ok(!proof.includes(data.plan.second));
});
