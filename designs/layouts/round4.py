# Round 4: picks of 2026-12-31, 5:18 PM. No open screens left.
CUT4='mk1 mk2 homeclip leaders3 weltilt money'.split()
TO4={'mk1':'mk3','mk2':'mk3','homeclip':'prop3','leaders3':'leaders','weltilt':'welcome','money':'homedash'}
PLACE={'mk3':('Markets','Markets'),'homefeed':('Home','Home'),'homedash':('Home','Your money'),'leaders':('Cabals','Leaderboard'),'redcabal':('Inside a cabal','A cabal'),'chatcards':('Inside a cabal','Chat'),'welcome':('Welcome and sign-up','Welcome'),'trending':('Search and discovery','Search')}
WHY.update(mk3='What your cabals own first, then everything else.',homefeed='Your timeline. Tap your total for your money.'+(' <em class="z-after">After MVP</em>'),homedash='Your total, what needs you, what moved. Opens from the total on Home.',leaders='One plain list, two small filters.',redcabal='The cabal’s front page. The bubble opens the chat.',chatcards='Opens from the cabal’s front page. A vote is a message.',welcome='Cabal covers drift behind the name.',trending='What people are talking about, before you type.')
def fix4(i,h):
    h=re.sub(r' data-go="([^"]*)"',lambda m:f' data-go="{TO4.get(m[1],m[1])}"',h)
    h=re.sub(r' data-to="([^"]*)"',lambda m:' data-to="'+' '.join(TO4.get(x,x) for x in m[1].split())+'"',h)
    if i not in('redcabal','portfolio'): h=h.replace('data-go="chatcards"','data-go="redcabal"')
    return h
S[:]=[(PLACE.get(i,(a,t))[0],i,PLACE.get(i,(a,t))[1],fix4(i,h)) for a,i,t,h in S if i not in CUT4]
for i in CUT4: del WHY[i]
def put(i,new): 
    n=next(k for k,x in enumerate(S) if x[1]==i); a,_,t,h=S[n]; S[n]=(a,i,t,new(h))
def oneof(h,a,b): assert a in h,a; return h.replace(a,b,1)
put('homedash',lambda h:oneof(oneof(h,top(go("<button class=x-me aria-label=Profile>"+face(YOU)+"</button>",'profx'),'',go(ib('bell.fill','Notifications'),'notifs')),top(back('homefeed'),'')),hd('Moved today'),two(go(b('go','Deposit'),'deposit'),go(b('','Withdraw'),'withdraw'))+hd('Moved today')))
RANK='welcome phone code name taste people refcode askpush homefeed newuser homedash redcabal chatcards portfolio about invite empty3 cabalscov leaders pstock pamount2 why prop3 voteword passed2 notpassed mk3 stock4'.split()
S.sort(key=lambda x:RANK.index(x[1]) if x[1] in RANK else 99)
SEC[:]=[x for x in dict.fromkeys(SEC+[p[0] for p in PLACE.values()]) if x in {s[0] for s in S}]
