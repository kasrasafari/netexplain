'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const {pingStats,privateReport,echoText} = require('../internal/netexplain/dashboard/logic.js');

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
