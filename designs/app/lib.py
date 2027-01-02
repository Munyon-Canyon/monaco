# Every part comes from ../system, so a change there reaches every screen here on the next build.
import os,re
HERE=os.path.dirname(os.path.abspath(__file__)); SYS=os.path.join(HERE,'..','system')
os.chdir(SYS); src=open('make.py').read(); src=src[:src.index('A=[("Foundations"')].split('\n')
exec('\n'.join(src)); os.chdir(HERE)
# one CSS class per picture, so each file is embedded once
PICS=set()
def im(f,n): PICS.add((f,n)); return 'im-'+n
crest=lambda n,s=44:f'<span class="crest {im("CabalCovers",n)}" style="--s:{s}px"></span>'
face=lambda n,s=44:f'<span class="face {im("Avatars","character-"+n)}" style="--s:{s}px"></span>'
tk=lambda n,s=44:f'<span class="logo tk" style="--s:{s}px;font-size:{11 if s>40 else 9}px">{n[:5]}</span>'
YOU,MIA,PRIYA,REX,KAI,SAM,NORA,MAYA,LEO,ROSA=('wen','madison','priya','rex','marcus','scraps','the_bull','harper','bruno','reginald')
AC,TT,DG,QK,LG,NO,GF=('cover-26','cover-23','cover-13','cover-15','cover-05','cover-08','cover-07')
S=[]; SEC=[]
def section(n): SEC.append(n)
def go(h,i): return re.sub(r'^<(\w+)',rf'<\1 data-go="{i}"',h,count=1)
TABS=(("Home","house.fill"),("Cabals","person.2.fill"),("Markets","chart.xyaxis.line"),("Profile","person.crop.circle.fill"))
def tabbar(on): return '<div class="tabrow x-row">'+pick('bar gl x-tab',[sf(i,20)+f'<span>{x}</span>' for x,i in TABS],on,f'data-refract data-tab="{on}"')+go(b('ic go plus',sf('plus',22),'aria-label="Propose"'),'chooser')+'</div>'
def orbs(s): return f'<canvas class="orbs" width="330" height="718" data-set="{s}" data-mode="1" data-orb="#FFA726 #0E5A38 #090704 #FF9560"></canvas>'
def screen(i,title,body,top='',tab=None,over='',orb='',dock='',cls='',state=''):
    orb='Key' if 'x-am1' in cls else 'Home' if 'x-in' in cls.split() else 'App' # orbs keep to the right edge, clear of bare text
    d=f'<div class="x-dk{"" if tab is None else " up"}">{dock}</div>' if dock else ''
    pad=('t' if tab is not None else '')+('d' if dock else '')
    S.append((SEC[-1],i,title,state+f'<div class="device {cls}">{orbs(orb)}<div class="pg {"p-"+pad if pad else ""}" {"data-fold" if "fold" in top else ""}>{body}</div>{top}{d}{tabbar(tab) if tab is not None else ""}<div data-t="status"></div>{over}<div class="home-ind"></div></div>'))
    return body
back=lambda i:go(ib('chevron.left','Back'),i)
def top(l,t,r='<i></i>',c=''): return f'<div class="topbar x-top {c}">{l or "<i></i>"}<span class="t-headline">{t}</span>{r}</div>'
two=lambda *b:f'<div class="x-two">{"".join(b)}</div>'
big=lambda t,s='':f'<div class="x-big"><div class="t-title">{t}</div>{f"""<div class="t-subhead c2">{s}</div>""" if s else ""}</div>'
hd=lambda t,r='':f'<div class="x-hd"><span class="t-money-row">{t}</span>{r}</div>'
allb=lambda i,l='See all':go(b('sm',l),i)
# a card only where you act: a list with a main button in it is lit, every other list sits on the page
card=lambda *r:'<div class="card2'+(' lit' if 'b sm go' in ''.join(r) else '')+'">'+''.join(r)+'</div>'
chev=sf('chevron.right',14)
ic=lambda i,k='calm':f'<i class="dome tile {k}">{sf(i,17)}</i>'
end=lambda m,d='',k='c2':f'<span class="end"><span class="t-money-row">{m}</span>'+(f'<span class="t-subhead {k}">{d}</span>' if d else '')+'</span>'
tag=lambda t,k='':f'<span class="pill {k}">{t}</span>'
small=lambda t:f'<p class="x-sm t-subhead">{t}</p>'
stat=lambda *a:'<div class="pn statg">'+''.join(f'<div><span class="t-caption c2">{l}</span><span class="t-money-row {k}">{v}</span></div>' for l,v,k in a)+'</div>'
facts=lambda *a:'<div class="pn"><div class="kvs">'+''.join(kv(*x) for x in a)+'</div></div>'
switch=lambda l,on=True:f'<button type="button" class="sw2" role="switch" aria-checked="{"true" if on else "false"}" aria-label="{l}"><i></i></button>'
ballot=lambda n='4h left':f'<div class="ballot"><div class="tally" style="--yes:0;--no:0"></div><div class="two">{hb("yes","checkmark","Yes")}{hb("no","xmark","No")}</div><div class="line2 vl"><span class="t-subhead c2"><span class="voted">5 of 8 voted</span> · {n}</span>{b("sm vreset","Change","hidden")}</div></div>'
nvda=lambda s='AC Capital · 6 replies':go(line(tk('NVDA'),nv('Buy NVDA','· $400'),s,chev),'proposal')
vote=lambda s='AC Capital · 6 replies':f'<div class="pn k x-vote">{nvda(s)}{ballot()}</div>'
# ribbon: value on top, drag to read it, ranges bend one line into the next
def chart(vals,ranges,on,delta='',size='t-title',pre='',label='',down=False):
    lab_=f'<div class="t-subhead c2">{label}</div>' if label else ''
    return f'<div class="x-ch" data-rib="{",".join(map(str,vals))}" data-on="{on}">{pre}{lab_}<div class="x-val {size}"></div><div class="x-del t-headline"></div><div class="x-rib" role="img" aria-label="Chart"></div>{pick("seg x-rng",ranges,on)}</div>'
