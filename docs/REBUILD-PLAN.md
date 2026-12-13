# 老库重建：最终落盘方案

> 一次性导入的完整方案。数据只有一份，这份文档必须能让人在不看对话记录的情况下重跑。
>
> 最后更新：2026-12-13

## 一、目标形状

```
BlackEggAI/zero@<分支>/
├─ sessions/                                      ← 对话，服务端强制前缀
│  └─ <会话id>/<YYYY-MM-DD>/<NNN>/<HHMMSS.微秒-3060>/
│       q.md  a.md  src.md  t/001.md  t/002.md …
└─ skills/                                        ← 不是对话的一切
   └─ <树名>/<YYYY-MM-DD>/<NNN>/<HHMMSS.微秒-N-3060>.md
```

三分支：

| 分支 | 内容 |
|---|---|
| `BlackEggAI/zero@chat` | 对话 + 人设/随笔 |
| `BlackEggAI/zero@record` | 老问答、主记录、review/rule |
| `BlackEggAI/zero@dev` | 开发会话、entries/bench |
| `BlackEggAI/weft@record` | 纬的记录 |
| `BlackEggAI/weft@main` | 纬的人设 |

关键约束（服务端行为，不是选择）：

- `sessions/` 由 writenote.go 硬编码（`path = "sessions/" + sess + …`）
- 轮次 id = `%s.%06d-%s`（时刻.微秒-endpoint），带 `--at` 时**不含**序号
- 单片戳 = `%s.%06d-%d-%s.md`（含 writeSeq）
- 槽 = 当天第几个 10 分钟（`DefaultSpan = 10m`，000–143）
- 树名不能带日期（服务端会拒）
- session 名只能是 `[A-Za-z0-9._-]`

## 二、源目录与真实规模

扫描根 `/c/tmp/scan/`：

| 目录 | 内容 | 文件数 |
|---|---|---|
| `chat/sessions/` | main.chat 会话（582 个会话） | 35,993 |
| `chatall/` | 老 main.chat 全树（含 `record/` `thought/` `sessions/` 等） | 59,043 |
| `rec/` | main.record（48 会话 + 松散） | 6,945 |
| `dev/` | main.dev（4 会话 + 松散） | 1,540 |
| `weft/` | weft main.record | 9,039 |
| `old/` | 原始完整树（qa/thought/ref/msg/doc/notes） | 57,272 |
| `live/thought/` | old/thought 完全副本 | 34,381 |

### 全库唯一内容 90,062（内容哈希去重）

各目录重叠情况：

- `live/thought` 是 `old/thought` 的完全副本 → **全丢**
- `chat/sessions/*/thought/` 7,200 片全部包含在 `old/thought` 里
- `old/thought` 34,381 是全集；`chatall/thought` 只有 16,665（残缺副本，含 3,866 个 ref 空指针）

## 三、导入批次

> 下表是 **全局去重 + 逐文件核实后的最终数字**。
> 生成：`docs/rebuild/final2.py`；明细 `docs/rebuild/final.tsv`；
> 残留名单 `docs/rebuild/junk.tsv`；松散转片 `docs/rebuild/piece_extra.tsv`。
> 所有批次一次性对撞，不是逐批估算。

### 轮次批（进 `sessions/`）

| # | 源 | 目标 | 文件 | 说明 |
|---|---|---|---|---|
| ① | `chat/sessions` | `zero@chat` | 35,993 | 10,990 轮 / 582 会话 |
| ② | `chatall/record` 轮次目录 | `zero@chat` | 2,860 | 1,430 轮，QQ 群聊 |
| ③ | `rec/sessions` | `zero@record` | 6,896 | 1,271 轮 |
| ④ | `dev/sessions` | `zero@dev` | 1,123 | 360 轮 |
| ⑤ | `weft` (main.record) | `weft@record` | 9,031 | 9,039 去残留 8 |
| ⑤b | `weftmain` 根散片 | `weft@main` | 11 | |
| ⑦ | `old/qa` | `zero@record` | 9,062 | 篇 → 轮次 |
| | | **小计** | **64,976** | |

### 思维链批（补已有轮次的 `t/`）

| # | 源 | 目标 | 片 | 说明 |
|---|---|---|---|---|
| ⑧ | `old/thought` | `zero@chat` | 15,272 | 全集 34,381，槽内已有 19,109 |
| ⑧b | `rec/thought` + `dev/thought` + 松散里带 `# Reasoning` 的 109 件 | `zero@record` / `zero@dev` | 124 | |
| | | **小计** | **15,396** | |

