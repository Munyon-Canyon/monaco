import re
A='repo:apps/mobile/Monaco/Assets.xcassets/'
img=lambda f,n:f"{A}{f}/{n}.imageset/{n}@2x.jpg"
sf=lambda n,s=17:f'<i class="sf" data-sf="{n}" data-w="semibold" style="font-size:{s}px"></i>'
crest=lambda n,s=44:f'''<span class="crest" style="--s:{s}px;background-image:url('{img("CabalCovers",n)}')"></span>'''
face=lambda n,s=44:f'''<span class="face" style="--s:{s}px;background-image:url('{img("Avatars","character-"+n)}')"></span>'''
tk=lambda n:f'<span class="logo tk" style="--s:44px;font-size:11px">{n[:5]}</span>'
ltr=lambda n,k="face",s=44:f'<span class="{k} ltr" style="--s:{s}px">{n}</span>' # shown when a picture fails to load
def mini(v,k):
    lo,hi=min(v),max(v); pad=max(0,1.5-(hi-lo))/2; lo-=pad; hi+=pad; p=[(2+i*52/(len(v)-1),30-(x-lo)/((hi-lo) or 1)*20) for i,x in enumerate(v)]; m,d,h={'up':('#1F9A4E','#0B4A25','#C9FFDD'),'down':('#A83C32','#4A140F','#FFD9D5'),'flat':('#6A6051','#332D23','#D8CCB6')}[k]
    P=lambda a:'M'+'L'.join(f'{x:.1f} {y:.1f}' for x,y in a); back=[(x+6,y-7) for x,y in p]
    return f'<svg class="mini-c" viewBox="0 0 62 34" width="62" height="34" aria-hidden="true"><path d="{P(p)}L{"L".join(f"{x:.1f} {y:.1f}" for x,y in back[::-1])}Z" fill="{m}" stroke="{m}" stroke-width=".6"/><path d="{P(p)}" fill="none" stroke="{h}" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round"/></svg>'
