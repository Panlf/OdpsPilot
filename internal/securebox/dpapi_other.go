//go:build !windows

package securebox

// 非 Windows 平台没有 DPAPI，保持裸密钥文件（仍是 0600）。
// 应用主要跑在 Windows 上，这里只为让代码在其他平台也能编译。
func protectKey(key []byte) ([]byte, bool) { return nil, false }

func unprotectKey(data []byte) ([]byte, error) { return nil, errNoPlatformKeyStore }

var errNoPlatformKeyStore = errorString("当前平台不支持本机密钥封装")

type errorString string

func (e errorString) Error() string { return string(e) }
