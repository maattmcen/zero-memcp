package server

import (
	"strings"
	"testing"

	"github.com/open-mcp-ai/zero-memcp/internal/gitstore"
)

func TestW13SourceAncestor(t *testing.T) {
	for _, verb := range []string{"cp", "mv", "CopyAs", "MoveAs"} {
		t.Run(verb, func(t *testing.T) {
			e := newW10(t)
			e.run("branch blackegg/daily staging")
			e.seed("first", "ready")
			e.seed("a/b/c", "source")
			if err := e.repo.Write("zero", "a/b", []byte("occupied"), gitstore.ModeContent); err != nil {
				t.Fatal(err)
			}
			src, dst := e.repo.Pending("zero"), e.repo.Pending("staging")
			const reason = "a/b is not a directory"
			switch verb {
			case "cp", "mv":
				// 第二项源冲突时，第一项也不能落盘。
				e.reject(verb+" blackegg/daily@zero:first blackegg/daily@zero:a/b/c -> blackegg/daily@staging:out/", reason)
			default:
				transfer := e.repo.CopyAs
				if verb == "MoveAs" {
					transfer = e.repo.MoveAs
				}
				if err := transfer("zero", "a/b/c", "staging", "out/a/b/c"); err == nil || !strings.Contains(err.Error(), reason) {
					t.Fatalf("%s: expected source ancestor conflict, got %v", verb, err)
				}
			}
			e.check("zero", "first", "ready")
			e.check("zero", "a/b/c", "source")
			e.check("zero", "a/b", "occupied")
			e.check("staging", "out/first", "")
			e.check("staging", "out/a/b/c", "")
			if s, d := e.repo.Pending("zero"), e.repo.Pending("staging"); s != src || d != dst {
				t.Fatalf("pending changed from (%d, %d) to (%d, %d)", src, dst, s, d)
			}
		})
	}
}
