package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"OdpsPilot/internal/model"
	"OdpsPilot/internal/store"
)

// EmitFunc 向前端推送事件。
type EmitFunc func(event string, payload any)

// Run 一次执行的运行时状态，行数据不在锁外暴露。
type Run struct {
	mu     sync.RWMutex
	state  model.RunState
	sets   [][][]string
	logs   []model.LogLine
	cancel context.CancelFunc
	seq    int
	// logCapNoted 日志达到上限后只留一行占位说明，避免反复插入
	logCapNoted bool
}

// Manager 管理内存中的执行记录。
type Manager struct {
	mu    sync.Mutex
	runs  map[string]*Run
	order []string
	emit  EmitFunc
	// OnDone 在一次执行结束时回调，用于落历史记录。
	OnDone func(model.RunState)
	// OnSubmitted 在作业真正提交到服务端（拿到 instanceID）后回调。
	// 连接状态的「已连接」只能由这里写：Start 只是起了个 goroutine，
	// 那时候一个网络请求都还没发出去，据此标已连接就是谎报。
	OnSubmitted func(connID, instanceID string)
	maxRuns     int
	maxRows     atomic.Int64
}

// NewManager 创建执行管理器。
func NewManager(emit EmitFunc) *Manager {
	m := &Manager{
		runs:    make(map[string]*Run),
		emit:    emit,
		maxRuns: 40,
	}
	m.maxRows.Store(50000)
	return m
}

// SetRowLimit 调整单结果集保留行数上限（超出部分丢弃并标记 truncated）。
func (m *Manager) SetRowLimit(n int) {
	if n > 0 {
		m.maxRows.Store(int64(n))
	}
}

// Start 异步执行一段 SQL，立即返回 runId。
// autoLimit 是调用方自动追加的 LIMIT 行数（0 表示没追加），只用于界面提示。
func (m *Manager) Start(connID, connName, project string, src DataSource, sql string, autoLimit int) (string, error) {
	stmt := strings.TrimSpace(sql)
	if stmt == "" {
		return "", errors.New("SQL 不能为空")
	}

	runID := store.NewID("r")
	ctx, cancel := context.WithCancel(context.Background())
	run := &Run{
		state: model.RunState{
			RunID:      runID,
			ConnID:     connID,
			ConnName:   connName,
			Project:    project,
			SQL:        stmt,
			Status:     "running",
			Stage:      "提交作业",
			Progress:   2,
			StartedAt:  time.Now().Format("2006-01-02 15:04:05"),
			ResultSets: []model.ResultSetMeta{},
			AutoLimit:  autoLimit,
		},
		cancel: cancel,
	}
	// 先把回调取出来固化到这次执行里，避免执行中途 OnSubmitted 被替换后行为不一致。
	// 拿到 instanceID 时立刻写进运行状态：执行链路图 / Logview 都靠它，不能等 Execute 返回
	// （成功分支才回填 InstanceID，运行期间界面就会一直停在「提交作业」等待态）。
	onSubmitted := m.OnSubmitted
	ctx = withSubmitHook(ctx, func(instanceID string) {
		if instanceID == "" {
			return
		}
		run.mu.Lock()
		changed := run.state.InstanceID == ""
		if changed {
			run.state.InstanceID = instanceID
		}
		snap := run.state
		run.mu.Unlock()
		if changed {
			m.emit("run:update", snap)
		}
		if onSubmitted != nil {
			onSubmitted(connID, instanceID)
		}
	})

	m.mu.Lock()
	m.runs[runID] = run
	m.order = append(m.order, runID)
	m.pruneLocked()
	m.mu.Unlock()

	m.emit("run:update", run.snapshot())

	// 让数据源知道本次最多保留多少行，拉结果时就按上限截断，省带宽和内存
	if rl, ok := src.(RowLimiter); ok {
		if cap := int(m.maxRows.Load()); cap > 0 {
			rl.SetRowCap(cap)
		}
	}

	go m.execute(ctx, runID, run, src, stmt)
	return runID, nil
}

