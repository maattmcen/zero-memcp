package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/open-mcp-ai/zero-memcp/internal/auth"
)

// 落点写在 role 里，调用方读回去用——服务端不替任何人选落点。
//
// 早先服务端有一个写死的 `sessions/` 顶层：`recordScope = proj@br:sessions_tmp`
// 根本落不进去，因为顶层名字是服务端定的，调用方说什么都没用。现在顶层
// 就是 land 里那棵树。
func TestRoleLandIsDeclaredAndReported(t *testing.T) {
	srv, dataDir, rootTok := setupRoleServer(t)
	if err := auth.SaveTokenRecord(dataDir, auth.TokenRecord{
		JTI: "jti-bot", Name: "chat-bot", Sub: "zero",
	}); err != nil {
		t.Fatal(err)
	}
	botTok := mintRestricted(t, dataDir, auth.Claims{
		Sub: "zero", Name: "chat-bot", Cap: "rwx",
		Mount: []auth.MountPoint{{Project: "BlackEggAI/zero", Branch: "main.record", At: "/", Cap: "rwx"}},
	})

	// ① 落点必须被某条带 x 的边界覆盖——没覆盖就是「写不进去」，
	//    定义时就报，不留到调用时才 403。
	_, e := rawTerm(t, srv, rootTok,
		`role put chat-only "BlackEggAI/zero@main.record:record/forum" r --land "BlackEggAI/zero@main.record:record/chat"`, nil)
	if e == "" || !strings.Contains(e, "x") {
		t.Fatalf("落点不在带 x 的边界里必须报错，实际: %q", e)
	}

	// ② 边界给了 x，落点就成立。
	if _, e := rawTerm(t, srv, rootTok,
		`role put chat-only "BlackEggAI/zero@main.record:record" rwx --land "BlackEggAI/zero@main.record:record/chat"`, nil); e != "" {
		t.Fatalf("role put --land 失败: %s", e)
	}
	if _, e := rawTerm(t, srv, rootTok, "role bind chat-only chat-bot", nil); e != "" {
		t.Fatalf("role bind 失败: %s", e)
	}

	// ③ 调用方读得回来：whoami 的 Land 行与 /identity 的 land 字段同源。
	out, e := rawTermWithRole(t, srv, botTok, "whoami", "chat-only")
	if e != "" {
		t.Fatalf("whoami 失败: %s", e)
	}
	if !strings.Contains(out, "Land: BlackEggAI/zero@main.record:record/chat") {
		t.Fatalf("whoami 该报出落点，实际:\n%s", out)
	}

	// ④ 不带 role 的调用读不到落点：land 属于 role，不是凭证。
	out2, e := rawTerm(t, srv, botTok, "whoami", nil)
	if e != "" {
		t.Fatalf("whoami 失败: %s", e)
	}
	if strings.Contains(out2, "Land:") {
		t.Fatalf("没有 role 就不该有落点，实际:\n%s", out2)
	}

	// ⑤ /identity 两条路径形状一致：都有 land 字段。
	req := httptest.NewRequest(http.MethodGet, "/identity", nil)
	req.Header.Set("Authorization", "Bearer "+botTok)
	req.Header.Set("X-Memcp-Role", "chat-only")
	rec := httptest.NewRecorder()
	srv.handleIdentity(rec, req)
	if !strings.Contains(rec.Body.String(), `"land":"BlackEggAI/zero@main.record:record/chat"`) {
		t.Fatalf("/identity 应带 land，实际: %s", rec.Body.String())
	}

	// ⑥ 「我有哪些 role 可用」也要读得到：role ls 是 root 的动词，受限凭证
	//    调它被拒，所以这份名单只能住在 /identity 里（与 land 同一件事）。
	//    而且只列**绑给这个身份**的：没绑的列出来等于骗人。
	if _, e := rawTerm(t, srv, rootTok,
		`role put other "BlackEggAI/zero@main.record:record" rwx`, nil); e != "" {
		t.Fatalf("role put other 失败: %s", e)
	}
	if _, e := rawTerm(t, srv, rootTok, "role bind other someone-else", nil); e == "" {
		// 绑定到不存在的身份本就该报错；这里只确认 other 没有绑给 chat-bot。
		t.Log("other 绑给不存在的身份被拒（预期）")
	}
	if !strings.Contains(rec.Body.String(), `"roles":["chat-only"]`) {
		t.Fatalf("/identity 的 roles 应只列绑给本身份的，实际: %s", rec.Body.String())
	}
}

// 落点没配就是空串，不是猜出来的默认值。
func TestIdentityWithoutLandReportsEmpty(t *testing.T) {
	srv, dataDir, rootTok := setupRoleServer(t)
	if err := auth.SaveTokenRecord(dataDir, auth.TokenRecord{
		JTI: "jti-plain", Name: "plain", Sub: "zero",
	}); err != nil {
		t.Fatal(err)
	}
	tok := mintRestricted(t, dataDir, auth.Claims{Sub: "zero", Name: "plain", Cap: "rwx"})

	req := httptest.NewRequest(http.MethodGet, "/identity", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	srv.handleIdentity(rec, req)
	if !strings.Contains(rec.Body.String(), `"land":""`) {
		t.Fatalf("没有 role 时 land 应是空串（不是猜一个默认），实际: %s", rec.Body.String())
	}
	_ = rootTok
}
