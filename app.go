package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"OdpsPilot/internal/engine"
	"OdpsPilot/internal/exporter"
	"OdpsPilot/internal/importer"
	"OdpsPilot/internal/meta"
	"OdpsPilot/internal/model"
	"OdpsPilot/internal/sqlutil"
	"OdpsPilot/internal/store"
)

// Version 应用版本，打包时可用 -ldflags 覆盖。
var Version = "2.1.0"

// App 是暴露给前端的门面，所有导出方法都会生成 TS 绑定。
type App struct {
	ctx  context.Context
	st   *store.Store
	pool *engine.Pool
	runs *engine.Manager
	meta *meta.Cache

	// 后台元数据刷新循环
	metaStop chan struct{}
	metaBusy atomic.Bool
	metaWG   sync.WaitGroup

	// 同一时间只允许一个导入任务，避免并发写同一张表互相干扰
	importMu     sync.Mutex
	importCancel context.CancelFunc
	importing    bool
}

// Bootstrap 首屏一次性下发的数据。
type Bootstrap struct {
	Connections  []model.Connection `json:"connections"`
	ActiveConnID string             `json:"activeConnId"`
	Settings     model.Settings     `json:"settings"`
	Folders      []string           `json:"folders"`
	SQLFiles     []model.SQLFile    `json:"sqlFiles"`
	Favorites    []string           `json:"favorites"`
	App          model.AppInfo      `json:"app"`
}

// NewApp 初始化应用。
func NewApp() (*App, error) {
	dir, err := dataDir()
	if err != nil {
		return nil, err
	}
	st, err := store.Open(dir)
	if err != nil {
		return nil, err
	}
	a := &App{st: st, meta: meta.Open(dir)}
	a.pool = engine.NewPool(st)
	a.runs = engine.NewManager(a.emit)
	a.runs.OnDone = a.onRunDone
	// 作业真正到达服务端（拿到 instanceID）后，才把这条连接纠正成「已连接」
	a.runs.OnSubmitted = func(connID, instanceID string) {
		a.st.SetConnectionStatus(connID, "connected", "")
	}
	a.runs.SetRowLimit(st.Settings().MaxDisplayRows)
	return a, nil
}

// startup 保存 Wails 上下文。
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.startMetaRefresher()
}

// domReady 前端加载完成后回调：此刻无边框窗口必然已创建，可以挂圆角。
func (a *App) domReady(ctx context.Context) {
	enableRoundedCorners(windowTitle)
}

// shutdown 关闭缓存连接。
func (a *App) shutdown(ctx context.Context) {
	if a.metaStop != nil {
		close(a.metaStop)
		a.metaStop = nil
	}
	// 后台刷新最多 3 分钟，退出最多等 3 秒，不阻塞关窗
	done := make(chan struct{})
	go func() {
		a.metaWG.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
	if err := a.st.Close(); err != nil {
		log.Printf("[store] 退出时落盘失败: %v", err)
	}
	a.pool.CloseAll()
}

func (a *App) emit(event string, payload any) {
	if a.ctx == nil {
		return
	}
	wailsRuntime.EventsEmit(a.ctx, event, payload)
}

func (a *App) onRunDone(state model.RunState) {
	rows := 0
	if len(state.ResultSets) > 0 {
		rows = state.ResultSets[0].RowCount
	}
	entry := model.HistoryEntry{
		ID:         store.NewID("h"),
		RunID:      state.RunID,
		ConnID:     state.ConnID,
		ConnName:   state.ConnName,
		InstanceID: state.InstanceID,
		SQL:        state.SQL,
		Summary:    summarizeSQL(state.SQL),
		Status:     state.Status,
		StartedAt:  state.StartedAt,
		DurationMs: state.DurationMs,
		RowCount:   rows,
		Error:      state.Error,
		Logview:    state.Logview,
	}
	a.st.AddHistory(entry)
	a.emit("history:changed", nil)
}

func summarizeSQL(sql string) string {
	s := strings.Join(strings.Fields(sql), " ")
	if r := []rune(s); len(r) > 120 {
		return string(r[:120]) + "…"
	}
	return s
}

// ---------------- 引导 ----------------

// Bootstrap 返回首屏数据。
func (a *App) Bootstrap() (Bootstrap, error) {
	return Bootstrap{
		Connections:  a.connectionViews(),
		ActiveConnID: a.st.ActiveConnID(),
		Settings:     a.st.Settings(),
		Folders:      nonNil(a.st.Folders()),
		SQLFiles:     nonNil(a.st.SQLFiles()),
		Favorites:    nonNil(a.st.Favorites()),
		App:          a.appInfo(),
	}, nil
}

func (a *App) appInfo() model.AppInfo {
	dir := ""
	if a.st != nil {
		dir = a.st.Dir()
	}
	return model.AppInfo{
		Version:   Version,
		GoVersion: runtime.Version(),
		DataDir:   dir,
		Platform:  runtime.GOOS + "/" + runtime.GOARCH,
	}
}

// GetAppInfo 返回版本与环境信息。
func (a *App) GetAppInfo() model.AppInfo { return a.appInfo() }

// ---------------- 窗口 ----------------

// Minimise 最小化窗口。
func (a *App) Minimise() { wailsRuntime.WindowMinimise(a.ctx) }

// ToggleMaximise 最大化 / 还原。
func (a *App) ToggleMaximise() { wailsRuntime.WindowToggleMaximise(a.ctx) }

// IsMaximised 返回窗口当前是否处于最大化，标题栏据此切换「最大化 / 还原」图标。
func (a *App) IsMaximised() bool { return wailsRuntime.WindowIsMaximised(a.ctx) }

// CloseApp 退出应用。
func (a *App) CloseApp() { wailsRuntime.Quit(a.ctx) }

// OpenExternal 用系统浏览器打开链接。
func (a *App) OpenExternal(url string) error {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return errors.New("只允许打开 http/https 链接")
	}
	wailsRuntime.BrowserOpenURL(a.ctx, url)
	return nil
}

