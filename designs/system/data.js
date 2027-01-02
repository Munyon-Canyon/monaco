(() => {
  // worst realistic values for every field the page shows. Only text nodes and sizes from data change, never markup or styles
  const $$ = (s, r = document) => [...r.querySelectorAll(s)], sw = $$('[data-set-data]'); if (location.protocol === 'file:') { $$('.dataset').forEach((d) => { d.hidden = true; }); return; }
  const P = ['Aleksandra Wiśniewska-Kowalczyk', 'Jo', 'Đặng Thị Ngọc Hân', 'نور الهدى عبد الرحمن', 'Christopher Montgomery III'];
  const C = ['Northwestern Alumni Growth Fund', 'J', 'Benachrichtigungseinstellungen', 'Đặng & Hân’s Saturday Investors', 'Night Owls'];
  const S = ['iShares 20+ Year Treasury Bond', 'Berkshire Hathaway Class B', 'Meta'], K = ['GOOGL', 'BRK.B', 'CRWD'], M = ['$12,345,678', '$0.04', '$1,284,330'], D = ['+1,284.3%', '−100.0%', '0.0%'];
  const note = 'Bartholomew’s write-up is at https://example.com/research/semiconductors/2026/q4/nvidia-data-centre-margin-review?tab=comments and it covers margins, supply and what a miss would do to us. I want in before the call, then we add on any dip below two hundred. Vote no if you disagree, ok?';
  const W = {
    'Rows': { '.t-headline': [C[0], S[0], P[0], 'Benachrichtigungseinstellungen'], '.t-subhead.c2': ['Less than 1% yours', 'BRK.B · Pre-IPO estimate', 'Invitation expired 12 days ago', 'Votes, trades, deposits and chat'], '.t-money-row': [M[0]], '.end .t-subhead': [D[0]], '.tk': ['GOOGL'], '.b': ['Resend invite'] },
    'Card and rows': { '.nv .cut': [`Buy ${S[1]}`], '.nv > :last-child': ['· $1,284,330'], '.t-headline:not(.nv)': C, '.t-subhead.c2': [`${C[0]} · 29d`, 'Less than 1% yours', '100% yours', '0% yours'], '.t-money-row': M, '.end .t-subhead': D, '.tk': ['BRK.B'] },
    'Loading, empty, error': { '.case:first-child .t-headline': C, '.case:first-child .c2': ['Less than 1% yours', '100% yours', '0% yours'], '.t-money-row': M, '.end .t-subhead': D },
    'Fact and stat': { '.kv span:first-child': ['Average price you paid', 'Network and trading fee'], '.kv span:last-child': ['12,345.678901 shares', '$1,284,330.18'], '.statg .t-money-row': ['$12,345,678.90', '+1,284.3%'] },
    'Section header': { '.t-title': ['Benachrichtigungseinstellungen'] },
    'Allocation bar': { '.alg .t-subhead:not(b)': ['GOOGL', 'BRK.B', 'CRWD', 'Anthropic', 'TLT', 'Cash'], '.alg b': ['91.2%', '6.1%', '1.9%', '0.4%', '0.3%', '0.1%'], flex: [91.2, 6.1, 1.9, .4, .3, .1] },
    'Text and links': { '.men': ['@' + 'aleksandra_wisniewska_kowalczyk'], '#lng': [' ' + note] },
    'Balance and chart': {}, 'Balance states': { '.t-money-home': ['$12,345,678.90', '$12,345,678.90'], '.pad .t-headline': ['+$1,284,330.18 · 1,284.3%', '−$12,345,678.90 · 100.0%'] },
    'Mini chart': { '.t-headline': S, '.t-subhead.c2': K, '.tk': K, '.t-money-row': ['$745,128.00', '$0.04', '$1,284.30'], '.end .t-subhead': D },
    'People, cabals and badges': { '.tk': ['GOOGL', 'ANTHR'], '.pill': ['1,284', '+1,284.3%', '−100.0%', 'Invitation expired'] },
    'Face stack': { '.t-subhead': [`${P[0]} and ${P[4]}`, `${P[0]}, Jo and 1,282 more`, '1 watching'], '.mor': ['+1,282'] },
    'Live labels': { '.ud.n': ['99+'], '.pill': ['29d left', '1m left'] },
    'Chat bubbles': { '.who': [P[0]], '.bub': ['https://example.com/research/semiconductors/2026/q4/nvidia-margin-review?tab=comments', '👍', 'نور الهدى عبد الرحمن', note], '.rx': ['🔥 1,284'] },
    'Chat extras': { '.who': [P[0]], '.men': ['@' + 'aleksandra_wisniewska_kowalczyk'], '.qt b': [P[0]], '.qt': [note], '.poll > .t-headline': ['Should we sell half of the treasury bond position before the December rate decision?'], '.po .t-body': ['Sell half now, then the rest in January', 'Wait'], '.poll .t-caption': ['1,284 voted'] },
    'Chat': { '.who': [P[0], 'Jo'], '.bub': [note, 'ok', 'https://example.com/research/semiconductors/2026/q4/nvidia-margin-review?tab=comments'], '.mini .t-headline': [`Buy ${S[0]}`], '.mini .c2': ['$1,284,330 · 29d left'], '.mini .tk': ['BRK.B'], '.rx': ['🔥 1,284'] },
    'Top bars': { '.big': ['Cabals'], '.topbar > .t-headline': ['Cabals', C[0]], '.case:nth-child(1) .cabal .t-headline': C, '.case:nth-child(2) .cabal .t-headline, .case:nth-child(3) .cabal .t-headline': [S[0], S[1], S[2], C[1], C[2], ...S], '.t-money-row': [...M, ...M, ...M, ...M], '.end .t-subhead': [...D, ...D, ...D, ...D] },
    'Menu, then pop-up': { '.topbar > .t-headline': [C[0]], '.cabal .t-headline': S, '.alrt .t-headline': [`Leave ${C[0]}?`], '.mi .t-body': ['Edit name, picture and voting rules'], '#lt .t-headline': [`You left ${C[0]}.`], '.t-money-row': M },
    'Are you sure?': { '.alrt > .t-headline': [`Leave ${C[2]}?`, `Withdraw “Buy ${S[0]}”?`], '.kv span:last-child': ['Jupiter and Monaco estimate', 'Dec 31, 2025, 11:59 PM', 'Every 30 seconds'] },
    'Swipe a row': { '.t-headline .cut': [P[0], P[1], P[4]], '.t-subhead:not(:has(.nv))': [note, C[0]], '.t-subhead .cut': [`Buy ${S[0]}`], '.t-subhead .nv > :last-child': ['· $1,284,330'] },
    'Pull to refresh': { '.t-headline': C, '.t-money-row': M, '.end .t-subhead': D },
    'Toasts': { '.t-headline': ['Deposited $1,284,330.18', 'Voted Yes. 1,284th of 1,300.', 'Couldn’t deposit $1,284,330.18. Try again.', 'You’re offline'] },
    'Sheet and toast': { '.sht .t-title': ['Deposit $1,284,330.18?'], '.sht .c2': [`Goes to ${C[0]}`], '#toast .t-headline': ['Deposited $1,284,330.18'] },
    'Notice': { '.t-headline': ['Only USDC on Solana', 'You’re offline', `Couldn’t send to ${C[2]}`], '.t-subhead': ['Coins sent on any other network won’t arrive and can’t be returned', 'Messages won’t send yet', 'Check your connection'] },
    'Proposal card': { '.ask .t-headline': [P[0], 'Jo', P[3], P[4]], '.ask .c2': ['11mo', '1m', '12d', '2h'], '.pill.cab .cut': [C[0], C[1], C[2], C[3]], '.hero .tk': ['BRK.B', 'BRK.B', 'BRK.B', 'BRK.B'], '.hl .t-title:first-child': ['Sell BRK.B', 'Buy ANTHROPIC', 'Buy TLT', 'Buy NVDA'], '.hl .t-title:last-child': ['$12,345,678', '$1,284,330', '$0.04', '$400'], '.fact': ['About 12,345.678901 shares · 100% of treasury', 'About 0.000182 shares · under 1% of treasury'], '.why': [note, 'ok', note, note], '.rep .grow .t-subhead': [note, 'What if they miss?'], '.rep > .c2': ['1,284 replies', '1 reply'] },
    'Vote result': { '.t-headline': ['You voted Yes', 'Passed 1,284–16', 'Not approved 2–4'], '.t-subhead': ['1,284 of 1,300 voted · 29d left', 'Bought 12,345.678901 shares at $1,284.30'] },
    'When you can’t': { '.t-subhead': ['You can still vote', 'You have $1,284,330.18 of $12,345,678.90'], '.t-headline': ['Trading is paused', 'Not enough cash'] },
    'Leaderboard': { '.case:nth-child(1) .t-headline': [P[0], P[1], P[2], P[3], 'You'], '.case:nth-child(2) .t-headline': C, '.rk': ['1', '2', '3', '1,284', '1,285'], '.t-subhead': ['1,284 of 1,300 right', '1 of 1 right', '0 of 1 right'], '.t-money-row': ['100%', '100%', '0%'] },
    'Stats': { '.t-money-row': ['$1,284.30', '12,345.68', '$1,284,330.18', '−100.0%'] },
    'Transactions': { '.t-headline': ['Deposit', `Bought ${S[0]}`, `Buy ${S[1]}`], '.t-subhead': ['Pending', '12,345.678901 shares', 'Didn’t go through'], '.t-money-row': [M[0], M[2]] },
    'Receipt': { '.rc > .c2': [`Bought ${S[0]}`, `Buying ${S[1]}`], '.t-money-home': ['$12,345,678', '$1,284,330', '$0.04'], '.kv span:last-child': ['12,345.678901', '$1,284.30', '$1,284.30', 'Dec 31, 2025, 11:59 PM', 'About 12,345.678901', 'About $1,284.30', C[0]] },
    'Money result': { '.t-body': ['$1,284,330.18 · You can close this.', '$1,284,330.18 is ready to use.', 'Your $1,284,330.18 didn’t move.'] },
    'Button, start to finish': { '.lbl': ['Deposit $1,284,330.18'] },
    'Buttons': { '.b': ['Deposit $1,284,330.18', 'Benachrichtigungseinstellungen', 'Paramètres de confidentialité et de sécurité'] },
    'Dropdown': { '.ddb span': ['Since the cabal started'], '.mi .t-body': ['This week', 'Since the cabal started', 'Dec 31, 2024 to Dec 31, 2025'] },
    'Deposit address': { '.addr span': ['WorstCaseSampleAddress', 'DoNotSendAnyMoneyHereX'] },
  };
  const swaps = []; // [node, nice, worst]
  $$('.board > figure').forEach((f) => { const w = W[f.querySelector('figcaption b').textContent] || {}; for (const [sel, vals] of Object.entries(w)) { if (sel === 'flex') { $$('.alb button', f).slice(0, vals.length).forEach((b, i) => swaps.push([b.style, 'flexGrow', b.style.flexGrow, String(vals[i])])); continue; } $$(sel, f).slice(0, vals.length).forEach((el, i) => { const t = [...el.childNodes].filter((n) => n.nodeType === 3 && n.nodeValue.trim()).at(-1) || el.querySelector('b, span')?.firstChild || el.firstChild; if (t) swaps.push([t, 'nodeValue', t.nodeValue, vals[i]]); }); } });
  const pics = $$('.cabal .face, .cabal .crest').filter((_, i) => i % 4 === 1).map((e) => [e, e.style.backgroundImage]);
  const tones = $$('.end .t-subhead, .statg .t-money-row, .kind .pill:not(.num)').map((e) => [e, ['up', 'down', 'c2'].find((c) => e.classList.contains(c))]).filter(([, c]) => c);
  const set = (worst) => { swaps.forEach(([o, k, a, b]) => { o[k] = worst ? b : a; }); tones.forEach(([e, c]) => { const t = e.textContent.trim(); e.classList.remove('up', 'down', 'c2'); e.classList.add(!worst ? c : t[0] === '+' ? 'up' : t[0] === '−' ? 'down' : 'c2'); }); pics.forEach(([e, bg]) => { e.style.backgroundImage = worst ? 'none' : bg; e.classList.toggle('ltr', worst); const n = e.parentElement.querySelector('.t-headline')?.textContent.trim() || ''; e.textContent = worst ? [...new Intl.Segmenter().segment(n)][0]?.segment.toUpperCase() ?? '' : ''; }); sw.forEach((b) => b.setAttribute('aria-pressed', (b.dataset.setData === 'worst') === worst)); document.documentElement.toggleAttribute('data-worst', worst); const u = new URL(location); worst ? u.searchParams.set('data', 'worst') : u.searchParams.delete('data'); history.replaceState(null, '', u); dispatchEvent(new Event('resize')); };
  sw.forEach((b) => b.addEventListener('click', () => set(b.dataset.setData === 'worst'))); if (new URLSearchParams(location.search).get('data') === 'worst') set(true);
})();
