package gitstore

import (
	"path/filepath"
	"testing"
)

// countEmptyTrees 递归扫描提交树，返回空 tree 的路径。
func countEmptyTrees(t *testing.T, r *Repo, treeSHA, prefix string) []string {
	t.Helper()
	var out []string
	items, err := r.treeItems(treeSHA)
	if err != nil {
		t.Fatalf("读 tree %s: %v", treeSHA, err)
	}
	if len(items) == 0 && prefix != "" {
		return []string{prefix}
	}
	for _, it := range items {
		if it.mode != "40000" {
			continue
		}
		out = append(out, countEmptyTrees(t, r, it.sha, prefix+it.name+"/")...)
	}
	return out
}

// 删空一个子目录后再提交，提交树里不能留下空 tree。
//
// 曾经的行为：patchChildDirs 把「被删空的子目录」当成新 SHA 挂回父层，
// writeTreeItems(nil) 写出的正是空 tree 对象，于是每删一次就固化一层
// 空目录（实测 zero@record 攒了 15,117 个）。
func TestCommitDropsEmptiedDirs(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "empty.git")
	r, err := Init(dir)
	if err != nil {
		t.Fatal(err)
	}

	if err := r.Write("main", "keep.md", []byte("留下\n"), ModeContent); err != nil {
		t.Fatal(err)
	}
	if err := r.Write("main", "gone/deep/leaf.md", []byte("要删的\n"), ModeContent); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Commit("main", "初版"); err != nil {
		t.Fatal(err)
	}

	// 删掉整棵 gone/ 子树，再提交。
	if err := r.Delete("main", "gone/deep/leaf.md"); err != nil {
		t.Fatal(err)
	}
	commit, err := r.Commit("main", "删空 gone")
	if err != nil {
		t.Fatal(err)
	}

	tree, err := r.TreeOfCommit(commit)
	if err != nil {
		t.Fatal(err)
	}
	if empty := countEmptyTrees(t, r, tree, ""); len(empty) > 0 {
		t.Fatalf("提交树里残留空目录: %v", empty)
	}
}
