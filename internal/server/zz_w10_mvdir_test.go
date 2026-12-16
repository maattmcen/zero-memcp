package server

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/open-mcp-ai/zero-memcp/internal/auth"
	"github.com/open-mcp-ai/zero-memcp/internal/gitstore"
)

type w10Env struct {
	t    *testing.T
	repo *gitstore.Repo
	term func(string) string
}

func newW10(t *testing.T) w10Env {
	t.Helper()
	srv, dir := setupMountServer(t)
	tok := mintRestricted(t, dir, auth.Claims{Sub: "zero", Cap: "rwx"})
	repo, err := srv.projects.Get("blackegg/daily")
	if err != nil {
		t.Fatal(err)
	}
	return w10Env{t, repo, func(cmd string) string {
		_, msg := rawTerm(t, srv, tok, cmd, nil)
		return msg
	}}
}

func (e w10Env) seed(path, body string) {
	e.t.Helper()
	if err := e.repo.Write("zero", path, []byte(body), gitstore.ModeContent); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.repo.Commit("zero", "seed "+path); err != nil {
		e.t.Fatal(err)
	}
}

func (e w10Env) run(cmd string) {
	e.t.Helper()
	if msg := e.term(cmd); msg != "" {
		e.t.Fatalf("%s: %s", cmd, msg)
	}
}

func (e w10Env) reject(cmd, reason string) {
	e.t.Helper()
	if msg := e.term(cmd); !strings.Contains(msg, reason) {
		e.t.Fatalf("%s: got %q, want error containing %q", cmd, msg, reason)
	}
}

func (e w10Env) check(branch, path, want string) {
	e.t.Helper()
	if want == "" {
		if _, ok, err := e.repo.Stat(branch, path); err != nil || ok {
			e.t.Fatalf("%s:%s should be absent, found=%v err=%v", branch, path, ok, err)
		}
		return
	}
	if got, err := e.repo.Read(branch, path); err != nil || string(got) != want {
		e.t.Fatalf("%s:%s got %q err=%v, want %q", branch, path, got, err, want)
	}
}

func TestW10NestedTransfer(t *testing.T) {
	e := newW10(t)
	e.run("branch blackegg/daily staging")
	e.seed("notes/week/log.txt", "journal")
	e.run("cp blackegg/daily@zero/notes/week/log.txt -> blackegg/daily@staging/snapshots/dec/")
	e.check("staging", "snapshots/dec/notes/week/log.txt", "journal")
	e.check("staging", "notes/week/log.txt", "")
	e.check("zero", "notes/week/log.txt", "journal")
	e.run("mv blackegg/daily@zero:notes/week/log.txt --to blackegg/daily@staging:archive/2026/12/")
	e.check("staging", "archive/2026/12/notes/week/log.txt", "journal")
	e.check("staging", "notes/week/log.txt", "")
	e.check("zero", "notes/week/log.txt", "")
}

func TestW10MoveWithinParent(t *testing.T) {
	e := newW10(t)
	e.seed("inbox/card.txt", "card")
	e.reject("mv blackegg/daily@zero:inbox/card.txt --to blackegg/daily@zero/", "identical")
	e.check("zero", "inbox/card.txt", "card")
	// Directory targets preserve the entire source path, even inside its own parent.
	e.run("mv blackegg/daily@zero:inbox/card.txt -> blackegg/daily@zero:inbox/")
	e.check("zero", "inbox/inbox/card.txt", "card")
	e.check("zero", "inbox/card.txt", "")
}

func TestW10MoveAsRefAlias(t *testing.T) {
	e := newW10(t)
	const p = "ledger/red.txt"
	e.seed(p, "red")
	for _, ref := range []string{"zero", "refs/heads/zero"} {
		if err := e.repo.MoveAs(ref, p, "zero", filepath.FromSlash(p)); err == nil {
			t.Fatal("self move accepted")
		}
		e.check("zero", p, "red")
		if n := e.repo.Pending("zero"); n != 0 {
			t.Fatalf("self move left %d changes", n)
		}
	}
}

func TestW10MoveEqualBasenames(t *testing.T) {
	e := newW10(t)
	e.seed("east/index.txt", "E")
	e.seed("west/index.txt", "W")
	e.run("mv blackegg/daily@zero:east/index.txt blackegg/daily@zero:west/index.txt -> blackegg/daily@zero:atlas/current/")
	for path, body := range map[string]string{"east/index.txt": "E", "west/index.txt": "W"} {
		e.check("zero", "atlas/current/"+path, body)
		e.check("zero", path, "")
	}
}

func TestW10RejectOccupiedTargets(t *testing.T) {
	e := newW10(t)
	e.seed("ready.txt", "ready")
	e.seed("report.txt", "new")
	e.seed("bin/year/report.txt", "old")
	e.seed("folder/item.txt", "item")
	e.seed("bin/year/folder", "blocker")
	for _, verb := range []string{"cp", "mv"} {
		e.reject(verb+" blackegg/daily@zero:report.txt --to blackegg/daily@zero:bin/year/", "already exists")
		e.reject(verb+" blackegg/daily@zero:ready.txt blackegg/daily@zero:report.txt -> blackegg/daily@zero:bin/year/", "already exists")
		e.reject(verb+" blackegg/daily@zero:folder/item.txt -> blackegg/daily@zero:bin/year/", "not a directory")
		e.check("zero", "ready.txt", "ready")
		e.check("zero", "bin/year/ready.txt", "")
		e.check("zero", "report.txt", "new")
		e.check("zero", "bin/year/report.txt", "old")
		e.check("zero", "folder/item.txt", "item")
		e.check("zero", "bin/year/folder", "blocker")
	}
}

func TestW10InvalidSources(t *testing.T) {
	e := newW10(t)
	e.seed("queue/task.txt", "todo")
	e.reject("mv blackegg/daily@zero:queue/task.txt blackegg/daily@zero:gone.txt -> blackegg/daily@zero:done/", "not found")
	e.reject("mv blackegg/daily@zero/ -> blackegg/daily@zero:done/", "source must be a file")
	e.reject("cp blackegg/daily@zero:queue/ -> blackegg/daily@zero:done/", "source must be a file")
	e.reject("mv blackegg/daily@zero:queue/task.txt -> blackegg/me@zero:done/", "cross-project")
	e.check("zero", "queue/task.txt", "todo")
	e.check("zero", "done/queue/task.txt", "")
}

func TestW10NativeSeparators(t *testing.T) {
	e := newW10(t)
	e.seed("draft/idea.txt", "idea")
	e.run("cp blackegg/daily@zero:" + filepath.FromSlash("draft/idea.txt") + " --to blackegg/daily@zero:" + filepath.FromSlash("published/v2/"))
	e.check("zero", "published/v2/draft/idea.txt", "idea")
	e.check("zero", "draft/idea.txt", "idea")
}
