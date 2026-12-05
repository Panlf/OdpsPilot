package store

import (
	"testing"

	"OdpsPilot/internal/model"
)

// 「清空历史」现在按数据仓作用：带上 connID 只清该仓，别的仓的记录必须留着；
// 空 connID 才是清空全部。
func TestClearHistoryByConn(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("打开存储失败: %v", err)
	}
	a := newConn(t, st, "sx_dw")
	b := newConn(t, st, "odps_test")

	add := func(connID, id string) {
		st.AddHistory(model.HistoryEntry{
			ID: id, ConnID: connID, SQL: "SELECT 1", Summary: "SELECT 1",
			Status: "success", StartedAt: "2026-12-03 10:00:00",
		})
	}
	add(a.ID, "h1")
	add(a.ID, "h2")
	add(b.ID, "h3")

	if err := st.ClearHistory(a.ID); err != nil {
		t.Fatalf("清空 a 失败: %v", err)
	}
	got := st.History()
	if len(got) != 1 || got[0].ID != "h3" {
		t.Fatalf("只应剩下 b 仓的 h3，实际 %+v", got)
	}

	// 空 connID 清全部
	if err := st.ClearHistory(""); err != nil {
		t.Fatalf("清空全部失败: %v", err)
	}
	if n := len(st.History()); n != 0 {
		t.Fatalf("清空全部后应为 0 条，实际 %d", n)
	}
}

// 清空要落盘：重开之后不能又冒出来
func TestClearHistoryPersists(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatalf("打开存储失败: %v", err)
	}
	c := newConn(t, st, "sx_dw")
	st.AddHistory(model.HistoryEntry{ID: "h1", ConnID: c.ID, StartedAt: "2026-12-03 10:00:00"})
	if err := st.ClearHistory(c.ID); err != nil {
		t.Fatalf("清空失败: %v", err)
	}

	st2, err := Open(dir)
	if err != nil {
		t.Fatalf("重新打开失败: %v", err)
	}
	if n := len(st2.History()); n != 0 {
		t.Fatalf("重开后历史应为空，实际 %d 条", n)
	}
}
