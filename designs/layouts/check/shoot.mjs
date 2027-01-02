// Pictures of named screens only: node shoot.mjs <out dir> id,id
import {zz,ev,cmd,open,finish} from './light.mjs'; import fs from 'fs';
const [out,ids]=process.argv.slice(2); if(!ids){console.log('name the screens');process.exit(1)}
await open(false); await ev(`document.head.insertAdjacentHTML('beforeend','<style>.board>*:not(.shot){display:none!important}</style>')`);
for(const f of ids.split(',')){const r=await ev(`(async()=>{document.querySelectorAll('.shot').forEach(x=>x.classList.remove('shot'));const g=document.getElementById('${f}');g.classList.add('shot');const e=g.querySelector('.device');e.scrollIntoView();await new Promise(r=>setTimeout(r,120));const b=e.getBoundingClientRect();return{x:b.x+scrollX,y:b.y+scrollY,width:b.width,height:b.height}})()`);
 const s=await cmd('Page.captureScreenshot',{format:'png',clip:{...r,scale:1},captureBeyondViewport:true});fs.writeFileSync(`${out}/${f}.png`,Buffer.from(s.result.data,'base64'))}
finish(0);
