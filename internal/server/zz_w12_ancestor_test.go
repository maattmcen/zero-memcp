package server

import (
	"strings"
	"testing"

	"github.com/open-mcp-ai/zero-memcp/internal/gitstore"
)

func TestW12MoveConflict(t *testing.T) {
	for _, tc := range []struct {
		name, src, dst, dir, blocker string
		committed                    bool
	}{
		{"crossDirty", "node/file", "staging", "vault/deep/", "vault/deep/node", false},
		// Directory targets preserve the source prefix. Here a/b blocks the source.
		{"sameDirtySource", "a/b/c", "zero", "a/", "a/b", false},
		{"sameDirtyDestination", "a/b/c", "zero", "a/", "a/a/b", false},
		{"committed", "node/file", "staging", "vault/deep/", "vault", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newW10(t)
			if tc.dst != "zero" {
				e.run("branch blackegg/daily staging")
			}
			e.seed(tc.src, "source")
			if err := e.repo.Write(tc.dst, tc.blocker, []byte("occupied"), gitstore.ModeContent); err != nil {
				t.Fatal(err)
			}
			if tc.committed {
				if _, err := e.repo.Commit(tc.dst, "occupy ancestor"); err != nil {
					t.Fatal(err)
				}
			}
			e.check("zero", tc.src, "source")
			e.check(tc.dst, tc.blocker, "occupied")
			before := map[string]int{"zero": e.repo.Pending("zero"), tc.dst: e.repo.Pending(tc.dst)}
			msg := e.term("mv blackegg/daily@zero:" + tc.src + " -> blackegg/daily@" + tc.dst + ":" + tc.dir)
			if !strings.Contains(msg, "not a directory") {
				t.Errorf("expected ancestor conflict, got %q", msg)
			}
			for branch, want := range before {
				if got := e.repo.Pending(branch); got != want {
					t.Errorf("Pending(%s) = %d, want %d", branch, got, want)
				}
			}
			e.check(tc.dst, tc.blocker, "occupied")
			if got, err := e.repo.Read("zero", tc.src); err != nil || string(got) != "source" {
				t.Errorf("source %s after mv = %q, err=%v", tc.src, got, err)
			}
			target := tc.dir + tc.src
			if _, found, err := e.repo.Stat(tc.dst, target); found || (err != nil && !strings.Contains(err.Error(), "not a directory")) {
				t.Errorf("expected absent target %s:%s, found=%v err=%v", tc.dst, target, found, err)
			}
		})
	}
}

func TestW12NestedCopyAndMove(t *testing.T) {
	e := newW10(t)
	e.run("branch blackegg/daily staging")
	e.seed("notes/week/file", "source")
	e.seed("vault/deep/notes/week/old", "keep")
	e.run("cp blackegg/daily@zero:notes/week/file -> blackegg/daily@zero:vault/deep/")
	e.check("zero", "notes/week/file", "source")
	e.check("zero", "vault/deep/notes/week/old", "keep")
	e.check("zero", "vault/deep/notes/week/file", "source")
	e.run("mv blackegg/daily@zero:vault/deep/notes/week/file -> blackegg/daily@staging:archive/new/")
	e.check("staging", "archive/new/vault/deep/notes/week/file", "source")
	e.check("zero", "vault/deep/notes/week/file", "")
	e.check("zero", "notes/week/file", "source")
}

func TestW12CheckFileParents(t *testing.T) {
	e := newW10(t)
	e.seed("tree/sub/file", "history")
	if err := e.repo.Write("zero", "tree/dirty", []byte("working"), gitstore.ModeContent); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path string
		blocked    bool
	}{
		{"missing", "new/deep/file", false},
		{"workingFile", "tree/dirty/deep/file", true},
		{"historyFile", "tree/sub/file/deep/file", true},
		// Only parents are checked. The caller must validate the leaf.
		{"directoryItself", "tree/sub", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := e.repo.CheckFileParents("zero", tc.path)
			if tc.blocked {
				if err == nil || !strings.Contains(err.Error(), "not a directory") {
					t.Fatalf("%s: expected file ancestor error, got %v", tc.path, err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}
