package server

import (
	"testing"

	"github.com/open-mcp-ai/zero-memcp/internal/auth"
)

// archive 不能静默覆盖已存在的归档目标分支：那会把上一次归档的内容
// 悄悄盖掉（旧内容只留在不可见 refs/archived/<branch> 里，用户看不到）。
func TestW14ArchiveDoesNotOverwriteExistingDestination(t *testing.T) {
	srv, dataDir := setupMountServer(t)
	tok := mintRestricted(t, dataDir, auth.Claims{Sub: "zero", Name: "boss", Cap: "rwx"})
	must := func(cmd string) {
		t.Helper()
		if _, e := callMCP(t, srv, tok, cmd); e != nil {
			t.Fatalf("%s: %v", cmd, e)
		}
	}
	must("write blackegg/me@old/x.md -- x")
	must("commit blackegg/me@old -m a")
	must("write blackegg/me@other/y.md -- y")
	must("commit blackegg/me@other -m b")
	must("archive blackegg/me@old") // 建出 old-archived

	// 第二次归档到已存在的 old-archived 必须被拒绝，不能覆盖。
	if _, err := callMCP(t, srv, tok, "archive blackegg/me@other -> blackegg/me@old-archived"); err == nil {
		t.Fatal("archive 到已存在的归档分支必须拒绝，否则会覆盖上一次归档")
	}
	repo, _ := srv.projects.Get("blackegg/me")
	if _, err := repo.Read("old-archived", "x.md"); err != nil {
		t.Fatalf("原有归档内容丢了: %v", err)
	}
	// 源分支仍在（失败不能半途移走源）
	if _, err := repo.Resolve("other"); err != nil {
		t.Fatalf("other 分支应仍在: %v", err)
	}
}
