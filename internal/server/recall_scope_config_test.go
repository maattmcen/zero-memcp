package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/open-mcp-ai/zero-memcp/internal/auth"
	"github.com/open-mcp-ai/zero-memcp/internal/config"
)

// 分层召回（[[index.scope]]）的三条底线。
//
// 这些测试钉的不是实现细节，是三条**会静默出错**的行为：
//
//  1. 声明顺序就是优先级，窄的写前面；写反了窄 lane 一条都拿不到，
//     而表现只是「分层配了没生效」——不报错。
//  2. dir 前缀必须是子树的边界，`law` 不能匹配 `laws/`。
//  3. weight 0 是「静音这一路」的合法取值，不能被当成「没写」。

func TestIndexScopeMatchesBranchAndDir(t *testing.T) {
	cases := []struct {
		name    string
		scope   config.IndexScope
		project string
		branch  string
		path    string
		want    bool
	}{
		{
			name:    "空 scope 匹配一切",
			scope:   config.IndexScope{Name: "all"},
			project: "zero", branch: "chat", path: "sessions/x/2026-11-11/069/q.md",
			want: true,
		},
		{
			name:    "分支名精确匹配",
			scope:   config.IndexScope{Name: "k", Branch: "main"},
			project: "zero", branch: "main", path: "04-names.md",
			want: true,
		},
		{
			name:    "分支名不匹配 main.chat",
			scope:   config.IndexScope{Name: "k", Branch: "main"},
			project: "zero", branch: "main.chat", path: "x.md",
			want: false,
		},
		{
			name:    "带 @ 时比 project@branch",
			scope:   config.IndexScope{Name: "k", Branch: "zero@main"},
			project: "zero", branch: "main", path: "x.md",
			want: true,
		},
		{
			name:    "带 @ 时不匹配别的项目",
			scope:   config.IndexScope{Name: "k", Branch: "zero@main"},
			project: "weft", branch: "main", path: "x.md",
			want: false,
		},
		{
			name:    "*@main 通配项目",
			scope:   config.IndexScope{Name: "k", Branch: "*@main"},
			project: "weft", branch: "main", path: "x.md",
			want: true,
		},
		{
			name:    "dir 前缀命中",
			scope:   config.IndexScope{Name: "law", Dir: "skills/law/"},
			project: "zero", branch: "main", path: "skills/law/01-x.md",
			want: true,
		},
		{
			name:    "dir 前缀不命中同级同前缀目录",
			scope:   config.IndexScope{Name: "law", Dir: "skills/law/"},
			project: "zero", branch: "main", path: "skills/laws/01-x.md",
			want: false,
		},
		{
			name:    "dir 与 branch 同时生效",
			scope:   config.IndexScope{Name: "k", Branch: "main", Dir: "skills/law/"},
			project: "zero", branch: "chat", path: "skills/law/01-x.md",
			want: false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := c.scope.MatchScope(c.project, c.branch, c.path)
			if got != c.want {
				t.Fatalf("MatchScope(%q, %q, %q) = %v, want %v",
					c.project, c.branch, c.path, got, c.want)
			}
		})
	}
}

// 声明顺序即优先级：窄 lane 必须写在宽 lane 之前。
//
// 写反的后果是静默的——catch-all 把候选池吃光，窄 lane 一条都拿不到。
// 这条测试同时钉住「反过来写会怎样」，让那件事成为已知行为而不是意外。
func TestAssignLanesOrderIsPriority(t *testing.T) {
	lanes := compileLanes([]config.IndexScope{
		{Name: "law", Branch: "main", Dir: "skills/law/", Weight: 1},
		{Name: "all", Weight: 1},
	})
	addrs := []string{
		"zero@main:skills/law/01-names.md",
		"zero@chat:sessions/s/2026-11-11/069/q.md",
		"zero@chat:sessions/s/2026-11-11/069/a.md",
	}
	quota := laneQuota(lanes, 10)
	got := assignLanes(lanes, addrs, quota)

	if len(got[0]) != 1 || got[0][0] != addrs[0] {
		t.Fatalf("law lane 应当只拿到 skills/law/ 那一条，实际 %v", got[0])
	}
	if len(got[1]) != 2 {
		t.Fatalf("all lane 应当拿到剩下两条，实际 %v", got[1])
	}

	// 反过来写：catch-all 在前，窄 lane 一条都拿不到。
	reversed := compileLanes([]config.IndexScope{
		{Name: "all", Weight: 1},
		{Name: "law", Branch: "main", Dir: "skills/law/", Weight: 1},
	})
	gotRev := assignLanes(reversed, addrs, laneQuota(reversed, 10))
	if len(gotRev[0]) != 3 {
		t.Fatalf("catch-all 在前时应当吃掉全部，实际 %v", gotRev[0])
	}
	if len(gotRev[1]) != 0 {
		t.Fatalf("catch-all 在前时窄 lane 应当为空（这是已知行为，不是 bug），实际 %v", gotRev[1])
	}
}

