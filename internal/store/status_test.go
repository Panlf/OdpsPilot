package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"OdpsPilot/internal/model"
)

func newConn(t *testing.T, st *Store, name string) Record {
	t.Helper()
	rec, err := st.UpsertConnection(model.ConnectionInput{
		Name:      name,
		Project:   "p_" + name,
		Endpoint:  "https://service.cn-shanghai.maxcompute.aliyun.com/api",
		AccessID:  "LTAI5tQ0000000009f2c",
		AccessKey: "placeholder-not-a-real-key",
	})
	if err != nil {
		t.Fatalf("保存连接失败: %v", err)
	}
	return rec
}

// 重启后不应沿用上次退出时的「已连接」：进程里一个客户端都没有，那就是没连。
// 用户主动断开的保持断开，error 作为上次测试结论也保留。
func TestOpenResetsLiveStatus(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatalf("打开存储失败: %v", err)
	}

	alive := newConn(t, st, "alive")
	off := newConn(t, st, "off")
	bad := newConn(t, st, "bad")

	st.SetConnectionStatus(alive.ID, "connected", "")
	st.MarkDisconnected(off.ID)
	st.SetConnectionStatus(bad.ID, "error", "鉴权失败")

	st2, err := Open(dir)
	if err != nil {
		t.Fatalf("重新打开失败: %v", err)
	}
	cases := []struct {
		id   string
		want string
	}{
		{alive.ID, "unknown"},
		{off.ID, "disconnected"},
		{bad.ID, "error"},
	}
	for _, c := range cases {
		rec, ok := st2.Connection(c.id)
		if !ok {
			t.Fatalf("连接 %s 丢失", c.id)
		}
		if rec.Status != c.want {
			t.Errorf("连接 %s 状态应为 %s，实际 %s", rec.Name, c.want, rec.Status)
		}
	}
	if rec, _ := st2.Connection(bad.ID); rec.LastError != "鉴权失败" {
		t.Errorf("error 状态的错误信息应保留，实际 %q", rec.LastError)
	}
	// 重置要落盘：否则 config.json 里还留着 connected，导出配置、手工看文件都对不上
	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"connected"`) {
		t.Error("重置后的状态没有写回 config.json")
	}
}

// 改连接参数后，旧的「已连接 / 最后测试」不能留着。
func TestEditConnectionResetsStatus(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatalf("打开存储失败: %v", err)
	}
	rec := newConn(t, st, "dwd")
	st.SetConnectionStatus(rec.ID, "connected", "")

	// 只改备注：属于改名不改连接，状态保留
	if _, err := st.UpsertConnection(model.ConnectionInput{
		ID: rec.ID, Name: rec.Name, Desc: "换个备注", Project: rec.Project,
		Endpoint: rec.Endpoint, AccessID: rec.AccessID,
	}); err != nil {
		t.Fatalf("更新连接失败: %v", err)
	}
	if got, _ := st.Connection(rec.ID); got.Status != "connected" {
		t.Errorf("只改备注不应重置状态，实际 %s", got.Status)
	}

	// 改 Endpoint：旧结论作废
	if _, err := st.UpsertConnection(model.ConnectionInput{
		ID: rec.ID, Name: rec.Name, Project: rec.Project,
		Endpoint: "https://service.cn-beijing.maxcompute.aliyun.com/api", AccessID: rec.AccessID,
	}); err != nil {
		t.Fatalf("更新连接失败: %v", err)
	}
	got, _ := st.Connection(rec.ID)
	if got.Status != "unknown" {
		t.Errorf("改 Endpoint 后状态应为 unknown，实际 %s", got.Status)
	}
	if got.LastTested != "" {
		t.Errorf("改 Endpoint 后应清掉最后测试时间，实际 %q", got.LastTested)
	}

	// 换 AccessKey 同理：状态和时间要一起清，不能出现「未测试 + 旧时间」
	if got.Status != "unknown" || got.LastTested != "" {
		t.Fatalf("前置状态异常: %s %q", got.Status, got.LastTested)
	}
	st.SetConnectionStatus(rec.ID, "connected", "")
	if _, err := st.UpsertConnection(model.ConnectionInput{
		ID: rec.ID, Name: rec.Name, Project: rec.Project, Endpoint: got.Endpoint,
		AccessID: rec.AccessID, AccessKey: "another-key-rotated",
	}); err != nil {
		t.Fatalf("更新密钥失败: %v", err)
	}
	rotated, _ := st.Connection(rec.ID)
	if rotated.Status != "unknown" {
		t.Errorf("换 AccessKey 后状态应为 unknown，实际 %s", rotated.Status)
	}
	if rotated.LastTested != "" {
		t.Errorf("换 AccessKey 后应清掉最后测试时间，实际 %q", rotated.LastTested)
	}
}

// 断开要在本进程内一直生效，不能被后续的普通读写悄悄改回来。
func TestMarkDisconnectedKeepsStatus(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatalf("打开存储失败: %v", err)
	}
	rec := newConn(t, st, "dwd")
	st.SetConnectionStatus(rec.ID, "connected", "")
	st.MarkDisconnected(rec.ID)

	got, _ := st.Connection(rec.ID)
	if got.Status != "disconnected" {
		t.Fatalf("断开后状态应为 disconnected，实际 %s", got.Status)
	}
	if got.LastTested == "" {
		t.Error("断开不应清掉最后测试时间")
	}
}
