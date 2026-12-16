package server

import (
	"strings"
	"testing"

	"github.com/open-mcp-ai/zero-memcp/internal/auth"
	"github.com/open-mcp-ai/zero-memcp/internal/gitstore"
)

func w9Setup(t *testing.T) (*gitstore.Repo, func(string), func(string)) {
	t.Helper()
	srv, dir := setupMountServer(t)
	tok := mintRestricted(t, dir, auth.Claims{Sub: "zero", Cap: "rwx"})
	run := func(cmd string) {
		t.Helper()
		var vars map[string]string
		if strings.HasPrefix(cmd, "write ") {
			i := strings.LastIndexByte(cmd, ' ')
			vars = map[string]string{"B": cmd[i+1:]}
			cmd = cmd[:i] + " $B"
		}
		if _, e := rawTerm(t, srv, tok, cmd, vars); e != "" {
			t.Fatalf("%s: %s", cmd, e)
		}
	}
	reject := func(cmd string) {
		t.Helper()
		if _, e := rawTerm(t, srv, tok, cmd, nil); e == "" {
			t.Fatalf("unexpected success: %s", cmd)
		}
	}
	run("write blackegg/me@zero/d1/d2/x.md payload")
	repo, err := srv.projects.Get("blackegg/me")
	if err != nil {
		t.Fatal(err)
	}
	return repo, run, reject
}

func w9Check(t *testing.T, repo *gitstore.Repo, branch, path, want string) {
	t.Helper()
	if want == "" {
		if _, found, err := repo.Stat(branch, path); err != nil || found {
			t.Fatalf("%s:%s expected absent, found=%v err=%v", branch, path, found, err)
		}
		return
	}
	if b, err := repo.Read(branch, path); err != nil || string(b) != want {
		t.Fatalf("%s:%s got %q, %v; want %q", branch, path, b, err, want)
	}
}

func TestW9DirectoryPrefix(t *testing.T) {
	repo, run, _ := w9Setup(t)
	run("branch blackegg/me feature")
	run("write blackegg/me@zero/a/b.md payload")
	run("cp blackegg/me@zero/a/b.md --to blackegg/me@feature/sub/")
	w9Check(t, repo, "feature", "sub/a/b.md", "payload")
	w9Check(t, repo, "feature", "a/b.md", "")
	w9Check(t, repo, "zero", "a/b.md", "payload")
	run("mv blackegg/me@zero/a/b.md -> blackegg/me@feature/other/")
	w9Check(t, repo, "feature", "other/a/b.md", "payload")
	w9Check(t, repo, "feature", "a/b.md", "")
	w9Check(t, repo, "zero", "a/b.md", "")
}

func TestW9SameBranchDirectory(t *testing.T) {
	repo, run, reject := w9Setup(t)
	reject("mv blackegg/me@zero:d1/d2/x.md -> blackegg/me@zero/")
	reject("mv blackegg/me@zero:d1/d2/x.md -> blackegg/me@zero/d1/d2/x.md")
	w9Check(t, repo, "zero", "d1/d2/x.md", "payload")
	run("mv blackegg/me@zero:d1/d2/x.md --to blackegg/me@zero/memcp/")
	w9Check(t, repo, "zero", "memcp/d1/d2/x.md", "payload")
	w9Check(t, repo, "zero", "d1/d2/x.md", "")
}

func TestW9MoveAsSelf(t *testing.T) {
	repo, _, _ := w9Setup(t)
	const path = "d1/d2/x.md"
	for _, dst := range []string{"zero", "refs/heads/zero"} {
		if err := repo.MoveAs("zero", path, dst, path); err == nil {
			t.Fatal("MoveAs accepted self move")
		}
		w9Check(t, repo, "zero", path, "payload")
	}
}

func TestW9MultiSourcePreflight(t *testing.T) {
	repo, run, reject := w9Setup(t)
	run("write blackegg/me@zero/y.md payload")
	run("write blackegg/me@zero/sub/y.md existing")
	const first = "mv blackegg/me@zero:d1/d2/x.md "
	reject(first + "blackegg/me@zero:y.md -> blackegg/me@zero/single.md")
	reject(first + "blackegg/me@zero:y.md -> blackegg/me@zero/sub/")
	reject(first + "blackegg/me@zero:missing.md -> blackegg/me@zero/sub/")
	reject(first + "blackegg/me@zero:d1/d2/x.md -> blackegg/me@zero/sub/")
	w9Check(t, repo, "zero", "sub/y.md", "existing")
	w9Check(t, repo, "zero", "sub/d1/d2/x.md", "")
	w9Check(t, repo, "zero", "d1/d2/x.md", "payload")
	run("cp blackegg/me@zero:d1/d2/x.md blackegg/me@zero:y.md -> blackegg/me@zero/out/")
	w9Check(t, repo, "zero", "out/d1/d2/x.md", "payload")
	w9Check(t, repo, "zero", "out/y.md", "payload")
	if repo.Pending("zero") != 0 {
		t.Fatal("same-branch copy left uncommitted changes")
	}
}

func TestW9TransferPermissions(t *testing.T) {
	srv, _ := setupMountServer(t)
	mount, err := NewMount([]auth.MountPoint{
		{Project: "blackegg/me", Branch: "zero", At: "/main"},
		{Project: "blackegg/me", Branch: "feature", At: "/limited", Path: "sub"},
	})
	if err != nil {
		t.Fatal(err)
	}
	c := Caller{User: "zero", Root: true, Cap: "rwx", Mount: mount}
	for _, cmd := range []string{
		"blackegg/me@zero:x.md -> blackegg/me@feature/out/",
		"blackegg/me@zero:x.md blackegg/me@feature:y.md -> blackegg/me@zero/out/",
	} {
		if _, err := srv.execCrossBranch(cmd, c, true); err == nil || !strings.Contains(err.Error(), "whole-branch") {
			t.Fatalf("%s: expected subtree rejection, got %v", cmd, err)
		}
	}
}