WEEK={'up':[1,1.6,1.3,2.2,2,2.9,3.4],'down':[3,2.6,2.8,2,2.2,1.5,1.2]}
week=lambda a,k:mini(WEEK[k],k) if 'class="crest' in a and k in WEEK else ''
# a cabal's row always draws its week; every other row stays plain
row=lambda a,n,sub,m,d,k:f'<button class="cabal">{a}<span class="grow"><span class="t-headline">{n}</span><span class="t-subhead c2">{sub}</span></span>{week(a,k)}<span class="end"><span class="t-money-row">{m}</span><span class="t-subhead {k}">{d}</span></span></button>'
sw=lambda n,h,u:f'<div class="sw"><i style="background:{h}"></i><b>{n}</b><code>{h if h[0]=="#" else ""}</code><span>{u}</span></div>'
ty=lambda c,n,v:f'<div class="ty"><span class="{c}">{n}</span><code>{v}</code></div>'
F=[]
import base64
b64=lambda p:base64.b64encode(open(p,'rb').read()).decode()
orb=lambda top=0:f'<canvas class="orbs" width="330" height="718" data-set="Stage" data-mode="1" data-orb="#FFA726 #0E5A38 #090704 #FF9560" style="top:{top}px"></canvas>'
stage=lambda h,top=0:f'<div class="stage">{orb(top)}<div class="in">{h}</div></div>'
def pick(c,items,on=0,x=''): return f'<div class="pick {c}" {x}><i class="lens"></i>'+''.join(f'<button type="button" aria-pressed="{"true" if i==on else "false"}">{l}</button>' for i,l in enumerate(items))+'</div>'
def fig(n,h): F.append((n,h))
fig("Colour",'<div class="pn">'+sw("Background","#090704","every screen")+sw("Card","#1A1611","lit from the top")+sw("Fill","#26211A","tiles, loading")+sw("Line","#3A3328","dividers")+sw("Text","#FFF9EC","titles, money")+sw("Quiet text","#B9AF9D","captions")+sw("Action","#2B7A3E","main button, done")+sw("Red","#A83C32","No, failed")+sw("Waiting","#6A6051","pending, paused")+sw("Special","#F3E3B8","rare big moments")+sw("Gain","#30F57A","money up only")+sw("Loss","#FF6259","money down, errors")+sw("Alert","#D70015","badges")+sw("Amber","#FFA726","orbs, typing")+sw("Copper","#FF9560","orbs only")+sw("Deep green","#0E5A38","orbs only")+'</div>')
R=[("r-hero","$12,082","Balance","40 / 44 semibold, −1.4"),("r-amt0","$250","Typing an amount","52 / 56 bold, −2"),("r-title","Tech Titans","Title","28 / 34 bold, −0.7"),("r-amt","$2,710","Row money","20 / 24 semibold, −0.4"),("r-head","Buy NVDA","Headline, buttons","17 / 22 semibold, −0.2"),("r-body","Vote before Friday","Body","17 / 24 regular, −0.2"),("r-sub","35% yours","Subhead","15 / 20 regular, −0.1"),("r-cap","4h left","Caption, smallest","13 / 18 medium, 0")]
fig("Type",'<div class="pn">'+''.join(f'<div class="ty"><span class="{c}">{x}</span><span class="tyn"><b>{n}</b><code>{v}</code></span></div>' for c,x,n,v in R)+'</div>')
fig("Spacing and corners",'<div class="pn"><div class="sp">'+''.join(f'<span><i style="width:{x}px;height:{x}px"></i>{x}</span>' for x in(4,8,12,16,24,32))+'</div><div class="nest"><span class="o" style="border-radius:26px"><i style="border-radius:14px">14</i><em>inside a card</em></span><span class="o" style="border-radius:26px"><i style="border-radius:99px;width:100%">round</i><em>controls</em></span></div><p class="t-caption c2">Card 26, inside it 14, controls round. 26 − gap 12 = 14.</p></div>')
b=lambda c,l,x='':f'<button type="button" class="b {c}" {x}>{l}</button>'
fig("Buttons",stage(b('go','Deposit')+b('','Propose')+b('gold','Start a cabal')+b('bad','Leave cabal')+'<div class="two">'+b('go','Deposit','disabled')+b('go load','<i class="spin"></i>','aria-label="Loading"')+'</div><div class="two">'+b('go sm','Fund')+b('sm','Share')+b('ic',sf('bell',20),'aria-label="Notifications"')+b('ic',sf('chevron.left',18),'aria-label="Back"')+'</div>'))
fig("Section header",f'<div class="opt"><div class="line2"><span class="t-title">Cabals</span>{b("sm","See all")}</div></div><div class="card2">'+row(crest("cover-26"),"AC Capital","35% yours","$7,000","+4.7%","up")+'</div>')
fig("Hold to vote",'<div class="pn k vbox"><div class="line2"><span class="t-headline voted">5 of 8 voted</span>'+b('sm vreset','Reset')+'</div><div class="tally" style="--yes:0;--no:0"></div><div class="two">'+f'<button type="button" class="b hold" data-v="yes"><i class="fill"></i><span>{sf("checkmark")}<b>Yes</b></span></button><button type="button" class="b hold" data-v="no"><i class="fill"></i><span>{sf("xmark")}<b>No</b></span></button></div></div>')
fig("Card and rows",'<div class="card2 lit"><button class="cabal first">'+tk("NVDA")+'<span class="grow"><span class="t-headline nv"><span class="cut">Buy NVDA</span><span>· $400</span></span><span class="t-subhead c2">AC Capital · 4h</span></span>'+sf('chevron.right',14)+'</button></div><div class="card2">'+row(crest("cover-26"),"AC Capital","35% yours","$7,000","+4.7%","up")+row(crest("cover-23"),"Tech Titans","12% yours","$2,710","−1.7%","down")+row(crest("cover-13"),"Degens","8% yours","$1,872","+11.2%","up")+'</div>')
fld=lambda ph,ic='',v='',x='':f'<label class="f">{ic}<input placeholder="{ph}" aria-label="{ph}" value="{v}" {x}><button type="button" class="clr" aria-label="Clear">{sf("xmark",11)}</button></label>'
fig("Inputs",'<div class="pn k">'+fld("Cabal name")+fld("Search stocks",sf("magnifyingglass"))+'<div>'+fld("Amount",'<span class="usd">$</span>','900','inputmode="decimal" id="lim"')+'<p class="t-caption down" id="limm" role="alert">You have $500.00</p></div><div class="line2" style="padding:0 4px"><span class="t-headline">Vote alerts</span><button type="button" class="sw2" role="switch" aria-checked="true" aria-label="Vote alerts"><i></i></button></div></div>')
fig("Amount",'<div class="pn k"><div class="amt t-money-amount" id="amt" aria-live="polite">$0</div><div class="two pre">'+''.join(b('sm',l,f'data-p="{v}"') for l,v in(("$50",50),("$100",100),("$250",250),("Max",500)))+'</div><div class="kp">'+''.join(f'<button type="button" data-k="{k}" aria-label="{"Delete" if k=="<" else k}">{sf("delete.left",22) if k=="<" else k}</button>' for k in "123456789.0<")+'</div>'+b('go','Deposit','id="dep" disabled')+'</div>')
fig("Chips, segments and tab bar",stage(pick('chips2',("All","Votes","Trades","Chat"))+pick('seg gl',("Treasury","Members","Rules"),0,'data-refract')+'<div class="tabrow">'+pick('bar gl',[sf(i,20)+f'<span>{x}</span>' for x,i in(("Home","house.fill"),("Cabals","person.2.fill"),("Markets","chart.xyaxis.line"),("Profile","person.crop.circle.fill"))],0,'data-refract')+b('ic go plus',sf('plus',22),'aria-label="Propose"')+'</div>'))
fig("Chart",'<div class="pn"><div><div class="t-subhead c2">Your money</div><div class="t-money-home" id="cv">$12,082.00</div><div class="t-headline" id="cd"></div></div><div id="chart"></div>'+pick('seg',("1W","2W","1M"),2,'id="rng"')+'</div>')
fig("People, cabals and badges",'<div class="pn"><div class="kind"><code>People: circle</code><div class="two mid">'+''.join(face(x) for x in('wen','rex','madison'))+ltr('A')+'</div></div><div class="kind"><code>Cabals and stocks: 14</code><div class="two mid">'+crest('cover-26')+crest('cover-23')+ltr('N','crest')+tk('NVDA')+tk('AAPL')+'</div></div><div class="kind"><code>Labels: capsule</code><div class="two mid"><span class="pill num">6</span><span class="pill up">+4.7%</span><span class="pill down">−1.7%</span><span class="pill">Invited</span></div></div></div>')
fig("Sheet and toast",f'''<div class="device"><canvas class="orbs" width="330" height="718" data-set="Home" data-mode="1" data-orb="#FFA726 #0E5A38 #090704 #FF9560"></canvas><canvas class="orbs" hidden width="330" height="718" data-set="Home" data-mode="0" data-orb="#FF9E43 #0E5A38 #090704 #FF9E43"></canvas><div data-t="status"></div>{pick('seg gl orbpick',('Sunset','One blend'))}<div class="mid2">{b('go','Open sheet','id="so"')}{b('','Show toast','id="to"')}</div><div class="tst" id="toast" role="status" data-refract="25" data-blur="8"><i class="dome">{sf("checkmark",13)}</i><span class="t-headline">Deposited $100</span></div><div class="scr" id="scr"></div><div class="sht" id="sht" tabindex="-1" data-refract="49" data-blur="16" role="dialog" aria-label="Deposit"><i class="grab"></i><div class="t-title">Deposit $100?</div><div class="t-subhead c2">Goes to your cash</div>{b('go','Deposit','data-close="1"')}{b('','Not now','data-close=""')}</div><div class="home-ind"></div></div>''')
rule=lambda i,h,s:f'<div class="cabal note"><i class="dome tile calm">{sf(i,17)}</i><span class="grow"><span class="t-headline">{h}</span><span class="t-subhead c2">{s}</span></span></div>'
fig("Rules",'<div class="card2">'+rule('sun.max.fill','Light comes from above','Buttons also have a thin edge')+rule('square.stack.3d.up.fill','Glass floats, cards stay solid','Buttons, bars, sheets, toasts')+rule('list.bullet','Cards only where you act','Lists sit on the page')+rule('square.on.square','No card inside a card','A sheet counts as a card')+rule('circle.circle.fill','Orbs stay in the background','Never behind bare text')+rule('eye.slash.fill','Vote first, then see totals','No following the crowd')+rule('rectangle.expand.vertical','Nothing jumps','Every state keeps its size')+rule('moon.fill','Dark only','No light version')+'</div>')
exec(open('states_parts.py').read())
exec(open('more_parts.py').read())
exec(open('primitives.py').read())
exec(open('last_parts.py').read())
A=[("Foundations",(("Colour","Motion","Haptics"),("Type","Icons"),("Rules","Spacing and corners","Surfaces"))),
("Controls",(("Buttons","Button, start to finish","Code entry"),("Chips, segments and tab bar","Hold to vote","Slide to send","Inputs","Picture picker"),("Keypad","Long text","Dropdown","Question page"))),
("Pieces",(("Rows","Section header","Fact and stat","Allocation bar","Text and links"),("Chart","Mini chart","Loading, empty, error"),("People, cabals and badges","Face stack","Live labels","Chat bubbles","Chat extras"))),
("Navigation",(("Top bars",),("Menu, then pop-up",),("Are you sure?",))),
("Gestures",(("Pull to refresh",),("Swipe a row",),())),
("Overlays",(("Sheet and toast",),("Toasts",),("Notice",),("Offline row",),("Menu rows",)))]
B=[("Voting",(("Proposal card",),("Vote result",),("When you can’t",))),
("Cabal",(("Chat",),("Leaderboard",),("Stats",))),
("Cabal page",(("Cabal page",),)),
("Profile page",(("Profile page",),)),
("Money",(("Balance and chart","Balance states","Transactions"),("Receipt","Deposit address"),("Amount","Money result","Card and rows")))]
D=dict(F); used=[n for _,cs in A+B for c0 in cs for n in c0]; assert sorted(used)==sorted(D),set(used)^set(D)
import glob,os
for f in glob.glob('frames/*.html'): os.remove(f)
inc='';k=0;nav=''
for v,G,T in (('a',A,'Primitives'),('b',B,'Combined')):
    inc+=f'<h2 class="part" id="{T.lower()}">{T}</h2>\n'; nav+=f'<a class="pt" href="#{T.lower()}">{T}</a>'
    for g,cs in G:
        inc+=f'<h2 id="{g.lower()}" data-v="{v}">{g}</h2>\n'; nav+=f'<a href="#{g.lower()}" data-v="{v}">{g}</a>'
        for ci,c0 in enumerate(cs):
            for n in c0:
                k+=1; f=f'{k:02d}-'+re.sub(r'[^a-z]+','-',n.lower()).strip('-')
                open(f'frames/{f}.html','w').write(f'<figure data-skin="monaco" data-col="{ci}" data-v="{v}"><figcaption><b>{n}</b></figcaption>\n<div class="stack">{D[n]}</div>\n</figure>'); inc+=f'  <!-- include frames/{f}.html -->\n'
