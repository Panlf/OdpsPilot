package main

import (
	"embed"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

// windowTitle 主窗口标题，同时是 FindWindow 定位窗口的依据（圆角用），两处必须一致。
const windowTitle = "OdpsPilot"

func main() {
	setupLog()

	app, err := NewApp()
	if err != nil {
		log.Fatalf("初始化失败: %v", err)
	}

	err = wails.Run(&options.App{
		Title:            windowTitle,
		Width:            1360,
		Height:           860,
		MinWidth:         1080,
		MinHeight:        680,
		Frameless:        true,
		DisableResize:    false,
		BackgroundColour: &options.RGBA{R: 244, G: 246, B: 250, A: 255},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		Windows: &windows.Options{
			// 独立 UserData 目录，避免与同机其他 WebView2 应用共享缓存导致锁冲突，
			// 也便于出问题时整体删除重建。
			WebviewUserDataPath: filepath.Join(userDataRoot(), "webview2"),
		},
		Logger:     fileLogger{},
		OnStartup:  app.startup,
		OnDomReady: app.domReady,
		OnShutdown: app.shutdown,
		Bind: []interface{}{
			app,
		},
	})
	if err != nil {
		log.Fatalf("启动失败: %v", err)
	}
}

func userDataRoot() string {
	if dir, err := os.UserCacheDir(); err == nil {
		return filepath.Join(dir, "OdpsPilot")
	}
	return os.TempDir()
}

// fileLogger 把 Wails 自身的日志（含 WebView2 渲染进程崩溃）写进同一个文件，
// 打包后的程序没有控制台，白屏只能靠这份日志定位。
type fileLogger struct{}

func (fileLogger) Print(message string)   { log.Println("[wails]", message) }
func (fileLogger) Trace(message string)   { log.Println("[wails][trace]", message) }
func (fileLogger) Debug(message string)   { log.Println("[wails][debug]", message) }
func (fileLogger) Info(message string)    { log.Println("[wails][info]", message) }
func (fileLogger) Warning(message string) { log.Println("[wails][warn]", message) }
func (fileLogger) Error(message string) {
	log.Println("[wails][error]", message)
	if strings.Contains(message, "failed with kind") {
		// 渲染进程崩溃在客户机上只会表现为白屏，这里直接给出可执行的排查方向。
		log.Println("[hint] 检测到 WebView2 渲染进程崩溃，窗口会白屏。常见原因与处理：")
		log.Println("[hint] 1) 安全软件/EDR 拦截 msedgewebview2.exe（把程序目录与 msedgewebview2.exe 加入白名单）")
		log.Println("[hint] 2) WebView2 运行时损坏（重装 Microsoft Edge WebView2 Runtime 后重启程序）")
		log.Println("[hint] 3) 用户数据目录异常（关闭程序后删除 %LOCALAPPDATA%\\OdpsPilot\\webview2 再启动）")
	}
}
func (fileLogger) Fatal(message string) { log.Fatalln("[wails][fatal]", message) }

// setupLog 把标准日志（含 Wails 日志）同时写入数据目录下的 logs/app.log。
// 打包后的窗口程序没有控制台，白屏 / 启动失败时只能靠这个文件定位。
func setupLog() {
	dir := logDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	logPath := filepath.Join(dir, "app.log")
	rotateLog(logPath, 5<<20)
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	log.SetOutput(io.MultiWriter(os.Stderr, f))
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.Printf("==== OdpsPilot 启动 pid=%d logDir=%s ====", os.Getpid(), dir)
}

// rotateLog 超过上限时把当前日志留一份 .1，只保留一代，避免长期使用无限膨胀。
func rotateLog(path string, limit int64) {
	st, err := os.Stat(path)
	if err != nil || st.Size() < limit {
		return
	}
	_ = os.Remove(path + ".1")
	_ = os.Rename(path, path+".1")
}
