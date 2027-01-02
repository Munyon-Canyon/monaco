(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)], calm = Feel.calm;
  const money = (n, d = 2) => '$' + n.toLocaleString('en-US', { minimumFractionDigits: d, maximumFractionDigits: d });

  // tapping a part that leads somewhere brings that screen to you
  const visit = (id) => { const f = document.getElementById(id); if (!f) return; f.scrollIntoView({ behavior: calm ? 'auto' : 'smooth', block: 'start' }); f.classList.add('x-hit'); setTimeout(() => f.classList.remove('x-hit'), 1800); };
  const toast = (el, text) => { const d = el.closest('.device'), t = document.createElement('div'); $$('.x-tst', d).forEach((x) => x.remove()); t.className = 'tst x-tst'; t.setAttribute('role', 'status'); t.innerHTML = '<i class="dome"><svg width="13" height="13" viewBox="0 0 13 13" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 7l3 3 6-7"/></svg></i><span class="t-headline"></span>'; t.lastChild.textContent = text; d.append(t); void t.offsetWidth; t.classList.add('show'); setTimeout(() => { t.classList.remove('show'); setTimeout(() => t.remove(), 500); }, 2200); };
  $('.board').addEventListener('click', (e) => {
    const say = e.target.closest('[data-toast]'); if (say) toast(say, say.dataset.toast);
    const r = e.target.closest('.x-rx button'); if (r) { const on = r.classList.toggle('on'); $('b', r).textContent = Number(r.dataset.n) + on; return; }
    const f = e.target.closest('.x-fol'); if (f) { const on = f.classList.toggle('on'); f.textContent = on ? 'Following' : 'Follow'; if (!f.classList.contains('sm')) f.classList.toggle('go', !on); return; }
    const s = e.target.closest('.x-star'); if (s) { s.setAttribute('aria-pressed', s.getAttribute('aria-pressed') !== 'true'); return; }
    const g = e.target.closest('[data-go], button, input, textarea, .x-rib'); if (g?.dataset.go) visit(g.dataset.go);
  });
  $$('.x-tab').forEach((p) => { const home = Number(p.dataset.tab); p.addEventListener('pick', (e) => { if (e.detail === home) return; visit(['home', 'cabals', 'markets', 'profile'][e.detail]); setTimeout(() => $$('button', p)[home].dispatchEvent(new MouseEvent('click', { bubbles: true })), 900); }); });
  $$('[data-fold]').forEach((r) => r.addEventListener('scroll', () => $('.topbar', r.parentElement).classList.toggle('on', r.scrollTop > 52), { passive: true }));
  $$('[data-panes]').forEach((p) => p.addEventListener('pick', (e) => {
    if (p.dataset.first && e.detail === 0) return visit(p.dataset.first); if ('jump' in p.dataset) { if (e.detail) visit(['', 'cabal', 'rules', 'members'][e.detail]); return; }
    let n = p.nextElementSibling, i = 0; for (; n?.matches('.x-pane'); n = n.nextElementSibling) n.hidden = i++ !== e.detail;
  }));
  $$('.x-at .pg').forEach((p) => { p.scrollTop = $('.x-5', p).offsetTop - 330; });
  $$('.x-find').forEach((f) => { const q = $('input', f), hits = $$('.cabal', $('.x-hits', f.closest('.pg')) || undefined); if (!$('.x-hits', f.closest('.pg'))) return; q.addEventListener('input', () => { const t = q.value.trim().toLowerCase(); hits.forEach((h) => { h.style.display = $('.grow', h).textContent.toLowerCase().includes(t) ? '' : 'none'; }); }); });

  // sheets open with the page. Pull down or press the cross to close; tap the page to bring one back
  $$('.sht.x-up').forEach((sh) => {
    const d = sh.closest('.device'), scr = $('.scr', d), S = { x: 0 }; let from = 0; const down = () => sh.offsetHeight + 16;
    const lay = (y) => { sh.style.transform = `translateY(${y}px)`; scr.style.opacity = Math.max(0, Math.min(1, 1 - y / down())); };
    const settle = (to, v = 0) => { if (calm) { S.x = to; return lay(to); } Feel.spring(S, to, v, lay, () => {}, v ? .8 : 1); };
    const close = (v = 0) => { d.classList.remove('x-open'); sh.style.visibility = 'visible'; settle(down(), v); setTimeout(() => { if (!d.classList.contains('x-open')) sh.style.visibility = 'hidden'; }, 600); }, open = () => { if (d.classList.contains('x-open')) return; d.classList.add('x-open'); sh.style.visibility = ''; settle(0); };
    d.classList.add('x-open'); lay(0); scr.addEventListener('click', () => close()); $$('[data-shut]', sh).forEach((b) => b.addEventListener('click', () => close()));
    d.addEventListener('click', (e) => { if (!d.classList.contains('x-open') && !sh.contains(e.target) && e.target !== scr) { e.stopPropagation(); open(); } }, true);
    Feel.track(sh, { skip: 'button, input, textarea, .cabal, .x-gifs', scale: () => .9, start: () => { cancelAnimationFrame(S.raf); from = S.x; }, move: (_, dy) => { const y = from + dy; S.x = y > 0 ? y : y * .15; lay(S.x); }, end: (q) => { if (!q.cancelled && q.vy > -200 && (S.x > sh.offsetHeight * .4 || (S.x > 0 && q.vy > 500))) close(q.vy); else settle(0, q.vy); } });
  });

  // amount screens
  $$('.x-am').forEach((a) => {
    let v = a.dataset.v; const max = Number(a.dataset.max), out = $('.amt', a), cta = $('.x-cta', a);
    const show = () => { const [w, c] = v.split('.'); out.textContent = '$' + Number(w || 0).toLocaleString('en-US') + (c === undefined ? '' : '.' + c); const on = Number(v) > 0; cta.disabled = !on; cta.textContent = a.dataset.cta === 'Review' || !on ? a.dataset.cta : `${a.dataset.cta} ${out.textContent}`; const s = $('.x-s', a); if (s.textContent.includes('shares')) s.textContent = `About ${(Number(v) / 219.78).toFixed(2)} shares`; if (s.textContent.includes('goes from')) s.textContent = `Your share goes from 35% to ${((7000 + Number(v)) / (20000 + Number(v)) * 100).toFixed(1)}%`; };
    const nope = () => { out.classList.remove('shake'); void out.offsetWidth; out.classList.add('shake'); };
    $$('[data-k]', a).forEach((k) => k.addEventListener('click', () => { const n = k.dataset.k === '<' ? v.slice(0, -1) : v + k.dataset.k; if (n && (!/^\d*\.?\d{0,2}$/.test(n) || Number(n) > max)) return nope(); v = n.replace(/^0+(?=\d)/, ''); show(); }));
    $$('[data-p]', a).forEach((p) => p.addEventListener('click', () => { v = p.dataset.p; show(); })); show();
  });
  $$('.otp').forEach((o) => { const q = $('input', o), cells = $$('i', o), show = () => { q.value = q.value.replace(/\D/g, ''); cells.forEach((c, i) => { c.textContent = q.value[i] || ''; c.classList.toggle('at', i === q.value.length); }); if (q.value.length === 6) { o.classList.add('ok'); setTimeout(() => visit('name'), 600); } else o.classList.remove('ok'); }; q.value = o.dataset.otp || ''; q.addEventListener('input', show); show(); });

  // pick a face: swipe, drag or tap. The one in the middle is yours
  $$('.x-faces').forEach((w) => {
    const all = $$('.face', w), to = (n, how) => w.scrollTo({ left: all[n].offsetLeft + all[n].offsetWidth / 2 - w.clientWidth / 2, behavior: calm ? 'auto' : how }); let from = null, moved = false;
    const size = () => { const mid = w.scrollLeft + w.clientWidth / 2; all.forEach((f) => { const d = Math.abs(f.offsetLeft + f.offsetWidth / 2 - mid) / f.offsetWidth; f.style.transform = `scale(${1 - Math.min(1, d) * .34})`; f.setAttribute('aria-pressed', d < .5); }); };
    const near = () => all.findIndex((f) => f.getAttribute('aria-pressed') === 'true');
    w.addEventListener('scroll', size, { passive: true }); all.forEach((f, i) => f.addEventListener('click', () => { if (!moved) to(i, 'smooth'); }));
    w.addEventListener('keydown', (e) => { const s = { ArrowLeft: -1, ArrowRight: 1 }[e.key]; if (s) { e.preventDefault(); to(Math.max(0, Math.min(all.length - 1, near() + s)), 'smooth'); } });
    w.addEventListener('pointerdown', (e) => { moved = false; if (e.pointerType === 'mouse') from = [e.clientX, w.scrollLeft]; });
    addEventListener('pointermove', (e) => { if (!from) return; const dx = e.clientX - from[0]; if (!moved && Math.abs(dx) < 5) return; moved = true; w.style.scrollSnapType = 'none'; w.scrollLeft = from[1] - dx / .9; });
    addEventListener('pointerup', () => { if (from && moved) { to(Math.max(0, near()), 'smooth'); setTimeout(() => { w.style.scrollSnapType = ''; }, 450); } from = null; });
    to(Number(w.dataset.at), 'auto'); size();
  });
  $$('.x-per').forEach((p) => { const all = ['Month', 'All time', 'Week']; let n = 0; p.addEventListener('click', () => { p.firstChild.textContent = all[n = (n + 1) % 3] + ' '; }); });

  // the ribbon chart: drag to read it, pick a range to bend it
  const N = 61, INK = { up: ['#30F57A', '#07391C', '#C9FFDD'], down: ['#FF6259', '#3F100C', '#FFD9D5'] }; let uid = 0;
  const spread = (a) => Array.from({ length: N }, (_, i) => { const f = i / (N - 1) * (a.length - 1), n = Math.floor(f); return a[n] + ((a[n + 1] ?? a[n]) - a[n]) * (f - n); });
  const soft = (a) => a.map((v, i) => { if (!i || i === N - 1) return v; const r = Math.min(1, i, N - 1 - i); let s = 0; for (let n = -r; n <= r; n++) s += a[i + n]; return s / (2 * r + 1); });
  const unit = (a) => { const lo = Math.min(...a), hi = Math.max(...a); return a.map((v) => (v - lo) / (hi - lo || 1)); };
  const paint = (box, cur, at, kind, id) => {
    const [mid, deep, hi] = INK[kind], w = box.offsetWidth, h = box.offsetHeight, DX = 8, DY = -10, base = h - 10, xy = cur.map((v, i) => [16 + i / (N - 1) * (w - 32 - DX), 34 + (1 - v) * (h - 60)]), P = (a) => a.map((p, i) => (i ? 'L' : 'M') + p[0].toFixed(1) + ' ' + p[1].toFixed(1)).join(''), on = xy.slice(0, Math.max(2, at + 1)), [x, y] = on.at(-1), slope = xy.map((_, i) => { const a = xy[Math.max(0, i - 2)], b = xy[Math.min(N - 1, i + 2)]; return (a[1] - b[1]) / (b[0] - a[0]); });
    const band = on.slice(1).map((b, i) => { const a = on[i], s = Math.max(0, Math.min(1, .5 + (slope[i] + slope[i + 1]) / 2 * .55)), c = `color-mix(in srgb, ${mid} ${(18 + s * 52).toFixed(0)}%, ${deep})`; return `<path d="M${a}L${b}L${b[0] + DX} ${b[1] + DY}L${a[0] + DX} ${a[1] + DY}Z" fill="${c}" stroke="${c}" stroke-width=".9"/>`; }).join('');
    box.innerHTML = `<svg viewBox="0 0 ${w} ${h}" aria-hidden="true"><defs><linearGradient id="xf${id}" gradientUnits="userSpaceOnUse" x1="0" y1="34" x2="0" y2="${base}"><stop offset="0" stop-color="${mid}" stop-opacity=".2"/><stop offset=".55" stop-color="${mid}" stop-opacity=".06"/><stop offset="1" stop-color="${mid}" stop-opacity="0"/></linearGradient><filter id="xd${id}" filterUnits="userSpaceOnUse" x="-40" y="-40" width="${w + 80}" height="${h + 80}"><feGaussianBlur stdDeviation="7"/></filter></defs>${at < N - 1 ? `<path d="${P(xy)}" fill="none" stroke="${mid}" stroke-width="2" opacity=".25"/>` : ''}<path d="${P(on)}L${x} ${base}L16 ${base}Z" fill="url(#xf${id})"/><path d="${P(on)}" fill="none" stroke="#000" stroke-width="12" opacity=".5" transform="translate(7,17)" filter="url(#xd${id})" stroke-linejoin="round"/>${band}<path d="${P(on.map(([a, b]) => [a + DX, b + DY]))}" fill="none" stroke="${hi}" opacity=".5"/><path d="M${x} ${y}l${DX} ${DY}" stroke="${hi}" stroke-width="1.5" opacity=".8"/><path d="${P(on)}" fill="none" stroke="${hi}" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`;
  };
  $$('[data-rib]').forEach((c) => {
    const real = c.dataset.rib.split(',').map(Number), home = Number(c.dataset.on), box = $('.x-rib', c), id = uid++, last = real.at(-1), now = real[0];
    // only the first range holds the sample figures; the others are made up and end on the same value
    const other = (n) => { const len = 26, step = (last - now) * [.25, .5, .8, 1.6, 2.4, 3.2][n]; let s = n * 97 + 13; const r = () => (s = (s * 16807) % 2147483647) / 2147483647; r(); return Array.from({ length: len }, (_, i) => i === len - 1 ? last : last - step * (1 - i / (len - 1)) + (i ? (r() - .5) * step * .35 : 0)); };
    let raw = real, cur = unit(soft(spread(raw))), at = N - 1, anim = 0, rq = 0;
    const draw = () => { const i = Math.round(at / (N - 1) * (raw.length - 1)), d = raw[i] - raw[0]; paint(box, cur, at, raw.at(-1) < raw[0] ? 'down' : 'up', id); $('.x-val', c).textContent = money(raw[i]); const l = $('.x-del', c); l.className = 'x-del t-headline ' + (d < 0 ? 'down' : 'up'); l.textContent = `${d < 0 ? '−' : '+'}${money(Math.abs(d))} · ${Math.abs(d / raw[0] * 100).toFixed(1)}%`; };
    const scrub = (e) => { const r = box.getBoundingClientRect(); at = Math.max(0, Math.min(N - 1, Math.round((e.clientX - r.left - 14) / (r.width - 43) * (N - 1)))); rq ||= requestAnimationFrame(() => { rq = 0; draw(); }); };
    box.addEventListener('pointerdown', (e) => { try { box.setPointerCapture(e.pointerId); } catch {} scrub(e); }); box.addEventListener('pointermove', scrub); for (const ev of ['pointerleave', 'pointerup', 'pointercancel']) box.addEventListener(ev, () => { at = N - 1; draw(); });
    $('.x-rng', c).addEventListener('pick', (e) => { raw = e.detail === home ? real : other(e.detail); const from = cur, to = unit(soft(spread(raw))), t0 = performance.now(); cancelAnimationFrame(anim); const step = (n) => { const t = calm ? 1 : Math.min(1, (n - t0) / 380), q = 1 - (1 - t) ** 4; cur = to.map((v, i) => from[i] + (v - from[i]) * q); draw(); if (t < 1) anim = requestAnimationFrame(step); }; anim = requestAnimationFrame(step); });
    draw(); document.fonts.ready.then(draw);
  });
  $$('[data-steps]').forEach((b) => { const s = b.dataset.steps.split(',').map(Number); paint(b, unit(Array.from({ length: N }, (_, i) => { const f = i / (N - 1) * s.length, n = Math.min(s.length - 1, Math.floor(f)), k = f - n; return n && k < .18 ? s[n - 1] + (s[n] - s[n - 1]) * (k / .18) : s[n]; })), N - 1, 'up', uid++); });

  // message boxes: send adds what you wrote
  $$('.comp').forEach((c) => { const q = $('input', c), send = $('[type=submit]', c), d = c.closest('.device'); q.addEventListener('input', () => { send.disabled = !q.value.trim(); }); c.addEventListener('submit', (e) => {
    e.preventDefault(); const t = q.value.trim(); if (!t) return; q.value = ''; send.disabled = true; const log = $('.log', d), reps = $('.x-reps', d), m = document.createElement('div');
    if (log) { m.className = 'm me in1'; m.innerHTML = '<button type="button" class="bub"></button>'; m.firstChild.textContent = t; log.append(m); log.scrollTo({ top: log.scrollHeight, behavior: calm ? 'auto' : 'smooth' }); }
    else if (reps) { m.className = 'x-cm m in1'; m.style.cssText = 'max-width:none;flex-wrap:nowrap;align-items:flex-start;gap:12px'; m.innerHTML = '<span class="face im-wen" style="--s:36px"></span><div class="grow"><div class="x-by"><b class="t-headline">You</b><span class="t-subhead c2">now</span></div><div class="t-body"></div></div>'; $('.t-body', m).textContent = t; reps.append(m); const pg = $('.pg', d); pg.scrollTo({ top: pg.scrollHeight, behavior: calm ? 'auto' : 'smooth' }); } else toast(c, 'Sent');
  }); });
  $$('.x-log').forEach((log) => { log.scrollTop = log.scrollHeight; const bar = log.nextElementSibling; let on = null; const hide = () => { bar.classList.remove('on'); on = null; };
    log.addEventListener('click', (e) => { const b = e.target.closest('button.bub'); if (!b || b === on) return hide(); on = b; const o = log.getBoundingClientRect(), r = b.getBoundingClientRect(), me = b.parentElement.classList.contains('me'), x = me ? (r.right - o.left) / .9 - bar.offsetWidth : (r.left - o.left) / .9; bar.style.left = Math.max(12, Math.min(402 - bar.offsetWidth - 12, x)) + 'px'; bar.style.top = (r.top - o.top) / .9 - 60 + 'px'; bar.style.zIndex = 50; bar.classList.add('on'); });
    $$('button', bar).forEach((b) => b.addEventListener('click', () => { const m = on?.parentElement; if (!m) return; const old = $('.rx', m); if (old?.dataset.mine === b.textContent) old.remove(); else { old?.remove(); m.insertAdjacentHTML('beforeend', `<span class="rx" data-mine="${b.textContent}">${b.textContent} 1</span>`); } hide(); })); log.addEventListener('scroll', hide, { passive: true });
  });
  if (location.protocol === 'file:') $('.mode').hidden = true;
  // refresh when a new build lands, keeping your place
  const at = sessionStorage.getItem('xy'); if (at) { sessionStorage.removeItem('xy'); requestAnimationFrame(() => scrollTo(0, Number(at))); }
  if (location.protocol !== 'file:') { let was; setInterval(async () => { try { const v = await (await fetch('version.svg', { cache: 'no-store' })).text(); if (was && v !== was) { sessionStorage.setItem('xy', scrollY); location.reload(); } was = v; } catch {} }, 2500); }
})();
