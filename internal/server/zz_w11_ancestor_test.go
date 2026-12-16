package server

import (
	"testing"

	"github.com/open-mcp-ai/zero-memcp/internal/gitstore"
)

func TestW11AncestorConflict(t *testing.T) {
	for _, tc := range []struct {
		name, dst, blocker string
		committed          bool
	}{
		{"crossDirty", "staging", "vault/deep/node", false},
		{"sameDirty", "zero", "vault/deep/node", false},
		{"crossCommitted", "staging", "vault/deep", true},
		{"sameCommitted", "zero", "vault", true},
		{"dirtyRoot", "staging", "vault", false},
		{"dirtyMiddle", "zero", "vault/deep", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newW10(t)
			if tc.dst != "zero" {
				e.run("branch blackegg/daily staging")
			}
			e.seed("node/file", "source")
			if err := e.repo.Write(tc.dst, tc.blocker, []byte("blocker"), gitstore.ModeContent); err != nil {
				t.Fatal(err)
			}
			if tc.committed {
				if _, err := e.repo.Commit(tc.dst, "block"); err != nil {
					t.Fatal(err)
				}
			}
			pending := map[string]int{"zero": e.repo.Pending("zero"), tc.dst: e.repo.Pending(tc.dst)}
			for _, verb := range []string{"mv", "cp"} {
				e.reject(verb+" blackegg/daily@zero:node/file -> blackegg/daily@"+tc.dst+":vault/deep/", "not a directory")
				e.check("zero", "node/file", "source")
				e.check(tc.dst, tc.blocker, "blocker")
				for branch, want := range pending {
					if got := e.repo.Pending(branch); got != want {
						t.Fatalf("Pending(%s) = %d, want %d", branch, got, want)
					}
				}
			}
		})
	}
}

func TestW11BatchAncestorConflict(t *testing.T) {
	e := newW10(t)
	e.seed("first", "one")
	e.seed("node/file", "two")
	if err := e.repo.Write("zero", "vault/deep/node", []byte("blocker"), gitstore.ModeContent); err != nil {
		t.Fatal(err)
	}
	e.reject("mv blackegg/daily@zero:first blackegg/daily@zero:node/file -> blackegg/daily@zero:vault/deep/", "not a directory")
	e.check("zero", "first", "one")
	e.check("zero", "node/file", "two")
	e.check("zero", "vault/deep/first", "")
	if got := e.repo.Pending("zero"); got != 1 {
		t.Fatalf("Pending = %d, want 1", got)
	}
}

func TestW11NestedDirectories(t *testing.T) {
	e := newW10(t)
	e.seed("vault/deep/node/old", "old")
	e.seed("node/file", "source")
	e.run("mv blackegg/daily@zero:node/file -> blackegg/daily@zero:vault/deep/")
	e.check("zero", "vault/deep/node/old", "old")
	e.check("zero", "vault/deep/node/file", "source")
	e.check("zero", "node/file", "")
}

func TestW11MoveAsAncestorConflict(t *testing.T) {
	e := newW10(t)
	e.seed("file", "source")
	if err := e.repo.Write("zero", "vault", []byte("blocker"), gitstore.ModeContent); err != nil {
		t.Fatal(err)
	}
	if err := e.repo.MoveAs("zero", "file", "zero", "vault/deep/file"); err == nil {
		t.Fatal("MoveAs accepted file ancestor")
	}
	e.check("zero", "file", "source")
	e.check("zero", "vault/deep/file", "")
	if got := e.repo.Pending("zero"); got != 1 {
		t.Fatalf("Pending = %d, want 1", got)
	}
}
