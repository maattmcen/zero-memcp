//go:build !windows

package server

import "os"

// 非 Windows 平台的 rename 没有共享冲突，一次性尝试即可。
func renameWithRetry(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}
