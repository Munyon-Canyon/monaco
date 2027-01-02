(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  const { spring, track } = Feel;

  $$('.mo').forEach((m) => { const o = { x: 0 }, i = $('.trk i', m); let on = false; m.addEventListener('click', () => { on = !on; if (m.dataset.m === 'spring') spring(o, on ? 104 : 0, 0, (x) => { i.style.transform = `translateX(${x}px)`; }, undefined, .72); else m.classList.toggle('go1', on); }); });
  $$('#hap .cabal').forEach((h) => h.addEventListener('click', () => { h.classList.remove('buzz'); void h.offsetWidth; h.classList.add('buzz'); navigator.vibrate?.({ tap: 12, tick: 6, ok: [8, 90, 18], bad: [18, 90, 8] }[h.dataset.h]); }));

  const dd = $('#dd'), db = $('.ddb', dd), open = (on) => { dd.classList.toggle('open', on); db.setAttribute('aria-expanded', on); };
  db.addEventListener('click', () => open(!dd.classList.contains('open'))); $('.veil', dd).addEventListener('click', () => open(false)); document.addEventListener('keydown', (e) => { if (e.key === 'Escape') open(false); });
  $$('.mi', dd).forEach((m) => m.addEventListener('click', () => { $$('.mi', dd).forEach((x) => x.setAttribute('aria-selected', x === m)); $('span', db).textContent = $('span', m).textContent; setTimeout(() => open(false), 160); }));

  $$('.albp').forEach((p) => { const al = $('.alb', p), as = $$('button', al), pickA = (i) => { const on = as[i].classList.contains('on'); as.forEach((b, n) => b.classList.toggle('on', !on && n === i)); al.classList.toggle('sel', !on); }; as.forEach((b, i) => b.addEventListener('click', () => pickA(i))); $$('.alg button', p).forEach((b, i) => b.addEventListener('click', () => pickA(i))); });

  let left = 15; const cdn = $('#cdn'); setInterval(() => { left = left <= -2 ? 15 : left - 1; cdn.textContent = left > 0 ? `0:${String(left).padStart(2, '0')} left` : 'Closed'; cdn.classList.toggle('late', left > 0 && left <= 10); }, 1000); cdn.style.minWidth = '64px'; cdn.style.fontVariantNumeric = 'tabular-nums';
  const lng = $('#lng'), lmo = $('#lmo'); lmo.addEventListener('click', () => { const on = lng.classList.toggle('all'); lmo.textContent = on ? 'Show less' : 'Show more'; lmo.setAttribute('aria-expanded', on); dispatchEvent(new Event('resize')); });
  // poll totals stay hidden until this person votes, same as proposals
  const pos = $$('#pol .po'); pos.forEach((p) => p.addEventListener('click', () => { const undo = p.classList.contains('mine'); pos.forEach((q) => { const mine = !undo && q === p, n = Number(q.dataset.n) + mine; q.classList.toggle('mine', mine); $('i', q).style.transform = undo ? '' : `scaleX(${n / 5})`; $('b', q).textContent = undo ? '' : `${n / 5 * 100}%`; }); $('#pol .t-caption').textContent = undo ? '4 voted' : '5 voted'; }));

  const ptr = $('#ptr'), pin = $('.pin', ptr), ind = $('.pind', ptr), arc = $('.arc', ind), P = { x: 0 }; let base = 0, busy = false, held = false, late = false;
  const lay = (y) => { pin.style.transform = `translateY(${y}px)`; ind.style.opacity = Math.min(1, Math.max(0, y / 40)); if (!busy) arc.style.strokeDasharray = `${Math.min(100, Math.max(0, y / 64 * 100))} 100`; };
  const home = () => spring(P, 0, 0, lay, () => { busy = late = false; ind.classList.remove('ok'); });
  track(ptr, { start: () => { held = true; cancelAnimationFrame(P.raf); base = P.x; }, move: (_, dy) => { const d = base + dy; P.x = d <= 0 ? 0 : d < 64 ? d : 64 + (d - 64) * .3; lay(P.x); }, end: (q) => {
    held = false; if (busy) return late ? home() : spring(P, 64, q.vy * .3, lay);
    if (q.cancelled || P.x < 60 || q.vy < -200) return spring(P, 0, Math.min(0, q.vy), lay);
    busy = true; ind.classList.add('spin1'); arc.style.strokeDasharray = '70 100'; spring(P, 64, q.vy * .3, lay);
    setTimeout(() => { ind.classList.replace('spin1', 'ok'); setTimeout(() => { late = true; if (!held) home(); }, 550); }, 1100);
  } });

  // past 96 px or a flick outward acts. A flick back, or the browser taking over, always returns
  // a decline is only sent once its toast has gone, so Undo is always true. A second decline settles the first
  const list = $('#swl'), swt = $('#swt'); let undo = null, swT, refill;
  const again = () => { clearTimeout(refill); refill = setTimeout(() => { if (!undo && !$$('.swr:not(.gone)', list).length) $$('.swr', list).forEach((z) => z.dispatchEvent(new Event('back'))); }, 700); };
  const settle = () => { clearTimeout(swT); undo = null; swt.classList.remove('show'); again(); };
  $('.undo', swt).addEventListener('click', () => { const u = undo; settle(); u?.(); });
  $$('.swr', list).forEach((r) => { const f = $('.swf', r), o = { x: 0 }; let from = 0; const lay = (x) => { f.style.transform = `translateX(${x}px)`; r.dataset.side = x > 0 ? 'l' : x < 0 ? 'r' : ''; $$('.sact', r).forEach((a) => a.classList.toggle('arm', Math.abs(x) > 96)); };
    track(f, { axis: 'x', slop: 8, start: () => { cancelAnimationFrame(o.raf); from = o.x; }, move: (dx) => { o.x = from + dx; lay(o.x); }, end: (q) => {
      const side = Math.sign(o.x), out = q.vx * side; if (q.cancelled || out < -200 || !(Math.abs(o.x) > 96 || out > 500)) return spring(o, 0, q.vx, lay);
      spring(o, side * r.offsetWidth, q.vx, lay, () => { r.classList.add('gone'); if (side > 0) return again(); undo = () => { r.classList.remove('gone'); spring(o, 0, 0, lay); }; swt.classList.add('show'); clearTimeout(swT); swT = setTimeout(settle, 5000); });
    } });
    r.addEventListener('back', () => { o.x = 0; lay(0); r.classList.remove('gone'); });
  });
  // notes need the review server, so a copy opened as a plain file has no Comment switch
  if (location.protocol === 'file:') $('.mode').hidden = true;
})();
