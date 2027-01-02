# Round 3: marks of 2026-12-31, 5 PM. One version per screen, except the open ones on top.
SEC.append('Still open'); O='Still open'
sq=lambda k,f,n,q:go(f'<button type="button" class="z-sq">{tk(k,48)}<span class="grow"><span class="z-r"><b class="t-headline grow">{STK[k][0]}</b><span class="t-subhead {"down" if STK[k][2][0]=="−" else "up"}">{STK[k][2]}</span></span><span class="z-r z-qt">{face(f,24)}<span class="t-body">{q}</span></span></span></button>','stock4')
srch=lambda:go(f'<button type="button" class="z-se">{sf("magnifyingglass",17)}Search</button>',"trending")
fc=lambda k,d,*p:go(f'<div class="z-fcc"><div class="z-r">{tk(k,40)}<b class="t-title grow">{STK[k][0]}</b><span class="t-headline {"down" if d=="down" else "up"}">{STK[k][2]}</span></div><div class="z-fl2">{sale(d,(),110)}{"".join(fp(*x) for x in p)}</div></div>','stock4')
add(O,'mk1','Markets: A. Faces on every chart','The chart you liked on a stock, for each stock your friends bought.',big('Markets')+srch()+fc('NVDA','up',(PRIYA,14,58),(REX,42,34),(MIA,78,14))+fc('AMZN','down',(ROSA,24,30),(KAI,66,56))+fc('META','up',(REX,56,30)),top('','Markets','<i></i>','fold'),2)
add(O,'mk2','Markets: B. What friends say','A timeline of stocks: the name, the move, and the last thing a friend said.',big('Markets')+srch()+'<div>'+sq('NVDA',PRIYA,'Priya','Data centers can’t buy enough.')+sq('AAPL',REX,'Rex','Reports Thursday. Want in?')+sq('META',MIA,'Mia','Ads are back.')+sq('TSLA',KAI,'Kai','I’d wait.')+sq('AMZN',ROSA,'Rosa','Holding.')+sq('MSFT',SAM,'Sam','Boring is good.')+'</div>',top('','Markets','<i></i>','fold'),2)
add(O,'mk3','Markets: C. Yours, then the rest','The plainest one: what your cabals own, then everything else.',big('Markets')+srch()+hd('Your cabals own')+rows(stk('NVDA','AC Capital'),stk('AAPL','AC Capital'),stk('META','Degens'))+hd('Everything else')+rows(*[stk(s) for s in('MSFT','AMZN','GOOGL','AMD','TSLA')]),top('','Markets','<i></i>','fold'),2)
OPEN=['mk1','mk2','mk3','homefeed','homeclip','homedash','leaders','leaders3','redcabal','chatcards','welcome','weltilt']
CUT3='you2 markets4 markets markets2 markets3 home home2 home3 homecards homestory homered homevoted prop2 proposal propposter proptable person4 leaders4 leaders2 cabal2 cabal clan goal stats3 stats versus passed pamount stock stock2 stock3 empty emptysteps cabals profile settings nav5 notifs2 redpost story explore topics inbox'.split()
TO={'markets':'mk1','markets2':'mk1','markets3':'mk1','markets4':'mk1','home':'homefeed','home2':'homefeed','home3':'homefeed','homevoted':'homefeed','proposal':'prop3','prop2':'prop3','person4':'person3','leaders4':'leaders','leaders2':'leaders','cabal':'chatcards','cabal2':'chatcards','stats':'race','stats3':'race','passed':'passed2','pamount':'pamount2','stock':'stock4','stock2':'stock4','stock3':'stock4','empty':'empty3','emptysteps':'empty3','cabals':'cabalscov','profile':'profx','you2':'profx','settings':'settings2','inbox':'notifs','explore':'trending'}
HOMES={'prop3':'Proposals','person3':'Profile','stock4':'Markets','empty3':'Inside a cabal'}
def fix(h):
    h=re.sub(r' data-go="([^"]*)"',lambda m:f' data-go="{TO.get(m[1],m[1])}"',h)
    return re.sub(r' data-to="([^"]*)"',lambda m:' data-to="'+' '.join(TO.get(x,x) for x in m[1].split())+'"',h)
have={x[1] for x in S}; assert set(CUT3)<=have,set(CUT3)-have; assert not set(OPEN)&set(CUT3)
S[:]=[(O if i in OPEN else HOMES.get(i,a),i,t,fix(h)) for a,i,t,h in S if i not in CUT3]
S.sort(key=lambda x:OPEN.index(x[1]) if x[1] in OPEN else 99)
for i in CUT3: del WHY[i]
NAME={'homefeed':'Home: A. Timeline','homeclip':'Home: B. One trade, full screen','homedash':'Home: C. Dashboard','leaders':'Leaderboard: A. Plain list','leaders3':'Leaderboard: B. Podium','redcabal':'Inside a cabal: A. Community page','chatcards':'Inside a cabal: B. Chat with votes','welcome':'Welcome: A. Wall of covers','weltilt':'Welcome: B. A peek at the app','cabalscov':'Cabals','prop3':'Proposal','person3':'Someone else','stock4':'A stock','passed2':'After the vote: it passed','pamount2':'Propose: amount','settings2':'Settings','race':'Stats','profx':'You','notifs':'Notifications','thread':'A post','refer':'Your code'}
S[:]=[(a,i,NAME.get(i,t),h) for a,i,t,h in S]
SEC[:]=[x for x in dict.fromkeys(SEC) if x in {s[0] for s in S}]
for a,i,t,h in S: assert not set(re.findall(r'[\w]+',' '.join(re.findall(r'data-(?:go|to)="([^"]*)"',h))))&set(CUT3),i
