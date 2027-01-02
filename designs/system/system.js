(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  const money = (n) => '$' + n.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  const calm = matchMedia('(prefers-reduced-motion: reduce)').matches;
  // one lens per picker: it follows the finger, then springs to the nearest option from wherever it is
  $$('.pick').forEach((p) => {
    const bs = $$('button', p), lens = $('.lens', p), box = (b) => ({ x: b.offsetLeft, w: b.offsetWidth });
    let on = bs.findIndex((b) => b.getAttribute('aria-pressed') === 'true'), x, w, vx = 0, vw = 0, tx, tw, big = 1, drag = null, raf = 0, last;
    const paint = () => { const s = Math.min(.16, Math.abs(vx) / 9000); lens.style.width = w + 'px'; lens.style.transform = `translateX(${x}px) scale(${(big + s).toFixed(4)},${(big - s * .7).toFixed(4)})`; };
    const tick = (now) => {
      const dt = Math.min(.032, (now - last) / 1000); last = now; const k = 320, c = 2 * .82 * Math.sqrt(k), n = 4;
      for (let i = 0; i < n; i++) { vx += (k * (tx - x) - c * vx) * dt / n; x += vx * dt / n; vw += (k * (tw - w) - c * vw) * dt / n; w += vw * dt / n; big += ((drag ? 1.07 : 1) - big) * Math.min(1, dt * 18 / n); }
      if (!drag && Math.abs(tx - x) < .1 && Math.abs(vx) < 1 && Math.abs(tw - w) < .1 && big < 1.001) { x = tx; w = tw; vx = vw = 0; big = 1; raf = 0; paint(); return; }
      paint(); raf = requestAnimationFrame(tick);
    };
    const go = () => { if (calm) { x = tx; w = tw; paint(); } else if (!raf) { last = performance.now(); raf = requestAnimationFrame(tick); } };
    const pickAt = (i) => { const changed = i !== on; on = i; bs.forEach((b, n) => b.setAttribute('aria-pressed', n === i)); ({ x: tx, w: tw } = box(bs[i])); go(); if (changed) p.dispatchEvent(new CustomEvent('pick', { detail: i })); };
    const near = (cx) => bs.reduce((m, b, i) => { const { x, w } = box(b), d = Math.abs(x + w / 2 - cx); return d < m[1] ? [i, d] : m; }, [0, 1e9])[0];
    const place = () => { if (!p.offsetWidth) return; const o = box(bs[on]); x = tx = o.x; w = tw = o.w; lens.style.top = bs[on].offsetTop + 'px'; lens.style.height = bs[on].offsetHeight + 'px'; paint(); };
    place(); new ResizeObserver(() => { if (!raf) place(); }).observe(p);
    const at = (e) => { const r = p.getBoundingClientRect(); return (e.clientX - r.left) * p.offsetWidth / r.width; };
    p.addEventListener('pointerdown', (e) => { if (drag || !e.target.closest('button')) return; p.setPointerCapture(e.pointerId); const cx = at(e), i = near(cx); drag = { cx, off: i === on ? cx - x : box(bs[i]).w / 2, v: 0, t: e.timeStamp }; tx = cx - drag.off; tw = box(bs[i]).w; if (i !== on) tx = box(bs[i]).x; go(); });
    p.addEventListener('pointermove', (e) => { if (!drag) return; const cx = at(e), dt = Math.max(1, e.timeStamp - drag.t); if (Math.abs(cx - drag.cx) < .5) return; drag.v = .6 * drag.v + .4 * (cx - drag.cx) / dt * 1000; drag.cx = cx; drag.t = e.timeStamp; const a = box(bs[0]).x, z = box(bs.at(-1)), hi = z.x + z.w - w; let q = cx - drag.off; if (q < a) q = a - (a - q) * .25; if (q > hi) q = hi + (q - hi) * .25; tx = q; tw = box(bs[near(cx)]).w; go(); });
    const up = (e) => { if (!drag) return; if (e.type === 'pointercancel') { drag = null; return pickAt(on); } const cx = drag.cx + (e.timeStamp - drag.t < 50 ? drag.v * .1 : 0); drag = null; pickAt(near(cx)); };
    p.addEventListener('pointerup', up); p.addEventListener('pointercancel', up);
    p.addEventListener('click', (e) => { const i = bs.indexOf(e.target.closest('button')); if (i >= 0 && e.detail === 0) pickAt(i); });
  });
  $$('.b').forEach((b) => b.addEventListener('pointerdown', (e) => { const r = b.getBoundingClientRect(); b.style.setProperty('--mx', e.clientX - r.left + 'px'); b.style.setProperty('--my', e.clientY - r.top + 'px'); }));

  // bends what is behind the glass near its edge. Chromium only; others keep the plain blur
  if (/Chrome\//.test(navigator.userAgent)) $$('[data-refract]').forEach((el, n) => {
    const w = el.offsetWidth, h = el.offsetHeight, r = Number(el.dataset.refract) || h / 2, rim = 20, cv = Object.assign(document.createElement('canvas'), { width: w, height: h }), cx = cv.getContext('2d'), im = cx.createImageData(w, h);
    for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) { const dx = x < r ? x - r : x > w - r ? x - (w - r) : 0, dy = y < r ? y - r : y > h - r ? y - (h - r) : 0, l = Math.hypot(dx, dy) || 1, t = Math.max(0, 1 - (r - l) / rim), m = t * t, i = (y * w + x) * 4; im.data[i] = 128 - 127 * dx / l * m; im.data[i + 1] = 128 - 127 * dy / l * m; im.data[i + 2] = 128; im.data[i + 3] = 255; }
    cx.putImageData(im, 0, 0);
    document.body.insertAdjacentHTML('beforeend', `<svg width="0" height="0" style="position:absolute"><filter id="rf${n}" x="0" y="0" width="${w}" height="${h}" filterUnits="userSpaceOnUse" color-interpolation-filters="sRGB"><feImage href="${cv.toDataURL()}" width="${w}" height="${h}" result="m"/><feGaussianBlur in="SourceGraphic" stdDeviation="${el.dataset.blur || 3}" result="b"/><feDisplacementMap in="b" in2="m" scale="70" xChannelSelector="R" yChannelSelector="G"/></filter></svg>`);
    el.style.backdropFilter = `url(#rf${n}) saturate(1.7)`;
  });

  $$('.clr').forEach((c) => c.addEventListener('click', () => { const i = $('input', c.parentElement); i.value = ''; i.dispatchEvent(new Event('input')); i.focus(); }));
  const lim = $('#lim'), over = () => { const bad = Number(lim.value) > 500; lim.closest('.f').classList.toggle('err', bad); lim.setAttribute('aria-invalid', bad); $('#limm').classList.toggle('ok', !bad); }; lim.addEventListener('input', over); over();
  $$('.sw2').forEach((s) => s.addEventListener('click', () => s.setAttribute('aria-checked', s.getAttribute('aria-checked') !== 'true')));

  // the review overlay leaves clicks alone inside elements that carry this attribute
  const board = $('.board'), modes = $$('[data-mode-set]'), setMode = (m) => { board.toggleAttribute('data-feedback-toolbar', m === 'press'); modes.forEach((b) => b.setAttribute('aria-pressed', b.dataset.modeSet === m)); };
  modes.forEach((b) => b.addEventListener('click', () => setMode(b.dataset.modeSet))); setMode('press');

  // totals stay hidden until this person has voted, so nobody follows the crowd
  const label = { yes: ['Yes 4', 'Yes 5'], no: ['No 1', 'No 2'] };
  $$('.ballot, .vbox').forEach((root) => {
    const holds = $$('.hold:not(:disabled)', root), again = $('.vreset', root); if (!holds.length) return;
    const setVote = (v) => { holds.forEach((h) => { h.disabled = !!v; h.classList.toggle('cast', h.dataset.v === v); $('b', h).textContent = v ? label[h.dataset.v][+(h.dataset.v === v)] : h.dataset.v === 'yes' ? 'Yes' : 'No'; }); $('.voted', root).textContent = v ? '6 of 8 voted' : '5 of 8 voted'; $('.tally', root).style.cssText = v ? `--yes:${v === 'yes' ? 62.5 : 50};--no:${v === 'no' ? 25 : 12.5}` : '--yes:0;--no:0'; if (root.matches('.ballot')) again.hidden = !v; };
    holds.forEach((h) => {
      let t; const fill = $('.fill', h), stop = () => { clearTimeout(t); h.classList.remove('down'); };
      // the fill starts empty on every press, so it always shows the time that is left. One button at a time
      const start = () => { if (h.disabled || holds.some((o) => o.classList.contains('down'))) return; fill.style.cssText = 'transition:none;clip-path:inset(0 100% 0 0)'; void fill.offsetWidth; fill.style.cssText = ''; h.classList.add('down'); t = setTimeout(() => { stop(); setVote(h.dataset.v); }, 600); };
      h.addEventListener('pointerdown', (e) => { if (!e.button) start(); }); for (const ev of ['pointerup', 'pointerleave', 'pointercancel', 'blur', 'keyup']) h.addEventListener(ev, stop);
      // touch never reports leaving the button, so sliding off is checked here
      h.addEventListener('pointermove', (e) => { const r = h.getBoundingClientRect(); if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) stop(); });
      h.addEventListener('keydown', (e) => { if ((e.key === ' ' || e.key === 'Enter')) { e.preventDefault(); if (!e.repeat) start(); } });
    });
    again.addEventListener('click', () => setVote(''));
  });

  let amt = ''; const out = $('#amt');
  const show = () => { const [w, d] = amt.split('.'); out.textContent = '$' + Number(w || 0).toLocaleString('en-US') + (d === undefined ? '' : '.' + d); $('#dep').disabled = !(Number(amt) > 0); };
  const nope = () => { out.classList.remove('shake'); void out.offsetWidth; out.classList.add('shake'); };
  $$('[data-k]').forEach((k) => k.addEventListener('click', () => { const next = k.dataset.k === '<' ? amt.slice(0, -1) : amt + k.dataset.k; if (next && (!/^\d*\.?\d{0,2}$/.test(next) || Number(next) > 500)) return nope(); amt = next.replace(/^0+(?=\d)/, ''); show(); }));
  $$('[data-p]').forEach((p) => p.addEventListener('click', () => { amt = p.dataset.p; show(); }));

  const gains = [0,25.4,4.9,46.6,14.8,48.5,28.2,67.8,64.3,84.9,72.4,104.2,84.4,110.1,99.2,128.1,128.6,144.4,139.9,161.9,154.1,171.8,170.1,188.3,192.9,203.9,207.4,219.5,223.7,233.4,241.1].map((g) => 11840.9 + g), box = $('#chart');
  // the line keeps 61 points at every range, so changing range bends one line into the next
  const N = 61, spread = (a) => Array.from({ length: N }, (_, i) => { const f = i / (N - 1) * (a.length - 1), n = Math.floor(f); return a[n] + ((a[n + 1] ?? a[n]) - a[n]) * (f - n); });
  const soft = (a) => a.map((v, i) => { if (!i || i === a.length - 1) return v; const r = Math.min(1, i, a.length - 1 - i); let s = 0; for (let n = -r; n <= r; n++) s += a[i + n]; return s / (2 * r + 1); });
  const unit = (a) => { const lo = Math.min(...a), hi = Math.max(...a); return a.map((v) => (v - lo) / (hi - lo)); };
  let days = gains, cur = unit(soft(spread(days))), at = N - 1, anim = 0;
  const draw = () => {
    // the front edge of the ribbon is the exact value; the band behind it is depth only
    const w = box.offsetWidth, h = box.offsetHeight, DX = 8, DY = -10, base = h - 12, xy = cur.map((v, i) => [16 + i / (N - 1) * (w - 32 - DX), 34 + (1 - v) * (h - 62)]), path = (a) => a.map((p, i) => (i ? 'L' : 'M') + p[0].toFixed(1) + ' ' + p[1].toFixed(1)).join('');
    const end = at === N - 1, d = Math.round(at / (N - 1) * (days.length - 1)), diff = days[d] - days[0], on = xy.slice(0, Math.max(2, at + 1)), [x, y] = on.at(-1);
    const slope = xy.map((_, i) => { const a = xy[Math.max(0, i - 2)], b = xy[Math.min(N - 1, i + 2)]; return (a[1] - b[1]) / (b[0] - a[0]); }), quad = (a, b) => `M${a}L${b}L${b[0] + DX} ${b[1] + DY}L${a[0] + DX} ${a[1] + DY}Z`;
    const band = on.slice(1).map((b, i) => { const s = Math.max(0, Math.min(1, .5 + (slope[i] + slope[i + 1]) / 2 * .55)), c = `color-mix(in srgb, #30F57A ${(18 + s * 52).toFixed(0)}%, #07391C)`; return `<path d="${quad(on[i], b)}" fill="${c}" stroke="${c}" stroke-width=".9"/>`; }).join(''), tail = on.map(([a, b]) => [a + DX, b + DY]);
    box.innerHTML = `<svg viewBox="0 0 ${w} ${h}" style="color:var(--c-profit)"><defs><linearGradient id="fade" gradientUnits="userSpaceOnUse" x1="0" y1="34" x2="0" y2="${base}"><stop offset="0" stop-color="currentColor" stop-opacity=".2"/><stop offset=".55" stop-color="currentColor" stop-opacity=".06"/><stop offset="1" stop-color="currentColor" stop-opacity="0"/></linearGradient><filter id="drop" filterUnits="userSpaceOnUse" x="-40" y="-40" width="${w + 80}" height="${h + 80}"><feGaussianBlur stdDeviation="7"/></filter></defs>${end ? '' : `<path d="${path(xy)}" fill="none" stroke="currentColor" stroke-width="2" opacity=".25" stroke-linecap="round" stroke-linejoin="round"/>`}<path d="${path(on)}L${x} ${base}L16 ${base}Z" fill="url(#fade)"/><path d="${path(on)}" fill="none" stroke="#000" stroke-width="12" opacity=".5" transform="translate(7,17)" filter="url(#drop)" stroke-linejoin="round"/>${band}<path d="${path(tail)}" fill="none" stroke="#C9FFDD" opacity=".5" stroke-linejoin="round"/><path d="M${x} ${y}l${DX} ${DY}" stroke="#C9FFDD" stroke-width="1.5" opacity=".8"/><path d="${path(on)}" fill="none" stroke="#C9FFDD" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`;
    $('#cv').textContent = money(days[d]); const cd = $('#cd'); cd.className = 't-headline ' + (diff < 0 ? 'down' : 'up'); cd.textContent = `${diff < 0 ? '−' : '+'}${money(Math.abs(diff))} · ${Math.abs(diff / days[0] * 100).toFixed(1)}%`;
  };
  let rq = 0; const scrub = (e) => { const r = box.getBoundingClientRect(); at = Math.max(0, Math.min(N - 1, Math.round((e.clientX - r.left - 16) / (r.width - 48) * (N - 1)))); rq ||= requestAnimationFrame(() => { rq = 0; draw(); }); };
  box.addEventListener('pointerdown', (e) => { try { box.setPointerCapture(e.pointerId); } catch {} scrub(e); }); box.addEventListener('pointermove', scrub); for (const ev of ['pointerleave', 'pointerup', 'pointercancel']) box.addEventListener(ev, () => { at = N - 1; draw(); });
  $('#rng').addEventListener('pick', (e) => { days = gains.slice(-[8, 15, 31][e.detail]); const from = cur, to = unit(soft(spread(days))), t0 = performance.now(); cancelAnimationFrame(anim); const step = (now) => { const t = calm ? 1 : Math.min(1, (now - t0) / 380), q = 1 - (1 - t) ** 4; cur = to.map((v, i) => from[i] + (v - from[i]) * q); draw(); if (t < 1) anim = requestAnimationFrame(step); }; anim = requestAnimationFrame(step); }); draw();

  $('.orbpick').addEventListener('pick', (e) => $$('.device .orbs').forEach((c, i) => { c.hidden = i !== e.detail; }));
  const phone = $('#sht').closest('.device'), toast = $('#toast'), sht = $('#sht'), scr = $('#scr'), back = $$('.mid2, .orbpick', phone), S = { x: 0 }; let tt, from = 0;
  const pop = () => { toast.classList.add('show'); clearTimeout(tt); tt = setTimeout(() => toast.classList.remove('show'), 2200); };
  // one number moves the sheet, the dimming and the page behind it, so they can never drift apart
  const down = () => sht.offsetHeight + 16, laySheet = (y) => { const p = Math.max(0, Math.min(1, 1 - y / down())); sht.style.transform = `translateY(${y}px)`; if (Feel.calm) return; scr.style.opacity = p; back.forEach((b) => { b.style.transform = `scale(${1 - .06 * p})`; }); };
  const settle = (to, v = 0, damp = 1) => { if (Feel.calm) { S.x = 0; sht.style.transform = ''; return; } sht.classList.add('mv'); Feel.spring(S, to, v, laySheet, () => sht.classList.remove('mv'), damp); };
  const open = () => { if (phone.classList.contains('open')) return; if (!sht.classList.contains('mv')) S.x = Feel.calm ? 0 : down(); phone.classList.add('open'); settle(0); sht.focus({ preventScroll: true }); };
  const close = (v = 0) => { if (!phone.classList.contains('open')) return; const had = sht.contains(document.activeElement); phone.classList.remove('open'); settle(down(), v); if (had) $('#so').focus({ preventScroll: true }); };
  $('#so').addEventListener('click', open); $('#to').addEventListener('click', pop); scr.addEventListener('click', () => close());
  // pull the sheet down: it tracks the finger, resists going up, and a flick or a long pull closes it
  Feel.track(sht, { skip: 'button', scale: () => sht.getBoundingClientRect().height / sht.offsetHeight, start: () => { cancelAnimationFrame(S.raf); from = S.x; }, move: (_, dy) => { const y = from + dy; S.x = y > 0 ? y : y * .15; laySheet(S.x); }, end: (q) => { if (!q.cancelled && q.vy > -200 && (S.x > sht.offsetHeight * .4 || (S.x > 0 && q.vy > 500))) close(q.vy); else settle(0, q.vy, q.vy ? .8 : 1); } });
  $$('[data-close]').forEach((b) => b.addEventListener('click', () => { close(); if (b.dataset.close) pop(); })); document.addEventListener('keydown', (e) => { if (e.key === 'Escape') close(); });

  // three packed columns per heading; every part stays a direct child of the board, which the comment tool needs
  const pack = () => {
    const kids = [...board.children].filter((e) => e.matches('h2, figure') && e.offsetParent); kids.forEach((e) => { e.style.gridArea = ''; }); board.style.gridAutoRows = '';
    const n = getComputedStyle(board).gridTemplateColumns.split(' ').length, tall = kids.map((e) => { const s = getComputedStyle(e); return Math.ceil(e.offsetHeight + parseFloat(s.marginTop) + parseFloat(s.marginBottom)); });
    let y = Array(n).fill(1); board.style.gridAutoRows = '1px';
    kids.forEach((e, i) => { if (e.matches('h2')) { const top = Math.max(...y); e.style.gridArea = `${top} / 1 / span ${tall[i]} / -1`; y = y.map(() => top + tall[i]); return; } const c = n === 3 ? Number(e.dataset.col) : y.indexOf(Math.min(...y)); e.style.gridArea = `${y[c]} / ${c + 1} / span ${tall[i]} / auto`; y[c] += tall[i]; });
  };
  pack(); addEventListener('load', () => setTimeout(pack, 300)); document.fonts.ready.then(pack); addEventListener('resize', pack);
})();
