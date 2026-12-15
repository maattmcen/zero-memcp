package server

import (
	"strings"
	"testing"

	"github.com/open-mcp-ai/zero-memcp/internal/memory"
)

// 轮次落在**树名**下面，服务端不认任何顶层命名空间。
//
// 早先这里是 `sessions/<会话id>/<日期>/<槽>/<轮次id>/…`：顶层目录名写死在
// 服务端，调用方想换个地方放就落不进去（`recordScope = proj@br:sessions_tmp`
// 被无视）。现在顶层就是调用方给的树名，不给就是日期在根上。
func TestRoundLandsUnderTheNamedTree(t *testing.T) {
	s, _ := newTestServer(t, "")
	c := Caller{User: "zero", Root: true}
	at := "2026-11-11T11:30:32.322562+08:00"

	if _, err := s.execTermVars("put daily@main:notes --at "+at+" --as q.md $TEXT",
		map[string]string{"TEXT": "问题"}, nil, Viewer{}, c); err != nil {
		t.Fatalf("put into tree: %v", err)
	}
	// 不给树名：日期就在根上，没有任何命名空间。
	if _, err := s.execTermVars("put daily@main --at "+at+" --as a.md $TEXT",
		map[string]string{"TEXT": "没有树名的回答"}, nil, Viewer{}, c); err != nil {
		t.Fatalf("put without tree: %v", err)
	}

	repo, err := s.projects.Get("daily")
	if err != nil {
		t.Fatal(err)
	}
	entries, err := repo.List("main")
	if err != nil {
		t.Fatal(err)
	}
	var inTree, atRoot []string
	for _, e := range entries {
		switch {
		case strings.HasPrefix(e.Path, "notes/"):
			if strings.HasSuffix(e.Path, "/src.md") {
				continue // 轮次出处旁挂，不是记忆
			}
			inTree = append(inTree, e.Path)
		case strings.HasSuffix(e.Path, "/a.md"):
			atRoot = append(atRoot, e.Path)
		}
	}
	if len(inTree) != 1 {
		t.Fatalf("树里应有一条，实际 %v", inTree)
	}
	if !strings.HasPrefix(inTree[0], "notes/2026-11-11/") {
		t.Errorf("树名后面紧跟日期，实际 %q", inTree[0])
	}
	if len(atRoot) != 1 {
		t.Fatalf("根上应有一条，实际 %v", atRoot)
	}
	if !strings.HasPrefix(atRoot[0], "2026-11-11/") {
		t.Errorf("没有树名时日期就在根上，实际 %q", atRoot[0])
	}
	// 服务端不再造任何命名空间目录。
	for _, e := range entries {
		if strings.HasPrefix(e.Path, "sessions/") {
			t.Errorf("服务端不该再造 sessions/ 顶层：%q", e.Path)
		}
	}
}

func TestRoundPathStillMatchesScopedRecall(t *testing.T) {
	s, _ := newTestServer(t, "")
	c := Caller{User: "zero", Root: true}
	at := "2026-11-11T11:30:32.322562+08:00"
	if _, err := s.execTermVars("put daily@main:notes --at "+at+" --as q.md $TEXT",
		map[string]string{"TEXT": "唯一的验收哨兵串 qzxw"}, nil, Viewer{}, c); err != nil {
		t.Fatalf("put: %v", err)
	}
	waitIndexReady(t, s)

	// 直接打 addrUnderScope：这是 scope 判定的唯一入口，recall / ls /
	// grep 都走它。绕过它去测上层只会掩盖真正的问题。
	addr := ""
	for _, tr := range s.treeList() {
		for _, b := range tr.Blocks {
			if strings.HasSuffix(b.Path, "/q.md") {
				addr = memory.MakeID(b.Project, b.Branch, b.Path)
			}
		}
	}
	if addr == "" {
		t.Fatal("没找到写入的块")
	}
	for _, scope := range []string{"daily@main", "daily@main:notes", "daily@main:notes/2026-11-11"} {
		if !addrUnderScope(addr, scope) {
			t.Errorf("scope %q 应覆盖 %s", scope, addr)
		}
	}
	// 树名之外的东西不该命中：`record` 不是路径上的层。
	if addrUnderScope(addr, "daily@main:record") {
		t.Errorf("scope %q 不该命中 %s", "daily@main:record", addr)
	}
}
