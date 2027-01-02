# Round 7: Logan's marks of 2027-01-01, 6:50 PM.
import random as _r
def mg(key,down=0,n=8):
    r=_r.Random(key); v=[0]
    for i in range(n-1): v.append(v[-1]+r.uniform(-.55,1))
    lo,hi=min(v),max(v); k=(v[-1]-v[0]) or 1
    v=[x+(i*(1.2 if k<1 else 0)) for i,x in enumerate(v)]
    return mini(v[::-1] if down else v,'down' if down else 'up')
def spark(h,name,pct): # a small graph just before the numbers of one row
    i=h.rindex('<span class="end">'); return h[:i]+mg(name,pct[0]=='−')+h[i:]
for i in 'leaders joinlook portfolio cabalabout cabalmenu invite voteword'.split(): S[:]=[x for x in S if x[1]!=i]
lb7=lambda n,p,t,m,q,me,to:spark(lb(n,p,t,m,q,me,to),t,q)
add('Cabals','leaders','Leaderboard','Ranked by profit and loss, each with its month as a small graph. Opens from Top cabals.',big('Leaderboard')+'<div class="z-lf">'+pick('chips2 x-flt',('People','Cabals'),0,'data-panes')+pane('<div class="card2">'+''.join(lb7(n+1,face(f),t,m,q,f==YOU,'profx' if f==YOU else 'person3') for n,(f,t,m,q) in enumerate(LP))+'</div>')+pane('<div class="card2">'+''.join(lb7(n+1,crest(f),t,m,q,0,'portfolio' if t in PNL else 'joinlook') for n,(f,t,m,q) in enumerate(LC))+'</div>',0)+b('sm x-per','Month '+sf('chevron.down',11))+'</div>',top(back('cabalscov'),'Leaderboard','<i></i>','fold'),1)
add('Cabals','joinlook','Look before you join','Their profit and their rules, nothing else. Shows after the code.',f'<div class="y-cov {im("CabalCovers",QK)}"></div><div class="x-q ctr">Quant Kids</div><div class="t-body ctr">Small bets, strict rules, no hype.</div><div class="y-mid">{stack((SAM,MAYA,LEO,ROSA),2,36)}</div>'+pnl6([0,90,40,260,410,380,620,790,730,1010,1240,1190,1480,1660,1620,1900,2110,2240,2430,2610],21933)+hd('Rules')+facts(('To pass','4 of 6'),('Votes stay open','1 day'),('Who votes','Everyone')),top(back('join'),'','<i></i>'),dock=go(b('go','Join'),'portfolio'),cls='y-full z-j5')
# A cabal: no Propose button on the cover; the tab bar's green plus does it
CHD7=hdr(AC,'AC Capital','8 members','')+'<div class="t-body">Long-term bets on AI and big tech.</div>'
PAGE7=CHD7+CT(0)+MONEY6.replace('class="x-ch"','class="x-ch z-c7"',1)
add(G,'portfolio','A cabal','Opens on the money. The green plus proposes a trade.',PAGE7,CTOP,1,cls='y-full z-cbn')
crown=lambda f:f'<span class="x-crown">{face(f)}{sf("crown.fill",14)}</span>'
ME7=go(line(crown(YOU),'You','Creator',chev),'profx')
OT7=[(MIA,'Mia'),(PRIYA,'Priya'),(REX,'Rex'),(KAI,'Kai'),(LEO,'Leo'),(SAM,'Sam'),(NORA,'Nora')]
add(G,'cabalabout','About','The first four members, then View all. A crown marks the creator.',CHD7+CT(2)+hd('Members',plain('Invite','invite'))+rows(ME7,*[m6(*x) for x in OT7[:3]])+go(b('tlink z-va','View all 8 '+sf('chevron.right',12)),'members')+hd('Rules',plain('Edit','rules'))+facts(('To pass','5 of 8'),('Votes stay open','6 hours'),('Who votes','Everyone'),('Started','Sep 3, 2026')),CTOP,1,cls='y-full z-cbn')
add(G,'members','All members','Opens from View all.',big('Members')+rows(ME7,*[m6(*x) for x in OT7]),top(back('cabalabout'),'Members',go(ib('person.badge.plus','Invite friends'),'invite'),'fold'))
add(G,'cabalmenu','Cabal menu','Behind the three dots.',PAGE7,CTOP,1,over='<div class="scr z-scr"></div><div class="z-mn gl z-m5">'+row_('person.badge.plus','Invite friends','invite')+row_('slider.horizontal.3','Edit rules','rules')+mi('rectangle.portrait.and.arrow.right','Leave cabal','down')+'</div>',cls='y-full z-cbn')
add(G,'invite','Invite friends','One code, two buttons.',PAGE7,CTOP,1,over=sheet(shead('Invite to AC Capital')+f'<div class="t-body">Friends type this code to join.</div><div class="y-code">MON4H6</div><div class="two">{b("go",sf("square.and.arrow.up")+" Share code")}{b("",sf("doc.on.doc")+" Copy",T("Code copied"))}</div>','z-i5'),cls='y-full z-cbn')
# The vote sheet rises over the proposal itself
add('Proposals','voteword','After you tap yes','A sheet over the same proposal. The post and its replies stay put.','','')
ph=next(x[3] for x in S if x[1]=='prop3'); d0=ph.index('<div class="x-dk">'); d1=ph.index('<div data-t="status">')
S[-1]=('Proposals','voteword','After you tap yes',ph[:d0]+'<div data-t="status"></div>'+sheet(f'<div class="z-r">{ic("checkmark","")}<span class="t-title">You voted yes</span></div>{fld("Say why, if you like")}<div class="two">{go(b("","Skip"),"prop3")}{go(b("go","Post"),"prop3")}</div>')+ph[d1+len('<div data-t="status"></div>'):])
# Cabal rows get the same small graph. Hearts are an outline until you tap
CB7=[('AC Capital','+4.7%'),('Tech Titans','−1.7%'),('Degens','+11.2%')]
def fix7(i,h):
    h=h.replace('data-go="chooser"','data-go="fan"')
    if i in('homefeed','homefeed2','profx','person3'):
        for n,p in CB7:
            h=re.sub(r'(<div data-go="[^"]*" class="cabal"><span class="crest [^>]*></span><span class="grow"><span class="t-headline">'+n+r'</span><span class="t-subhead c2">[^<]*</span></span>)(<span class="end">)',lambda m:m[1]+mg(n,p[0]=='−')+m[2],h)
    h=re.sub(r'(aria-label="Like">)<i class="sf" data-sf="heart\.fill"([^>]*)></i>',r'\1<i class="sf z-ho" data-sf="heart"\2></i><i class="sf z-hf" data-sf="heart.fill"\2></i>',h)
    return h.replace(mi('heart.fill','Like'),mi('heart','Like'))
S[:]=[(a,i,t,fix7(i,h)) for a,i,t,h in S]
RANK='welcome phone code name taste people refcode askpush homefeed homefeed2 newuser portfolio chatcards cabalabout members cabalmenu invite rules empty3 cabalscov leaders pstock pamount2 why prop3 voteword passed2 notpassed mk3 stock4 stockabout results profx person3 followers'.split()
S.sort(key=lambda x:RANK.index(x[1]) if x[1] in RANK else 99)
SEC[:]=[x for x in dict.fromkeys(SEC) if x in {s[0] for s in S}]
