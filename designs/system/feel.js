// shared by every gesture: a spring that starts from wherever the thing is, and a finger tracker
const Feel = (() => {
  const calm = matchMedia('(prefers-reduced-motion: reduce)').matches;
  const spring = (o, to, v = 0, paint = () => {}, done = () => {}, damp = 1) => {
    cancelAnimationFrame(o.raf); if (calm) { o.x = to; paint(o.x); return done(); }
    let last = performance.now(); const k = 280, c = 2 * damp * Math.sqrt(k);
    const step = (now) => { const dt = Math.min(.032, Math.max(0, now - last) / 1000) / 4; last = now; for (let i = 0; i < 4; i++) { v += (k * (to - o.x) - c * v) * dt; o.x += v * dt; } if (Math.abs(to - o.x) < .3 && Math.abs(v) < 5) { o.x = to; paint(o.x); return done(); } paint(o.x); o.raf = requestAnimationFrame(step); };
    o.raf = requestAnimationFrame(step);
  };
  // speed is that of the last move, and zero once the finger has rested 50 ms. A second finger is ignored.
  // slop: how far the finger goes before it counts as a drag. scale: drawn size over real size
  const track = (el, { start, move, end, skip, slop = 0, axis = 'y', scale = () => 1 }) => {
    let d = null;
    el.addEventListener('pointerdown', (e) => { if (d || e.button || (skip && e.target.closest(skip))) return; d = { id: e.pointerId, x: e.clientX, y: e.clientY, lx: e.clientX, ly: e.clientY, t: e.timeStamp, vx: 0, vy: 0, on: !slop }; try { el.setPointerCapture(e.pointerId); } catch {} start(); });
    el.addEventListener('pointermove', (e) => {
      if (!d || e.pointerId !== d.id) return; const dx = e.clientX - d.lx, dy = e.clientY - d.ly; if (!dx && !dy) return; const dt = Math.max(8, e.timeStamp - d.t), k = scale();
      d.vx = dx / dt * 1000 / k; d.vy = dy / dt * 1000 / k; d.lx = e.clientX; d.ly = e.clientY; d.t = e.timeStamp;
      if (!d.on) { const go = axis === 'x' ? e.clientX - d.x : e.clientY - d.y; if (Math.abs(go) < slop) return; d.on = true; d[axis] += Math.sign(go) * slop; }
      move((e.clientX - d.x) / k, (e.clientY - d.y) / k);
    });
    const up = (e) => { if (!d || e.pointerId !== d.id) return; const q = d; d = null; q.cancelled = e.type === 'pointercancel'; if (q.cancelled || !q.on || e.timeStamp - q.t > 50) q.vx = q.vy = 0; end(q); };
    el.addEventListener('pointerup', up); el.addEventListener('pointercancel', up);
  };
  return { calm, spring, track };
})();
// cents are quieter than dollars wherever a balance is shown, also when the number changes under a finger
document.querySelectorAll('.t-money-home:not(.amt)').forEach((v) => { const f = () => { if (v.children.length) return; const [a, c] = v.textContent.split('.'); if (!/^\d\d$/.test(c || '')) return; const s = document.createElement('small'); s.textContent = '.' + c; v.replaceChildren(a, s); }; new MutationObserver(f).observe(v, { childList: true, characterData: true, subtree: true }); f(); });
