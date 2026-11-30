package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// DataDirInfo 数据目录概况，供设置页展示。
type DataDirInfo struct {
	Current    string `json:"current"`    // 当前生效目录
	Default    string `json:"default"`    // 默认目录
	Custom     bool   `json:"custom"`     // 是否使用了自定义目录
	ConfigFile string `json:"configFile"` // 配置文件完整路径
	CacheDir   string `json:"cacheDir"`   // 元数据缓存目录
	LogDir     string `json:"logDir"`     // 日志目录
	Writable   bool   `json:"writable"`   // 当前目录是否可写
	Exists     bool   `json:"exists"`     // 目录是否存在
}

// GetDataDirInfo 读取数据目录信息。
func (a *App) GetDataDirInfo() DataDirInfo {
	cur := a.st.Dir()
	def, _ := defaultDataDir()
	info := DataDirInfo{
		Current:    cur,
		Default:    def,
		Custom:     customDataDir() != "",
		ConfigFile: filepath.Join(cur, "config.json"),
		CacheDir:   filepath.Join(cur, "cache"),
		LogDir:     logDir(),
	}
	if st, err := os.Stat(cur); err == nil && st.IsDir() {
		info.Exists = true
	}
	info.Writable = probeWritable(cur)
	return info
}

// ChooseDataDir 选择目录（只选择，不立即生效）。
func (a *App) ChooseDataDir() (string, error) {
	cur := a.st.Dir()
	dir, err := wailsRuntime.OpenDirectoryDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title:            "选择数据保存目录",
		DefaultDirectory: cur,
	})
	if err != nil {
		return "", err
	}
	return dir, nil
}

// ApplyDataDir 切换数据目录。migrate=true 时把现有配置、密钥与缓存复制过去。
// 切换后需要重启应用才会生效（store 已按旧目录打开）。
func (a *App) ApplyDataDir(path string, migrate bool) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", errors.New("目录不能为空")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("路径无效: %w", err)
	}
	// 不允许直接选程序自身所在目录，避免卸载/覆盖安装时误删数据
	if exe, err := os.Executable(); err == nil {
		if filepath.Clean(abs) == filepath.Clean(filepath.Dir(exe)) {
			return "", errors.New("不建议把数据目录放在程序安装目录，请另选一个目录")
		}
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return "", fmt.Errorf("无法创建目录: %w", err)
	}
	if !probeWritable(abs) {
		return "", errors.New("该目录不可写，请换一个目录或检查权限")
	}

	cur := a.st.Dir()
	if filepath.Clean(abs) == filepath.Clean(cur) {
		return cur, errors.New("新目录与当前目录相同")
	}

	if migrate {
		if err := copyDataFiles(cur, abs); err != nil {
			return "", err
		}
	}

	// 写引导文件。默认目录可能还不存在（首次运行即改目录的极端情况）
	lf, err := locationFile()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(lf), 0o755); err != nil {
		return "", fmt.Errorf("无法写入引导文件目录: %w", err)
	}
	if err := os.WriteFile(lf, []byte(abs), 0o600); err != nil {
		return "", fmt.Errorf("记录新目录失败: %w", err)
	}
	return abs, nil
}

// ResetDataDir 恢复默认目录（不迁移数据，默认目录里原有的数据仍会继续使用）。
func (a *App) ResetDataDir() error {
	lf, err := locationFile()
	if err != nil {
		return err
	}
	if err := os.Remove(lf); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// OpenDataDir 在资源管理器中打开当前数据目录。
func (a *App) OpenDataDir() error {
	return openInExplorer(a.st.Dir())
}

// OpenLogDir 打开日志目录。
func (a *App) OpenLogDir() error {
	return openInExplorer(logDir())
}

// RestartApp 重新启动应用（切换数据目录后使用）。
func (a *App) RestartApp() {
	exe, err := os.Executable()
	if err == nil {
		cmd := exec.Command(exe)
		cmd.Dir = filepath.Dir(exe)
		cmd.Stdout = nil
		cmd.Stderr = nil
		if startErr := cmd.Start(); startErr == nil {
			wailsRuntime.Quit(a.ctx)
			return
		}
	}
	wailsRuntime.Quit(a.ctx)
}

func openInExplorer(path string) error {
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("目录不存在: %s", path)
	}
	cmd := exec.Command("explorer", path)
	// explorer 打开成功也常返回非 0，这里不校验退出码
	_ = cmd.Start()
	return nil
}

// probeWritable 写一个临时文件判断目录可写。
func probeWritable(dir string) bool {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	f, err := os.CreateTemp(dir, ".write-probe-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

// copyDataFiles 复制配置、密钥与缓存目录，不删除源目录（保留回退能力）。
func copyDataFiles(from, to string) error {
	files := []string{"config.json", "key.bin"}
	for _, name := range files {
		src := filepath.Join(from, name)
		if _, err := os.Stat(src); err != nil {
			continue
		}
		if err := copyFile(src, filepath.Join(to, name)); err != nil {
			return fmt.Errorf("复制 %s 失败: %w", name, err)
		}
	}
	// 缓存属于可再生成数据，复制失败不影响使用，忽略错误
	_ = copyDir(filepath.Join(from, "cache"), filepath.Join(to, "cache"))
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func copyDir(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if err := copyFile(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
			return err
		}
	}
	return nil
}
