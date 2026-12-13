# -*- coding: utf-8 -*-
"""只在【松散文件】里核实测试残留。轮次文件一律不动。"""
import os, re, collections
ROOT='C:/tmp/scan'; BS=chr(92)
BARE=re.compile(r'^(x|probe\d*|probe|final-\d+|rt\d-\d+|latency-\d+|realtime-probe-\d+|live\d?-\d+)$',re.I)
PROBE_LINE=re.compile(r'^probe\d*\s+\d\d:\d\d:\d\d$|^LATENCY-PROBE|^selftest-roundtrip$',re.I)
SENT=re.compile(r'[。，！？；：、]|吗|吧|呢|的|了')   # 有句子结构就不是裸标签
KW=re.compile(r'探针|probe|e2e|selftest|smoke|roundtrip|nonce|可删',re.I)
KEEP_EXACT={'weft/probe-cold-backup-20261124.md','weft/probe-cold-backup-20261124-v2.md',
            'weft/probe-cold-backup-20261124-v3.md','weft/probe-diff-rootcause.md'}
KEEP_PREFIX=('dev/entries/w13-loop-','weftmain/2026-11-27/','weftmain/2026-11-28/115812.918086','weftmain/2026-12-01/')

# 候选：松散批次 + weft 根散片 + weftmain 根散片/probe
LOOSE={'⑨','⑩','⑪','⑫','⑥'}
cands=[]
for line in open('C:/tmp/manifest/final.tsv',encoding='utf-8'):
    b,h,br,p=line.rstrip('\n').split('\t')
    if b in LOOSE: cands.append((b,p))
    elif b in ('⑤','⑤b'):
        g=p.split('/')
        if len(g)==2 or (len(g)==3 and re.match(r'^\d{4}-\d{2}-\d{2}$',g[1])) or g[1]=='probe':
            cands.append((b,p))

rows=[]
for b,p in cands:
    rel=p
    if rel in KEEP_EXACT or rel.startswith(KEEP_PREFIX): continue
    t=open(ROOT+'/'+rel,encoding='utf-8',errors='replace').read()
    body=t.strip()
    if len(body)<=2: rows.append((b,rel,'空片',body)); continue
    if BARE.match(body) or PROBE_LINE.match(body): rows.append((b,rel,'裸标签',body[:40])); continue
    if len(body)<=80 and KW.search(body) and not SENT.search(body):
        rows.append((b,rel,'短探针无句子',body[:50].replace('\n',' '))); continue
    if re.search(r'/probe/|/selftest/|/smoke',rel) and len(body)<=300:
        rows.append((b,rel,'探针目录',body[:50].replace('\n',' '))); continue

print('候选松散文件 %d 个；核实为残留 %d 个\n'%(len(cands),len(rows)))
c=collections.Counter((x[0],x[2]) for x in rows)
for (b,w),v in sorted(c.items()): print('  %-3s %-14s %4d'%(b,w,v))
print()
print('=== 全部残留 ===')
for b,rel,why,body in rows: print('  %-3s %-56s %-14s %s'%(b,rel,why,body))
open('C:/tmp/manifest/junk.tsv','w',encoding='utf-8',newline='\n').write(
    ''.join('%s\t%s\t%s\t%s\n'%(b,r,w,bd) for b,r,w,bd in rows))
print('\n→ junk.tsv  %d 条'%len(rows))
