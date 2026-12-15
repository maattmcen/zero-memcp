package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/open-mcp-ai/zero-memcp/internal/auth"
)

// passwdDataDir 必须拒绝「什么都没给」，而不是回落到某个默认库。
//
// 猜错的后果是「改成功了，但改的是另一个库的口令」——那看起来
// 和成功一模一样，直到你发现登不上。
func TestPasswdDataDirRequiresExplicitTarget(t *testing.T) {
	if _, err := passwdDataDir("", ""); err == nil {
		t.Fatal("既没给 -config 也没给 -data 时应当报错")
	}
	if _, err := passwdDataDir("", "  "); err == nil {
		t.Fatal("空白 -data 应当等同于没给")
	}
	if d, err := passwdDataDir("", "/tmp/x"); err != nil || d != "/tmp/x" {
		t.Fatalf("-data 应当原样采用，得到 %q / %v", d, err)
	}
}

// 配了 [server] data 时从配置里取；没有就报错，不猜。
func TestPasswdDataDirFromConfig(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "d")
	cfg := filepath.Join(dir, "z.toml")
	src := "[server]\ndata = \"" + strings.ReplaceAll(dataDir, `\`, `\\`) + "\"\n\n[[user]]\nname = \"zero\"\nroot = true\n"
	if err := os.WriteFile(cfg, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := passwdDataDir(cfg, "")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Clean(got) != filepath.Clean(dataDir) {
		t.Fatalf("应当取配置里的 data，得到 %q", got)
	}
}

// 长度门槛与 WebUI 改密接口一致：两处不一致时，
// 绕过 WebUI 的那条路会成为弱点。
func TestCheckNewPasswordMatchesWebUIFloor(t *testing.T) {
	if _, err := checkNewPassword("1234567"); err == nil {
		t.Fatal("7 位应当被拒")
	}
	if pw, err := checkNewPassword("12345678"); err != nil || pw != "12345678" {
		t.Fatalf("8 位应当通过，得到 %q / %v", pw, err)
	}
}

// 端到端：改完之后新口令能验、旧口令不能。
func TestRunPasswdReplacesPassword(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "system"), 0o750); err != nil {
		t.Fatal(err)
	}
	store := auth.NewPasswordStore(filepath.Join(dir, "system"))
	if err := store.Set("oldpassword"); err != nil {
		t.Fatal(err)
	}

	// 从管道喂入新口令（readNewPassword 的非 tty 分支）。
	old := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdin = r
	defer func() { os.Stdin = old }()
	go func() {
		_, _ = w.WriteString("brandnewpass\n")
		_ = w.Close()
	}()

	if code := runPasswd([]string{"-data", dir}); code != 0 {
		t.Fatalf("runPasswd 返回 %d", code)
	}

	if !store.Verify("brandnewpass") {
		t.Fatal("新口令应当生效")
	}
	if store.Verify("oldpassword") {
		t.Fatal("旧口令应当失效")
	}
	// 改密同时要清掉「必须改密」标记，否则用户改完还被告知要改。
	if store.MustChange() {
		t.Fatal("改密后不应还要求改密")
	}
}