scripts=open('orbs.html').read()
css=''.join(open(f'{n}.css').read() for n in('tokens','system','states','more','last','fit')); js=open('feel.js').read()+'\n'+open('system.js').read()+'\n'+open('states.js').read()+'\n'+open('more.js').read()+'\n'+open('last.js').read()+'\n'+open('data.js').read()
open('system.src.html','w').write(f'''<!doctype html>
<html lang="en" data-theme="dark"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Monaco design system</title>
<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Inter:opsz,wght@14..32,400..800&display=block">
<!-- kit:css -->
<style>
{css}</style></head><body>
<!-- include kit:chrome -->
<header class="page-head"><h1>Monaco design system</h1><div class="heads" data-feedback-toolbar><div class="mode"><button type="button" data-mode-set="press" aria-pressed="true">Press</button><button type="button" data-mode-set="comment" aria-pressed="false">Comment</button></div><div class="mode dataset"><button type="button" data-set-data="nice" aria-pressed="true">Nice data</button><button type="button" data-set-data="worst" aria-pressed="false">Worst data</button></div><nav>{nav}</nav></div><button type="button" id="orbs" hidden></button><button type="button" data-toggle-guesses hidden></button></header>
<main class="board">
{inc}</main>
<!-- kit:js -->
{scripts}<script>
{js}</script>
</body></html>''')

