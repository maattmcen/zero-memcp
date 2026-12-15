package config

import (
	"os"
	"path/filepath"
	"testing"
)

// 示例配置里那段 [[index.scope]] 必须真能解析通过。
func TestExampleScopesParse(t *testing.T) {
	src := `
[server]
data = "~/x"

[[user]]
name = "zero"
root = true
[index]
enabled = true

[[index.scope]]
name   = "law"
branch = "main"
dir    = "skills/law/"
weight = 2.5

[[index.scope]]
name = "all"
`
	p := filepath.Join(t.TempDir(), "z.toml")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Load(p)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	sc := f.Index.ActiveScopes()
	if len(sc) != 2 {
		t.Fatalf("应当解析出 2 条 scope，实际 %d: %+v", len(sc), sc)
	}
	if sc[0].Name != "law" || sc[0].Branch != "main" || sc[0].Dir != "skills/law/" || sc[0].Weight != 2.5 {
		t.Fatalf("第一条 scope 解析错了: %+v", sc[0])
	}
	if sc[1].Weight != 1 {
		t.Fatalf("没写 weight 应当是 1，实际 %v", sc[1].Weight)
	}
}

// dir 不以 / 结尾必须报错：写 "law" 会连 "laws/" 一起匹配。
func TestScopeDirMustEndWithSlash(t *testing.T) {
	src := `
[server]
data = "~/x"

[[user]]
name = "zero"
root = true
[index]
enabled = true

[[index.scope]]
name = "bad"
dir  = "skills/law"
`
	p := filepath.Join(t.TempDir(), "z.toml")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err == nil {
		t.Fatal("dir 不以 / 结尾应当报错")
	}
}

// scope 名必须唯一。
func TestScopeNameMustBeUnique(t *testing.T) {
	src := `
[server]
data = "~/x"

[[user]]
name = "zero"
root = true
[index]
enabled = true

[[index.scope]]
name = "dup"

[[index.scope]]
name = "dup"
`
	p := filepath.Join(t.TempDir(), "z.toml")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err == nil {
		t.Fatal("重名 scope 应当报错")
	}
}
