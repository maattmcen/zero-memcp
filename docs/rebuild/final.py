# -*- coding: utf-8 -*-
"""13 批全库去重 —— 唯一真相。"""
import os, re, hashlib, collections, json
ROOT='C:/tmp/scan'; BS=chr(92); OUT='C:/tmp/manifest'
RID=re.compile(r'^\d{6}\.\d+-\d+-\d+$'); DATE=re.compile(r'^\d{4}-\d{2}-\d{2}$'); SLOT=re.compile(r'^\d{3}$')
def files(root):
    for r,ds,fs in os.walk(root):
        for f in fs: yield os.path.join(r,f).replace(BS,'/')
def rel(p): return p[len(ROOT)+1:] if p.startswith(ROOT+'/') else p
def txt(p):
    with open(p,encoding='utf-8',errors='replace') as fh: return fh.read()
def H(p):
    with open(p,'rb') as fh: return hashlib.sha1(fh.read()).hexdigest()
def slotof(p):
    g=p.split('/')
    for i in range(len(g)-1):
        if DATE.match(g[i]) and SLOT.match(g[i+1]): return (g[i],g[i+1])
    return None
def is_junk(t):
    return t.startswith('ref: ') or len(t.strip())<=2

# 批次：(id, 名称, 谓词, 目标分支, 角色)
B=[
 ('①','chat/sessions','chat',  'round', lambda r: r.startswith('chat/sessions/')),
 ('②','chatall/record','chat', 'round', lambda r: r.startswith('chatall/record/') and len(r.split('/'))>=6),
 ('③','rec/sessions','record', 'round', lambda r: r.startswith('rec/sessions/')),
 ('④','dev/sessions','dev',    'round', lambda r: r.startswith('dev/sessions/')),
 ('⑤','weft main.record','weft','round',lambda r: r.startswith('weft/')),
 ('⑤b','weft main 根散片','weft','round',lambda r: r.startswith('weftmain/') and DATE.match(r.split('/')[1])),
 ('⑦','old/qa','record',       'round', lambda r: r.startswith('old/qa/')),
 ('⑧','old/thought','chat',    'piece', lambda r: r.startswith('old/thought/')),
 ('⑧b','rec+dev/thought','record/dev','piece', lambda r: (r.startswith('rec/thought/') or r.startswith('dev/thought/'))),
 ('⑩','chatall 松散','chat',   'loose', lambda r: r.startswith('chatall/') and r.split('/')[1] not in ('sessions','thought','unclassified') and not (r.split('/')[1]=='record' and len(r.split('/'))>=6)),
 ('⑥','weftmain 人设','weft',  'loose', lambda r: r.startswith('weftmain/') and r.split('/')[1] in ('me','probe')),
 ('⑨','old/{doc,notes}','chat','loose', lambda r: r.startswith('old/doc/') or r.startswith('old/notes/')),
 ('⑪','rec 松散','record',     'loose', lambda r: r.startswith('rec/') and r.split('/')[1] not in ('sessions','thought')),
 ('⑫','dev 松散','dev',        'loose', lambda r: r.startswith('dev/') and r.split('/')[1] not in ('sessions','thought')),
]
DROPS=[('old/msg',lambda r:r.startswith('old/msg/')),
       ('old/ref',lambda r:r.startswith('old/ref/')),
       ('chatall/unclassified',lambda r:r.startswith('chatall/unclassified/')),
       ('chatall/thought',lambda r:r.startswith('chatall/thought/')),
       ('chatall/sessions',lambda r:r.startswith('chatall/sessions/')),
       ('live/thought',lambda r:r.startswith('live/'))]

# 分类
buck=collections.OrderedDict((b[0],[]) for b in B); buck['DROP']=[]
dstat=collections.Counter()
for p in files(ROOT):
    if not p.endswith('.md'): continue
    r=rel(p)
    for bid,name,br,role,pred in B:
        if pred(r): buck[bid].append(p); break
    else:
        for name,pred in DROPS:
            if pred(r): buck['DROP'].append(p); dstat[name]+=1; break
        else: dstat['未归类']+=1

