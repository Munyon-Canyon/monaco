import {S,ev,cmd,open,finish,errs} from './light.mjs'; import fs from 'fs'; await open(false);
const figs=await ev(`[...document.querySelectorAll('.board>figure')].map(f=>f.id)`);
const rep=await ev(`(()=>{const out=[];for(const f of document.querySelectorAll('.board>figure')){const d=f.querySelector('.device');const D=d.getBoundingClientRect(),A=(m)=>out.push(f.id+': '+m);
 const vis=e=>{const r=e.getBoundingClientRect(),c=getComputedStyle(e);return r.width>0&&r.height>0&&c.visibility!=='hidden'&&!e.closest('[hidden]')&&+c.opacity>0.05};
 for(const e of d.querySelectorAll('[data-go]')) if(e.dataset.go&&!document.getElementById(e.dataset.go))A('dead link '+e.dataset.go);
 for(const e of d.querySelectorAll('.z-sc5 > *,.z-co .z-h')){const p=e.parentElement.closest('.z-sc5,.z-co').getBoundingClientRect(),g=document.createRange();g.selectNodeContents(e);if(vis(e)&&g.getBoundingClientRect().right>p.right-8)A('text past its card "'+e.textContent.trim().slice(0,20)+'"')}
 const C='.pn,.card2.lit,.sht,.z-cd'; for(const e of d.querySelectorAll(C)) if(vis(e)&&e.parentElement.closest(C))A('card in card '+e.className+' in '+e.parentElement.closest(C).className);
 const T=[];for(const e of d.querySelectorAll('*')){if(!vis(e)||e.closest('svg'))continue;const own=[...e.childNodes].filter(n=>n.nodeType===3&&n.textContent.trim());if(!own.length)continue;
  for(const n of own)for(const w of n.textContent.matchAll(/\\S+/g)){const a=document.createRange();a.setStart(n,w.index);a.setEnd(n,w.index+w[0].length);const R=[...a.getClientRects()];if(R.length>1&&R.at(-1).top-R[0].top>4&&w[0].length<16){A('squashed word "'+w[0]+'"');break}}
  const g=document.createRange();g.selectNodeContents(own[0]);for(const n of own){const rr=document.createRange();rr.selectNodeContents(n);for(const r of rr.getClientRects())T.push([r,n.textContent.trim().slice(0,30),e])}
  if(e.scrollWidth>e.clientWidth+1&&getComputedStyle(e).overflowX!=='visible'&&!['INPUT','TEXTAREA'].includes(e.tagName))A('cut text "'+e.textContent.trim().slice(0,40)+'"');
  const fs=parseFloat(getComputedStyle(e).fontSize);if(fs<11&&!e.closest('.kbd,[data-t],.logo'))A('small '+fs+' "'+e.textContent.trim().slice(0,24)+'"')}
 for(const [r,t,e] of T){const P=(e.closest('.z-hs>.pg')||d).getBoundingClientRect();if((r.right>P.right-4||r.left<P.left+4)&&!e.closest('.z-x,.x-flt,.chips2,.z-peek,.z-cl'))A('past edge "'+t+'" '+Math.round(r.left-D.left)+'..'+Math.round(r.right-D.left))}
 const L=e=>e.closest('.topbar,.x-dk,.sht,.tabrow,.x-dkb,.comp,.gl,.z-bar,.z-sb,.kbd,.x-kb,.pg,.z-pk,.z-fan,[data-t]');
 for(let i=0;i<T.length;i++)for(let j=i+1;j<T.length;j++){const a=T[i][0],b=T[j][0];if(L(T[i][2])!==L(T[j][2]))continue;const w=Math.min(a.right,b.right)-Math.max(a.left,b.left),h=Math.min(a.bottom,b.bottom)-Math.max(a.top,b.top);if(w>3&&h>Math.min(a.height,b.height)*.45)A('overlap "'+T[i][1]+'" / "'+T[j][1]+'"')}
 for(const b of d.querySelectorAll('button:not(.kbd *)')){if(!vis(b))continue;const r=b.getBoundingClientRect();if(r.right>(b.closest('.z-hs>.pg')||d).getBoundingClientRect().right+2&&!b.closest('.z-x,.x-flt,.chips2,.z-peek'))A('button past edge '+b.textContent.trim().slice(0,20))}
}return [...new Set(out)]})()`);
{console.log(figs.length,'screens');console.log(rep.filter(x=>!x.includes('small 10')).join('\n'))}

console.log('errors',errs.length,errs);finish(0);
