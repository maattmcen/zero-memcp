package server

import (
	"strings"
	"testing"

	"github.com/open-mcp-ai/zero-memcp/internal/auth"
)

// branch <project> <new> 的语义是「用新名字分叉」，目标已存在时必须拒绝：
// Fork 无条件覆盖 refs/heads/<new>，会静默盖掉已存在分支的内容。
func TestW14BranchDoesNotOverwriteExisting(t *testing.T) {
	srv, dataDir := setupMountServer(t)
	tok := mintRestricted(t, dataDir, auth.Claims{Sub: "zero", Name: "boss", Cap: "rwx"})
	must := func(cmd string) {
		t.Helper()
		if _, e := callMCP(t, srv, tok, cmd); e != nil {
			t.Fatalf("%s: %v", cmd, e)
		}
	}
	must("write blackegg/me@existing/x.md -- old-content")
	must("commit blackegg/me@existing -m a")
	must("write blackegg/me@src/y.md -- new-content")
	must("commit blackegg/me@src -m b")

	_, err := callMCP(t, srv, tok, "branch blackegg/me existing from src")
	if err == nil {
		t.Fatal("branch 到已存在的分支名必须拒绝")
	}
	if !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("错误信息应说明已存在，实际: %v", err)
	}
	repo, _ := srv.projects.Get("blackegg/me")
	if _, rerr := repo.Read("existing", "x.md"); rerr != nil {
		t.Fatalf("已存在分支内容被覆盖了: %v", rerr)
	}
}
