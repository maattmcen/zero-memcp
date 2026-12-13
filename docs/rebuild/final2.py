# -*- coding: utf-8 -*-
"""最终清单：去残留 + 松散里的思维链转片 + .md 目录归一。"""
import os, re, collections, hashlib
ROOT='C:/tmp/scan'
junk={}
for line in open('C:/tmp/manifest/junk.tsv',encoding='utf-8'):
    b,r,w,bd=line.rstrip('\n').split('\t'); junk[r]=w

rows=[]
for line in open('C:/tmp/manifest/final.tsv',encoding='utf-8'):
    b,h,br,p=line.rstrip('\n').split('\t')
    rows.append([b,h,br,p])

# .md 目录归一：树名取上一层（若有），否则 record
def fix_tree(p):
    g=p.split('/')
    for i,seg in enumerate(g):
        if seg.endswith('.md') and i<len(g)-1:
            parent = g[i-1] if i>=1 else ''
            ok = parent and parent not in ('chatall','weft','dev','rec','old','live','weftmain') and not re.match(r'^\d{4}-\d{2}-\d{2}$', parent) and not parent.isdigit()
            tree = parent if ok else 'record'
            return tree, '/'.join(g[:i]+g[i+1:]), g[i]
    return None

out=[]; stat=collections.Counter(); fixed=[]
for b,h,br,p in rows:
    if p in junk: stat['残留']+=1; continue
    ft=fix_tree(p)
    if ft: tree,np_,name=ft; fixed.append((p,tree,name)); stat['归一 .md 目录']+=1
    out.append([b,h,br,p])

# 松散批里以 # Reasoning 开头的 → 转片
piece_extra=[]
newout=[]
for b,h,br,p in out:
    if b in ('⑨','⑩','⑪','⑫','⑥'):
        t=open(ROOT+'/'+p,encoding='utf-8',errors='replace').read(400)
        if t.lstrip().startswith('# Reasoning'):
            piece_extra.append((b,p)); stat['松散→片']+=1; continue
    newout.append([b,h,br,p])
out=newout

c=collections.Counter(x[0] for x in out)
c['⑧b'] += len(piece_extra)
print('=== 最终批次 ===')
NAME={'①':'chat/sessions','②':'chatall/record 轮次','③':'rec/sessions','④':'dev/sessions',
 '⑤':'weft main.record','⑤b':'weftmain 根散片','⑥':'weftmain 人设','⑦':'old/qa',
 '⑧':'old/thought','⑧b':'rec+dev/thought','⑨':'old/{doc,notes}','⑩':'chatall 松散',
 '⑪':'rec 松散','⑫':'dev 松散'}
tot=0
for b in ['①','②','③','④','⑤','⑤b','⑦','⑧','⑧b','⑥','⑨','⑩','⑪','⑫']:
    if c[b]: print('  %-4s %-22s %6d'%(b,NAME[b],c[b])); tot+=c[b]
print('  %-4s %-22s %6d'%('','合计',tot))
print()
print('=== 调整 ===')
for k,v in stat.items(): print('  %-14s %4d'%(k,v))
print()
print('=== .md 目录归一（%d）==='%len(fixed))
for p,tree,name in fixed: print('  %-58s → tree=%s  (原名 %s)'%(p[:58],tree,name))
print()
print('=== 松散→片（%d）==='%len(piece_extra))
for b,p in piece_extra[:12]: print('  %-3s %s'%(b,p))
print()
open('C:/tmp/manifest/final2.tsv','w',encoding='utf-8',newline='\n').write(
    ''.join('%s\t%s\t%s\t%s\n'%(b,h,br,p) for b,h,br,p in out))
print('→ final2.tsv  %d 行 (+%d 片)'%(len(out),len(piece_extra)))
with open('C:/tmp/manifest/piece_extra.tsv','w',encoding='utf-8',newline=chr(10)) as fh:
    for b,p in piece_extra: fh.write('%s	%s' % (b,p) + chr(10))
