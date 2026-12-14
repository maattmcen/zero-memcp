//go:build windows

package vecindex

import (
	"reflect"
	"unsafe"
)

// unsafeSliceFromAddr 把 MapViewOfFile 返回的地址包成 []byte。
//
// 长度用全尺寸而不是「实际用到多少」：映射区是只读的，
// 越界读会被操作系统当场拦下（访问违例），比静默读脏数据好。
func unsafeSliceFromAddr(addr uintptr, n int) []byte {
	var s []byte
	//lint:ignore SA1019 同 internal/index：vet 只豁免 SliceHeader 这条路（unsafe 规则 6）
	h := (*reflect.SliceHeader)(unsafe.Pointer(&s))
	h.Data = addr
	h.Len = n
	h.Cap = n
	return s
}
