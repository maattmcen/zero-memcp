# 删除「默认分支」这个概念的完整计划

> 结论先说：`gitstore.DefaultBranch = "zero"` 不是「一个过时的默认值」，
> 它是**一处把分支名当身份的历史错误**，并且它教出了 30 多处同形状的
> 兜底。要删的不是一个常量，是「没人说分支就替他编一条」这个习惯。

## 0. 判据

一条分支只能来自这四件事，按序，前一个说了就轮不到后一个：

1. **地址里写明**：`proj@branch:path`
2. **凭证的挂载点写明**：`MountPoint.Branch`
3. **仓库自己的 HEAD**：`.git/HEAD` → `refs/heads/<branch>`
4. **都没有 → 报错**

没有第五项。没有「配置里的 default_branch」，没有「内置的 zero」，
没有「第一个可写分支」。第 4 条是这次改动的全部价值：**报错优于猜**。

## 1. 现状：兜底的完整清单

### 1.1 全局常量 `gitstore.DefaultBranch = "zero"`（7 处）

| # | 位置 | 现在的行为 | 病灶 |
|---|------|-----------|------|
| A1 | `internal/gitstore/gitstore.go:330` | `const DefaultBranch = "zero"` | 分支名被写成全局身份 |
| A2 | `internal/gitstore/gitstore.go:386` | `InitWith` 新建库时把 HEAD 写成 `refs/heads/zero` | 新库天生指向一条没人要的分支 |
| A3 | `internal/gitstore/smarthttp.go:97` | advertise 收到空 defaultBranch → 常量 | git 协议里广播一个假 symref |
| A4 | `internal/server/mount.go:54` | `NewMount(points, "")` → 常量 | 空挂载点分支被编成 zero |
| A5 | `internal/server/mount.go:99` | `Mount.DefaultBranch()` 空 → 常量 | 上面那条的出口 |
| A6 | `internal/server/server.go:650` | 配置没写 → 常量 | 服务端全局默认值 |
| A7 | `internal/server/acl_verbs.go:232` | `_ = gitstore.DefaultBranch` | 死引用，纯噪声 |

### 1.2 「没人说分支」时的猜测（9 类，约 30 处）

**B1. 地址解析失败就编分支（8 处，最危险）**

`memory.SplitID` 解析不出分支时，直接拿 `s.defaultBranch` 顶上，然后
**用这个编出来的分支去问权限**：

- `internal/server/server.go:2044, 2861, 2993, 3033, 3250`
- `internal/server/srecall.go:213, 327`
- `internal/server/recall_fold.go:240`

这不是「默认值」，是**拿一个凭空的字符串去做授权判定**。地址解析失败
本身就该是错误（索引键坏了 / 调用方传了垃圾），编一条分支只是把错误
藏起来，顺便让权限判定基于一个不存在的分支。

**B2. 仓库没有分支时拿默认分支去问权限（6 处）**

- `internal/server/access.go:140, 148`（`projectWritableFor`）
- `internal/server/remotes.go:840, 848`（`projectVisibleFor`）
- `internal/server/githttp.go:305`（`projectVisibleWithMode`）
- `internal/server/githttp.go:409, 420`（`gitPushAllowedRepo`）

空仓库「至少有一条它能写的分支」这个问题**无法**用一个具体分支名回答。
正确做法是逐条问挂载表（`c.Mount.BranchesOf(project)`），而不是拿
服务端默认分支去问——`githttp.go:400` 的注释已经把这个 bug 写下来了，
但代码里还留着那条错误路径当第一个候选。

**B3. 挂载表内部用 defaultBranch 补全（6 处）**

- `mount.go:166, 200, 243, 265`：`Lookup/LookupPath/BranchWide/rootOf`
  收到空 branch → `m.defaultBranch`
- `mount.go:363`：`ToVirtual` 里 `e.branch == m.defaultBranch && branch == ""`
  的特例
- `mount.go:429`：`ToReal` 把 `*` 挂载项翻成 `m.defaultBranch`

**B4. 写入落点（3 处）**

- `internal/server/writenote.go:528` `planWrite` 起手 `defaultBranch := s.defaultBranch`
- `internal/server/writenote.go:880` `resolveWriteTarget` 落到 `Mount.DefaultBranch()`
- `internal/server/put_verb.go:905` `s.writeTarget(c, s.defaultBranch)`

**B5. 地址解析（1 处，影响面最大）**

- `internal/server/surgery.go:514` `parseBranchAddr`：`def := s.defaultBranch`，
  然后「没写 @branch」和「@ 后面是空的」都填 `def`。
  这个函数有 **19 个调用点**（read/write/erase/put/rule/lock/branch/merge/mv/…），
  等于所有动词共享同一条猜测。

**B6. 身份注入选支（1 处）**

- `internal/server/server.go:1827` `identityTreeFor` 第 3 步：没有 `main`
  就退回 `s.defaultBranch`，第 3.5 步再排序取第一个。**「身份从哪条分支来」
  被三次猜测决定**。

