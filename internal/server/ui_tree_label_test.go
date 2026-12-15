package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/open-mcp-ai/zero-memcp/internal/gitstore"
)

// 面板里每一层的 label（branch 字段）必须能直接当 read 的地址前缀用。
//
// 踩过的坑（2026-12-15，用户报「怎么两个 @chat@chat」）：空挂载表的
// ToVirtual 本来就返回 "project@branch"，ui.go 又拼了一次 "@"+branch，
// 于是分支节点叫 "BlackEggAI/zero@chat@chat"。
//
// 那个名字不只是难看——它同时被塞进 addr（branch + ":" + path），
// 而 resolveAddr 只认一个 @，于是点开任何一个文件都返回 not found。
// 症状是「树看得见，点开 404」，即用户说的「读取也失败」。
//
// 断言的是形状：label 里 @ 恰好一个，且 label 能被 readAddr 读回来。
func TestTreeBranchLabelIsReadableAddr(t *testing.T) {
	srv, _ := setupMountServer(t)

	repo, err := srv.projects.Ensure("blackegg/me")
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Write("zero", "SKILL.md", []byte("我是 zero\n"), gitstore.ModeRule); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Commit("zero", "seed"); err != nil {
		t.Fatal(err)
	}
	if err := srv.refreshBranch("blackegg/me", "zero"); err != nil {
		t.Fatal(err)
	}

	sess, err := srv.sessions.Create()
	if err != nil {
		t.Fatal(err)
	}
	get := func(q string) []map[string]any {
		t.Helper()
		req := httptest.NewRequest("GET", "/api?action=tree"+q, nil)
		req.AddCookie(&http.Cookie{Name: uiSessionCookie, Value: sess})
		rec := httptest.NewRecorder()
		srv.handleAPIAsUI(rec, req)
		if rec.Code != 200 {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var out []map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("响应不是数组：%v\n%s", err, rec.Body.String())
		}
		return out
	}

	// ① 根层：分支节点的 branch 字段
	label := ""
	for _, root := range get("") {
		kids, ok := root["children"].([]any)
		if !ok {
			continue
		}
		for _, k := range kids {
			kn := k.(map[string]any)
			// 取有内容的那个分支：blackegg/me@zero（setupMountServer 播的种子）。
			if b, _ := kn["branch"].(string); strings.HasPrefix(b, "blackegg/me@") {
				label = b
			}
		}
	}
	if label == "" {
		t.Fatal("根层没有任何带 branch 的分支节点")
	}
	if got := countByte(label, '@'); got != 1 {
		t.Fatalf("分支标签必须是 project@branch（一个 @），实际 %q（%d 个 @）——"+
			"多出来的那个会让 addr 变成 project@branch@branch:path，点开文件就 404", label, got)
	}

	// ② 点开这一层：文件节点的 addr 必须能被 read 读回来
	var addr string
	for _, root := range get("&branch=" + url.QueryEscape(label)) {
		kids, ok := root["children"].([]any)
		if !ok {
			continue
		}
		for _, k := range kids {
			if a, ok := k.(map[string]any)["addr"].(string); ok && a != "" {
				addr = a
			}
		}
	}
	if addr == "" {
		t.Fatalf("分支 %q 的第一层没有任何带 addr 的文件节点", label)
	}
	if got := countByte(addr, '@'); got != 1 {
		t.Fatalf("文件 addr 必须只有一个 @，实际 %q（%d 个）", addr, got)
	}

	// 面板点开文件走的就是 readAddr，这里按同一条路径验一次：
	// 树里给出的地址必须真能读出内容。
	text, err := srv.readAddr(addr, srv.rootCaller())
	if err != nil {
		t.Fatalf("面板给出的地址读不回来（点开文件必 404）：addr=%q err=%v", addr, err)
	}
	if text == "" {
		t.Fatalf("addr=%q 读出来是空的", addr)
	}
}

func countByte(s string, b byte) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			n++
		}
	}
	return n
}
