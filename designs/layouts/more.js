  $$('[data-ruler]').forEach((r) => { const f = r.closest('figure'), o = $('[data-rout]', f), sh = $('[data-rsh]', f), set = (v) => { r.scrollLeft = v / 25 * 12; };
    const on = () => { const v = Math.max(0, Math.min(5100, Math.round(r.scrollLeft / 12) * 25)); o.textContent = '$' + v.toLocaleString('en-US'); sh.textContent = `About ${(v / 220).toFixed(2)} shares`; r.setAttribute('aria-valuenow', v); };
    r.addEventListener('scroll', on, { passive: true }); r.addEventListener('keydown', (e) => { const d = { ArrowRight: 25, ArrowLeft: -25 }[e.key]; if (d) { e.preventDefault(); set(+r.getAttribute('aria-valuenow') + d); } }); set(+r.dataset.ruler); });
  $$('[data-wheel]').forEach((w) => { const bs = $$('button', w), on = () => { const n = Math.round(w.scrollTop / 60); bs.forEach((x, i) => { x.classList.toggle('on', i === n); x.classList.toggle('far', Math.abs(i - n) > 1); x.setAttribute('aria-selected', i === n); }); }; bs.forEach((x, i) => x.addEventListener('click', () => w.scrollTo({ top: i * 60, behavior: 'smooth' }))); w.addEventListener('scroll', on, { passive: true }); w.scrollTop = w.dataset.wheel * 60; on(); });
  $$('[data-swipe]').forEach((c) => { const f = c.closest('figure'), yes = $('.yes', c), no = $('.no', c); let x0 = null, x = 34; const paint = (v) => { x = v; c.style.transform = `translateX(${v}px) rotate(${v / 7}deg)`; yes.style.opacity = Math.max(0, Math.min(1, v / 34)); no.style.opacity = Math.max(0, Math.min(1, -v / 34)); }, glide = (v) => { c.classList.add('back'); paint(v); };
    c.addEventListener('pointerdown', (e) => { x0 = e.clientX - x; c.classList.remove('back'); c.setPointerCapture(e.pointerId); }); c.addEventListener('pointermove', (e) => { if (x0 !== null) paint(e.clientX - x0); }); const up = (e) => { if (x0 === null) return; x0 = null; glide(e.type === 'pointerup' && Math.abs(x) > 110 ? Math.sign(x) * 460 : 0); }; c.addEventListener('pointerup', up); c.addEventListener('pointercancel', up);
    $('[data-yes]', f).addEventListener('click', () => glide(460)); $('[data-no]', f).addEventListener('click', () => glide(-460)); $('[data-back]', f).addEventListener('click', () => glide(0)); });
  $$('[data-clock]').forEach((e) => { let n = +e.dataset.clock; setInterval(() => { n = n ? n - 1 : 59; e.textContent = '0:' + String(n).padStart(2, '0'); }, 1000); });
  // two pages side by side: swipe, drag or tap a tab
  $$('.z-hs').forEach((w) => {
    const tabs = $('[data-two]', w.parentElement), bs = $$('button', tabs); let from = null, moved = false, tap = false;
    const to = (n, how) => w.scrollTo({ left: n * w.clientWidth, behavior: calm ? 'auto' : how }), at = () => Math.round(w.scrollLeft / w.clientWidth);
    tabs.addEventListener('pick', (e) => { if (!tap) to(e.detail, 'smooth'); });
    const sync = () => { const b = bs[at()]; if (b.getAttribute('aria-pressed') === 'true') return; tap = true; b.dispatchEvent(new MouseEvent('click', { bubbles: true })); tap = false; };
    w.addEventListener('scrollend', sync);
    w.addEventListener('pointerdown', (e) => { moved = false; if (e.pointerType === 'mouse' && !e.target.closest('.x-rib, .pick, .z-x')) from = [e.clientX, w.scrollLeft]; });
    addEventListener('pointermove', (e) => { if (!from) return; const dx = (e.clientX - from[0]) / (w.getBoundingClientRect().width / w.offsetWidth); if (!moved && Math.abs(dx) < 8) return; moved = true; w.style.scrollSnapType = 'none'; w.scrollLeft = from[1] - dx; });
    const up = (e) => { if (from && moved) { const d = w.scrollLeft - from[1], a = Math.round(from[1] / w.clientWidth), n = Math.max(0, Math.min(1, Math.abs(d) > w.clientWidth * .18 ? a + Math.sign(d) : a)); to(n, 'smooth'); setTimeout(() => { w.style.scrollSnapType = ''; sync(); }, 450); } from = null; };
    addEventListener('pointerup', up); addEventListener('pointercancel', up);
    w.addEventListener('click', (e) => { if (moved) { e.stopPropagation(); e.preventDefault(); moved = false; } }, true);
    w.scrollLeft = Number(w.dataset.at) * w.clientWidth;
  });
  // rows that slide sideways can be dragged with a mouse too
  $$('.z-x').forEach((w) => { let from = null, moved = false; w.addEventListener('pointerdown', (e) => { moved = false; if (e.pointerType === 'mouse') from = [e.clientX, w.scrollLeft]; }); addEventListener('pointermove', (e) => { if (!from) return; const dx = e.clientX - from[0]; if (Math.abs(dx) > 5) moved = true; if (moved) w.scrollLeft = from[1] - dx; }); addEventListener('pointerup', () => { from = null; }); w.addEventListener('click', (e) => { if (moved) { e.stopPropagation(); e.preventDefault(); moved = false; } }, true); });
  // typing in a search box narrows the page to what matches
  $$('.z-q5').forEach((f) => { const q = $('input', f), r = f.parentElement, sug = $('.z-sug', r), none = $('.z-none', r), rows = $$('.z-all .cabal, .z-c5', r); q.addEventListener('input', () => { const t = q.value.trim().toLowerCase(); let n = 0; rows.forEach((x) => { const on = $('.grow, .z-h', x).textContent.toLowerCase().includes(t); x.style.display = on ? '' : 'none'; n += on; }); if (sug) sug.hidden = !!t; if (none) none.hidden = n > 0; }); });
  $$('.z-rt').forEach((r) => r.addEventListener('click', () => { const on = r.classList.toggle('on'); $('b', r).textContent = Number(r.dataset.n) + on; }));