**B7. 地址显示（2 处）**

- `internal/server/semantic.go:987` `addrToVirtualFor`：`br == s.defaultBranch`
  时省掉 `@branch`
- `internal/server/mount.go:344` `ToVirtual`：同上（空挂载表分支）

**B8. 授权 / 管理面（2 处）**

- `internal/server/ui_admin.go:399`：`acl grant` 不填分支 → `s.defaultBranch`
- `internal/server/role.go:300, 358`：`chooseBranch(e.Branch, s.defaultBranch)`
  —— role 条目写 `*` 或空，天花板校验时被编成具体分支

**B9. 展示（3 处）**

- `internal/server/surgery.go:186`：`branch ls` 用 `name == s.defaultBranch`
  打 `*` 标记
- `internal/server/server.go:1413`：工具描述里印 `s.defaultBranch`
- `internal/server/ui_admin.go:51` / `ui_settings_api.go:104, 127`

### 1.3 引导流程里写死的 `"main"`（3 处，性质不同）

- `cmd/zero-memcp/serve.go:163` `setupBranch = "main"`
- `internal/server/server.go:517` 空 `SetupBranch` → `"main"`
- `internal/config/setup.go:171` 空 `DefaultBranch` → `"main"`（写进生成的配置）

这三处**不是兜底**：引导流程必须给用户一份写死 `default_branch = "main"`
的配置。但如果 §2 把字段删了，这三处要一起删——引导不再问「默认分支叫什么」，
因为不该有这个东西。

### 1.4 配置面

- `internal/config/config.go:723` `knownKeys["server"]` 含 `default_branch`
- `internal/config/config.go:817` 解析 `f.Server.DefaultBranch`
- `internal/config/config.go` `Server` 结构体的 `DefaultBranch` 字段
- `internal/server/ui_settings.go:47` UI 可编辑键
- `internal/server/ui_settings_api.go:293` 写回
- `pkg/zeromem/core.go:32` `Options.DefaultBranch`
- `internal/server/static/app.js:1029` 概览页显示

### 1.5 文档与注释里把 `zero` 当默认分支讲的（5 处）

- `gitstore.go:337`、`blockio.go:196`、`server.go:512`、`serve.go:162`、
  `mount.go:22`（示例里 `branch:"zero"`）

这些注释记录的是**同一个 bug 的历次踩坑**，删代码时要一并重写，
否则注释会指向不存在的常量。

### 1.6 测试（14 文件，21 处）

`semantic_*` 6 个文件用 `DefaultBranch: "main.record"`；
`server_test.go:362,595`、`weight_e2e_test.go:43`、`core_test.go:55` 用 `"zero"`；
`mount_test.go:102,126`、`perm_matrix_test.go:351`、`ui_grant_test.go:34`
把 `"zero"` 当 NewMount 的第二参数。

## 2. 目标形态

### 2.1 新仓库的 HEAD：git 的 unborn 语义

`git init` 从不写「HEAD 指向一条已存在的分支」，它写
`ref: refs/heads/main`——**指向一条还不存在的分支**。那是 unborn HEAD：
第一次提交到 `main` 时它自动成为真的。

我们照抄这个语义，但**不写死名字**：`InitWith` 收到的分支名由调用方给，
给不出来就写 `ref: refs/heads/HEAD-UNBORN` 这种一看就知道「还没定」的值，
第一次写入时由写入路径把它改成真正的分支名。

- `gitstore.Init(path)` → `InitWith(path, nil, nil, "")`，HEAD 留空
- `gitstore.InitOnBranch(path, branch)` 给需要指定的调用方
- `Repo.HeadBranch()` 读到 `HEAD-UNBORN` 或读不到 → 返回 `""`（不是报错）

### 2.2 分支解析只有一个入口

新增 `internal/server/branch.go`：

```go
// branchOf 返回 (project) 的分支，按 §0 的顺序，最后一个都没有就报错。
func (s *Server) branchOf(project, explicit string) (string, error)
```

- `explicit != ""` → 用它（并校验它真的存在，或这是该项目的首次写入）
- 否则 `repo.HeadBranch()`
- 否则 `error: project %q has no HEAD branch and no @branch was given; say which branch (proj@branch:path)`

所有动词、所有权限判定都走它。`parseBranchAddr` 不再有 `def`。

### 2.3 空分支不再是「填一个」而是「全部分支」

挂载表里 `branch == ""` 的语义改成 `"*"`（这条项目所有分支），
不再编一个具体名字。`Mount` 删掉 `defaultBranch` 字段和
`Mount.DefaultBranch()`。于是：

- `Lookup/LookupPath/BranchWide/rootOf` 收到空 branch → 与 `*` 同样处理
- `ToVirtual` 空 branch → 不写 `@branch`（本来就是「不限分支」）
- `ToReal` 遇到 `*` 挂载项 → 报错（虚拟路径不带分支时无法确定真实分支，
  必须由调用方给）