# 轮次批：全保留（⑤b 去重）
round_hash=set(); rstat=[]
for bid,name,br,role,pred in B:
    if role!='round': continue
    keep=[];dup=0
    for p in buck[bid]:
        h=H(p)
        if h in round_hash and bid=='⑤b': dup+=1; continue
        round_hash.add(h); keep.append((p,h))
    buck[bid]=keep; rstat.append((bid,name,br,len(keep),dup))

# 槽内 t/ 索引（供 ⑧）
tidx=collections.defaultdict(set)
for bid,name,br,role,pred in B:
    if role!='round': continue
    for p,h in buck[bid]:
        r=rel(p); g=p.split('/')
        if not ('thought' in r.split('/') or ('t' in g and g.index('t')>0 and RID.match(g[g.index('t')-1]))): continue
        s=slotof(p)
        if s: tidx[s].add(h)

# ⑧：按槽去重
pstat={}
for bid,name,br,role,pred in B:
    if role!='piece': continue
    keep=[];dup=0;junk=0
    for p in buck[bid]:
        if is_junk(txt(p)): junk+=1; continue
        s=slotof(p); h=H(p)
        if s and h in tidx[s]: dup+=1; continue
        keep.append((p,h))
    buck[bid]=keep; pstat[bid]=(name,br,len(keep),dup,junk)

# 随笔批：全局内容去重，顺序即优先级
loose_hash=set(); lstat=[]
for bid,name,br,role,pred in B:
    if role!='loose': continue
    keep=[];dr=0;dl=0;junk=0
    for p in buck[bid]:
        if is_junk(txt(p)): junk+=1; continue
        h=H(p)
        if h in round_hash: dr+=1; continue
        if h in loose_hash: dl+=1; continue
        loose_hash.add(h); keep.append((p,h))
    buck[bid]=keep; lstat.append((bid,name,br,len(keep),dr,dl,junk))

# 输出
L=[]
L.append('批次  源                   目标      轮次件/片/随笔   去重丢弃')
L.append('-'*74)
tr=tl=tp=0
for bid,name,br,n,dup in rstat:
    L.append('%-4s %-20s %-8s %7d 件%s' % (bid,name,br,n,'   (重 %d)'%dup if dup else ''))
    tr+=n
for bid,(name,br,n,dup,junk) in pstat.items():
    L.append('%-4s %-20s %-8s %7d 片   (槽内已有 %d, 垃圾 %d)'%(bid,name,br,n,dup,junk)); tp+=n
for bid,name,br,n,dr,dl,junk in lstat:
    L.append('%-4s %-20s %-8s %7d 件   (重轮次 %d, 重随笔 %d, 垃圾 %d)'%(bid,name,br,n,dr,dl,junk)); tl+=n
    tc=collections.Counter()
    for pp,hh in buck[bid]:
        rr=rel(pp).split('/')
        top = rr[1] if rr[0] in ('chatall','old') else rr[0]
        tc[top]+=1
    L.append('       ' + '  '.join('%s=%d'%(k,v) for k,v in tc.most_common()))
L.append('-'*74)
L.append('轮次件 %d | 思维链片 %d | 随笔 %d' % (tr,tp,tl))
L.append('')
L.append('丢弃:')
for k,v in sorted(dstat.items(),key=lambda x:-x[1]): L.append('  %6d  %s'%(v,k))
L.append('  %6d  合计'%sum(dstat.values()))
s='\n'.join(L); print(s)
open(OUT+'/final.txt','w',encoding='utf-8').write(s+'\n')
with open(OUT+'/final.tsv','w',encoding='utf-8',newline='\n') as fh:
    for bid,name,br,role,pred in B:
        for p,h in buck[bid]: fh.write('%s\t%s\t%s\t%s\n'%(bid,h,br,rel(p)))
print('\n→ C:/tmp/manifest/final.txt / final.tsv')