func (m *Manager) execute(ctx context.Context, runID string, run *Run, src DataSource, sql string) {
	started := time.Now()
	var lastEmit time.Time

	progress := func(stage string, pct int, msg string) {
		if ctx.Err() != nil {
			return
		}
		run.mu.Lock()
		changed := run.state.Stage != stage
		if pct < run.state.Progress {
			pct = run.state.Progress
		}
		run.state.Progress = pct
		run.state.Stage = stage
		if msg != "" {
			run.state.Message = msg
		}
		snap := run.state
		// lastEmit 在锁内读写，Execute 从多个协程回报进度时也不会竞争
		shouldEmit := changed || time.Since(lastEmit) > 250*time.Millisecond
		if shouldEmit {
			lastEmit = time.Now()
		}
		run.mu.Unlock()

		if shouldEmit {
			m.emit("run:update", snap)
		}
	}

	logSink := func(line model.LogLine) {
		if line.Time == "" {
			line.Time = time.Now().Format("2006-01-02 15:04:05")
		}
		run.mu.Lock()
		if len(run.logs) >= 2000 {
			// 本地达到上限后不再追加，只留一行占位说明；事件流照常推送，
			// 这样前端实时日志是全的，回看时也不会疑惑为什么少了
			if !run.logCapNoted {
				run.logCapNoted = true
				run.logs = append(run.logs, model.LogLine{
					Level: "WARN",
					Text:  "日志超过 2000 行，此处仅保留前 2000 行，完整日志请打开实例 Logview 查看",
				})
			}
			run.mu.Unlock()
			m.emit("run:log", map[string]any{"runId": runID, "line": line})
			return
		}
		run.logs = append(run.logs, line)
		run.mu.Unlock()
		m.emit("run:log", map[string]any{"runId": runID, "line": line})
	}

	logSink(model.LogLine{Level: "INFO", Text: "Instance created, project=" + run.snapshot().Project})
	out, err := src.Execute(ctx, sql, progress, logSink)
	// desc 的结果是一大段 ASCII 边框文本，转成真正的多列表格再交给界面
	if out != nil && err == nil && isDescStatement(sql) {
		out = reshapeDescTables(out)
	}
	duration := time.Since(started)

	run.mu.Lock()
	run.state.DurationMs = duration.Milliseconds()
	switch {
	case errors.Is(err, context.Canceled) || ctx.Err() != nil:
		run.state.Status = "cancelled"
		run.state.Stage = "已取消"
		run.state.Message = "作业已被终止"
		if run.state.Error == "" {
			run.state.Error = "执行被取消"
		}
	case err != nil:
		run.state.Status = "failed"
		run.state.Stage = "失败"
		run.state.Error = err.Error()
		run.state.Message = err.Error()
	default:
		run.state.Status = "success"
		run.state.Stage = "完成"
		run.state.Progress = 100
		run.state.Message = out.Message
		if out != nil {
			run.state.InstanceID = out.InstanceID
			run.state.Logview = out.Logview
			run.state.AffectedRows = out.Affected
			run.sets = out.Data
			run.state.ResultSets = out.ResultSets
			limit := int(m.maxRows.Load())
			for i := range run.state.ResultSets {
				if len(run.sets) <= i {
					run.sets = append(run.sets, nil)
				}
				// 只保留前 limit 行，行数仍按真实总数显示，另用 truncated 标记
				if limit > 0 && len(run.sets[i]) > limit {
					run.sets[i] = run.sets[i][:limit]
					run.state.ResultSets[i].Truncated = true
				}
			}
		}
	}
	snap := run.state
	run.mu.Unlock()

	if snap.Status != "running" && snap.InstanceID != "" {
		logSink(model.LogLine{Level: "SUCCESS", Text: fmt.Sprintf("Instance completed with status %s in %s", snap.Status, duration.Round(time.Millisecond))})
	}
	m.emit("run:update", snap)
	if m.OnDone != nil {
		m.OnDone(snap)
	}
	m.emit("run:done", snap)
}

func (m *Manager) pruneLocked() {
	if len(m.order) <= m.maxRuns {
		return
	}
	drop := len(m.order) - m.maxRuns
	kept := make([]string, 0, m.maxRuns)
	for i, id := range m.order {
		r, ok := m.runs[id]
		if i < drop {
			// 运行中的作业不裁剪，否则长查询会被静默掐断
			if ok && r.snapshot().Status == "running" {
				kept = append(kept, id)
				continue
			}
			if ok && r.cancel != nil {
				r.cancel()
			}
			delete(m.runs, id)
			continue
		}
		kept = append(kept, id)
	}
	m.order = kept
}

