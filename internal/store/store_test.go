package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"OdpsPilot/internal/model"
)

func TestUpsertEncryptsSecretAndPersists(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatalf("打开存储失败: %v", err)
	}

	rec, err := st.UpsertConnection(model.ConnectionInput{
		Name:      "生产集群",
		Project:   "sx_data_center",
		Endpoint:  "https://service.cn-shanghai.maxcompute.aliyun.com/api",
		AccessID:  "LTAI5tQ0000000009f2c",
		AccessKey: "super-secret-key",
	})
	if err != nil {
		t.Fatalf("保存连接失败: %v", err)
	}
	if rec.AccessKey == "super-secret-key" {
		t.Fatal("AccessKey 不应明文保存")
	}

	// 落盘文件里也不能出现明文密钥
	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "super-secret-key") {
		t.Fatal("配置文件出现明文 AccessKey")
	}

	// 重新打开应能解出原始密钥
	st2, err := Open(dir)
	if err != nil {
		t.Fatalf("重新打开失败: %v", err)
	}
	got, ok := st2.Connection(rec.ID)
	if !ok {
		t.Fatal("连接丢失")
	}
	key, err := st2.Secret(got)
	if err != nil {
		t.Fatalf("解密失败: %v", err)
	}
	if key != "super-secret-key" {
		t.Fatalf("解密结果不一致: %q", key)
	}
}

func TestHistoryPruneAndOrder(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st.AddHistory(model.HistoryEntry{ID: "h1", StartedAt: "2026-11-28 10:00:00", Status: "success"})
	st.AddHistory(model.HistoryEntry{ID: "h2", StartedAt: "2026-11-29 10:00:00", Status: "failed"})

	list := st.History()
	if len(list) < 2 {
		t.Fatalf("历史条数异常: %d", len(list))
	}
	if list[0].ID != "h2" {
		t.Fatalf("历史应按时间倒序，实际首条是 %s", list[0].ID)
	}
	if err := st.DeleteHistory("h2"); err != nil {
		t.Fatal(err)
	}
	for _, h := range st.History() {
		if h.ID == "h2" {
			t.Fatal("删除未生效")
		}
	}
}

func TestSettingsAndFolders(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveSettings(model.Settings{Theme: "dark", MaxDisplayRows: 500}); err != nil {
		t.Fatal(err)
	}
	if got := st.Settings(); got.Theme != "dark" || got.MaxDisplayRows != 500 {
		t.Fatalf("设置未生效: %+v", got)
	}
	if err := st.AddFolder("质量巡检"); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range st.Folders() {
		if f == "质量巡检" {
			found = true
		}
	}
	if !found {
		t.Fatal("目录未保存")
	}
}

// 首次运行必须是完全空白的配置：不带任何示例连接、示例脚本、收藏或历史。
// 发布包靠这条保证不夹带测试数据。
func TestFreshInstallHasNoSeedData(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Connections(); len(got) != 0 {
		t.Fatalf("首次运行不应预置连接，实际 %d 条: %+v", len(got), got)
	}
	if got := st.ActiveConnID(); got != "" {
		t.Fatalf("首次运行不应激活任何连接，实际 %q", got)
	}
	if got := st.SQLFiles(); len(got) != 0 {
		t.Fatalf("首次运行不应预置脚本，实际 %d 个", len(got))
	}
	if got := st.Folders(); len(got) != 0 {
		t.Fatalf("首次运行不应预置目录，实际 %v", got)
	}
	if got := st.Favorites(); len(got) != 0 {
		t.Fatalf("首次运行不应预置收藏，实际 %v", got)
	}
	// 默认设置仍要有，界面的默认行为不能因为去掉种子而丢
	s := st.Settings()
	if s.Theme == "" || s.MaxDisplayRows <= 0 || s.DefaultLimit <= 0 {
		t.Fatalf("默认设置缺失: %+v", s)
	}
	// 落盘的文件里也不能出现示例数据
	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"local-mock", "dim_user_info_df", "订单日报"} {
		if strings.Contains(string(raw), bad) {
			t.Fatalf("配置文件里出现了测试数据 %q", bad)
		}
	}
}