⑧ 的判据是 **按槽去重**（同一 `(日期, 槽)` 内内容已存在于 `t/` 就跳过），
不是全局按内容去重 —— 同一段思维链出现在两个轮次里是合法的。

### 随笔批（进 `skills/`）

| # | 源 | 目标 | 件 | 说明 |
|---|---|---|---|---|
| ⑩ | `chatall` 松散 | `zero@chat` | 478 | record 240 / ops 73 / fact 48 / notes 42 / … |
| ⑨ | `old/{doc,notes}` | `zero@chat` | 1,496 | 去 918 重轮次 + 433 重随笔 + 20 残留 |
| ⑫ | `dev` 松散 | `zero@dev` | 23 | 109 件 `# Reasoning` 已转片 |
| ⑪ | `rec` 松散 | `zero@record` | 5 | review 3 / rule 1 / record 1 |
| ⑥ | `weftmain` 人设 | `weft@main` | 3 | `me/SKILL.md` + `me/skills/01-weft/{SKILL,01-craft}.md`（16 个 lat 探针已丢）|
| | | **小计** | **2,005** | |

### ⑬ 资产表 → zero@chat

46 条进 `skills/ops/`，走 `apply`（显式落文件，不是流水）。

### 合计

```
轮次件   64,976
思维链片 15,396
随笔      2,005
───────────────
保留     82,377 文件
```

### 数据修正（与源结构不一致，导入时必须处理）

**① `.md` 目录（怪路径）**：旧服务端把 `put` 的第一段当树名，写者传了 `qqmcp-setup-2026-11-11.md`
这种带 `.md` 的段，于是文件名变成了目录名。共 10 个，内容真实，树名归一：

```
chatall/qqmcp-setup-2026-11-11.md/2026-11-11/062/…       → tree=record
chatall/qqmcp-e2e-verified-2026-11-11.md/…              → tree=record
chatall/qqmcp-wake-verified-2026-11-11.md/…             → tree=record
chatall/zero-memcp-wake-snippet-path.md/…               → tree=record
chatall/scope-probe.md/…                                → tree=record
chatall/dogfood/dogfood-1796788045.md/… ×3              → tree=dogfood
weft/qqmcp-status-2026-11-11.md/…                       → tree=record
weft/2026-11-26/112916.-1-laptop.md/…                   → tree=record
```

**② ⑤ weft 没有轮次目录**：9,039 件全是平铺文件（`weft/thought/…`、`weft/record/…`、根散片），
「2,723 轮」是导入器按 frontmatter 的 `session` + 时刻**分组**出来的，不是源结构。
其中 2,384 件文件名带 `-import`（旧导入污染），不影响导入（新 id 由服务端按时刻重生）。

**③ ⑫ 里混了思维链**：`dev/record/*.md` 有 109 件以 `# Reasoning` 开头，已从随笔移到片批（⑧b）。

## 四、丢弃清单

### 4.1 副本与空指针（100,672）

| 内容 | 数量 | 原因 |
|---|---|---|
| `chatall/sessions` | 35,993 | 与 `chat/sessions` 同一份（① 的来源）|
| `live/thought` | 34,381 | `old/thought` 完全副本 |
| `chatall/thought` | 16,665 | 残片，内容已在 `old/thought` 里 |
| `old/ref` | 6,623 | `ref:` 空指针，目标全不存在 |
| `old/msg` | 4,578 | inbox 原始消息，每条一篇（用户裁定：全丢）|
| `chatall/unclassified` | 2,432 | 全 ref 空指针 |

### 4.2 测试残留（57，逐文件核实）

判据：只在**松散文件**里查（轮次文件一律不动——`q.md`="继续" 也是真实轮次）；
内容必须是裸标签/无句子的短探针，或位于探针目录。全表 `docs/rebuild/junk.tsv`。

| 批 | 数 | 例 |
|---|---|---|
| ⑤ weft 根 | 8 | `final-1795372009`、`rt2-1795367116`、`live2-1795368906` |
| ⑥ weftmain/probe | 15 | `probe15 10:38:21`、`probe2 09:39:22` |
| ⑨ old/doc | 20 | `e2e 唤醒验证`、`probe-event 第五条`、`colon form probe` |
| ⑩ chatall | 12 | `v18 probe 测完即删`、`perm-test-可删`、`# probe 块（可删）` |
| ⑫ dev | 2 | `dev/qa/smoke-1794695014.md`、`dev/selftest/roundtrip.md` |

**故意保留的**（虽然名字像探针，但内容是结论/证据）：

