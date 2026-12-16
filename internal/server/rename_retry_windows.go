//go:build windows

package server

import (
	"errors"
	"os"
	"syscall"
	"time"
)

// Windows 上 os.Rename 目标文件被瞬时打开时会返回这些错误：
//   - ERROR_SHARING_VIOLATION(32)：目标正被别的进程读写
//   - ERROR_LOCK_VIOLATION(33)：字节锁冲突
//   - ERROR_ACCESS_DENIED(5)：目标只读，或正被打开
//
// 都是微秒~毫秒级的瞬时窗口（并行测试、配置热读），不是永久失败。
// 重试有上界：最坏 8 次、总等待 ~36ms。
const (
	errSharingViolation = syscall.Errno(32)
	errLockViolation    = syscall.Errno(33)
	errAccessDenied     = syscall.Errno(5)
)

func isTransientRenameErr(err error) bool {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	return errno == errSharingViolation || errno == errLockViolation || errno == errAccessDenied
}

func renameWithRetry(oldpath, newpath string) error {
	var lastErr error
	for i := 0; i < 8; i++ {
		err := os.Rename(oldpath, newpath)
		if err == nil {
			return nil
		}
		if !isTransientRenameErr(err) {
			return err
		}
		lastErr = err
		time.Sleep(time.Duration(i+1) * time.Millisecond)
	}
	return lastErr
}