// 没配 [[index.scope]] 时只有一条榜：不替任何库猜「哪条分支算知识」。
//
// 这里曾经断言内置默认是 {knowledge, branch="main"} + {all}。那个默认
// 把一处写死的分支名从代码搬进了配置默认值，症状不变：分支叫 main.record
// 或 trunk 的库，knowledge 那层永远匹配不到，且没有任何提示。
func TestBuiltinScopesAreSingleLane(t *testing.T) {
	scopes := config.BuiltinScopes()
	if len(scopes) != 1 {
		t.Fatalf("未配置时应当只有一条 lane，实际 %d 条: %v", len(scopes), scopes)
	}
	if scopes[0].Name != config.DefaultScopeName {
		t.Fatalf("那一条应当是全量兜底，实际 %q", scopes[0].Name)
	}
	if scopes[0].Branch != "" {
		t.Fatalf("全量兜底不该绑任何分支，实际 %q", scopes[0].Branch)
	}
	if scopes[0].Weight != 1 {
		t.Fatalf("weight 应当是 1，实际 %v", scopes[0].Weight)
	}
}

// weight 0 是「静音这一路」，不能与「没写」混为一谈。
func TestActiveScopesDistinguishesZeroWeight(t *testing.T) {
	c := config.IndexConfig{}
	c.Scopes = []config.IndexScope{
		{Name: "a"}, // 没写 weight -> 1
	}
	got := c.ActiveScopes()
	if got[0].Weight != 1 {
		t.Fatalf("没写 weight 时应当是 1，实际 %v", got[0].Weight)
	}

	// 显式 0（静音这一路）必须保留：用 SetWeight 表达「写了」。
	c2 := config.IndexConfig{}
	silent := config.IndexScope{Name: "silent"}
	silent.SetWeight(0)
	c2.Scopes = []config.IndexScope{silent}
	got2 := c2.ActiveScopes()
	if got2[0].Weight != 0 {
		t.Fatalf("显式 weight 0 应当保留（静音这一路），实际 %v", got2[0].Weight)
	}
}

// 端到端：配了 dir 级 scope 之后，知识层里的子树能与全量分庭抗礼。
//
// 这条是「用配置表达原来只能改代码的事」的验收：law/ 只有一篇，
// 而 chat 上有二十篇同词记录；分层生效时 law/ 那篇必须进前列。
func TestRecallDirScopeNotDrownedOut(t *testing.T) {
	srv, dataDir := setupMountServer(t)
	tok := mintRestricted(t, dataDir, auth.Claims{Sub: "zero", Name: "boss", Cap: "rwx"})

	// 热替换生效中的配置：正是 `config put` 走的那条路。
	// 复制一份而不是原地改：cfgFilePtr 里的对象是共享的，原地改会污染
	// 同一测试进程里其它用例（它们拿到的是同一个指针）。
	cur := srv.cfgFilePtr.Load()
	next := *cur
	next.Index.Scopes = []config.IndexScope{
		{Name: "law", Branch: "main", Dir: "skills/law/", Weight: 1},
		{Name: "all", Weight: 1},
	}
	srv.cfgFilePtr.Store(&next)

	if _, err := callMCPWithVars(t, srv, tok, "write blackegg/me@main/skills/law/01-rule.md -- $B",
		map[string]string{"B": "法条是壬。"}); err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("法条", 40)
	for i := 0; i < 20; i++ {
		if _, err := callMCPWithVars(t, srv, tok, fmt.Sprintf("write blackegg/me@chat/%02d.md -- $B", i),
			map[string]string{"B": body}); err != nil {
			t.Fatal(err)
		}
	}
	for _, br := range []string{"main", "chat"} {
		if _, err := callMCP(t, srv, tok, "commit blackegg/me@"+br); err != nil {
			t.Fatal(err)
		}
	}

	out, err := callMCP(t, srv, tok, "recall 法条")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "01-rule.md") {
		t.Fatalf("law/ 那篇被二十篇同词记录淹掉了——dir 级 scope 没生效。实际：%s", out)
	}
}
