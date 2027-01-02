// One low-priority Chrome, no pictures unless asked, always killed.
import {spawn,execSync} from 'child_process'; import os from 'os'; import fs from 'fs';
export const S=os.tmpdir(),zz=ms=>new Promise(r=>setTimeout(r,ms)),errs=[];
const port=9341,dir=`${S}/chromeL`,t0=Date.now();
const ch=spawn('/usr/sbin/taskpolicy',['-c','utility','/usr/bin/nice','-n','15','/Applications/Google Chrome.app/Contents/MacOS/Google Chrome','--headless=new',`--remote-debugging-port=${port}`,`--user-data-dir=${dir}`,'--hide-scrollbars','--mute-audio','--disable-extensions','--renderer-process-limit=1','--window-size=1700,1000','about:blank'],{stdio:'ignore',detached:true});
let dead=false; const stop=()=>{if(!dead){dead=true;try{process.kill(-ch.pid,'SIGKILL')}catch{}}};
export const finish=code=>{const cpu=execSync(`ps -Ao pgid,time | awk '$1==${ch.pid}{split($2,a,":");s+=a[1]*60+a[2]}END{print s+0}'`).toString().trim();console.log(`took ${((Date.now()-t0)/1000).toFixed(1)}s, Chrome used ${cpu}s of CPU, load ${os.loadavg()[0].toFixed(1)}`);stop();process.exit(code)};
process.on('exit',stop);process.on('SIGINT',()=>process.exit(1));process.on('SIGTERM',()=>process.exit(1));process.on('uncaughtException',e=>{console.log(e.stack);process.exit(1)});process.on('unhandledRejection',e=>{console.log(e.stack||e);process.exit(1)});
setTimeout(()=>{console.log('TIMEOUT 60s');process.exit(1)},60000).unref();
let pg;for(let i=0;i<60&&!pg;i++){await zz(250);try{pg=(await(await fetch(`http://127.0.0.1:${port}/json`)).json()).find(x=>x.type==='page')}catch{}}
const ws=new WebSocket(pg.webSocketDebuggerUrl);await new Promise(r=>ws.onopen=r);let id=0;const W={};
ws.onmessage=e=>{const m=JSON.parse(e.data);if(m.id){W[m.id](m);delete W[m.id]}else if(m.method==='Runtime.exceptionThrown')errs.push(m.params.exceptionDetails.exception?.description?.slice(0,200));else if(m.method==='Runtime.consoleAPICalled'&&m.params.type==='error')errs.push(JSON.stringify(m.params.args.map(a=>a.value)).slice(0,200))};
export const cmd=(method,params={})=>new Promise(r=>{W[++id]=r;ws.send(JSON.stringify({id,method,params}))});
export const ev=async x=>{const r=await cmd('Runtime.evaluate',{expression:x,awaitPromise:true,returnByValue:true});if(r.result.exceptionDetails)throw new Error(JSON.stringify(r.result.exceptionDetails).slice(0,500));return r.result.result.value};
export const open=async full=>{await cmd('Runtime.enable');await cmd('Page.enable');await cmd('Emulation.setEmulatedMedia',{features:[{name:'prefers-reduced-motion',value:'reduce'}]});
 const css='body>header,header,nav{display:none!important}'+(full?'':'*,*::before,*::after{animation:none!important;filter:none!important;backdrop-filter:none!important;-webkit-backdrop-filter:none!important;box-shadow:none!important}.orbs{visibility:hidden!important}');
 await cmd('Page.addScriptToEvaluateOnNewDocument',{source:`new MutationObserver((_,o)=>{if(document.head){o.disconnect();const s=document.createElement('style');s.textContent=${JSON.stringify(css)};document.head.append(s)}}).observe(document,{childList:true,subtree:true})`});
 await cmd('Page.navigate',{url:new URL('../layouts.html',import.meta.url).href});for(let i=0;i<60;i++){await zz(250);if(await ev(`document.readyState==='complete'&&document.querySelectorAll('.board>figure').length>0`))break}await zz(800)};