// ---------------- 连接 ----------------

// nonNil 把 nil 切片规范成空切片。Go 的 nil 切片会序列化成 JSON 的 null，
// 前端读 .length 会直接抛错，整页渲染中断（「运行中作业」就这么白过一次）。
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// normalizeRun 保证执行记录里的切片字段不是 nil。
func normalizeRun(st model.RunState) model.RunState {
	st.ResultSets = nonNil(st.ResultSets)
	return st
}

// normalizePage 保证结果页的列与行都是数组。
func normalizePage(p *model.ResultPage) *model.ResultPage {
	if p == nil {
		return nil
	}
	p.Columns = nonNil(p.Columns)
	p.Rows = nonNil(p.Rows)
	return p
}

func (a *App) connectionViews() []model.Connection {
	recs := a.st.Connections()
	out := make([]model.Connection, 0, len(recs))
	for _, r := range recs {
		out = append(out, toView(r))
	}
	return out
}

func toView(r store.Record) model.Connection {
	return model.Connection{
		ID:           r.ID,
		Name:         r.Name,
		Project:      r.Project,
		Endpoint:     r.Endpoint,
		TunnelHost:   r.TunnelHost,
		AccessID:     r.AccessID,
		AccessIDMask: maskID(r.AccessID),
		HasKey:       r.AccessKey != "",
		Desc:         r.Desc,
		Mock:         r.Mock,
		Status:       r.Status,
		LastTestedAt: r.LastTested,
		LastError:    r.LastError,
	}
}

func maskID(id string) string {
	if len(id) <= 8 {
		if len(id) <= 3 {
			return id
		}
		return id[:2] + "***"
	}
	return id[:6] + "******" + id[len(id)-4:]
}

// ListConnections 连接列表。
func (a *App) ListConnections() []model.Connection { return a.connectionViews() }

// SaveConnection 新增或更新连接。
func (a *App) SaveConnection(in model.ConnectionInput) (model.Connection, error) {
	rec, err := a.st.UpsertConnection(in)
	if err != nil {
		return model.Connection{}, err
	}
	a.pool.Invalidate(rec.ID)
	return toView(rec), nil
}

// DeleteConnection 删除连接。
func (a *App) DeleteConnection(id string) error {
	if err := a.st.DeleteConnection(id); err != nil {
		return err
	}
	a.pool.Invalidate(id)
	return nil
}