### 2.4 权限判定不接受猜出来的分支

B1 的 8 处统一改成：`memory.SplitID` 失败 → **跳过这条命中并记日志**，
不拿任何分支去问权限。理由：索引键坏了不是权限问题，编一条分支去问
只会让「坏键」伪装成「有权/无权」。

B2 的 6 处统一改成：空仓库 → 逐条问 `c.Mount.BranchesOf(project)`，
一条都问不出来就 `false`（不是「拿默认分支问一次」）。

### 2.5 配置面全删

- 删 `Server.DefaultBranch` 字段、`knownKeys` 里的键、解析代码
- 删 `Options.DefaultBranch`
- 删 UI 设置项、概览页那一行
- 删 `SetupBranch` / `Setup.DefaultBranch`
- `config.Validate` 遇到 `default_branch` 键 → 明确报错
  「default_branch 已被删除：分支来自地址、凭证挂载点或仓库 HEAD，
  三者都没有时会报错，而不是替你选一条」

## 3. 执行顺序（每步都能独立编译、独立测试）

| 步 | 内容 | 文件数 | 风险 |
|----|------|--------|------|
| **S1** | `gitstore` 去常量：`InitWith` 加分支参数、HEAD unborn、删 `DefaultBranch`、`smarthttp` 空参数报错 | 3 + 4 测试 | 低（gitstore 自洽） |
| **S2** | `Mount` 去 `defaultBranch`：空 branch ≡ `*`、删 `Mount.DefaultBranch()` | 2 + 4 测试 | 中（挂载语义变化） |
| **S3** | 新增 `branchOf`，改 `parseBranchAddr` 去掉 `def`，19 个调用点补错 | 4 + 6 测试 | **高**（所有动词） |
| **S4** | B1 八处：解析失败跳过而非编分支 | 3 | 低 |
| **S5** | B2 六处：空仓库逐条问挂载表 | 3 | 低 |
| **S6** | B4/B6/B7/B8/B9 剩余猜测点 | 8 | 中 |
| **S7** | 配置面删除 + UI + 引导流程 | 8 + 2 测试 | 中 |
| **S8** | 注释与文档重写（§1.5） | 5 | 低 |

每步结束跑 `go build ./... && go vet ./... && go test ./internal/<pkg>/`，
S8 之后跑全量 `go test ./...`。

## 4. 回滚

S1–S8 全部在一条分支上、**每步一个 commit**。回滚粒度 = 一步。
S3 是唯一需要整体回滚的（19 个调用点），所以它单独成一个 commit，
不夹带任何其它改动。

## 5. 兼容性影响（必须让用户知道）

1. **老配置里的 `default_branch` 会被拒**。生产 `zero-memcp.toml`
   与 `import.toml` 都没写这个键（已核实），所以实际不受影响；
   但 example.toml 的用户会撞上。→ `config.Validate` 报错要给出
   「删掉这一行即可」的明确指引。
2. **不带 `@branch` 的地址会开始报错**（当仓库 HEAD 也读不到时）。
   现有数据的 HEAD 都正常（`data` zero→main、weft→zero；`data.new`
   zero→dev、weft→main），所以不会立刻炸；`data.new/zero.git` 的 HEAD
   本来就是错的（→dev），这次切换顺手改成 main。
3. **空挂载点分支从「zero」变成「所有分支」**。当前生产实例**没有**
   `[[listen]]` 挂载声明，现存有效凭证数 0，所以无实际影响。
4. **`git clone` 的 symref**：`AdvertiseRefsFiltered` 不再广播
   `symref=HEAD:refs/heads/zero`。客户端 clone 后 HEAD 会指到它
   实际拉下来的第一条分支——比指一条不存在的 zero 更诚实。

## 6. 不做什么

- 不重写历史（`weft@main` 里的 `probe/lat-*.md` 留着）
- 不动 `weft@lockfix-probe-done`（切库时自然消失）
- 不建索引（用户已定调）
- 不改 client / dsh / npm（它们没有这个字段，已核实）

## 7. 验收

- [ ] `grep -rn '"zero"' --include=*.go internal/ cmd/ pkg/ | grep -v _test` 只剩注释
- [ ] `grep -rn "gitstore.DefaultBranch\|\.DefaultBranch" --include=*.go .` 为空
- [ ] `grep -rn "default_branch" --include=*.go .` 只剩 Validate 的拒绝逻辑
- [ ] `grep -rn "s.defaultBranch" --include=*.go .` 为空
- [ ] `go build ./... && go vet ./... && go test ./...` 全绿
- [ ] 起一个实例，`put` 一个不带 `@branch` 的地址到空仓库 → 明确报错，
      而不是写进 `zero`
- [ ] `headbranch_test.go` 的断言（输出不含 `@zero`）仍然通过
