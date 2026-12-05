package engine

import (
	"testing"

	"OdpsPilot/internal/model"
	"OdpsPilot/internal/store"
)

// 取数据源是本地动作（含后台定时刷新、轮询），不能把用户显式断开的状态改回已连接。
func TestPoolGetKeepsDisconnectedStatus(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("打开存储失败: %v", err)
	}
	rec, err := st.UpsertConnection(model.ConnectionInput{Name: "mock", Mock: true})
	if err != nil {
		t.Fatalf("保存连接失败: %v", err)
	}
	st.MarkDisconnected(rec.ID)

	p := NewPool(st)
	src, err := p.Get(rec.ID)
	if err != nil {
		t.Fatalf("取数据源失败: %v", err)
	}
	if src == nil {
		t.Fatal("数据源为空")
	}

	got, _ := st.Connection(rec.ID)
	if got.Status != "disconnected" {
		t.Fatalf("backend 取数据源后状态不应变化，实际 %s", got.Status)
	}
}
