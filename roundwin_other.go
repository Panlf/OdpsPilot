//go:build !windows

package main

// enableRoundedCorners 在非 Windows 平台是空实现（应用只发布 Windows 版，
// 保留桩文件是为了让 go vet / 交叉检查不至于编译失败）。
func enableRoundedCorners(title string) {}
