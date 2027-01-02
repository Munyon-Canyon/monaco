(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  $$('[data-show]').forEach((p) => p.addEventListener('pick', (e) => $$('.case', p.parentElement).forEach((c, i) => c.classList.toggle('on', i === e.detail))));
  $$('[data-retry]').forEach((b) => b.addEventListener('click', () => { const t = $$('.pick button', b.closest('.stack')); t[1].click(); setTimeout(() => { if (t[1].getAttribute('aria-pressed') === 'true') t[0].click(); }, 1100); }));

  const G = [0,25.4,4.9,46.6,14.8,48.5,28.2,67.8,64.3,84.9,72.4,104.2,84.4,110.1,99.2,128.1,128.6,144.4,139.9,161.9,154.1,171.8,170.1,188.3,192.9,203.9,207.4,219.5,223.7,233.4,241.1], N = 61;
  const wide = Array.from({ length: N }, (_, i) => { const f = i / (N - 1) * 30, n = Math.floor(f); return (G[n] + ((G[n + 1] ?? G[n]) - G[n]) * (f - n)) / 241.1; }), unit = wide.map((_, i) => { const a = wide.slice(Math.max(0, i - 1), i + 2); return a.reduce((x, y) => x + y) / a.length; });
  const INK = { up: ['#30F57A', '#07391C', '#C9FFDD'], down: ['#FF6259', '#3F100C', '#FFD9D5'], load: ['#6A6051', '#26211A', '#8A7F6C'] };
  // front edge is the value, the band behind it is depth only
  const ribbon = (box, n) => {
    const kind = box.dataset.chart, w = box.offsetWidth || 388, h = 180, DX = 8, DY = -10, base = h - 14;
    if (kind === 'new') { box.innerHTML = `<svg viewBox="0 0 ${w} ${h}"><path d="M16 ${base - 30}H${w - 16}" stroke="#6A6051" stroke-width="2.5" stroke-dasharray=".1 9" stroke-linecap="round"/></svg>`; return; }
    const [mid, deep, hi] = INK[kind], xy = unit.map((v, i) => [16 + i / (N - 1) * (w - 32 - DX), 30 + (kind === 'load' ? .55 + .16 * Math.sin(i / 60 * Math.PI * 4) : kind === 'down' ? v : 1 - v) * (h - 62)]), P = (a) => a.map((p, i) => (i ? 'L' : 'M') + p[0].toFixed(1) + ' ' + p[1].toFixed(1)).join('');
    const band = xy.slice(1).map((b, i) => { const a = xy[i], p = xy[Math.max(0, i - 2)], q = xy[Math.min(N - 1, i + 3)], s = Math.max(0, Math.min(1, .5 + (p[1] - q[1]) / (q[0] - p[0]) * .55)), c = `color-mix(in srgb, ${mid} ${(18 + s * 52).toFixed(0)}%, ${deep})`; return `<path d="M${a}L${b}L${b[0] + DX} ${b[1] + DY}L${a[0] + DX} ${a[1] + DY}Z" fill="${c}" stroke="${c}" stroke-width=".9"/>`; }).join('');
    box.innerHTML = `<svg viewBox="0 0 ${w} ${h}" ${kind === 'load' ? 'opacity=".45"' : ''}><defs><linearGradient id="f${kind}${n}" gradientUnits="userSpaceOnUse" x1="0" y1="30" x2="0" y2="${base}"><stop offset="0" stop-color="${mid}" stop-opacity=".2"/><stop offset=".55" stop-color="${mid}" stop-opacity=".06"/><stop offset="1" stop-color="${mid}" stop-opacity="0"/></linearGradient><filter id="d${kind}${n}" filterUnits="userSpaceOnUse" x="-40" y="-40" width="${w + 80}" height="${h + 80}"><feGaussianBlur stdDeviation="7"/></filter></defs><path d="${P(xy)}L${xy.at(-1)[0]} ${base}L16 ${base}Z" fill="url(#f${kind}${n})"/><path d="${P(xy)}" fill="none" stroke="#000" stroke-width="12" opacity=".5" transform="translate(7,17)" filter="url(#d${kind}${n})"/>${band}<path d="${P(xy.map(([x, y]) => [x + DX, y + DY]))}" fill="none" stroke="${hi}" opacity=".5"/><path d="${P(xy)}" fill="none" stroke="${hi}" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`;
  };
  $$('[data-chart]').forEach(ribbon);

  const dep = $('#dep2'), lbl = $('.lbl', dep), tick = $('#toast .dome .sf').outerHTML; let fails = false, timers = [];
  const say = (html, cls = '') => { lbl.classList.add('out'); timers.push(setTimeout(() => { dep.className = 'b go ' + cls; lbl.innerHTML = html; lbl.classList.remove('out'); lbl.classList.add('pre'); void lbl.offsetWidth; lbl.classList.remove('pre'); }, 160)); };
  const reset = () => { timers.forEach(clearTimeout); timers = []; dep.className = 'b go'; lbl.className = 'lbl'; lbl.textContent = 'Deposit $100'; };
  $('#run').addEventListener('pick', (e) => { fails = e.detail === 1; reset(); });
  dep.addEventListener('click', () => { if (dep.classList.contains('busy')) return; if (dep.classList.contains('ok')) return reset(); timers.forEach(clearTimeout); timers = []; dep.classList.add('busy'); say('<i class="spin"></i>Depositing…', 'busy'); timers.push(setTimeout(() => fails ? say('Try again', 'err') : say(tick + 'Deposited', 'ok'), 1500)); if (!fails) timers.push(setTimeout(() => say('Deposit $100'), 3600)); });
})();
