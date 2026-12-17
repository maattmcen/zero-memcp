package server

import (
	"testing"

	"github.com/open-mcp-ai/zero-memcp/internal/auth"
)

// reset 的 `from` 必须是独立词：分支名可以含字母，`xfromy` 这种名字
// 用 strings.Cut(rest, "from") 会被从中间切开，报错「cross-project resets
// are not supported」。
func TestW14ResetKeywordWordBoundary(t *testing.T) {
	srv, dataDir := setupMountServer(t)
	tok := mintRestricted(t, dataDir, auth.Claims{Sub: "zero", Name: "boss", Cap: "rwx"})
	must := func(cmd string) {
		t.Helper()
		if _, e := callMCP(t, srv, tok, cmd); e != nil {
			t.Fatalf("%s: %v", cmd, e)
		}
	}
	must("write blackegg/me@xfromy/z.md -- x")
	must("commit blackegg/me@xfromy -m a")
	must("write blackegg/me@src/x.md -- x")
	must("commit blackegg/me@src -m b")

	out, err := callMCP(t, srv, tok, "reset blackegg/me@xfromy from blackegg/me@src")
	if err != nil {
		t.Fatalf("reset with branch containing 'from' must work: %v", err)
	}
	if out == "" {
		t.Fatal("reset returned empty output")
	}

	// 真正缺 from 的写法仍要报 usage。
	if _, err := callMCP(t, srv, tok, "reset blackegg/me@xfromy"); err == nil {
		t.Fatal("reset without from keyword must fail")
	}
}

func TestW14CutKeyword(t *testing.T) {
	cases := []struct {
		s, kw       string
		left, right string
		ok          bool
	}{
		{"a from b", "from", "a ", " b", true},
		{"xfromy from b", "from", "xfromy ", " b", true},
		{"xfromy", "from", "", "", false},
		{"from b", "from", "", " b", true},
		{"a from", "from", "a ", "", true},
	}
	for _, c := range cases {
		l, r, ok := cutKeyword(c.s, c.kw)
		if ok != c.ok || l != c.left || r != c.right {
			t.Errorf("cutKeyword(%q,%q) = (%q,%q,%v), want (%q,%q,%v)",
				c.s, c.kw, l, r, ok, c.left, c.right, c.ok)
		}
	}
}