```
weft/probe-cold-backup-20261124.md      「这是一条写入冷备份的探针。冷备份不建索引，但 Git 仓库里必须有它。」
weft/probe-cold-backup-…-v2.md          「冷备份闭环验证：索引彻底静止，Git 正常同步」
weft/probe-cold-backup-…-v3.md          「增量验证：这一条应该以 appl=1 到达 rock64，不重发整树」
weft/probe-diff-rootcause.md            「树到树差分根治整树重发：18,446 篇里只发变化的几篇」
dev/entries/w13-loop-*.md（67）          自举循环实验产物，对话里明确引用过（「转录产物在
                                       zero@main.dev:entries/w13-loop-1794657103.md 且数字对得上」）
weftmain/2026-11-27/*.md                技术笔记（v0.2.12 启动 42 分钟→84 秒、容器部署事实）
weftmain/2026-11-28/115812*.md          「90 秒的根因是内容树重建」
weftmain/2026-12-01/009/*.md            「冷数据治理方案」
weft/rt2,3,4.md 里 **只有** 那 3 个文件被丢；weft/thought 里引用它们的推理全部保留
```

## 五、session 命名规则

| 来源 | 规则 | 例 |
|---|---|---|
| uuid 原样 | `[A-Za-z0-9._-]` | `01a1c790-ba96-7565-b9a1-9708f65b7ac5` |
| 子代理 | `sub%3A<uuid>` / `sub:<uuid>` → `sub-<uuid>` | `sub-01a1df6e-…` |
| QQ 私聊 | `qq-private-<号>` | `qq-private-254203716` |
| QQ 群 | `qq-group-<号>` | `qq-group-638296638` |
| 贴吧 | `tieba-thread-<id>` | `tieba-thread-11224703136` |
| 贴吧巡视 | `tieba-patrol` | — |
| 无来源 | `blackbox` | — |

### ② `chatall/record` 的 1,430 轮（QQ 群聊）

`q.md` 带 zeroncall 信封：

```markdown
<!-- zeroncall
type: message
source: qq
chat: group:638296638
from: 3086659203
name: 小豆泥
id: 1872620175
-->
```

按 `chat:` 值映射：

| 数量 | session |
|---|---|
| 530 | `qq-private-254203716` |
| 302 | `qq-group-1136214099` |
| 258 | **无信封** ← 按时间最近会话归 |
| 153 | `qq-group-638296638` |
| 127 | `qq-group-1090282018` |
| 37 | `tieba-thread-11224703136` |
| 5 | `tieba-thread-11223143112` |
| 2 | `qq-group-1137409203` |
| 2 | `tieba-thread-11206315434` |
| 1 | `qq-group-215902473` |
| 1 | `tieba-thread-11206914796` |
| 1 | `at:325044198144`（异常值）|

无信封的 258 轮：`q.md` 是纯文本（`路径验证`、`列出你当前可用的 skill 名称…`）。
此前测得行索引 + 时间最近会话命中 1,390/1,430，中位时间差 3 秒。

另有 **500 篇松散 `chatall/record`**（不是轮次目录，如 `record/2026-11-11/045/073925-38-3060.md`
="收件线通了"）—— 它们已算在 ⑩ 的 `record=240` 里（其余与轮次重复）。

### ⑦ `old/qa` 的 9,062 篇

两种格式：

- `**问**：… **答**：…` — 8,074 篇（11-03 → 12-05）
- `## User / ## Assistant` — 988 篇（10-24 → 11-01）

session 归属：

| 类别 | 篇数 | session |
|---|---|---|
| `chat:` 信封 | 5,641 | 按值映射（55 个会话）|
| 真对话，pi 会话能匹配 | 459 | 匹配到的 pi 会话（68 个）|
| `## User` 有 blackbox frontmatter | 475 | 32 个真会话 id |
| 外部回调（提不出来源） | 444 | `blackbox` |
| 子代理/定时任务 | 366 | `blackbox` |
| 真对话，哪都找不到 | 1,677 | `blackbox` |

时刻规则：文件名是内容哈希（`011f997944518597.md`），**时刻取槽起点**（槽 076 → 12:40:00）。

### ⑧ `old/thought` 的归并

```
槽内已有  19,109 片（已随 ① 导入）
需补      15,272 片
```

三级归并判据（优先序）：

1. **文本**：`> Asked:` 引文归一化后匹配已有 `q.md`
2. **坐标**：片的槽内有轮次 → 按微秒并入最近轮次
3. **时间最近会话**：中位差 3 秒

## 六、执行顺序