// DisconnectConnection 断开连接：释放本地缓存的客户端、HTTP 空闲连接与该连接的作业日志。
// MaxCompute 走 HTTP API，服务端没有会话概念，断开只做本地回收，下次使用会自动重连。
func (a *App) DisconnectConnection(connID string) (model.Connection, error) {
	rec, ok := a.st.Connection(connID)
	if !ok {
		return model.Connection{}, errors.New("连接不存在或已删除")
	}
	a.pool.Invalidate(connID)
	a.st.MarkDisconnected(connID)
	rec.Status, rec.LastError = "disconnected", ""
	return toView(rec), nil
}

// TestConnection 测试连通性并记录结果。
func (a *App) TestConnection(id string) (model.Connection, error) {
	rec, ok := a.st.Connection(id)
	if !ok {
		return model.Connection{}, errors.New("连接不存在")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if rec.Mock {
		a.st.SetConnectionStatus(id, "connected", "")
		rec.Status = "connected"
		rec.LastTested = time.Now().Format("2006-01-02 15:04")
		return toView(rec), nil
	}

	src, err := a.pool.Get(id)
	if err != nil {
		a.st.SetConnectionStatus(id, "error", err.Error())
		rec.Status, rec.LastError = "error", err.Error()
		rec.LastTested = time.Now().Format("2006-01-02 15:04")
		return toView(rec), err
	}
	if err := src.Ping(ctx); err != nil {
		msg := friendlyNetErr(err)
		a.st.SetConnectionStatus(id, "error", msg)
		rec.Status, rec.LastError = "error", msg
		rec.LastTested = time.Now().Format("2006-01-02 15:04")
		return toView(rec), errors.New(msg)
	}
	a.st.SetConnectionStatus(id, "connected", "")
	rec.Status, rec.LastError = "connected", ""
	rec.LastTested = time.Now().Format("2006-01-02 15:04")
	return toView(rec), nil
}

func friendlyNetErr(err error) string {
	msg := err.Error()
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "no such host"), strings.Contains(low, "dial tcp"):
		return "网络不可达，请检查 Endpoint 与网络代理：" + msg
	case strings.Contains(low, "timeout"), strings.Contains(low, "deadline exceeded"):
		return "连接超时，请检查 Endpoint / 网络：" + msg
	case strings.Contains(low, "403"), strings.Contains(low, "signature"):
		return "鉴权失败，请检查 AccessId / AccessKey：" + msg
	case strings.Contains(low, "404"):
		return "Project 不存在或无权访问：" + msg
	default:
		return msg
	}
}

// ActivateConnection 切换当前连接。
func (a *App) ActivateConnection(id string) error {
	return a.st.SetActive(id)
}

