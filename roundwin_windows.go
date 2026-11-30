//go:build windows

package main

// 无边框窗口圆角。
//
// 纯 CSS 圆角只裁页面内容，窗口本身仍是矩形，四角会露出桌面，
// 所以必须在系统窗口层处理：
//   - Win11：DWM 原生圆角（DwmSetWindowAttribute），保留系统阴影，效果最好；
//   - Win10 及更早：DWM 没有切角能力，退化为 SetWindowRgn 手动切角
//     （代价是失去系统阴影，应用自带全局描边，观感可接受）。
//
// 两种路径都会在窗口最大化/还原时跟随状态：最大化必须是直角，由系统撑满。

import (
	"log"
	"syscall"
	"time"
	"unsafe"
)

const (
	// DWM 窗口圆角偏好（Win11 22000+ 才认识这个属性）
	dwmwaWindowCornerPreference = 33
	dwmwcpRound                 = 2

	// Win10 SetWindowRgn 方案的圆角半径（96 DPI 下的逻辑像素，实际按 DPI 缩放）
	winCornerRadius = 10
)

var (
	user32 = syscall.NewLazyDLL("user32.dll")
	gdi32  = syscall.NewLazyDLL("gdi32.dll")
	dwmapi = syscall.NewLazyDLL("dwmapi.dll")

	procFindWindowW           = user32.NewProc("FindWindowW")
	procGetWindowRect         = user32.NewProc("GetWindowRect")
	procIsZoomed              = user32.NewProc("IsZoomed")
	procGetDpiForWindow       = user32.NewProc("GetDpiForWindow")
	procSetWindowRgn          = user32.NewProc("SetWindowRgn")
	procCreateRoundRectRgn    = gdi32.NewProc("CreateRoundRectRgn")
	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

// enableRoundedCorners 在 OnDomReady 时调用——此刻无边框窗口必然已创建完毕。
// title 必须与 options.App.Title 一致（窗口标题）。
func enableRoundedCorners(title string) {
	hwnd := findMainWindow(title)
	if hwnd == 0 {
		log.Printf("[ui] 圆角：未找到标题为 %q 的主窗口，放弃", title)
		return
	}

	// 先试 DWM 圆角（Win11）：成功就直接返回，保留系统阴影。
	pref := int32(dwmwcpRound)
	ret, _, _ := procDwmSetWindowAttribute.Call(
		uintptr(hwnd),
		dwmwaWindowCornerPreference,
		uintptr(unsafe.Pointer(&pref)),
		unsafe.Sizeof(pref),
	)
	if ret == 0 {
		log.Println("[ui] 圆角：已启用 DWM 原生圆角（Win11）")
		return
	}

	// Win10：SetWindowRgn 手动切角，轮询跟随窗口尺寸与最大化状态。
	log.Println("[ui] 圆角：DWM 不支持，改用 SetWindowRgn（失去系统阴影）")
	go watchWindowRgn(hwnd, winCornerRadius)
}

// findMainWindow 按类名+标题找顶层窗口。Wails v2 的窗口类固定为 "wailsWindow"。
func findMainWindow(title string) syscall.Handle {
	cls, _ := syscall.UTF16PtrFromString("wailsWindow")
	ttl, _ := syscall.UTF16PtrFromString(title)
	r, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(ttl)))
	return syscall.Handle(r)
}

// watchWindowRgn 轮询窗口矩形，尺寸变化或最大化状态翻转时重设圆角区域。
// 用轮询而不是子类化 WM_SIZE：不侵入 Wails 的窗口过程，最不容易出兼容问题。
func watchWindowRgn(hwnd syscall.Handle, radius int) {
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()

	var lastW, lastH int32
	shaped := false
	for range ticker.C {
		var r winRect
		if ret, _, _ := procGetWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&r))); ret == 0 {
			continue
		}
		w, h := r.Right-r.Left, r.Bottom-r.Top
		if w <= 0 || h <= 0 {
			continue
		}
		maximized := isZoomed(hwnd)

		switch {
		case maximized:
			// 最大化必须直角撑满；还原后 shaped=false 会触发重设。
			if shaped {
				procSetWindowRgn.Call(uintptr(hwnd), 0, 1)
				shaped = false
			}
		case !shaped || w != lastW || h != lastH:
			// +1：经典的 region 尺寸补偿，避免右边/底边出现 1px 直边残影。
			rgn := createRoundRectRgn(w+1, h+1, dpiScaledRadius(hwnd, radius))
			if rgn == 0 {
				continue
			}
			procSetWindowRgn.Call(uintptr(hwnd), rgn, 1)
			shaped = true
		}
		lastW, lastH = w, h
	}
}

func isZoomed(hwnd syscall.Handle) bool {
	r, _, _ := procIsZoomed.Call(uintptr(hwnd))
	return r != 0
}

// dpiScaledRadius 按窗口 DPI 缩放圆角半径；取不到 DPI 时按 96 处理。
func dpiScaledRadius(hwnd syscall.Handle, radius int) int32 {
	dpi, _, _ := procGetDpiForWindow.Call(uintptr(hwnd))
	if dpi == 0 {
		dpi = 96
	}
	r := int32(radius) * int32(dpi) / 96
	if r < 4 {
		r = 4
	}
	return r
}

// createRoundRectRgn 创建圆角矩形区域，返回 HRGN（交给 SetWindowRgn 接管）。
func createRoundRectRgn(w, h, rad int32) uintptr {
	rgn, _, _ := procCreateRoundRectRgn.Call(0, 0, uintptr(w), uintptr(h), uintptr(rad), uintptr(rad))
	return rgn
}
