import re,glob,os,sys
d=sys.argv[1]
tables={}  # name -> [file, create body, [alters], [indexes]]
for f in sorted(glob.glob(d+'/*.sql')):
    b=os.path.basename(f)[:14]
    sql=re.sub(r'--[^\n]*','',open(f).read())
    for st in re.split(r';\s*\n',sql):
        s=st.strip()
        m=re.match(r'CREATE TABLE (?:IF NOT EXISTS )?"?(?:public\.)?"?(\w+)"?\s*\((.*)\)\s*$',s,re.S|re.I)
        if m: tables[m.group(1)]=[b,m.group(2),[],[]]; continue
        m=re.match(r'DROP TABLE (?:IF EXISTS )?([\w", .]+?)\s*(?:CASCADE)?$',s,re.I)
        if m:
            for t in m.group(1).split(','):
                tables.pop(t.strip().strip('"').replace('public.',''),None)
            continue
        m=re.match(r'ALTER TABLE (?:IF EXISTS )?"?(?:public\.)?"?(\w+)"? RENAME TO "?(\w+)"?',s,re.I)
        if m and m.group(1) in tables: tables[m.group(2)]=tables.pop(m.group(1)); continue
        m=re.match(r'ALTER TABLE (?:IF EXISTS )?(?:ONLY )?"?(?:public\.)?"?(\w+)"?\s+(.*)',s,re.S|re.I)
        if m and m.group(1) in tables: tables[m.group(1)][2].append(b+' '+' '.join(m.group(2).split())); continue
        m=re.match(r'CREATE (?:UNIQUE )?INDEX.*? ON (?:ONLY )?"?(?:public\.)?"?(\w+)"?\s*(.*)',s,re.S|re.I)
        if m and m.group(1) in tables: tables[m.group(1)][3].append(' '.join(s.split())[:200])
want=sys.argv[2:] or sorted(tables)
for t in want:
    if t not in tables: print('MISSING',t); continue
    f,body,alt,idx=tables[t]
    print('=== %s (%s)'%(t,f))
    print('\n'.join('  '+l.strip() for l in body.strip().splitlines() if l.strip()))
    for a in alt: print('  ALTER', a[:400])
    for i in idx: print('  IDX', i)