sheet=lambda h,c='':f'<div class="scr"></div><div class="sht x-up {c}" role="dialog" tabindex="-1" data-refract="49" data-blur="16"><i class="grab"></i>{h}</div>'
shead=lambda t,r='':f'<div class="x-sh"><span class="t-title">{t}</span>{r}{ib("xmark","Close","data-shut")}</div>'
keys='<div class="kp">'+''.join(f'<button type="button" data-k="{k}" aria-label="{"Delete" if k=="<" else k}">{sf("delete.left",22) if k=="<" else k}</button>' for k in "123456789.0<")+'</div>'
def amount(v,sub,pre,cta,to,mx,head=''):
    return f'<div class="x-am" data-v="{v}" data-max="{mx}" data-cta="{cta}">{head}<div class="x-mid"><div class="amt t-money-amount" aria-live="polite"></div><div class="t-subhead c2 x-s">{sub}</div></div><div class="two pre">'+''.join(b('sm',l,f'data-p="{p}"') for l,p in pre)+f'</div>{keys}{go(b("go x-cta",""),to)}</div>'
def kbd(ret='return'):
    k=lambda s:''.join(f'<span class="k">{c}</span>' for c in s)
    return f'<div class="kbd x-kb"><div class="r">{k("qwertyuiop")}</div><div class="r">{k("asdfghjkl")}</div><div class="r"><span class="k fn">{sf("shift",17)}</span>{k("zxcvbnm")}<span class="k fn">{sf("delete.left",17)}</span></div><div class="r"><span class="k fn wide">123</span><span class="k space">space</span><span class="k fn wide">{ret}</span></div></div>'
numpad='<div class="x-np"><div data-t="numpad"></div></div>'
comp=lambda ph:f'<form class="comp x-comp">{ib("plus","Add")}<label class="f"><input placeholder="{ph}" aria-label="{ph}" autocomplete="off"></label>'+b('ic go',sf('arrow.up',18),'type="submit" aria-label="Send" disabled').replace('type="button" ','',1)+'</form>'
rx=lambda *a:'<div class="x-rx">'+''.join(f'<button type="button" class="pill" data-n="{n}" aria-label="React {e}">{e} <b>{n}</b></button>' for e,n in a)+'</div>'
def cm(f,n,t,x,like=(),q='',extra=''):
    qq=f'<span class="qt"><b>{q[0]}</b>{q[1]}</span>' if q else ''
    return f'<div class="x-cm">{f if f[0]=="<" else face(f,36)}<div class="grow"><div class="x-by"><b class="t-headline">{n}</b><span class="t-subhead c2">{t}</span></div>{qq}<div class="t-body">{x}</div>{extra}'+(rx(*like) if like else '')+'</div></div>'
reps=lambda *c:'<div class="pn x-reps">'+''.join(c)+'</div>'
def sale(k='up',bs=((.12,'B'),(.86,'S')),h=84):
    import random; r=random.Random(7); v=[i/40+r.random()*.12+(.12 if 12<i<26 else 0) for i in range(41)]
    if k=='down': v=v[::-1]
    lo,hi=min(v),max(v); m,hl=(('#1F9A4E','#C9FFDD') if k=='up' else ('#A83C32','#FFD9D5')); p=[(6+i*(314/40),h-14-(x-lo)/(hi-lo)*(h-40)) for i,x in enumerate(v)]
    P=lambda a:'L'.join(f'{x:.1f} {y:.1f}' for x,y in a); bk=[(x+11,y-13) for x,y in p]
    dots=''.join(f'<i class="dome {"bad" if t=="S" else ""}" style="left:{p[int(f*40)][0]/338*100:.1f}%;top:{p[int(f*40)][1]:.0f}px">{sf("minus" if t=="S" else "plus",11)}</i>' for f,t in bs)
    return f'<div class="x-sale" style="height:{h}px"><svg viewBox="0 0 338 {h}" preserveAspectRatio="none" aria-hidden="true"><path d="M{P(p)}L{P(bk[::-1])}Z" fill="{m}"/><path d="M{P(p)}" fill="none" stroke="{hl}" stroke-width="2.2" stroke-linejoin="round" vector-effect="non-scaling-stroke"/></svg>{dots}</div>'
up,dn=WEEK['up'],WEEK['down']
STK={'NVDA':('NVIDIA','$220.00','+4.18%'),'AAPL':('Apple','$180.00','−0.80%'),'TSLA':('Tesla','$412.55','−2.40%'),'META':('Meta','$724.40','+1.10%'),'AMZN':('Amazon','$184.50','−2.10%'),'MSFT':('Microsoft','$512.30','+0.60%'),'GOOGL':('Alphabet','$196.20','+0.90%'),'AMD':('AMD','$162.30','+7.90%'),'MU':('Micron','$188.40','+1.90%'),'SMCI':('Supermicro','$44.10','+2.60%'),'MCHP':('Microchip','$71.20','−0.70%')}
def stk(s,sub=None):
    n,p,d=STK[s]; k='down' if d[0]=='−' else 'up'
    return go(f'<div class="cabal">{tk(s)}<span class="grow"><span class="t-headline">{n}</span><span class="t-subhead c2">{sub or s}</span></span>{mini(dn if k=="down" else up,k)}{end(p,d,k)}</div>','stock')
def pre(s,sub,p,r): return go(line(tk(s),s,sub,end(p,r)),'preipo')
T=lambda t:f'data-toast="{t}"'