// ExportConnections 导出连接配置到 JSON 文件，返回路径。
func (a *App) ExportConnections(includeSecrets bool) (string, error) {
	path, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "导出连接配置",
		DefaultFilename: "odpspilot-connections.json",
		Filters:         []wailsRuntime.FileFilter{{DisplayName: "JSON", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	type exportItem struct {
		Name       string `json:"name"`
		Project    string `json:"project"`
		Endpoint   string `json:"endpoint"`
		TunnelHost string `json:"tunnelHost,omitempty"`
		AccessID   string `json:"accessId"`
		AccessKey  string `json:"accessKey,omitempty"`
		Desc       string `json:"desc,omitempty"`
		Mock       bool   `json:"mock,omitempty"`
	}
	var items []exportItem
	for _, r := range a.st.Connections() {
		item := exportItem{Name: r.Name, Project: r.Project, Endpoint: r.Endpoint, TunnelHost: r.TunnelHost, AccessID: r.AccessID, Desc: r.Desc, Mock: r.Mock}
		if includeSecrets {
			if key, err := a.st.Secret(r); err == nil {
				item.AccessKey = key
			}
		}
		items = append(items, item)
	}
	raw, err := json.MarshalIndent(map[string]any{"version": 1, "connections": items}, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// ImportConnectionsResult 导入连接配置的结果，失败条目带原因。
type ImportConnectionsResult struct {
	Imported int      `json:"imported"`
	Failed   []string `json:"failed"`
}

// ImportConnections 从 JSON 文件导入连接，返回导入/失败明细。
func (a *App) ImportConnections() (*ImportConnectionsResult, error) {
	path, err := wailsRuntime.OpenFileDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title:   "导入连接配置",
		Filters: []wailsRuntime.FileFilter{{DisplayName: "JSON", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Connections []struct {
			Name       string `json:"name"`
			Project    string `json:"project"`
			Endpoint   string `json:"endpoint"`
			TunnelHost string `json:"tunnelHost"`
			AccessID   string `json:"accessId"`
			AccessKey  string `json:"accessKey"`
			Desc       string `json:"desc"`
			Mock       bool   `json:"mock"`
		} `json:"connections"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("配置文件格式不正确: %w", err)
	}
	res := &ImportConnectionsResult{Failed: []string{}}
	for _, c := range payload.Connections {
		if _, err := a.st.UpsertConnection(model.ConnectionInput{
			Name: c.Name, Project: c.Project, Endpoint: c.Endpoint, TunnelHost: c.TunnelHost,
			AccessID: c.AccessID, AccessKey: c.AccessKey, Desc: c.Desc, Mock: c.Mock,
		}); err != nil {
			res.Failed = append(res.Failed, fmt.Sprintf("%s（%s）", c.Name, err.Error()))
			continue
		}
		res.Imported++
	}
	if res.Imported == 0 && len(res.Failed) > 0 {
		return nil, fmt.Errorf("全部 %d 条导入失败：%s", len(res.Failed), strings.Join(res.Failed, "；"))
	}
	return res, nil
}

// ---------------- 执行 ----------------

// RunSQL 提交执行，返回 runId。
func (a *App) RunSQL(connID, sql string) (string, error) {
	rec, ok := a.st.Connection(connID)
	if !ok {
		return "", errors.New("请先选择一个可用连接")
	}
	src, err := a.pool.Get(connID)
	if err != nil {
		return "", err
	}
	// MaxCompute 要求语句以分号结尾，单条执行时切分结果不带分号，这里统一补齐
	sql = sqlutil.EnsureSemicolon(sql)
	// 没写 LIMIT 的查询按设置补一个，避免 SELECT * 直接拉回几十万行
	stmt, autoLimit := sqlutil.ApplyLimit(sql, a.st.Settings().DefaultLimit)
	runID, err := a.runs.Start(rec.ID, rec.Name, rec.Project, src, stmt, autoLimit)
	if err != nil {
		return "", err
	}
	// 连接状态不在这里改：Start 只是起了个 goroutine，一个网络请求都还没发出去，
	// 此刻标「已连接」就是谎报（Endpoint 写错、AK 失效也照样显示已连接）。
	// 真正的时机在 Manager.OnSubmitted —— 数据源拿到 instanceID 之后。
	return runID, nil
}

// CancelRun 终止执行。
func (a *App) CancelRun(runID string) error { return a.runs.Cancel(runID) }

// DropRun 丢弃一次执行的内存记录（界面关掉结果面板时调用）。
// 结果集可能占几百 MB，关掉面板就该释放；仍在跑的会先被取消。
func (a *App) DropRun(runID string) { a.runs.Drop(runID) }

// GetRun 查询执行状态。
func (a *App) GetRun(runID string) (model.RunState, error) {
	st, ok := a.runs.Get(runID)
	if !ok {
		return model.RunState{}, errors.New("执行记录不存在")
	}
	return normalizeRun(st), nil
}

// GetRunStages 返回运行中作业的实时阶段（查询页执行链路图定时刷新用）。
// 只拉阶段进度与明细，比完整日志轻；实例还没生成时返回空列表由界面显示等待态。
func (a *App) GetRunStages(runID string) ([]model.StageInfo, error) {
	st, ok := a.runs.Get(runID)
	if !ok {
		return nil, errors.New("执行记录不存在")
	}
	if st.InstanceID == "" {
		return []model.StageInfo{}, nil
	}
	src, err := a.pool.Get(st.ConnID)
	if err != nil {
		return nil, err
	}
	ss, ok := src.(engine.StageSource)
	if !ok {
		return []model.StageInfo{}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := ss.InstanceStages(ctx, st.InstanceID)
	if err != nil {
		return nil, err
	}
	return nonNil(out), nil
}

// GetResultPage 分页读取结果。
func (a *App) GetResultPage(runID string, setIndex, offset, limit int) (model.ResultPage, error) {
	page, err := a.runs.Page(runID, setIndex, offset, limit)
	if err != nil {
		return model.ResultPage{}, err
	}
	out := normalizePage(page)
	return *out, nil
}

// GetRunLogs 返回本次执行的日志行。
func (a *App) GetRunLogs(runID string) []model.LogLine { return nonNil(a.runs.Logs(runID)) }

// RecentRuns 返回本次会话最近的执行记录。
func (a *App) RecentRuns() []model.RunState {
	list := a.runs.Recent()
	out := make([]model.RunState, 0, len(list))
	for _, st := range list {
		out = append(out, normalizeRun(st))
	}
	return out
}

// FormatSQL 格式化 SQL。
func (a *App) FormatSQL(sql string) string { return sqlutil.Format(sql) }

// PrecheckSQL 静态预检。
func (a *App) PrecheckSQL(sql string) model.PrecheckResult { return sqlutil.Precheck(sql) }

// ExportResult 导出结果集，返回写入路径。
// 结果集被「最大显示行数」截断时拒绝导出：静默导出半截数据比报错更危险。
func (a *App) ExportResult(runID string, setIndex int, format string) (string, error) {
	cols, rows, err := a.runs.AllRows(runID, setIndex)
	if err != nil {
		return "", err
	}
	if len(cols) == 0 {
		return "", errors.New("该结果集没有可导出的列")
	}
	if st, ok := a.runs.Get(runID); ok && setIndex >= 0 && setIndex < len(st.ResultSets) && st.ResultSets[setIndex].Truncated {
		return "", fmt.Errorf(
			"该结果集已按设置截断为 %d 行，导出会丢数据；请调大设置中的「最大显示行数」，或给查询加更精确的过滤/LIMIT 后重试",
			len(rows))
	}
	ext := map[string]string{"csv": ".csv", "json": ".json", "txt": ".txt", "xlsx": ".xlsx", "excel": ".xlsx"}[strings.ToLower(format)]
	if ext == "" {
		return "", errors.New("不支持的导出格式")
	}
	defaultName := fmt.Sprintf("odpspilot_%s%s", time.Now().Format("20060102_150405"), ext)
	path, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "导出结果集",
		DefaultFilename: defaultName,
		Filters:         []wailsRuntime.FileFilter{{DisplayName: strings.ToUpper(strings.TrimPrefix(ext, ".")), Pattern: "*" + ext}},
	})
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", errors.New("已取消导出")
	}
	if _, err := exporter.Write(path, format, cols, rows); err != nil {
		return "", err
	}
	return path, nil
}

// ---------------- 历史 ----------------

// ListHistory 执行历史。
func (a *App) ListHistory() []model.HistoryEntry { return nonNil(a.st.History()) }

// ClearHistory 清空历史。connID 为空表示清空全部，非空只清该连接的记录。
func (a *App) ClearHistory(connID string) error { return a.st.ClearHistory(connID) }

// DeleteHistory 删除单条历史。
func (a *App) DeleteHistory(id string) error { return a.st.DeleteHistory(id) }

// ---------------- SQL 库 ----------------

// ListSQLFiles 全部脚本。
func (a *App) ListSQLFiles() []model.SQLFile { return nonNil(a.st.SQLFiles()) }

// ListFolders 目录列表。
func (a *App) ListFolders() []string { return nonNil(a.st.Folders()) }

// SaveSQLFile 保存脚本。
func (a *App) SaveSQLFile(f model.SQLFile) (model.SQLFile, error) {
	saved, err := a.st.SaveSQLFile(f)
	if err != nil {
		return model.SQLFile{}, err
	}
	a.emit("sqllib:changed", nil)
	return saved, nil
}

// DeleteSQLFile 删除脚本。
func (a *App) DeleteSQLFile(id string) error {
	if err := a.st.DeleteSQLFile(id); err != nil {
		return err
	}
	a.emit("sqllib:changed", nil)
	return nil
}

// CreateFolder 新建目录。
func (a *App) CreateFolder(name string) error {
	if err := a.st.AddFolder(name); err != nil {
		return err
	}
	a.emit("sqllib:changed", nil)
	return nil
}

// DeleteFolder 删除目录。
func (a *App) DeleteFolder(name string) error {
	if err := a.st.DeleteFolder(name); err != nil {
		return err
	}
	a.emit("sqllib:changed", nil)
	return nil
}

// ImportSQLFile 选择本地 .sql 导入到库。
func (a *App) ImportSQLFile(folder string) (model.SQLFile, error) {
	path, err := wailsRuntime.OpenFileDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title:   "导入 SQL 文件",
		Filters: []wailsRuntime.FileFilter{{DisplayName: "SQL", Pattern: "*.sql"}},
	})
	if err != nil || path == "" {
		return model.SQLFile{}, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return model.SQLFile{}, err
	}
	if len(raw) > 4<<20 {
		return model.SQLFile{}, errors.New("文件超过 4MB，不适合放入 SQL 库")
	}
	saved, err := a.st.SaveSQLFile(model.SQLFile{
		Name:    filepath.Base(path),
		Folder:  folder,
		Content: string(raw),
		Desc:    "从本地导入",
	})
	if err != nil {
		return model.SQLFile{}, err
	}
	a.emit("sqllib:changed", nil)
	return saved, nil
}

// ---------------- 表 ----------------

// ListTables 表列表。默认走缓存，force=true 强制回源。
// 缓存过期与否由设置里的自动刷新间隔控制，这里不做时间判断——
// 用户点「刷新」就一定要拿到新数据，其余场景优先保证打开速度。
func (a *App) ListTables(connID, keyword string, force bool) (*model.TableListResult, error) {
	kw := strings.ToLower(strings.TrimSpace(keyword))
	cached, hasCache := a.meta.TableList(connID)

	// 只有开启缓存且不是强制刷新时才直接命中缓存
	if !force && hasCache && a.st.Settings().MetaCacheEnabled {
		return buildTableResult(cached, kw, true, ""), nil
	}

	tables, err := a.fetchTables(connID)
	if err != nil {
		// 刷新失败但有旧缓存：把旧数据交给界面，同时给出提示，避免一片空白
		if hasCache {
			return buildTableResult(cached, kw, true, "刷新失败，显示的是 "+cached.FetchedAt.Format("01-02 15:04")+" 的缓存："+err.Error()), nil
		}
		return nil, err
	}
	entry := a.meta.PutTables(connID, tables)
	return buildTableResult(entry, kw, false, ""), nil
}

// RefreshTables 强制刷新表列表（供后台定时任务与手动刷新共用）。
func (a *App) RefreshTables(connID string) (*model.TableListResult, error) {
	return a.ListTables(connID, "", true)
}

// fetchTables 从数据源拉全量表列表并写入缓存。
func (a *App) fetchTables(connID string) ([]model.TableInfo, error) {
	src, err := a.pool.Get(connID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return src.Tables(ctx, "")
}

func buildTableResult(e *meta.TableEntry, kw string, fromCache bool, warning string) *model.TableListResult {
	out := make([]model.TableInfo, 0, len(e.Tables))
	for _, t := range e.Tables {
		if kw != "" && !matchTable(t, kw) {
			continue
		}
		out = append(out, t)
	}
	return &model.TableListResult{
		Tables:    out,
		Total:     len(e.Tables),
		FetchedAt: e.FetchedAt.Format("2006-01-02 15:04:05"),
		FromCache: fromCache,
		AgeSec:    int(time.Since(e.FetchedAt).Seconds()),
		Warning:   warning,
	}
}

func matchTable(t model.TableInfo, kw string) bool {
	if strings.Contains(strings.ToLower(t.Name), kw) {
		return true
	}
	return t.Comment != "" && strings.Contains(strings.ToLower(t.Comment), kw)
}

// GetTable 表详情（含字段与分区）。force=true 跳过缓存重新读取。
func (a *App) GetTable(connID, name string, force bool) (*model.TableDetail, error) {
	if !force {
		if d, ok := a.meta.Detail(connID, name); ok {
			return d, nil
		}
	}
	src, err := a.pool.Get(connID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	d, err := src.Table(ctx, name)
	if err != nil {
		return nil, err
	}
	// 后端 nil 切片会被序列化成 null，前端读 .length 会直接抛错导致整页白屏
	if d.Columns == nil {
		d.Columns = []model.ColumnInfo{}
	}
	if d.Partitions == nil {
		d.Partitions = []model.PartitionInfo{}
	}
	a.meta.PutDetail(connID, d)
	return d, nil
}

// GetTableGrants 查表的对外授权。做一次 SHOW GRANTS，比较慢，前端切到「权限」页才拉。
func (a *App) GetTableGrants(connID, name string) (*model.TableGrants, error) {
	src, err := a.pool.Get(connID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	return src.TableGrants(ctx, name)
}

// PreviewTable 预览表数据。
func (a *App) PreviewTable(connID, name string, limit int) (*model.ResultPage, error) {
	src, err := a.pool.Get(connID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	page, err := src.Preview(ctx, name, limit)
	return normalizePage(page), err
}

// ChooseImportFile 弹出文件选择框，并返回按自动识别参数解析出的预览。
func (a *App) ChooseImportFile() (*model.ImportPreview, error) {
	path, err := wailsRuntime.OpenFileDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title: "选择要导入的数据文件",
		Filters: []wailsRuntime.FileFilter{
			{DisplayName: "数据文件 (*.csv;*.tsv;*.txt)", Pattern: "*.csv;*.tsv;*.txt"},
			{DisplayName: "全部文件", Pattern: "*.*"},
		},
	})
	if err != nil {
		return nil, err
	}
	if path == "" {
		return nil, nil // 用户取消
	}
	opt, err := importer.Sniff(path)
	if err != nil {
		return nil, fmt.Errorf("识别文件格式失败: %w", err)
	}
	return a.buildPreview(path, model.ImportOptions{
		Delimiter: opt.Delimiter,
		HasHeader: opt.HasHeader,
		Encoding:  opt.Encoding,
	})
}

// PreviewImport 按用户调整后的参数（分隔符/编码/表头）重新解析文件。
func (a *App) PreviewImport(path string, opt model.ImportOptions) (*model.ImportPreview, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("未选择文件")
	}
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("文件无法读取: %w", err)
	}
	return a.buildPreview(path, opt)
}

func (a *App) buildPreview(path string, opt model.ImportOptions) (*model.ImportPreview, error) {
	pv, err := importer.Inspect(path, importer.Options{
		Delimiter: opt.Delimiter,
		HasHeader: opt.HasHeader,
		Encoding:  opt.Encoding,
	}, 12)
	if err != nil {
		return nil, fmt.Errorf("解析文件失败: %w", err)
	}
	return &model.ImportPreview{
		Path:      pv.Path,
		Name:      pv.Name,
		Size:      pv.Size,
		Delimiter: pv.Delimiter,
		Encoding:  pv.Encoding,
		HasHeader: pv.HasHeader,
		Header:    pv.Header,
		Rows:      pv.Rows,
		ScanLines: pv.ScanLines,
	}, nil
}

// ImportTableData 执行导入。进度通过 import:progress 事件推送，可调 CancelImport 中止。
func (a *App) ImportTableData(req model.ImportRequest) (*model.ImportResult, error) {
	src, err := a.pool.Get(req.ConnID)
	if err != nil {
		return nil, err
	}

	a.importMu.Lock()
	if a.importing {
		a.importMu.Unlock()
		return nil, errors.New("已有导入任务在运行，请等待完成或先取消")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	a.importing = true
	a.importCancel = cancel
	a.importMu.Unlock()

	defer func() {
		cancel()
		a.importMu.Lock()
		a.importing = false
		a.importCancel = nil
		a.importMu.Unlock()
	}()

	progress := func(stage string, pct int, msg string) {
		a.emit("import:progress", map[string]any{
			"table":   req.Table,
			"stage":   stage,
			"percent": pct,
			"message": msg,
		})
	}
	logSink := func(l model.LogLine) {
		a.emit("import:log", map[string]any{"table": req.Table, "level": l.Level, "text": l.Text})
	}

	res, err := src.ImportTable(ctx, req, progress, logSink)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, errors.New("导入已取消")
		}
		return nil, err
	}
	// 导入会改变行数与分区，表详情缓存必须失效
	a.meta.InvalidateTable(req.ConnID, req.Table)
	// 导入会改变行数，通知界面刷新表详情
	a.emit("table:changed", map[string]any{"connId": req.ConnID, "table": req.Table})
	return res, nil
}

// CancelImport 中止正在运行的导入。
func (a *App) CancelImport() {
	a.importMu.Lock()
	cancel := a.importCancel
	a.importMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// ListFavorites 收藏表。
func (a *App) ListFavorites() []string { return nonNil(a.st.Favorites()) }

// ToggleFavorite 切换收藏，返回收藏后的状态。
func (a *App) ToggleFavorite(name string) (bool, error) {
	return a.st.ToggleFavorite(name)
}

// ---------------- 作业 ----------------

// ListRunning 运行中的实例。
func (a *App) ListRunning(connID string) ([]model.InstanceInfo, error) {
	src, err := a.pool.Get(connID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	out, err := src.RunningInstances(ctx)
	return nonNil(out), err
}

// TerminateInstance 终止实例。
func (a *App) TerminateInstance(connID, instanceID string) error {
	src, err := a.pool.Get(connID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	return src.Terminate(ctx, instanceID)
}

// GetInstanceLog 实例日志。
func (a *App) GetInstanceLog(connID, instanceID string) (*model.InstanceLog, error) {
	src, err := a.pool.Get(connID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	log, err := src.InstanceLog(ctx, instanceID)
	if log != nil {
		log.Lines = nonNil(log.Lines)
		log.Tasks = nonNil(log.Tasks)
		log.Stages = nonNil(log.Stages)
	}
	return log, err
}

// GetLogviewURL 生成 Logview 链接。
func (a *App) GetLogviewURL(connID, instanceID string) (string, error) {
	src, err := a.pool.Get(connID)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	return src.Logview(ctx, instanceID)
}

// ---------------- 资源 ----------------

// ListResources 项目资源。
func (a *App) ListResources(connID string) ([]model.ResourceInfo, error) {
	src, err := a.pool.Get(connID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, err := src.Resources(ctx)
	return nonNil(out), err
}

// ListFunctions 注册的 UDF。
func (a *App) ListFunctions(connID string) ([]model.FunctionInfo, error) {
	src, err := a.pool.Get(connID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, err := src.Functions(ctx)
	return nonNil(out), err
}

// DeleteResource 删除资源。
func (a *App) DeleteResource(connID, name string) error {
	src, err := a.pool.Get(connID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	return src.DeleteResource(ctx, name)
}

// ---------------- 设置 ----------------

// GetSettings 读取设置。
func (a *App) GetSettings() model.Settings { return a.st.Settings() }

// SaveSettings 保存设置。
func (a *App) SaveSettings(s model.Settings) error {
	if s.Theme == "" {
		s.Theme = "sky"
	}
	if s.MetaAutoRefreshMin < 0 {
		s.MetaAutoRefreshMin = 0
	}
	if err := a.st.SaveSettings(s); err != nil {
		return err
	}
	// 行数上限改了要立即对后续执行生效
	a.runs.SetRowLimit(s.MaxDisplayRows)
	return nil
}

// ---------------- 元数据缓存 ----------------

// GetMetaCacheInfo 当前连接的缓存概况。
func (a *App) GetMetaCacheInfo(connID string) meta.Info {
	if connID == "" {
		connID = a.st.ActiveConnID()
	}
	return a.meta.Info(connID)
}

// ClearMetaCache 清空全部元数据缓存（只删本地缓存文件，不动配置）。
func (a *App) ClearMetaCache() error {
	return a.meta.Clear()
}

// startMetaRefresher 后台按设置间隔刷新当前连接的表列表。
// 只在「已开启缓存 + 间隔大于 0」时工作，且同一时刻只跑一个刷新任务。
func (a *App) startMetaRefresher() {
	if a.metaStop != nil {
		return
	}
	stop := make(chan struct{})
	a.metaStop = stop
	go func() {
		tick := time.NewTicker(30 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				s := a.st.Settings()
				if !s.MetaCacheEnabled || s.MetaAutoRefreshMin <= 0 {
					continue
				}
				connID := a.st.ActiveConnID()
				if connID == "" {
					continue
				}
				age := a.meta.Age(connID)
				// age < 0 表示还没有缓存，等用户第一次打开表浏览再拉，避免启动即打满网络
				if age < 0 || age < time.Duration(s.MetaAutoRefreshMin)*time.Minute {
					continue
				}
				if !a.metaBusy.CompareAndSwap(false, true) {
					continue
				}
				a.metaWG.Add(1)
				go func(id string) {
					defer a.metaWG.Done()
					defer a.metaBusy.Store(false)
					tables, err := a.fetchTables(id)
					if err != nil {
						log.Printf("[meta] 自动刷新失败 conn=%s: %v", id, err)
						return
					}
					e := a.meta.PutTables(id, tables)
					a.emit("tables:refreshed", buildTableResult(e, "", false, ""))
				}(connID)
			}
		}
	}()
}
