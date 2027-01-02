# The whole app laid out again, from the same parts. ../app supplies the parts, screens.py holds the new layouts.
import glob,os,re,json
os.chdir('../app'); exec(open('lib.py').read()); HERE=os.path.abspath('../app'); os.chdir(HERE); WHY={}
for f in sorted(glob.glob('screens/*.py')): exec(open(f).read())
OLD=len(S); S.clear(); SEC.clear(); os.chdir('../layouts'); exec(open('screens.py').read()); exec(open('more.py').read()); exec(open('round2.py').read()); exec(open('round3.py').read()); exec(open('round4.py').read()); exec(open('round5.py').read()); exec(open('round6.py').read()); exec(open('round7.py').read())
ids={s[1] for s in S}; assert len(ids)==len(S)
used=set()
def live(h):
    def f(m): used.add(m[1]); return m[0] if m[1] in ids else ''
    return re.sub(r' data-go="([^"]*)"',f,h)
S[:]=[(a,i,t,live(h)) for a,i,t,h in S]; print('links dropped:',sorted(x for x in used-ids if x)); assert set(WHY)==ids,set(WHY)^ids
PICS={p for p in PICS if re.search('im-'+re.escape(p[1])+r'(?![\w-])',''.join(s[3] for s in S))}
ORD='Still open|Welcome and sign-up|Navigation and menus|Home|Feed and posts|Search and discovery|Notifications|Messages|Cabals|Inside a cabal|Proposals|Markets|Money|Invites and rewards|Stats|Profile|Settings and states'.split('|'); assert set(SEC)<=set(ORD),set(SEC)-set(ORD); ORD=[x for x in ORD if x in SEC]; order=ORD; slug=lambda n:re.sub(r'[^a-z]+','-',n.lower()).strip('-')
inc=nav=''
for f in glob.glob('frames/*.html'): os.remove(f)
for g in order:
    nav+=f'<a href="#s-{slug(g)}">{g}</a>'; inc+=f'<h2 id="s-{slug(g)}">{g}</h2>\n'
    for sec,i,t,h in S:
        if sec==g: open(f'frames/{slug(g)}-{i}.html','w').write(f'<figure data-skin="monaco" id="{i}"><figcaption><b>{t}</b>{WHY[i]}</figcaption>\n{h}\n</figure>'); inc+=f'<!-- include frames/{slug(g)}-{i}.html -->\n'
a=open('../app/app.src.html').read(); pics=''.join(f'.im-{n}{{background-image:url("{img(f,n)}")}}\n' for f,n in sorted(PICS|{('Avatars','character-wen')}))+f'.im-wen{{background-image:url("{img("Avatars","character-wen")}")}}\n'
a=re.sub(r'^\.im-[\w-]+\{background-image:[^\n]*\n','',a,flags=re.M).replace('</style></head>',open('layouts.css').read()+pics+'</style></head>',1)
a=re.sub(r'<title>.*?</title>','<title>Monaco, new layouts</title>',a,count=1); a=a.replace('<h1>Monaco app</h1>','<h1>New layouts</h1>'); a=re.sub(r'<nav>.*?</nav>',lambda m:f'<nav>{nav}</nav>',a,count=1,flags=re.S)
i=a.index('<main class="board">'); j=a.index('</main>'); a=a[:i]+'<main class="board">\n'+inc+a[j:]
js=open('more.js').read()+"  $$('.z-ck2').forEach((t) => t.addEventListener('click', () => t.setAttribute('aria-pressed', t.getAttribute('aria-pressed') !== 'true')));\n  $$('.z-sl').forEach((s) => { const d = $('.dome', s); let x0 = null, x = 0; const max = () => s.clientWidth - 64; const send = () => { d.style.transform = `translateX(${max()}px)`; setTimeout(() => { visit('prop3'); d.style.transform = ''; }, 300); }; s.addEventListener('pointerdown', (e) => { x0 = e.clientX; x = 0; s.classList.remove('back'); s.setPointerCapture(e.pointerId); }); s.addEventListener('pointermove', (e) => { if (x0 === null) return; x = Math.max(0, Math.min(max(), (e.clientX - x0) / (s.getBoundingClientRect().width / s.offsetWidth))); d.style.transform = `translateX(${x}px)`; }); const up = (e) => { if (x0 === null) return; x0 = null; s.classList.add('back'); if (e.type === 'pointerup' && x > max() * .85) send(); else d.style.transform = ''; }; s.addEventListener('pointerup', up); s.addEventListener('pointercancel', up); s.addEventListener('click', (e) => { if (e.detail === 0) send(); }); });\n  $$('.z-tp').forEach((t) => t.addEventListener('click', () => t.setAttribute('aria-pressed', t.getAttribute('aria-pressed') !== 'true')));\n  $$('[data-to]').forEach((p) => { const all = p.dataset.to.split(' '), home = all.indexOf(p.closest('figure').id); p.addEventListener('pick', (e) => { if (e.detail === home) return; visit(all[e.detail]); setTimeout(() => $$('button', p)[home].dispatchEvent(new MouseEvent('click', { bubbles: true })), 900); }); });\n"
k="  $$('.otp').forEach("; assert a.count(k)==1; a=a.replace(k,js+k).replace("q.value.replace(/\\D/g, '')","('code' in o.dataset ? q.value.toUpperCase() : q.value.replace(/\\D/g, ''))").replace("visit('name'), 600","visit('code' in o.dataset ? 'empty' : 'name'), 600")
a=a.replace("a.dataset.cta === 'Review'","['Review', 'Next'].includes(a.dataset.cta)")
for o,n in (("const l = $('.x-del', c);","if (B) { const g = [...$('.x-rng', c).querySelectorAll('button')].findIndex((q) => q.getAttribute('aria-pressed') === 'true'); $('.x-val', c).textContent = $('.x-val', c).textContent.replace(/\\.\\d\\d$/, ''); $('.x-val', c).classList.toggle('down', raw[i] < 0); c.firstElementChild.textContent = (raw[i] < 0 ? 'Loss ' : 'Profit ') + ['in the past hour', 'today', 'this week', 'this month', 'so far'][g]; } const l = $('.x-del', c);"),("['home', 'cabals', 'markets', 'profile'][e.detail]","['homefeed', 'cabalscov', 'mk3', 'profx'][e.detail]"),("$('.x-val', c).textContent = money(raw[i]);","const B = Number(c.dataset.pnl || 0); $('.x-val', c).textContent = (B ? (raw[i] < 0 ? '−' : '+') : '') + money(B ? Math.abs(raw[i]) : raw[i]);"),("`${d < 0 ? '−' : '+'}${money(Math.abs(d))} · ${Math.abs(d / raw[0] * 100).toFixed(1)}%`","(d < 0 ? '−' : '+') + (B ? '' : money(Math.abs(d)) + ' · ') + Math.abs(d / (B || raw[0]) * 100).toFixed(1) + '%'")):
    assert a.count(o)==1,(o,a.count(o)); a=a.replace(o,n)
open('layouts.src.html','w').write(a); print(len(S),'layouts, was',OLD,'screens')
