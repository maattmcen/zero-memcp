//go:build windows

package gittransport

import (
	"errors"

	"golang.org/x/sys/windows"
)

// processAlive 报告 pid 对应的进程是否还活着。
//
// 用 PROCESS_QUERY_LIMITED_INFORMATION 打开：它只需要「查」，不需要
// 读内存或改别人，所以跨用户、跨提权级别也大多能拿到句柄。
//
// 两种失败要分开：
//
//	ERROR_INVALID_PARAMETER  这个 pid 不存在——进程真的没了，锁是残留
//	ERROR_ACCESS_DENIED      进程存在但拿不到句柄——算活着，不抢
//
// 早先这里一律返回 true，理由是「分不清不存在和没权限就别抢」。代价是
// **任何** Windows 上崩溃残留的锁都永远接管不了：push 会等在 5 秒超时后
// 报「another process is being written」，而那个进程早已不在。
// 实测（TestStaleLockIsTakenOver）：写一个不存在的 pid 当锁，第一天就卡住。
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return false
		}
		// 权限不足等其它错误：宁可当作活着，也不要抢别人正在持有的锁。
		return true
	}
	defer windows.CloseHandle(h)
	// 句柄能打开不代表进程还在跑：僵尸进程的句柄仍然可查。
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return true
	}
	const stillActive = 259 // STILL_ACTIVE
	return code == stillActive
}
