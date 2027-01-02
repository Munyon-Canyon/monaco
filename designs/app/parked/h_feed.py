section('Feed')
def post(p,n,v,t,h,r): return go(f'<article class="pn x-post"><div class="x-by">{p}<span class="nv t-body"><b class="cut">{n}</b><span class="c2">{v}</span></span><span class="t-subhead c2 x-t">{t}</span></div>{h}{r}</article>','post')
def att(s,t,a,c,d='',k='up'): return f'<div class="x-att">{tk(s)}<span class="grow"><span class="t-headline nv"><span class="cut">{t}</span><span>· {a}</span></span><span class="t-subhead c2">{c}</span></span>{f"""<span class="t-money-row {k}">{d}</span>""" if d else ""}</div>'
R3x=lambda n=5:rx(('💪',3),('👀',2)).replace('</div>',f'<span class="pill">{sf("bubble.left",13)} {n}</span></div>')
band=lambda c:f'<div class="x-band {im("CabalCovers",c)}"></div>'
P=dict(
 mia=post(face(PRIYA,36),'Priya','proposed','12m','<div class="t-body">Earnings next week. I want more before, and we can add on a dip.</div>'+f'<div class="x-in2">{att("NVDA","Buy NVDA","$400","AC Capital")}{ballot()}</div>',R3x(8)),
 meta=post(both(MIA,DG),'Mia','called it','5h',band(DG)+att('META','Buy META','$300','Degens · passed 4–1','+1.1%'),R3x()),
 sold=post(face(YOU,36),'You','sold','5h',att('AAPL','Sold AAPL','$480','Tech Titans','+6.7%')+sale(),R3x()),
 said=post(face(REX,36),'Rex','on Sell TSLA','1h','<div class="t-body">“Taking profit here is right, before the deliveries print.”</div>',R3x(1)),
 join=post(face(NORA,36),'Nora','joined AC Capital','1h','',R3x(1)),
 tsla=post(both(NORA,TT),'Nora','lost a vote','4d',band(TT)+att('TSLA','Sell TSLA','$900','Tech Titans · 2–2'),R3x(4)),
 open=post(face(SAM,36),'Sam','bought','4d',att('OpenAI','Bought OpenAI','$200','Quant Kids · Pre-IPO'),R3x(2)),
 amzn=post(face(PRIYA,36),'Priya','sold','5d',att('AMZN','Sold AMZN','$250','Degens','−2.1%','down')+sale('down'),R3x()),
 fail=post(both(MIA,AC),'Mia','is retrying a buy','3d',att('GOOGL','Buy GOOGL','$300','Didn’t go through'),R3x()))
feed=big('Feed')+''.join(P.values())+'<div class="say"><div class="t-headline">You’re caught up</div></div>'
FT=top('','Feed',ib('line.3.horizontal.decrease','Filter'),'fold')
screen('feed','Feed',feed,FT,3,orb='Home')
postb=P['sold'].replace('data-go="post"','')+hd('Replies')+reps(cm(NORA,'Nora','50m','Why sell here?',(('❤️',1),)),cm(KAI,'Kai','40m','Good timing on this one.',(('❤️',2),)),cm(MIA,'Mia','30m','',(('😂',3),),('You','Took the gain while it was there.'),f'<span class="gif">{crest("cover-20",168)}<span class="pill">GIF</span></span>'),cm(SAM,'Sam','20m','Called the top again.',(('🔥',1),)))
POT=top(back('feed'),'Post',go(ib('square.and.arrow.up','Share'),'share'))
screen('post','Post',postb,POT,over=comp('Say something'),cls='x-c',orb='Cabal')
screen('comment','Write a comment',feed,FT,over='<div class="scr on"></div>'+f'<div class="x-kbs"><div class="x-re">{att("AAPL","You sold AAPL","$480","Tech Titans","+6.7%")}{ib("xmark","Close")}</div>{comp("Say something")}{kbd("return")}</div>')
screen('gif','Pick a GIF',postb,POT,over=sheet(shead('GIFs')+fld('Search GIFs',sf('magnifyingglass'))+'<div class="x-gifs">'+''.join(f'<button type="button" class="{im("CabalCovers",c)}" aria-label="GIF" data-toast="GIF added" style="height:{h}px"></button>' for c,h in(('cover-20',132),('cover-07',96),('cover-22',96),('cover-24',132),('cover-17',110),('cover-09',110)))+'</div><div class="t-caption ctr">Powered by GIPHY</div>','x-l'),orb='Cabal')
screen('quiet','Empty feed',big('Feed')+f'<div class="pn k"><div class="say">{dome("calm","newspaper.fill")}<div class="t-title">Quiet week</div><div class="t-body c2">Nothing new in your cabals.</div></div><div class="two">{go(b("go","Find people"),"following")}{go(b("","Start a cabal"),"newcabal")}</div></div>'+hd('From everyone')+post(face(MAYA,36),'Maya','proposed','30m',att('AMZN','Buy AMZN','$250','Long Game'),rx(('👀',2),))+post(face(ROSA,36),'Rosa','proposed','50m',att('Stripe','Buy Stripe','$300','Night Owls · Pre-IPO'),rx(('👀',4),))+P['open'],FT,3)
