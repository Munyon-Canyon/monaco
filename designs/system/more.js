(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  $$('[data-fold]').forEach((r) => r.addEventListener('scroll', () => r.parentElement.querySelector('.topbar').classList.toggle('on', r.scrollTop > 52), { passive: true }));
  const q = $('#q'), hits = $$('#hits .cabal'), none = $('#none');
  q.addEventListener('input', () => { const t = q.value.trim().toLowerCase(); let n = 0; hits.forEach((h) => { const on = $('.grow', h).textContent.toLowerCase().includes(t); h.style.display = on ? '' : 'none'; n += on; }); $('#hits').hidden = !n; $('#hits').style.display = n ? '' : 'none'; none.hidden = !!n; none.style.display = n ? 'none' : ''; $('.t-headline', none).textContent = `No results for “${q.value.trim()}”`; });
  none.style.display = 'none'; $('#qx').addEventListener('click', () => { q.value = ''; q.dispatchEvent(new Event('input')); q.blur(); });

  const mn = $('#mn'), mo = $('#mo'), menu = (on) => { if (!on && $('.menu', mn).contains(document.activeElement)) mo.focus({ preventScroll: true }); mn.classList.toggle('open', on); mo.setAttribute('aria-expanded', on); }, ask = (on) => { if (on) { mn.classList.add('asking'); return $('#lc').focus({ preventScroll: true }); } if ($('.alrt', mn).contains(document.activeElement)) mo.focus({ preventScroll: true }); mn.classList.remove('asking'); }, lt = $('#lt'); let ltT;
  mo.addEventListener('click', () => menu(!mn.classList.contains('open'))); $('.veil', mn).addEventListener('click', () => menu(false));
  $$('.mi', mn).forEach((m) => m.addEventListener('click', () => { menu(false); if (m.classList.contains('danger')) ask(true); }));
  $('#lc').addEventListener('click', () => ask(false)); $('.dim', mn).addEventListener('click', () => ask(false));
  $('#lv').addEventListener('click', () => { ask(false); lt.classList.add('show'); clearTimeout(ltT); ltT = setTimeout(() => lt.classList.remove('show'), 2200); });
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape') { menu(false); ask(false); hide(); } });

  // chat: send, retry, react
  const log = $('#log'), comp = $('#comp'), say = $('input', comp), send = $('[type=submit]', comp), rbar = $('#rbar'); let target = null, answered = false;
  const add = (cls, html) => { const m = document.createElement('div'); m.className = 'm in1 ' + cls; m.innerHTML = html; log.append(m); log.scrollTo({ top: log.scrollHeight, behavior: 'smooth' }); return m; };
  const hide = () => { rbar.classList.remove('on'); target = null; };
  say.addEventListener('input', () => { send.disabled = !say.value.trim(); });
  comp.addEventListener('submit', (e) => {
    e.preventDefault(); const t = say.value.trim(); if (!t) return; $('.bub', add('me', '<button type="button" class="bub"></button>')).textContent = t; say.value = ''; send.disabled = true; hide(); if (answered) return; answered = true;
    const rex = $('.m .face', log).outerHTML; setTimeout(() => { const d = add('a', rex + '<span class="bub"><span class="dots" aria-label="Rex is typing"><i></i><i></i><i></i></span></span>'); setTimeout(() => { d.remove(); add('a', rex + '<button type="button" class="bub"><b class="who">Rex</b>Fair. Voting now.</button>'); }, 1500); }, 700);
  });
  log.addEventListener('click', (e) => {
    const rt = e.target.closest('.rt'); if (rt) { rt.parentElement.classList.remove('fail'); rt.remove(); return; }
    const bub = e.target.closest('button.bub'); if (!bub || target === bub) return hide(); target = bub;
    const box = log.parentElement, o = box.getBoundingClientRect(), k = o.width / box.offsetWidth, r = bub.getBoundingClientRect(), w = rbar.offsetWidth, me = bub.parentElement.classList.contains('me');
    const x = Math.max(12, Math.min(box.offsetWidth - w - 12, me ? (r.right - o.left) / k - w : (r.left - o.left) / k)), up = (r.top - o.top) / k - 60, y = up > 8 ? up : (r.bottom - o.top) / k + 8;
    rbar.style.left = x + 'px'; rbar.style.top = y + 'px'; rbar.style.transformOrigin = `${me ? '90%' : '10%'} ${up > 8 ? '100%' : '0'}`; rbar.classList.add('on');
  });
  log.addEventListener('scroll', () => { if (target) hide(); }, { passive: true });
  $$('button', rbar).forEach((b) => b.addEventListener('click', () => { if (!target) return; const m = target.parentElement; let rx = $('.rx', m); const same = rx && rx.dataset.e === b.textContent; if (rx) rx.remove(); if (!same) { rx = document.createElement('span'); rx.className = 'rx'; rx.dataset.e = rx.textContent = b.textContent; target.after(rx); } hide(); }));
  log.scrollTop = log.scrollHeight;

  const cp = $('#cp'), cl = $('.lbl', cp), was = cl.innerHTML, tick = $('#toast .dome .sf').outerHTML; let ct, ci;
  const swap = (h) => { clearTimeout(ci); cl.classList.add('out'); ci = setTimeout(() => { cl.innerHTML = h; cl.classList.remove('out'); cl.classList.add('pre'); void cl.offsetWidth; cl.classList.remove('pre'); }, 160); };
  cp.addEventListener('click', () => { clearTimeout(ct); swap(tick + 'Copied'); ct = setTimeout(() => swap(was), 1800); });

  const otp = $('#otp'), oi = $('input', otp), cells = $$('i', otp), ot = $('#ot'); let bad = false, oT = [];
  const note = (t, c = 'c2') => { ot.textContent = t; ot.className = 't-subhead ' + c; }, paint = () => cells.forEach((c, i) => { const v = oi.value[i] || ''; if (v && c.textContent !== v) { c.classList.remove('pop'); void c.offsetWidth; c.classList.add('pop'); } c.textContent = v; c.classList.toggle('at', i === Math.min(5, oi.value.length)); });
  const clear = (t) => { oT.forEach(clearTimeout); oT = []; oi.value = ''; oi.readOnly = false; otp.className = 'otp'; note(t); paint(); };
  oi.addEventListener('input', () => { oi.value = oi.value.replace(/\D/g, '').slice(0, 6); if (otp.classList.contains('err')) { otp.classList.remove('err'); note('Enter any 6 digits'); } paint(); if (oi.value.length < 6) return; oi.readOnly = true; otp.classList.add('wait'); note('Checking…'); oT.push(setTimeout(() => { otp.classList.remove('wait'); otp.classList.add(bad ? 'err' : 'ok'); note(bad ? 'Wrong code. Try again.' : 'You’re in', bad ? 'down' : ''); if (bad) { oi.readOnly = false; oi.value = ''; oT.push(setTimeout(paint, 500)); } }, 900)); });
  $('#om').addEventListener('pick', (e) => { bad = e.detail === 1; clear('Enter any 6 digits'); }); $('#on').addEventListener('click', () => clear('New code sent.')); paint();

  const sl = $('#slide'), sd = $('.dome', sl); let s0 = null;
  sl.addEventListener('pointerdown', (e) => { s0 = e.clientX; sl.classList.remove('back'); sl.setPointerCapture(e.pointerId); });
  sl.addEventListener('pointermove', (e) => { if (s0 !== null) sd.style.transform = `translateX(${Math.min(Math.max(e.clientX - s0, 0), sl.clientWidth - 64)}px)`; });
  ['pointerup', 'pointercancel'].forEach((n) => sl.addEventListener(n, () => { s0 = null; sl.classList.add('back'); sd.style.transform = ''; }));

  // the counter stays quiet until the last 40 characters
  const ta = $('#ta'), tc = $('#tc'); ta.addEventListener('input', () => { ta.style.height = 'auto'; ta.style.height = ta.scrollHeight + 'px'; const n = ta.value.length; tc.textContent = n >= 240 ? `${n} / 280` : ''; tc.classList.toggle('down', n === 280); dispatchEvent(new Event('resize')); });


  // an open tab picks up each rebuild by itself, but never while someone is typing a note
  if (location.protocol === 'http:') { let was; setInterval(async () => { if (document.hidden) return; try { const t = await (await fetch('version.svg', { cache: 'no-store' })).text(); if (was && t !== was && !/INPUT|TEXTAREA/.test(document.activeElement?.tagName) && !document.activeElement?.isContentEditable && !$$('textarea').some((x) => x.value)) location.reload(); else was ??= t; } catch {} }, 2000); }
})();
