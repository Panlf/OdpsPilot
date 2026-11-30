package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// 数据目录解析：
//   - 默认位置 %APPDATA%\OdpsPilot（os.UserConfigDir）
//   - 用户可在「设置」里改成任意目录，改动记录在默认目录下的 location.txt
//   - location.txt 只是引导文件，体积极小；真正的配置、密钥、缓存都在自定义目录里
//
// 为什么不把 location.txt 也放进自定义目录：启动时得先知道去哪读，否则鸡生蛋。

const appDirName = "OdpsPilot"

// defaultDataDir 默认数据目录。
func defaultDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("无法定位配置目录: %w", err)
	}
	return filepath.Join(base, appDirName), nil
}

// locationFile 引导文件路径（固定在默认目录）。
func locationFile() (string, error) {
	d, err := defaultDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "location.txt"), nil
}

// customDataDir 读取用户自定义目录；未设置或目录不可用时返回空串。
func customDataDir() string {
	lf, err := locationFile()
	if err != nil {
		return ""
	}
	raw, err := os.ReadFile(lf)
	if err != nil {
		return ""
	}
	p := strings.TrimSpace(string(raw))
	if p == "" {
		return ""
	}
	p = filepath.Clean(p)
	st, err := os.Stat(p)
	if err != nil || !st.IsDir() {
		return ""
	}
	return p
}

// dataDir 当前生效的数据目录。
func dataDir() (string, error) {
	if d := customDataDir(); d != "" {
		return d, nil
	}
	return defaultDataDir()
}

// logDir 日志目录。跟随数据目录，便于整体备份；数据目录不可写时退回本机缓存目录。
func logDir() string {
	var candidates []string
	if d, err := dataDir(); err == nil {
		candidates = append(candidates, filepath.Join(d, "logs"))
	}
	candidates = append(candidates, filepath.Join(userDataRoot(), "logs"))
	for _, dir := range candidates {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			continue
		}
		f, err := os.OpenFile(filepath.Join(dir, ".probe"), os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			continue
		}
		_ = f.Close()
		_ = os.Remove(filepath.Join(dir, ".probe"))
		return dir
	}
	return candidates[len(candidates)-1]
}
