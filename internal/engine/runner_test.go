package engine

import (
	"context"
	"strings"
	"testing"
	"time"
)

// waitDone 轮询直到执行结束或超时。
func waitDone(t *testing.T, m *Manager, runID string) (string, bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		st, ok := m.Get(runID)
		if !ok {
			t.Fatalf("执行记录丢失: %s", runID)
		}
		if st.Status != "running" {
			return st.Status, true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return "", false
}

func TestManagerRunAndPage(t *testing.T) {
	m := NewManager(func(string, any) {})
	src := NewMockSource("c1", "mock")
	defer src.Close()

	id, err := m.Start("c1", "mock", "proj", src, "SELECT * FROM demo_sales", 0)
	if err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	status, ok := waitDone(t, m, id)
	if !ok {
		t.Fatal("执行超时")
	}
	if status != "success" {
		st, _ := m.Get(id)
		t.Fatalf("执行未成功: %s %s", status, st.Error)
	}

	sets, _ := m.Get(id)
	if len(sets.ResultSets) == 0 {
		t.Fatal("没有结果集")
	}
	page, err := m.Page(id, 0, 0, 20)
	if err != nil {
		t.Fatalf("取结果失败: %v", err)
	}
	if len(page.Columns) == 0 {
		t.Fatal("结果集缺少列定义")
	}
	if page.Total == 0 || len(page.Rows) == 0 {
		t.Fatalf("结果行为空: total=%d rows=%d", page.Total, len(page.Rows))
	}
	// 越界分页要返回空行而不是报错
	tail, err := m.Page(id, 0, page.Total+10, 20)
	if err != nil {
		t.Fatalf("越界分页报错: %v", err)
	}
	if len(tail.Rows) != 0 {
		t.Fatal("越界分页应返回空")
	}
}

func TestManagerRowLimit(t *testing.T) {
	m := NewManager(func(string, any) {})
	m.SetRowLimit(3)
	src := NewMockSource("c1", "mock")
	defer src.Close()

	// 这条 SQL 会命中 mock 预置的 5 行结果，便于验证截断
	id, err := m.Start("c1", "mock", "proj", src, "SELECT region, SUM(gmv) FROM demo_sales GROUP BY region", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := waitDone(t, m, id); !ok {
		t.Fatal("执行超时")
	}
	_, rows, err := m.AllRows(id, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) > 3 {
		t.Fatalf("行数上限未生效: %d", len(rows))
	}
	st, _ := m.Get(id)
	if !st.ResultSets[0].Truncated {
		t.Fatal("截断后应标记 truncated")
	}
}

func TestManagerCancel(t *testing.T) {
	m := NewManager(func(string, any) {})
	src := NewMockSource("c1", "mock")
	defer src.Close()

	id, err := m.Start("c1", "mock", "proj", src, "SELECT 1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Cancel(id); err != nil {
		t.Fatalf("取消失败: %v", err)
	}
	status, ok := waitDone(t, m, id)
	if !ok {
		t.Fatal("取消后执行未结束")
	}
	if status != "cancelled" && status != "success" {
		t.Fatalf("取消后状态异常: %s", status)
	}
	// 已结束的作业再取消应报错而不是 panic
	if err := m.Cancel(id); err == nil {
		t.Fatal("重复取消应返回错误")
	}
}

func TestManagerPruneKeepsRunning(t *testing.T) {
	m := NewManager(func(string, any) {})
	m.maxRuns = 2
	src := NewMockSource("c1", "mock")
	defer src.Close()

	// 造 3 个执行，最早的应被裁掉
	var ids []string
	for i := 0; i < 3; i++ {
		id, err := m.Start("c1", "mock", "proj", src, "SELECT 1", 0)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
		waitDone(t, m, id)
	}
	if _, ok := m.Get(ids[0]); ok {
		t.Fatal("最早的执行应被裁剪")
	}
	if _, ok := m.Get(ids[2]); !ok {
		t.Fatal("最新的执行被误删")
	}
}

func TestManagerRejectsEmptySQL(t *testing.T) {
	m := NewManager(func(string, any) {})
	src := NewMockSource("c1", "mock")
	defer src.Close()
	if _, err := m.Start("c1", "mock", "proj", src, "   ", 0); err == nil {
		t.Fatal("空 SQL 应报错")
	}
}

func TestSnapshotImmutable(t *testing.T) {
	m := NewManager(func(string, any) {})
	src := NewMockSource("c1", "mock")
	defer src.Close()
	id, _ := m.Start("c1", "mock", "proj", src, "SELECT 1", 0)
	waitDone(t, m, id)

	snap, _ := m.Get(id)
	if !strings.HasPrefix(snap.RunID, "r") {
		t.Fatalf("runId 命名异常: %s", snap.RunID)
	}
	snap.Status = "hacked"
	again, _ := m.Get(id)
	if again.Status == "hacked" {
		t.Fatal("Get 返回的应是副本，修改不应影响内部状态")
	}
}

// 连接状态只能由「真的拿到 instanceID」触发，不能被 Start 立刻当成已提交。
func TestManagerOnSubmittedFiresAfterInstance(t *testing.T) {
	m := NewManager(func(string, any) {})
	src := NewMockSource("c1", "mock")
	defer src.Close()

	got := make(chan string, 1)
	var connID string
	m.OnSubmitted = func(cid, instanceID string) {
		connID = cid
		select {
		case got <- instanceID:
		default:
		}
	}

	id, err := m.Start("c1", "mock", "proj", src, "SELECT 1", 0)
	if err != nil {
		t.Fatal(err)
	}
	waitDone(t, m, id)

	select {
	case iid := <-got:
		if iid == "" {
			t.Fatal("instanceID 为空")
		}
		if connID != "c1" {
			t.Fatalf("连接 id 传错: %s", connID)
		}
	default:
		// 回调在 execute 协程里同步触发，waitDone 之后必然已经发生
		t.Fatal("提交成功后未回调 OnSubmitted，连接状态不会被纠正")
	}
}

// 运行期间就要能读到 instanceId：执行链路图靠它拉阶段进度，否则界面一直停在「提交作业」。
func TestManagerInstanceIDVisibleWhileRunning(t *testing.T) {
	m := NewManager(func(string, any) {})
	src := NewMockSource("c1", "mock")
	defer src.Close()

	id, err := m.Start("c1", "mock", "proj", src, "SELECT 1", 0)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		st, ok := m.Get(id)
		if ok && st.InstanceID != "" {
			if st.Status != "running" {
				t.Fatalf("instanceId 回填太晚，执行已结束: %s", st.Status)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("运行中拿不到 instanceId，执行链路图会一直停在「提交作业」")
}

// 关掉结果面板要真的释放内存，不能只是从界面摘掉。
func TestManagerDropRemovesRun(t *testing.T) {
	m := NewManager(func(string, any) {})
	src := NewMockSource("c1", "mock")
	defer src.Close()

	id, err := m.Start("c1", "mock", "proj", src, "SELECT 1", 0)
	if err != nil {
		t.Fatal(err)
	}
	waitDone(t, m, id)
	if _, ok := m.Get(id); !ok {
		t.Fatal("执行记录应存在")
	}
	m.Drop(id)
	if _, ok := m.Get(id); ok {
		t.Fatal("Drop 后记录仍在")
	}
	if _, err := m.Page(id, 0, 0, 10); err == nil {
		t.Fatal("Drop 后仍能分页读取")
	}
	// 重复 Drop 不应 panic（界面可能连点）
	m.Drop(id)
}

var _ = context.Background