```
① chat/sessions       → zero@chat      64,984 文件里的 35,993
② chatall/record      → zero@chat      QQ 群聊轮次，需 session 归属
③ rec/sessions        → zero@record
④ dev/sessions        → zero@dev
⑤ weft                → weft@record
⑤b weftmain 根散片    → weft@main
⑥ weftmain 人设       → weft@main
⑦ old/qa              → zero@record   需新导入器
⑧ old/thought         → zero@chat     需新导入器（补 t/）
⑧b rec+dev/thought    → record/dev
⑨ old/{doc,notes}     → zero@chat
⑩ chatall 松散        → zero@chat
⑪ rec 松散            → zero@record
⑫ dev 松散            → zero@dev
⑬ 资产表              → zero@chat
```

**顺序要点**：① 必须最先（⑧ 要按槽查它是否已含）；⑧/⑧b 必须在 ① 之后。其余无关顺序。

## 六之二、测试残留的核实过程

不能看文件名就删。核实方法：

1. **先排轮次**：只在松散文件里查。`q.md`="继续"、"在吗" 是真实轮次，一条不动。
2. **看内容**：裸标签（`x`、`probe15 10:38:21`、`rt2-1795367116`）才可疑；有句子结构的不算。
3. **看 frontmatter session**：`probe-sess-1` / `evil-sess-1` / `ref-probe` / `adapt-sess-1` / `ref-src-sess` 是自述的探针会话。
4. **全文搜索是否被引用**：一次遍历全库建索引，查每个候选的内容串。
5. **名字像探针但内容是结论的要留**（见 4.2 末尾的表）。

实际查出的反面例：

```
dev/entries/w13-loop-*.md（67）  名字像循环测试，实际是自举实验产物，
                              对话里引用了具体文件（w13-loop-1794657103），数字对得上 → 保留
weft/probe-cold-backup-*.md      名字带 probe，实际是冷备份闭环验证的结论 → 保留
weftmain/2026-11-27/*.md         内容为 v0.2.12 启动从 42 分钟降到 84 秒的根因分析 → 保留
weft/rt2.md 等 8 个              内容只有 `rt2-1795367116`，但其推理（“rt2.md IS there now，
                               但 rt3.md 缺失”）在 weft/thought 里保留 → 探针本体可丢
```

初版判据写错过一次：把 `q.md`="继续" 当空片，一口气误判 211 个。教训：
**先按“是不是轮次的一部分”一刀切开**，再在松散文件里查内容。

## 七、导入实例

```
data    C:/Users/anonymous/.zero-memcp/data.new
配置    data.new/import.toml
  endpoint = "3060"        ← 必须与正式库一致
  enforce_auth = false     ← 只监听 127.0.0.1
  [index] enabled = false  ← 导入期间关索引，导完再开
  [commit] interval = "1s"
启动    /c/tmp/zero-memcp-new.exe serve -config data.new/import.toml -listen 127.0.0.1:1731
```

**导入期间索引关闭**（用户要求：先确认结构对了再开索引，免得浪费时间）。

## 八、工具

### 现成

```bash
node tools/import-old.mjs zero-sessions <目录> --branch X --endpoint http://127.0.0.1:1731
node tools/import-old.mjs weft-records <目录> --branch X --endpoint ...
node tools/import-old.mjs loose <目录> --branch X --trees a,b,c --endpoint ...
```

`loose` 已改：文件名是内容哈希时取槽起点当 `--at`。

### 需要新写

1. **`old-qa`**：`qa/<date>/<slot>/<hash>.md` → 一轮
   - 解析 `**问**：…**答**：…` 或 `## User / ## Assistant`
   - session 从 `chat:` 信封 / pi 会话匹配 / `blackbox`
   - `--at` = 槽起点

2. **`thought-merge`**：27,181 片按 `> Asked:` 匹配追加到已有轮次 `t/`
   - 匹配不上就按时间最近会话归入 / 新建轮

3. **`chatall-record`**：1,430 轮，session 从 `chat:` 信封取，无信封的按时间归

## 九、校验

每批导完对账：

```
轮次数  == 源轮次目录数
片数    == 源 .md 数
会话数  == 源 session 目录数
```

对账命令：

```bash
git -C data.new/repos/BlackEggAI/zero.git ls-tree -r --name-only <branch> \
  | grep -c '/q\.md$'          # 有 q 的轮次
git -C ... | grep -c '^sessions/' | ...
```

## 十、待办

- [ ] 写 `old-qa` 导入器
- [ ] 写 `thought-merge` 导入器
- [ ] 写 `chatall-record` 导入器
- [ ] 按 ①→⑬ 顺序执行
- [ ] 对账
- [ ] 开索引重跑
- [ ] 切换正式库（rename `data` → `data.old`，`data.new` → `data`）
