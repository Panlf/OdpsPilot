//go:build windows

package securebox

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// CRYPTPROTECT_UI_FORBIDDEN：后台进程不能弹任何 UI，验证失败直接返回错误。
const cryptProtectUIForbidden = 0x1

// protectKey 用 DPAPI 按当前 Windows 用户封装密钥。
// 失败时返回 ok=false，调用方退回裸密钥，保证功能可用（安全降级，而不是启动失败）。
func protectKey(key []byte) ([]byte, bool) {
	in, err := blobOf(key)
	if err != nil {
		return nil, false
	}
	var out windows.DataBlob
	if err := windows.CryptProtectData(in, nil, nil, 0, nil, cryptProtectUIForbidden, &out); err != nil {
		return nil, false
	}
	defer freeBlob(&out)
	return copyBlob(&out), true
}

// unprotectKey 解开 DPAPI 封装的密钥。
func unprotectKey(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("密钥文件为空")
	}
	in, err := blobOf(data)
	if err != nil {
		return nil, err
	}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(in, nil, nil, 0, nil, cryptProtectUIForbidden, &out); err != nil {
		return nil, err
	}
	defer freeBlob(&out)
	return copyBlob(&out), nil
}

func blobOf(b []byte) (*windows.DataBlob, error) {
	if len(b) == 0 {
		return nil, errors.New("待加密数据为空")
	}
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}, nil
}

// copyBlob 把 Crypt*Data 分配的缓冲区拷成 Go 切片，之后才能 LocalFree。
func copyBlob(b *windows.DataBlob) []byte {
	if b.Data == nil || b.Size == 0 {
		return nil
	}
	out := make([]byte, b.Size)
	copy(out, unsafe.Slice(b.Data, int(b.Size)))
	return out
}

func freeBlob(b *windows.DataBlob) {
	if b.Data != nil {
		_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(b.Data)))
	}
}
