'use strict';
// Hosted Windows-only smoke test of the actual embedded UI. No external
// libraries, user credentials, real Internet probes, or persistent profile.
const {spawn} = require('node:child_process');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const assert = require('node:assert/strict');

const delay = ms => new Promise(resolve=>setTimeout(resolve,ms));
async function waitFor(fn, timeout=15000) {
  const end=Date.now()+timeout;
  while(Date.now()<end) {
    try { const result=await fn(); if(result) return result; } catch {}
    await delay(150);
  }
  throw new Error('Timed out waiting for browser state');
}
async function smoke() {
  const exe=process.env.NETEXPLAIN_BROWSER;
  const origin=process.env.NETEXPLAIN_TEST_ORIGIN;
  const session=process.env.NETEXPLAIN_TEST_SESSION;
  assert.ok(exe && /^http:\/\/127\.0\.0\.1:\d+$/.test(origin) && /^[a-f0-9]{64}$/.test(session));
  const profile=await fs.mkdtemp(path.join(os.tmpdir(),'netexplain-browser-'));
  let child, socket;
  try {
    child=spawn(exe,['--headless','--disable-gpu','--disable-background-networking','--disable-extensions','--no-first-run','--no-default-browser-check','--remote-debugging-address=127.0.0.1','--remote-debugging-port=0','--user-data-dir='+profile,'about:blank'],{stdio:'ignore',windowsHide:true});
    let spawnError=null;
    child.on('error',err=>{spawnError=err;});
    const port=await waitFor(async()=>{
      if(spawnError || child.exitCode!==null) return 'failed';
      const text=await fs.readFile(path.join(profile,'DevToolsActivePort'),'utf8');
      return /^\d+$/.test(text.split(/\r?\n/)[0]) && text.split(/\r?\n/)[0];
    });
    assert.notEqual(port,'failed','Browser could not start');
    const ws=await waitFor(async()=>{
      const res=await fetch('http://127.0.0.1:'+port+'/json/list',{signal:AbortSignal.timeout(1000)});
      const tabs=await res.json();
      return tabs.find(tab=>tab.type==='page')?.webSocketDebuggerUrl;
    });
    const address=new URL(ws);
    assert.ok(address.protocol==='ws:' && address.hostname==='127.0.0.1' && address.port===port);
    socket=new WebSocket(ws);
    await waitFor(()=>socket.readyState===WebSocket.OPEN);
    let id=0;
    const pending=new Map();
    const exceptions=[];
    socket.addEventListener('message',event=>{
      const packet=JSON.parse(String(event.data));
      if(packet.method==='Runtime.exceptionThrown') exceptions.push('Page JavaScript exception');
      if(!pending.has(packet.id)) return;
      const callback=pending.get(packet.id);pending.delete(packet.id);callback(packet);
    });
    const cdp=(method,params={})=>new Promise((resolve,reject)=>{
      const key=++id;
      const timer=setTimeout(()=>{pending.delete(key);reject(new Error('Browser command timed out: '+method));},5000);
      pending.set(key,packet=>{clearTimeout(timer);if(packet.error) reject(new Error('Browser command failed: '+method));else resolve(packet.result);});
      socket.send(JSON.stringify({id:key,method,params}));
    });
    const evaluate=async expression=>{
      const response=await cdp('Runtime.evaluate',{expression,returnByValue:true,awaitPromise:true});
      if(response.exceptionDetails) throw new Error('Browser expression failed');
      return response.result?.value;
    };
    await cdp('Runtime.enable');
    await cdp('Page.navigate',{url:origin+'/#'+session});
    await waitFor(()=>evaluate("document.querySelector('#title')?.textContent==='Connection health' && document.querySelector('#description')?.textContent.length>0"));
    assert.equal(await evaluate("document.querySelector('#consent').checked"),false);
    assert.equal(await evaluate("document.querySelector('#first').value"),'https://example.com');
    assert.equal(await evaluate("document.querySelector('#output').hidden"),true);
    await evaluate("document.querySelector('nav [data-mode=watch]').click(); document.querySelector('#first').value='127.0.0.1'; document.querySelector('#second').value='127.0.0.2'; document.querySelector('#duration').value='1'; document.querySelector('#consent').click(); document.querySelector('#start').click(); true");
    await waitFor(()=>evaluate("!document.querySelector('#chart-panel').hidden && document.querySelector('#recent table tbody tr')!==null"));
    assert.equal(await evaluate("JSON.parse(document.querySelector('#raw').textContent).snapshots[0].a.status"),'REPLY');
    await evaluate("document.querySelector('#cancel').click()");
    await waitFor(()=>evaluate("document.querySelector('#status').textContent.includes('Stopped')"));
    assert.equal(await evaluate("privateReport(latest).includes('127.0.0.1')"),false);
    assert.equal(await evaluate("privateReport(latest).includes('replies')"),true);
    await cdp('Emulation.setDeviceMetricsOverride',{width:390,height:844,deviceScaleFactor:1,mobile:false});
    await evaluate("document.querySelector('nav [data-mode=health]').click()");
    assert.equal(await evaluate("document.documentElement.scrollWidth<=window.innerWidth"),true);
    assert.deepEqual(exceptions,[]);
    console.log('PASS: actual Windows browser dashboard, ICMP chart, stop, redaction, responsive layout');
  } finally {
    if(socket) socket.close();
    if(child && child.exitCode===null) {
      child.kill();
      await waitFor(()=>child.exitCode!==null || child.signalCode!==null,5000).catch(()=>{});
    }
    await fs.rm(profile,{recursive:true,force:true,maxRetries:8,retryDelay:250});
  }
}
smoke().catch(error=>{console.error(error.message);process.exitCode=1;});
