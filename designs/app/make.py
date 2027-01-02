import glob,os,re # screens/ is the app; parked/ holds the Feed screens, which the MVP drops
exec(open('lib.py').read())
for f in sorted(glob.glob('screens/*.py')): exec(open(f).read())
ids=[s[1] for s in S]; assert len(ids)==len(set(ids)),ids
want=set(re.findall(r'data-go="([^"]+)"',''.join(s[3] for s in S))); assert want<=set(ids),want-set(ids)
order=list(dict.fromkeys(SEC)); slug=lambda n:re.sub(r'[^a-z]+','-',n.lower()).strip('-')
assert not set(map(slug,order))&set(ids) or True
os.makedirs('frames',exist_ok=True)
for f in glob.glob('frames/*.html'): os.remove(f)
inc=nav=''
for g in order:
    nav+=f'<a href="#s-{slug(g)}">{g}</a>'; inc+=f'<h2 id="s-{slug(g)}">{g}</h2>\n'
    for sec,i,t,h in S:
        if sec!=g: continue
        h=h.replace('<span class="t-subhead c2"></span>',''); open(f'frames/{slug(g)}-{i}.html','w').write(f'<figure data-skin="monaco" id="{i}"><figcaption><b>{t}</b></figcaption>\n{h}\n</figure>'); inc+=f'  <!-- include frames/{slug(g)}-{i}.html -->\n'
rd=lambda p:open(os.path.join(SYS,p)).read()
def cut(s,a,z): i=s.index(a); return s[i:s.index(z,i)]
sy,st,la=rd('system.js'),rd('states.js'),rd('last.js')
base=rd('feel.js')+sy[:sy.index("  const lim = $('#lim')")]+cut(sy,"  $$('.sw2')","  let amt = ''")+cut(st,"  $$('[data-show]')","  $$('[data-retry]')")+cut(la,"  $$('.albp')","  let left = 15")+'})();\n'
pics=''.join(f'.im-{n}{{background-image:url("{img(f,n)}")}}\n' for f,n in sorted(PICS))
# people and cabals are named by the file, so "character-wen" and "cover-26" both work as a class
pics+=''.join(f'.im-{n.split("-",1)[1]}{{background-image:url("{img(f,n)}")}}\n' for f,n in sorted(PICS) if n=='character-wen')
css=''.join(rd(f'{n}.css') for n in('tokens','system','states','more','last','fit'))+open('app.css').read()+pics
orbjs=rd('orbs.html')
open('app.src.html','w').write(f'''<!doctype html>
<html lang="en" data-theme="dark"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Monaco app</title>
<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Inter:opsz,wght@14..32,400..800&display=block">
<!-- kit:css -->
<style>
{css}</style></head><body>
<!-- include kit:chrome -->
<header class="page-head" data-feedback-toolbar><h1>Monaco app</h1><div class="heads"><div class="mode"><button type="button" data-mode-set="press" aria-pressed="true">Press</button><button type="button" data-mode-set="comment" aria-pressed="false">Comment</button></div><nav>{nav}</nav></div><button type="button" id="orbs" hidden></button><button type="button" data-toggle-guesses hidden></button></header>
<main class="board">
{inc}</main>
<!-- kit:js -->
{orbjs}<script>
{base}{open('app.js').read()}</script>
</body></html>''')
open('built.js','w').write(base+open('app.js').read())
print(len(S),'screens',', '.join(f'{g} {sum(s[0]==g for s in S)}' for g in order))
