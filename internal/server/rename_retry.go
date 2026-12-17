package server

import "github.com/open-mcp-ai/zero-memcp/internal/fsx"

// renameWithRetry 是 fsx.RenameWithRetry 的包内别名（server 包多处原子替换用）。
func renameWithRetry(oldpath, newpath string) error {
	return fsx.RenameWithRetry(oldpath, newpath)
}
