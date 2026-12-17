// Package fsx 放跨包共享的文件系统小工具。
package fsx

// RenameWithRetry 原子地把 oldpath 换到 newpath。
//
// Windows 上 os.Rename 的目标文件正被别的进程读/写时会瞬时返回
// ERROR_ACCESS_DENIED / SHARING_VIOLATION / LOCK_VIOLATION——并行测试、
// 配置热读、索引读者都会撞上。这种失败是微秒~毫秒级的窗口，不是永久错误；
// 重试有上界（8 次，退避 1ms 起）。非 Windows 平台直通一次。
func RenameWithRetry(oldpath, newpath string) error {
	return renameWithRetry(oldpath, newpath)
}
