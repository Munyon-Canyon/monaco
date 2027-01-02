section('Sign in') # the eight steps settled in rounds/onboarding/r2, drawn with the system's parts
ask=lambda t:f'<div class="x-q">{t}</div>'
kb=lambda b_,k:f'<div class="x-dkb"><div>{b_}</div>{k}</div>'
cont=lambda to:go(b('go','Continue'),to)
ART=((1,12,14,7,20,3,10),(5,9,26,25,15,18,2),(16,13,21,22,11,6,8))
art='<div class="x-art" aria-hidden="true">'+''.join('<div>'+''.join(f'<i class="{im("CabalCovers",f"cover-{n:02}")}"></i>' for n in c*2)+'</div>' for c in ART)+'</div>'
screen('welcome','Welcome','',over=art+'<img class="x-word" src="repo:apps/web/public/assets/wordmark.svg" alt="monaco"><div class="two x-in1">'+go(b('','Log in'),'phone')+go(b('go','Sign up'),'phone')+'</div>',cls='x-wel')
screen('phone','Number',ask('What’s your<br>number?')+'<div class="x-num"><button type="button" class="b" aria-label="Country, United States">🇺🇸 +1 '+sf('chevron.down',11)+'</button>'+fld('Phone number','','(555) 123-4567','inputmode=tel')+'</div>',top(back('welcome'),''),over=kb(cont('code'),numpad),cls='x-ask')
screen('code','Code',ask('Enter<br>the code.')+'<div class="otp" data-otp="465">'+'<i></i>'*6+'<input inputmode="numeric" autocomplete="one-time-code" maxlength="6" aria-label="6-digit code"></div><span class="t-subhead c2 x-lab">Resend in 23s</span>',top(back('phone'),''),over=numpad,cls='x-ask')
screen('name','Name',ask('What’s your<br>name?')+fld('Name','','Logan'),top(back('code'),''),over=kb(cont('handle'),kbd()),cls='x-ask')
screen('handle','Handle',ask('Pick your<br>handle.')+fld('Handle','<span class="usd">@</span>','logan').replace('<button type="button" class="clr"',f'<i class="dome x-free" role="img" aria-label="Available">{sf("checkmark",13)}</i><button type="button" class="clr"'),top(back('name'),''),over=kb(cont('photo'),kbd()),cls='x-ask')
FACES=[os.path.basename(p)[10:-9] for p in sorted(glob.glob(os.path.join(HERE,'../../apps/mobile/Monaco/Assets.xcassets/Avatars/character-*.imageset')))]
FACES.remove(YOU); FACES.insert(len(FACES)//2,YOU)
screen('photo','Profile photo',ask('Pick your face.')+f'<div class="x-faces" data-at="{FACES.index(YOU)}" tabindex="0" role="group" aria-label="Characters">'+''.join(f'<button type="button" class="face {im("Avatars","character-"+n)}" aria-label="{n.replace("_"," ").title()}"></button>' for n in FACES)+'</div><div class="t-title ctr">Logan</div>'+b('x-self',sf('photo',17)+' Use a photo'),top(back('handle'),''),dock=cont('friends'),cls='x-ask')
ring=((YOU,50,50,132),(PRIYA,50,16,100),(KAI,50,84,100),(MAYA,16,50,100),(SAM,84,50,100),(REX,22,22,64),(NORA,78,22,64),(LEO,22,78,64),(ROSA,78,78,64))
screen('friends','Friends',ask('Find your<br>friends.')+'<div class="x-ring">'+''.join(face(f,s).replace('style="',f'style="left:{x}%;top:{y}%;') for f,x,y,s in ring)+'</div>',top(back('photo'),''),dock=go(b('go','Find friends'),'found')+go(b('tlink x-later','Not now'),'newuser'),cls='x-ask')
fnd=lambda f,n,on=0:line(face(f),n,'@'+n.lower(),b('sm x-fol'+(' on' if on else ''),'Following' if on else 'Follow'))
screen('found','Friends found',ask('6 friends<br>are here.')+card(fnd(PRIYA,'Priya',1),fnd(MIA,'Mia'),fnd(REX,'Rex'),fnd(KAI,'Kai'),fnd(SAM,'Sam'),fnd(NORA,'Nora')),top(back('friends'),''),dock=cont('newuser'),cls='x-ask')