func (r *Run) snapshot() model.RunState {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.state
}

// Get 返回状态快照。
func (m *Manager) Get(runID string) (model.RunState, bool) {
	m.mu.Lock()
	run, ok := m.runs[runID]
	m.mu.Unlock()
	if !ok {
		return model.RunState{}, false
	}
	return run.snapshot(), true
}

// Page 分页读取结果集。
func (m *Manager) Page(runID string, setIdx, offset, limit int) (*model.ResultPage, error) {
	m.mu.Lock()
	run, ok := m.runs[runID]
	m.mu.Unlock()
	if !ok {
		return nil, errors.New("执行记录已过期，请重新运行")
	}
	run.mu.RLock()
	defer run.mu.RUnlock()

	if setIdx < 0 || setIdx >= len(run.state.ResultSets) {
		return nil, fmt.Errorf("结果集 %d 不存在", setIdx+1)
	}
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 5000 {
		limit = 5000
	}
	rows := [][]string{}
	var all [][]string
	if setIdx < len(run.sets) {
		all = run.sets[setIdx]
	}
	total := len(all)
	if offset < total {
		end := offset + limit
		if end > total {
			end = total
		}
		rows = all[offset:end]
	}
	return &model.ResultPage{
		Columns: run.state.ResultSets[setIdx].Columns,
		Rows:    rows,
		Offset:  offset,
		Total:   total,
	}, nil
}

// Logs 返回本次执行的日志。
func (m *Manager) Logs(runID string) []model.LogLine {
	m.mu.Lock()
	run, ok := m.runs[runID]
	m.mu.Unlock()
	if !ok {
		return nil
	}
	run.mu.RLock()
	defer run.mu.RUnlock()
	out := make([]model.LogLine, len(run.logs))
	copy(out, run.logs)
	return out
}

// Cancel 终止执行。
func (m *Manager) Cancel(runID string) error {
	m.mu.Lock()
	run, ok := m.runs[runID]
	m.mu.Unlock()
	if !ok {
		return errors.New("执行记录不存在")
	}
	run.mu.RLock()
	status := run.state.Status
	run.mu.RUnlock()
	if status != "running" {
		return errors.New("作业已结束")
	}
	if run.cancel != nil {
		run.cancel()
	}
	return nil
}

// Drop 丢弃一条执行记录，界面关掉结果面板时调用。
// 结果行可能几百 MB，关掉面板还留在内存里没有任何意义；跑着的先取消再丢，
// 否则后台协程会往一个没人看的记录里继续拉数据。
func (m *Manager) Drop(runID string) {
	m.mu.Lock()
	run, ok := m.runs[runID]
	if ok {
		delete(m.runs, runID)
		for i, id := range m.order {
			if id == runID {
				m.order = append(m.order[:i], m.order[i+1:]...)
				break
			}
		}
	}
	m.mu.Unlock()

	if ok && run.cancel != nil {
		run.cancel()
	}
}

// Recent 返回最近的执行记录（按开始时间倒序）。
func (m *Manager) Recent() []model.RunState {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.RunState, 0, len(m.order))
	for i := len(m.order) - 1; i >= 0; i-- {
		if r, ok := m.runs[m.order[i]]; ok {
			out = append(out, r.snapshot())
		}
	}
	return out
}

// LogsOf 返回某次执行的日志（runId 不可用时返回空）。
func (m *Manager) LogsOf(runID string) []model.LogLine { return m.Logs(runID) }

// AllRows 返回完整行数据，供导出使用。
func (m *Manager) AllRows(runID string, setIdx int) ([]model.Column, [][]string, error) {
	m.mu.Lock()
	run, ok := m.runs[runID]
	m.mu.Unlock()
	if !ok {
		return nil, nil, errors.New("执行记录已过期，请重新运行后再导出")
	}
	run.mu.RLock()
	defer run.mu.RUnlock()
	if setIdx < 0 || setIdx >= len(run.state.ResultSets) {
		return nil, nil, fmt.Errorf("结果集 %d 不存在", setIdx+1)
	}
	cols := run.state.ResultSets[setIdx].Columns
	var rows [][]string
	if setIdx < len(run.sets) {
		rows = run.sets[setIdx]
	}
	return cols, rows, nil
}
