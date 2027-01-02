for (let use; (use = document.querySelector('[data-t]')); ) {
  const tpl = document.getElementById(use.dataset.t);
  if (!tpl) throw new Error(`no <template id="${use.dataset.t}">`);
  const copy = tpl.content.cloneNode(true);
  copy.querySelector('slot')?.replaceWith(...use.childNodes);
  copy.firstElementChild.classList.add(...use.classList);
  if (use.dataset.on) copy.querySelector(`[data-tab="${use.dataset.on}"]`).classList.add('on');
  use.replaceWith(copy);
}

const scale = Number(getComputedStyle(document.documentElement).getPropertyValue('--device-scale'));
for (const el of document.querySelectorAll('.device')) el.style.marginBottom = `${-el.offsetHeight * (1 - scale)}px`;

const root = document.documentElement;
const setTheme = (t) => { root.dataset.theme = t; document.querySelector('[data-toggle-theme]')?.setAttribute('aria-pressed', t === 'light'); };
setTheme(location.hash === '#theme=light' ? 'light' : 'dark');
document.querySelector('[data-toggle-theme]')?.addEventListener('click', () => setTheme(root.dataset.theme === 'light' ? 'dark' : 'light'));
document.querySelector('[data-toggle-guesses]').addEventListener('click', (e) => e.target.setAttribute('aria-pressed', root.classList.toggle('show-guesses')));

window.mprotoProblems = () => [...document.querySelectorAll('.board > figure')].flatMap((figure, i) => {
  const phone = figure.querySelector('.device')?.getBoundingClientRect();
  if (!phone) return [];
  return [...figure.querySelectorAll('.device *')].filter((el) => el.childElementCount === 0 && el.textContent.trim()).flatMap((el) => {
    const r = el.getBoundingClientRect(), text = el.textContent.trim().slice(0, 40);
    if (r.left < phone.left - 1 || r.right > phone.right + 1) return [`frame ${i + 1}: "${text}" runs outside the phone`];
    if (el.scrollWidth > el.clientWidth + 1 && getComputedStyle(el).overflow === 'hidden') return [`frame ${i + 1}: "${text}" is cut off`];
    return [];
  });
});
