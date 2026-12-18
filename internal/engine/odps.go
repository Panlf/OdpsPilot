package engine

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/aliyun/aliyun-odps-go-sdk/odps"
	"github.com/aliyun/aliyun-odps-go-sdk/odps/data"
	"github.com/aliyun/aliyun-odps-go-sdk/odps/tableschema"
	"github.com/aliyun/aliyun-odps-go-sdk/odps/tunnel"
	"golang.org/x/text/encoding/simplifiedchinese"

	"OdpsPilot/internal/model"
	"OdpsPilot/internal/sqlutil"
)

// odpsSource 真实 MaxCompute 数据源。
// Execute 走「提交 → 轮询进度 → 取结果」的异步链路，与作业页的语义保持一致。
type odpsSource struct {
	id      string
	name    string
	project string
	client  *odps.Client
	ins     *odps.Odps
	tunnel  string

	mu   sync.Mutex
	logs map[string][]model.LogLine
	runs map[string]runRef

	// 列注释缓存：表名 → 列名(小写) → 注释。查一次元数据能反复用，按 TTL 过期。
	cmu      sync.Mutex
	comments map[string]cachedComments

	// 单次执行最多拉取的行数，由 Manager 按「最大显示行数」设置注入；
	// 0 值时用默认兜底，避免设置没同步时拉爆内存。
	rowCap atomic.Int64
}

type runRef struct {
	instanceID string
	taskName   string
	sql        string
	startedAt  time.Time
	status     string
}

// NewODPSSource 按连接配置构造数据源。
func NewODPSSource(id, name, project, endpoint, tunnelHost, accessID, accessKey string) (DataSource, error) {
	if strings.TrimSpace(accessID) == "" || strings.TrimSpace(accessKey) == "" {
		return nil, errors.New("缺少 AccessId / AccessKey")
	}
	ep := normalizeEndpoint(endpoint)
	cfg := odps.NewConfig()
	cfg.AccessId = accessID
	cfg.AccessKey = accessKey
	cfg.Endpoint = ep
	cfg.ProjectName = project
	cfg.TunnelEndpoint = tunnelHost

	acc := cfg.GenAccount()
	client, err := odps.NewClient(acc, odps.ClientOptions{
		Endpoint:             ep,
		Project:              project,
		HTTPTimeout:          90 * time.Second,
		TCPConnectionTimeout: durationPtr(20 * time.Second),
	})
	if err != nil {
		return nil, err
	}
	return &odpsSource{
		id:       id,
		name:     name,
		project:  project,
		client:   client,
		ins:      cfg.GenOdps(),
		tunnel:   tunnelHost,
		logs:     map[string][]model.LogLine{},
		runs:     map[string]runRef{},
		comments: map[string]cachedComments{},
	}, nil
}

// defaultRowCap 未收到 RowLimiter 注入时的兜底拉取上限。
const defaultRowCap = 50000

// SetRowCap 由 Manager 在每次执行前注入，随设置即时生效。
func (s *odpsSource) SetRowCap(n int) {
	if n > 0 {
		s.rowCap.Store(int64(n))
	}
}

func durationPtr(d time.Duration) *time.Duration { return &d }

func normalizeEndpoint(ep string) string {
	ep = strings.TrimSpace(ep)
	if ep == "" {
		return ep
	}
	if !strings.Contains(ep, "://") {
		ep = "http://" + ep
	}
	return ep
}

func (s *odpsSource) ID() string { return s.id }

func (s *odpsSource) Ping(ctx context.Context) error {
	return s.client.Ping(ctx)
}

// Execute 提交并等待 SQL 完成。
func (s *odpsSource) Execute(ctx context.Context, sql string, p Progress, log LogSink) (*Outcome, error) {
	started := time.Now()
	job, err := s.client.SubmitSQL(ctx, odps.SQLRequest{Statement: sql})
	if job == nil {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("提交作业失败：服务端未返回实例")
	}
	ref := job.Ref()
	instanceID := ref.InstanceID

	s.mu.Lock()
	s.runs[instanceID] = runRef{instanceID: instanceID, taskName: ref.TaskName, sql: sql, startedAt: started, status: "RUNNING"}
	s.trimLocked()
	s.mu.Unlock()

	// 拿到 instanceID 才算真的通到了服务端，这时才有资格把连接标成「已连接」。
	// 后面即使 SQL 语法错、作业跑失败，连接本身也是好的。
	notifySubmitted(ctx, instanceID)

	// 过程日志同时存一份到实例上，之后在「作业日志」页还能看到提交/排队/完成这几步
	log = s.captureLog(instanceID, log)

	log(model.LogLine{Level: "INFO", Text: "Instance created, id=" + instanceID})
	log(model.LogLine{Level: "INFO", Text: "Submitting SQL job to project " + s.project})
	if err != nil {
		// 提交阶段报错但已有实例：继续跟踪一轮，方便看到真实原因
		log(model.LogLine{Level: "WARN", Text: "提交返回告警: " + err.Error()})
	}
	p("已提交", 6, "Instance "+instanceID)

	if err := s.wait(ctx, job, ref, p, log); err != nil {
		s.markStatus(instanceID, "FAILED")
		return nil, err
	}
	p("下载结果", 92, "读取结果集")
	out, err := s.fetchResult(ctx, job, ref)
	if err != nil {
		s.markStatus(instanceID, "FAILED")
		return nil, err
	}
	s.markStatus(instanceID, "SUCCESS")
	out.InstanceID = instanceID
	// 结果列补中文注释：表头显示成「注释(字段名)」
	s.fillColumnLabels(ctx, sql, out)
	if link, lerr := job.LogView(ctx, 24*3); lerr == nil {
		out.Logview = link
	}
	if out.Message == "" {
		out.Message = "执行成功"
	}
	log(model.LogLine{Level: "SUCCESS", Text: fmt.Sprintf("Instance %s completed in %s", instanceID, time.Since(started).Round(time.Millisecond))})
	return out, nil
}

func (s *odpsSource) markStatus(instanceID, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.runs[instanceID]
	r.status = status
	s.runs[instanceID] = r
}

// ---------------- 结果列的中文注释 ----------------

// cachedComments 一张表的列注释，带取回时间做 TTL。
type cachedComments struct {
	cols map[string]string
	at   time.Time
}

// commentsTTL 注释变动很少，缓存 10 分钟足够，也避免每次查询都多打一轮元数据请求。
const commentsTTL = 10 * time.Minute

// commentsTimeout 补注释是锦上添花，卡住就放弃，不能拖慢结果展示。
const commentsTimeout = 15 * time.Second

// fillColumnLabels 给结果列补上中文注释（存 Column.Label）。
// SQL 的结果集 schema 只有列名和类型，注释得回头查表元数据；
// 解析出表名后按列名匹配，表达式、别名这类对不上的列就保持空。
func (s *odpsSource) fillColumnLabels(ctx context.Context, sql string, out *Outcome) {
	if out == nil || len(out.ResultSets) == 0 || isDescStatement(sql) {
		return
	}
	need := false
	for _, set := range out.ResultSets {
		for _, c := range set.Columns {
			if c.Label == "" && c.Name != "" {
				need = true
				break
			}
		}
		if need {
			break
		}
	}
	if !need {
		return
	}

	cctx, cancel := context.WithTimeout(context.Background(), commentsTimeout)
	defer cancel()
	if ctx != nil && ctx.Err() != nil {
		return
	}

	comments := s.columnComments(cctx, sql)
	if len(comments) == 0 {
		return
	}
	applyColumnComments(out, comments)
}

// applyColumnComments 把「列名 → 注释」填进结果列，已经带注释的（如 tunnel schema 自带）不动。
func applyColumnComments(out *Outcome, comments map[string]string) {
	if out == nil || len(comments) == 0 {
		return
	}
	for si := range out.ResultSets {
		cols := out.ResultSets[si].Columns
		for ci := range cols {
			if cols[ci].Label != "" {
				continue
			}
			if cm := comments[strings.ToLower(cols[ci].Name)]; cm != "" {
				cols[ci].Label = cm
			}
		}
	}
}

// columnComments 把 SQL 里各表的列注释合并成「列名(小写) → 注释」。
// 同名列出现在多张表时以先出现的表为准，够用且可预期。
// 总预算受 ctx 截止时间约束：每张表的超时取剩余预算与单表上限的较小值，
// 预算耗尽立即停止——否则补注释会把整个执行结果拖住（最坏表数 × 单表超时）。
func (s *odpsSource) columnComments(ctx context.Context, sql string) map[string]string {
	tables := sqlutil.Tables(sql)
	if len(tables) == 0 {
		return nil
	}
	merged := map[string]string{}
	for _, t := range tables {
		budget := commentsTimeout
		if dl, ok := ctx.Deadline(); ok {
			if rem := time.Until(dl); rem < budget {
				budget = rem
			}
		}
		if budget <= 0 {
			break
		}
		for name, comment := range s.tableComments(ctx, t, budget) {
			if _, ok := merged[name]; !ok {
				merged[name] = comment
			}
		}
	}
	return merged
}

// tableComments 取一张表的列注释，命中缓存就直接返回。
func (s *odpsSource) tableComments(ctx context.Context, name string, timeout time.Duration) map[string]string {
	s.cmu.Lock()
	if c, ok := s.comments[name]; ok && time.Since(c.at) < commentsTTL {
		s.cmu.Unlock()
		return c.cols
	}
	s.cmu.Unlock()

	// proj.schema.tbl 这种跨 project 的引用当前连接拿不到，只留最后一段试试
	short := name
	if i := strings.LastIndex(short, "."); i >= 0 {
		short = short[i+1:]
	}
	tb, err := fetchWithTimeout(timeout, func() (*odps.Table, error) {
		t := s.ins.Tables().Get(short)
		return t, t.Load()
	})
	if err != nil || tb == nil {
		return nil
	}
	cols := map[string]string{}
	for _, c := range tb.Schema().Columns {
		if cm := strings.TrimSpace(c.Comment); cm != "" {
			cols[strings.ToLower(c.Name)] = cm
		}
	}
	s.cmu.Lock()
	if len(cols) > 0 {
		s.comments[name] = cachedComments{cols: cols, at: time.Now()}
	} else {
		// 没注释也缓存，省得每次查询都重查一遍
		s.comments[name] = cachedComments{cols: nil, at: time.Now()}
	}
	s.cmu.Unlock()
	return cols
}

// maxLinesPerRun 每个实例在本会话里保留的过程日志行数上限
const maxLinesPerRun = 200

// captureLog 把执行过程中的日志行留一份到内存，供「作业日志」页回看。
func (s *odpsSource) captureLog(instanceID string, sink LogSink) LogSink {
	return func(l model.LogLine) {
		if l.Time == "" {
			l.Time = time.Now().Format("15:04:05")
		}
		s.mu.Lock()
		buf := append(s.logs[instanceID], l)
		if len(buf) > maxLinesPerRun {
			buf = append([]model.LogLine(nil), buf[len(buf)-maxLinesPerRun:]...)
		}
		s.logs[instanceID] = buf
		s.mu.Unlock()
		if sink != nil {
			sink(l)
		}
	}
}

// maxCachedRuns 每个连接在内存里最多保留的作业记录数（连带日志）。
// runs/logs 按实例累积、原先从不清理，长时间挂着不停跑作业会一直涨；
// 这里按开始时间淘汰最旧的，只影响早已结束作业的本地日志，正在跑的不动。
const maxCachedRuns = 200

// trimLocked 超出上限时淘汰最旧的实例，调用方必须已持有 s.mu。
func (s *odpsSource) trimLocked() {
	extra := len(s.runs) - maxCachedRuns
	if extra <= 0 {
		return
	}
	oldest := make([]runRef, 0, len(s.runs))
	for _, r := range s.runs {
		oldest = append(oldest, r)
	}
	sort.Slice(oldest, func(i, j int) bool { return oldest[i].startedAt.Before(oldest[j].startedAt) })
	for i := 0; i < extra && i < len(oldest); i++ {
		delete(s.runs, oldest[i].instanceID)
		delete(s.logs, oldest[i].instanceID)
	}
}

// wait 轮询实例状态并上报进度。
// 轮询间隔从 800ms 指数退避到 5s：短作业保持灵敏，长作业（半小时级）
// 不再每 0.8s 打状态 + 进度两个接口。
func (s *odpsSource) wait(ctx context.Context, job *odps.SQLJob, ref odps.SQLJobRef, p Progress, log LogSink) error {
	instance := s.ins.Instance(ref.InstanceID)
	ramp := 8
	delay := 800 * time.Millisecond

	for {
		select {
		case <-ctx.Done():
			cancelCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = job.Cancel(cancelCtx)
			cancel()
			return ctx.Err()
		case <-time.After(delay):
		}
		if delay < 5*time.Second {
			delay = delay * 3 / 2
			if delay > 5*time.Second {
				delay = 5 * time.Second
			}
		}

		status, err := job.Status(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("查询作业状态失败: %w", err)
		}
		switch status {
		case odps.InstanceTerminated:
			// Wait 用于拿最终结果/错误信息
			if _, werr := job.Wait(ctx); werr != nil {
				detail := s.failureDetail(instance)
				if detail == "" {
					detail = werr.Error()
				}
				log(model.LogLine{Level: "ERROR", Text: detail})
				return errors.New(detail)
			}
			p("执行完成", 88, "作业完成")
			return nil
		case odps.InstanceSuspended:
			log(model.LogLine{Level: "WARN", Text: "Instance suspended, waiting for quota"})
			p("排队", ramp, "实例挂起等待资源")
			continue
		}

		pct := ramp
		stage := "运行中"
		if stages, perr := instance.GetTaskProgress(ref.TaskName); perr == nil && len(stages) > 0 {
			sum, n := 0, 0
			for _, st := range stages {
				switch st.Status {
				case "RUNNING":
					stage = "Map/Reduce 执行"
				case "WAITING":
					stage = "等待调度"
				}
				sum += st.FinishedPercentage
				n++
			}
			if n > 0 {
				pct = 8 + int(float64(sum)/float64(n)*0.8)
			}
		} else {
			ramp += 3
			if ramp > 80 {
				ramp = 80
			}
			pct = ramp
		}
		p(stage, pct, "Instance "+ref.InstanceID)
	}
}

// failureDetail 读取任务的错误信息。
// failureDetail 取失败任务的报错正文。ODPS 的真实错误信息（ODPS-0130071 之类）
// 在任务返回内容里，任务状态只写了个 FAILED，之前只报状态等于把有用信息丢了。
func (s *odpsSource) failureDetail(instance *odps.Instance) string {
	if err := instance.Load(); err != nil {
		return ""
	}
	tasks, err := instance.GetTasks()
	if err != nil {
		return ""
	}
	content := map[string]string{}
	if rs, rerr := instance.GetResult(); rerr == nil {
		for _, r := range rs {
			if c := strings.TrimSpace(r.Content()); c != "" {
				content[r.Name] = c
			}
		}
	}
	for _, t := range tasks {
		if t.Status != odps.TaskFailed {
			continue
		}
		if c := content[t.Name]; c != "" {
			return c
		}
		if summary, serr := instance.GetTaskSummary(t.Name); serr == nil && summary != nil {
			if txt := strings.TrimSpace(summary.Summary); txt != "" {
				return txt
			}
		}
		return fmt.Sprintf("任务 %s 失败(%s)，服务端未返回错误详情，请打开 Logview 查看", t.Name, t.Type)
	}
	return ""
}

// fetchResult 优先用 Tunnel 拿带列名的结果，失败时退回 Instance 内联 CSV。
func (s *odpsSource) fetchResult(ctx context.Context, job *odps.SQLJob, ref odps.SQLJobRef) (*Outcome, error) {
	res, werr := job.Wait(ctx)
	if werr != nil {
		return nil, werr
	}
	page, err := s.readTunnel(ctx, res.Ref())
	if err == nil {
		return page, nil
	}
	// 回退：非查询语句没有结果集，内联结果通常为空
	out, ferr := s.readInline(ref.InstanceID)
	if ferr != nil {
		return nil, fmt.Errorf("读取结果失败: %v（Tunnel 错误: %v）", ferr, err)
	}
	return out, nil
}

func (s *odpsSource) readTunnel(ctx context.Context, ref odps.SQLJobRef) (*Outcome, error) {
	sess, err := tunnel.OpenSQLResult(ctx, s.client, ref, tunnel.ResultOptions{Endpoint: s.tunnel})
	if err != nil {
		return nil, err
	}
	defer sess.CloseIdleConnections()

	sch := sess.Schema()
	cols := make([]model.Column, 0, len(sch.Columns))
	for _, c := range sch.Columns {
		cols = append(cols, model.Column{Name: c.Name, Label: c.Comment, Type: typeName(c.Type)})
	}

	count := sess.RecordCount()
	limit := count
	truncated := false
	// 拉取上限随「最大显示行数」设置走：显示只有 5000 行时就别拉 50000 行，
	// 反正多出来的会被执行管理器丢弃
	maxFetch := int(s.rowCap.Load())
	if maxFetch <= 0 {
		maxFetch = defaultRowCap
	}
	if limit > maxFetch {
		limit = maxFetch
		truncated = true
	}
	if limit == 0 {
		return &Outcome{
			ResultSets: []model.ResultSetMeta{{Index: 0, Columns: cols, RowCount: 0}},
			Data:       [][][]string{{}},
			Message:    "执行成功，无结果集",
		}, nil
	}

	reader, err := sess.OpenRecordReaderContext(ctx, 0, limit, 0, nil)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	rows := make([][]string, 0, minInt(limit, 1024))
	for {
		rec, rerr := reader.Read()
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			return nil, rerr
		}
		n := rec.Len()
		row := make([]string, n)
		for i := 0; i < n; i++ {
			row[i] = dataString(rec.Get(i))
		}
		rows = append(rows, row)
		if len(rows) >= limit {
			break
		}
	}
	return &Outcome{
		ResultSets: []model.ResultSetMeta{{Index: 0, Columns: cols, RowCount: len(rows), Truncated: truncated}},
		Data:       [][][]string{rows},
		Message:    fmt.Sprintf("执行成功，返回 %d 行", len(rows)),
	}, nil
}

// readInline 解析实例内联的 CSV 结果（无列名，按 col_n 命名）。
func (s *odpsSource) readInline(instanceID string) (*Outcome, error) {
	instance := s.ins.Instance(instanceID)
	results, err := instance.GetResult()
	if err != nil {
		return nil, err
	}
	out := &Outcome{ResultSets: []model.ResultSetMeta{}, Data: [][][]string{}}
	idx := 0
	for _, tr := range results {
		if tr.Type != "SQL" {
			continue
		}
		content := tr.Content()
		if strings.TrimSpace(content) == "" {
			continue
		}
		recs, err := csv.NewReader(strings.NewReader(content)).ReadAll()
		if err != nil {
			continue
		}
		if len(recs) == 0 {
			continue
		}
		width := 0
		for _, r := range recs {
			if len(r) > width {
				width = len(r)
			}
		}
		cols := make([]model.Column, width)
		for i := range cols {
			cols[i] = model.Column{Name: fmt.Sprintf("col_%d", i+1), Type: "STRING"}
		}
		out.ResultSets = append(out.ResultSets, model.ResultSetMeta{Index: idx, Columns: cols, RowCount: len(recs)})
		out.Data = append(out.Data, recs)
		idx++
	}
	if len(out.ResultSets) == 0 {
		out.Message = "执行成功，无结果集"
	}
	return out, nil
}

const maxStringLen = 4096

func dataString(d data.Data) string {
	if d == nil {
		return ""
	}
	if n, ok := d.(interface{ IsNull() bool }); ok && n.IsNull() {
		return ""
	}
	s := d.String()
	if len(s) > maxStringLen {
		return s[:maxStringLen] + "…"
	}
	return s
}

func typeName(t any) string {
	if t == nil {
		return "STRING"
	}
	if s, ok := t.(fmt.Stringer); ok {
		return strings.ToUpper(s.String())
	}
	return "STRING"
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ---------------- 元数据 ----------------

func (s *odpsSource) Tables(ctx context.Context, keyword string) ([]model.TableInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	kw := strings.ToLower(strings.TrimSpace(keyword))
	out := make([]model.TableInfo, 0, 256)
	var listErr error

	// Extended 让列表接口顺带返回每张表的 schema，一次分页请求就能拿到
	// 字段、分区键、行数、大小与更新时间；不传的话这些信息全是空，
	// 逐表再 Load 一遍就是几千次 HTTP 请求，慢到不可用。
	s.ins.Tables().List(func(t *odps.Table, err error) {
		if err != nil {
			listErr = err
			return
		}
		if ctx.Err() != nil {
			return
		}
		name := t.Name()
		if kw != "" && !strings.Contains(strings.ToLower(name), kw) {
			return
		}
		out = append(out, tableInfoOf(t))
	}, odps.TableFilter.Extended())

	if listErr != nil {
		return nil, listErr
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// tableInfoOf 把 SDK 的 Table 转成界面用的摘要。
// schema 解析失败时退化为「只有名字」，不影响列表展示。
func tableInfoOf(t *odps.Table) model.TableInfo {
	info := model.TableInfo{
		Name:    t.Name(),
		Comment: t.Comment(),
		Type:    t.Type().String(),
		Schema:  t.SchemaName(),
	}
	if raw := t.SchemaJson(); raw != "" {
		var sch tableschema.TableSchema
		if err := json.Unmarshal([]byte(raw), &sch); err == nil {
			info.Partitioned = len(sch.PartitionColumns) > 0
			info.Rows = int64(sch.RecordNum)
			info.Size = sch.Size
			if !time.Time(sch.LastModifiedTime).IsZero() {
				info.LastModified = time.Time(sch.LastModifiedTime).Format("2006-01-02 15:04:05")
			}
			if info.Comment == "" {
				info.Comment = sch.Comment
			}
		}
	}
	return info
}

func (s *odpsSource) Table(ctx context.Context, name string) (*model.TableDetail, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	t := s.ins.Table(name)
	// Load 内部已做 basic + extended 两次请求，extended 才带 FileNum / PhysicalSize，
	// 所以不用再单独 LoadExtendedInfo()
	if err := t.Load(); err != nil {
		return nil, err
	}

	sch := t.Schema()
	isView := t.Type() == odps.VirtualView || sch.IsVirtualView
	detail := &model.TableDetail{
		Name:         t.Name(),
		Comment:      t.Comment(),
		Owner:        t.Owner(),
		Type:         t.Type().String(),
		Lifecycle:    sch.Lifecycle,
		Rows:         int64(t.RecordNum()),
		Size:         t.Size(),
		Partitioned:  len(sch.PartitionColumns) > 0,
		LastModified: fmtODPSTime(time.Time(sch.LastModifiedTime)),

		Project:      t.ProjectName(),
		Created:      fmtODPSTime(time.Time(sch.CreateTime)),
		LastDDL:      fmtODPSTime(time.Time(sch.LastDDLTime)),
		LastAccess:   fmtODPSTime(time.Time(sch.LastAccessTime)),
		FileNum:      int64(sch.FileNum),
		PhysicalSize: int64(sch.PhysicalSize),
		IsView:       isView,
	}
	if isView {
		detail.ViewText = strings.TrimSpace(t.ViewText())
		if detail.ViewText == "" {
			detail.ViewText = strings.TrimSpace(sch.ViewText)
		}
	}
	if detail.Comment == "" {
		detail.Comment = sch.Comment
	}
	for _, c := range sch.Columns {
		detail.Columns = append(detail.Columns, model.ColumnInfo{Name: c.Name, Type: typeName(c.Type), Comment: c.Comment, NotNull: c.NotNull})
	}
	for _, c := range sch.PartitionColumns {
		detail.Columns = append(detail.Columns, model.ColumnInfo{Name: c.Name, Type: typeName(c.Type), Comment: c.Comment, IsPart: true})
	}
	if detail.Partitioned {
		if parts, err := t.GetPartitions(); err == nil {
			for i, p := range parts {
				if i >= 500 {
					break
				}
				if err := p.Load(); err != nil {
					// 单个分区扩展信息拉取失败：行数/大小会显示 0，
					// 记入 app.log 方便排查"分区明明有数据却是 0"的疑问
					log.Printf("[odps] 分区 %s 扩展信息加载失败: %v", p.Spec(), err)
				}
				detail.Partitions = append(detail.Partitions, model.PartitionInfo{
					Spec:     p.Spec(),
					Rows:     int64(p.RecordNum()),
					Size:     int64(p.Size()),
					Modified: p.LastModifiedTime().Format("2006-01-02 15:04:05"),
				})
			}
		} else {
			log.Printf("[odps] 表 %s 分区列表获取失败: %v", name, err)
		}
	}
	return detail, nil
}

// fmtODPSTime 统一元数据时间格式；零值与 1970 这类占位值返回空串，界面上直接不显示。
func fmtODPSTime(t time.Time) string {
	if t.IsZero() || t.Year() < 1971 {
		return ""
	}
	return t.Format("2006-01-02 15:04:05")
}

// TableGrants 查表的对外授权。
// SDK 没有 ACL 接口，只能执行 SHOW GRANTS；这条语句和普通查询不同，
// 授权信息在 task result 的 content 里（结构与 Java SDK 的 getTaskResults 一致），
// 所以走 Instance.GetResult 而不是结果集通道。
func (s *odpsSource) TableGrants(ctx context.Context, name string) (*model.TableGrants, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := &model.TableGrants{Table: name, Grants: []model.TableGrant{}}

	job, err := s.client.SubmitSQL(ctx, odps.SQLRequest{
		Statement: fmt.Sprintf("SHOW GRANTS ON TABLE %s;", quoteIdent(name)),
	})
	if err != nil {
		return nil, err
	}
	ref := job.Ref()
	if _, err := job.Wait(ctx); err != nil {
		return nil, err
	}

	results, err := s.ins.Instance(ref.InstanceID).GetResult()
	if err != nil {
		return nil, err
	}
	var raw strings.Builder
	for _, tr := range results {
		if tr.Type != "SQL" {
			continue
		}
		content := strings.TrimSpace(tr.Content())
		if content == "" {
			continue
		}
		if raw.Len() > 0 {
			raw.WriteString("\n")
		}
		raw.WriteString(content)
		parseGrantResult(content, out)
	}
	out.Raw = clipText(raw.String(), maxDetailBytes)
	return out, nil
}

// parseGrantResult 解析单条 task result。
// 官方结构：{"errorCode":0,"result":"{\"12\":{\"rec\":{\"2\":{\"map\":[\"str\",\"lst\",N,{principal:entry}]}}}}"}
// 其中 1=Implicit 2=ACL 3=Policy 4=Package；结构变化时退化为宽松遍历。
func parseGrantResult(text string, out *model.TableGrants) {
	var payload map[string]any
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		return
	}
	if code := scalarString(payload["errorCode"]); code != "" && code != "0" {
		if msg := scalarString(payload["result"]); msg != "" {
			out.Error = msg
		} else {
			out.Error = "SHOW GRANTS 返回错误码 " + code
		}
		return
	}

	inner := any(payload)
	if resStr, ok := payload["result"].(string); ok && strings.TrimSpace(resStr) != "" {
		var parsed any
		if json.Unmarshal([]byte(resStr), &parsed) == nil {
			inner = parsed
		}
	}

	before := len(out.Grants)
	if rec, ok := jsonPath(inner, "12", "rec").(map[string]any); ok {
		for k, v := range rec {
			src := grantSourceName(k)
			if src == "" {
				continue
			}
			m, ok := v.(map[string]any)
			if !ok {
				continue
			}
			if lst, ok := m["map"].([]any); ok {
				collectGrantSection(lst, src, out)
			}
		}
	}
	if len(out.Grants) == before {
		walkGrantEntries(inner, out)
	}
}

// grantSourceName 把 show grants 的分节编号翻成来源名。
func grantSourceName(key string) string {
	switch key {
	case "1":
		return "IMPLICIT"
	case "2":
		return "ACL"
	case "3":
		return "POLICY"
	case "4":
		return "PACKAGE"
	}
	return ""
}

// collectGrantSection 取分节里第 4 项那张 principal -> 权限 的映射表。
func collectGrantSection(lst []any, src string, out *model.TableGrants) {
	if len(lst) < 4 {
		return
	}
	entries, ok := lst[3].(map[string]any)
	if !ok {
		return
	}
	for principal, raw := range entries {
		if g, ok := buildGrant(principal, raw, src); ok {
			out.Grants = append(out.Grants, g)
		}
	}
}

// walkGrantEntries 兜底：结构变化时，凡是 key 形如 user/role/package 开头、
// 值是 ["str"|"rec", n, ...] 的项，都当作授权条目收进来。
func walkGrantEntries(v any, out *model.TableGrants) {
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			if arr, ok := child.([]any); ok && isGrantEntry(arr) && strings.Contains(k, "/") {
				if g, ok := buildGrant(k, arr, "ACL"); ok {
					out.Grants = append(out.Grants, g)
				}
				continue
			}
			walkGrantEntries(child, out)
		}
	case []any:
		for _, c := range t {
			walkGrantEntries(c, out)
		}
	}
}

func isGrantEntry(arr []any) bool {
	if len(arr) < 3 {
		return false
	}
	s := scalarString(arr[0])
	return s == "str" || s == "rec"
}

// buildGrant 解析单条授权：ACL 是 ["str",n,"Select"]，
// Policy 是 ["rec",n,{"1":{"str":"Allow"},"3":{"lst":["str",n,"odps:Read"]}}]。
func buildGrant(principal string, raw any, src string) (model.TableGrant, bool) {
	arr, ok := raw.([]any)
	if !ok || len(arr) < 3 {
		return model.TableGrant{}, false
	}
	kind, name := splitPrincipal(principal)
	g := model.TableGrant{Principal: principal, Kind: kind, Name: name, Source: src}

	switch scalarString(arr[0]) {
	case "str":
		if p := scalarString(arr[2]); p != "" {
			g.Privileges = append(g.Privileges, p)
		}
	case "rec":
		rec, ok := arr[2].(map[string]any)
		if !ok {
			return model.TableGrant{}, false
		}
		effect := scalarString(jsonPath(rec, "1", "str"))
		var actions []string
		if lst, ok := jsonPath(rec, "3", "lst").([]any); ok && len(lst) > 2 {
			for _, a := range lst[2:] {
				if s := scalarString(a); s != "" {
					actions = append(actions, s)
				}
			}
		}
		if len(actions) == 0 {
			if effect != "" {
				actions = []string{effect}
			}
		} else if effect != "" && !strings.EqualFold(effect, "Allow") {
			// Deny 之类的效果值必须能看出来，不然会误读成已授权
			for i := range actions {
				actions[i] = effect + ":" + actions[i]
			}
		}
		g.Privileges = actions
	}
	if len(g.Privileges) == 0 {
		g.Privileges = []string{"Unknown"}
	}
	return g, true
}

// splitPrincipal 拆 "user/RAM$123456:proj_name" → ("USER", "proj_name")。
func splitPrincipal(p string) (string, string) {
	kind, rest := "UNKNOWN", p
	if i := strings.Index(p, "/"); i > 0 {
		kind = strings.ToUpper(p[:i])
		rest = p[i+1:]
	}
	if i := strings.LastIndex(rest, ":"); i >= 0 && i < len(rest)-1 {
		rest = rest[i+1:]
	}
	return kind, rest
}

// jsonPath 按 key 逐层取值，任意一层类型不符就返回 nil。
func jsonPath(v any, keys ...string) any {
	for _, k := range keys {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[k]
	}
	return v
}

func scalarString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case json.Number:
		return t.String()
	case bool:
		return strconv.FormatBool(t)
	}
	return ""
}

func (s *odpsSource) Preview(ctx context.Context, name string, limit int) (*model.ResultPage, error) {
	if limit <= 0 || limit > 500 {
		limit = 20
	}
	sql := fmt.Sprintf("SELECT * FROM %s LIMIT %d;", quoteIdent(name), limit)
	job, err := s.client.SubmitSQL(ctx, odps.SQLRequest{Statement: sql})
	if err != nil {
		return nil, err
	}
	out, err := s.fetchResult(ctx, job, job.Ref())
	if err != nil {
		return nil, err
	}
	s.fillColumnLabels(ctx, sql, out)
	page := &model.ResultPage{}
	if len(out.ResultSets) > 0 {
		page.Columns = out.ResultSets[0].Columns
	}
	if len(out.Data) > 0 {
		page.Rows = out.Data[0]
	}
	page.Total = len(page.Rows)
	return page, nil
}

func quoteIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// ---------------- 作业 ----------------

func (s *odpsSource) RunningInstances(ctx context.Context) ([]model.InstanceInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	now := time.Now()
	var out []model.InstanceInfo
	type pending struct {
		idx  int
		ins  *odps.Instance
		task string
	}
	// GetTaskProgress 是网络调用，必须在 s.mu 之外做，否则会阻塞
	// Execute 侧的日志写入与状态更新（同一个锁）。
	var pend []pending
	// SDK 的 status 过滤只支持单值（query param 互相覆盖），改用时间范围拉取后
	// 本地过滤，排队挂起（SUSPENDED）的实例也能在作业页看到。
	lerr := s.ins.Instances().List(func(ins *odps.Instance) {
		if ins == nil {
			return
		}
		if ins.Status() != odps.InstanceRunning && ins.Status() != odps.InstanceSuspended {
			return
		}
		info := model.InstanceInfo{
			ID:        ins.Id(),
			ConnID:    s.id,
			Owner:     ins.Owner(),
			Status:    ins.Status().String(),
			StartedAt: ins.StartTime().Format("2006-01-02 15:04:05"),
		}
		if !ins.StartTime().IsZero() {
			info.RunningSec = int64(now.Sub(ins.StartTime()).Seconds())
		}
		s.mu.Lock()
		if r, ok := s.runs[ins.Id()]; ok {
			info.SQL = r.sql
			if r.taskName != "" {
				pend = append(pend, pending{idx: len(out), ins: ins, task: r.taskName})
			}
		}
		s.mu.Unlock()
		out = append(out, info)
	}, odps.InstanceFilter.TimeRange(now.Add(-24*time.Hour), now))
	if lerr != nil {
		return nil, lerr
	}
	for _, pd := range pend {
		if ctx.Err() != nil {
			break
		}
		if stages, perr := pd.ins.GetTaskProgress(pd.task); perr == nil && len(stages) > 0 {
			sum, n := 0, 0
			for _, st := range stages {
				sum += st.FinishedPercentage
				n++
				out[pd.idx].Stage = st.Status
			}
			if n > 0 {
				out[pd.idx].Progress = sum / n
			}
		}
	}
	return out, nil
}

func (s *odpsSource) Terminate(ctx context.Context, instanceID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.ins.Instance(instanceID).TerminateContext(ctx)
}

// 日志详情里几处附加请求的超时：这些接口都不吃 ctx，只能各自兜一层，
// 免得某个卡住的请求把整个日志页拖死。
const (
	logFetchTimeout = 8 * time.Second
	// maxDetailBytes 明细原文上限，SQL 计划可能几百 KB，超出截断避免卡界面
	maxDetailBytes = 200 << 10
	// maxResultText 单个任务返回内容的展示上限（失败时是报错正文）
	maxResultText = 4 << 10
)

// stagesFromProgress 把 instanceprogress 的阶段转成界面使用的阶段结构。
func stagesFromProgress(progress []odps.TaskProgressStage) []model.StageInfo {
	out := make([]model.StageInfo, 0, len(progress))
	for _, st := range progress {
		out = append(out, model.StageInfo{
			ID:             st.ID,
			Status:         st.Status,
			TotalWorkers:   atoiSafe(st.TotalWorkers),
			RunningWorkers: atoiSafe(st.RunningWorkers),
			InputRecords:   int64(st.InputRecords),
			OutputRecords:  int64(st.OutRecords),
			Percent:        st.FinishedPercentage,
		})
	}
	return out
}

// InstanceStages 轻量查询实例的实时阶段（查询页执行链路图定时刷新用）：
// 只取 instanceprogress + instancedetail，不拉任务结果、作业摘要和 Logview。
func (s *odpsSource) InstanceStages(ctx context.Context, instanceID string) ([]model.StageInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ins := s.ins.Instance(instanceID)
	// 本会话提交的作业在 s.runs 里记了 taskName；拿不到再查一次任务列表兜底
	s.mu.Lock()
	taskName := s.runs[instanceID].taskName
	s.mu.Unlock()
	if taskName == "" {
		if err := ins.Load(); err == nil {
			if tasks, terr := ins.GetTasks(); terr == nil && len(tasks) > 0 {
				taskName = tasks[0].Name
			}
		}
	}

	var (
		progress  []odps.TaskProgressStage
		rawDetail []byte
		wg        sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		if st, err := fetchWithTimeout(logFetchTimeout, func() ([]odps.TaskProgressStage, error) {
			return ins.GetTaskProgress(taskName)
		}); err == nil {
			progress = st
		}
	}()
	go func() {
		defer wg.Done()
		if raw, err := fetchWithTimeout(logFetchTimeout, func() ([]byte, error) {
			return ins.GetTaskDetail(taskName)
		}); err == nil {
			rawDetail = raw
		}
	}()
	wg.Wait()

	stages := stagesFromProgress(progress)
	if len(rawDetail) > 0 {
		if ds := parseInstanceDetail(taskDetailText(rawDetail), taskName); len(ds) > 0 {
			stages = mergeStages(stages, ds)
		}
	}
	return stages, nil
}

// InstanceLog 汇总一个实例的信息。ODPS 的 REST 把内容分散在好几个接口：
// 任务列表（taskstatus）、任务返回（result）、作业摘要（instancesummary）、
// 任务明细（instancedetail）、阶段进度（instanceprogress），只取第一个就只剩一行状态。
func (s *odpsSource) InstanceLog(ctx context.Context, instanceID string) (*model.InstanceLog, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ins := s.ins.Instance(instanceID)
	if err := ins.Load(); err != nil {
		return nil, err
	}
	lg := &model.InstanceLog{
		InstanceID: instanceID,
		Status:     ins.Status().String(),
		Owner:      ins.Owner(),
	}
	if st := ins.StartTime(); !st.IsZero() {
		lg.StartTime = st.Local().Format("2006-01-02 15:04:05")
	}
	if et := ins.EndTime(); !et.IsZero() {
		lg.EndTime = et.Local().Format("2006-01-02 15:04:05")
		if st := ins.StartTime(); !st.IsZero() {
			lg.DurationMs = et.Sub(st).Milliseconds()
		}
	}
	if link, err := s.ins.GenerateLogViewContext(ctx, ins, 24*3); err == nil {
		lg.Logview = link
	}

	// 本会话提交时的过程日志（提交、排队、完成），历史实例没有这部分
	s.mu.Lock()
	lg.Lines = append(lg.Lines, s.logs[instanceID]...)
	s.mu.Unlock()

	tasks, terr := ins.GetTasks()
	if terr != nil || len(tasks) == 0 {
		return lg, nil
	}
	lg.TaskName = tasks[0].Name

	// 四个附加接口并行取，任何一个失败都不影响其余内容
	var (
		results   []odps.TaskResult
		summary   *odps.TaskSummary
		stages    []odps.TaskProgressStage
		rawDetail []byte
		wg        sync.WaitGroup
	)
	wg.Add(4)
	go func() {
		defer wg.Done()
		if rs, err := fetchWithTimeout(logFetchTimeout, ins.GetResult); err == nil {
			results = rs
		}
	}()
	go func() {
		defer wg.Done()
		if sum, err := fetchWithTimeout(logFetchTimeout, func() (*odps.TaskSummary, error) {
			return ins.GetTaskSummary(lg.TaskName)
		}); err == nil {
			summary = sum
		}
	}()
	go func() {
		defer wg.Done()
		if st, err := fetchWithTimeout(logFetchTimeout, func() ([]odps.TaskProgressStage, error) {
			return ins.GetTaskProgress(lg.TaskName)
		}); err == nil {
			stages = st
		}
	}()
	go func() {
		defer wg.Done()
		if raw, err := fetchWithTimeout(logFetchTimeout, func() ([]byte, error) {
			return ins.GetTaskDetail(lg.TaskName)
		}); err == nil {
			rawDetail = raw
		}
	}()
	wg.Wait()

	content := make(map[string]string, len(results))
	for _, r := range results {
		if c := strings.TrimSpace(r.Content()); c != "" {
			content[r.Name] = c
		}
	}

	for _, t := range tasks {
		info := model.TaskInfo{
			Name:   t.Name,
			Type:   t.Type,
			Status: t.Status.String(),
		}
		startAt, endAt := time.Time(t.StartTime), time.Time(t.EndTime)
		if !startAt.IsZero() {
			info.StartTime = startAt.Local().Format("2006-01-02 15:04:05")
		}
		if !endAt.IsZero() {
			info.EndTime = endAt.Local().Format("2006-01-02 15:04:05")
			if !startAt.IsZero() {
				info.DurationMs = endAt.Sub(startAt).Milliseconds()
			}
		}
		lg.Tasks = append(lg.Tasks, info)

		lineTime := t.StartTime.Format("15:04:05")
		text := fmt.Sprintf("Task %s (%s) %s", t.Name, t.Type, t.Status.String())
		if info.DurationMs > 0 {
			text += " · 耗时 " + fmtDuration(time.Duration(info.DurationMs)*time.Millisecond)
		}
		if info.StartTime != "" && info.EndTime != "" {
			text += "（" + shortStamp(info.StartTime) + " → " + shortStamp(info.EndTime) + "）"
		}
		lg.Lines = append(lg.Lines, model.LogLine{Time: lineTime, Level: taskLevel(t.Status), Text: text})

		// 失败任务的报错正文、成功任务的返回值（多为 OK）都在这里
		if c := content[t.Name]; c != "" && c != "OK" {
			lg.Lines = append(lg.Lines, model.LogLine{
				Time:  shortStamp(info.EndTime),
				Level: taskLevel(t.Status),
				Text:  clipText(c, maxResultText),
			})
		}
	}

	if summary != nil {
		if txt := strings.TrimSpace(summary.Summary); txt != "" {
			lg.Summary = txt
			// 摘要里的报错行也进事件流，方便只看日志时一眼看到
			for _, ln := range strings.Split(txt, "\n") {
				if isErrorLine(ln) {
					lg.Lines = append(lg.Lines, model.LogLine{Level: "ERROR", Text: strings.TrimSpace(ln)})
				}
			}
		}
		if js := strings.TrimSpace(summary.JsonSummary); js != "" {
			lg.Plan = clipText(prettyJSON(js), maxDetailBytes)
		}
	}
	lg.Stages = stagesFromProgress(stages)
	if len(rawDetail) > 0 {
		text := taskDetailText(rawDetail)
		// instancedetail 里的阶段信息比 instanceprogress 全（带字节数和每个 worker 的明细），
		// 能解析出来就用它替换，解析不了就保持进度接口的结果。
		if ds := parseInstanceDetail(text, lg.TaskName); len(ds) > 0 {
			lg.Stages = mergeStages(lg.Stages, ds)
		}
		lg.Detail = clipText(text, maxDetailBytes)
	}

	sortLines(lg.Lines)
	return lg, nil
}

// fetchWithTimeout 给不支持 ctx 的 SDK 调用套一层超时：超时就先返回零值，
// 后台请求自己跑完再丢弃（channel 带缓冲，不会阻塞协程）。
func fetchWithTimeout[T any](d time.Duration, fn func() (T, error)) (T, error) {
	type res struct {
		v   T
		err error
	}
	ch := make(chan res, 1)
	go func() {
		v, err := fn()
		ch <- res{v: v, err: err}
	}()
	select {
	case r := <-ch:
		return r.v, r.err
	case <-time.After(d):
		var zero T
		return zero, errors.New("请求超时")
	}
}

// sortLines 按时间排序事件流，没有时间的行（本地提示）留在最前且保持原顺序。
func sortLines(lines []model.LogLine) {
	sort.SliceStable(lines, func(i, j int) bool {
		a, b := lines[i].Time, lines[j].Time
		if a == "" || b == "" {
			return a == "" && b != ""
		}
		return a < b
	})
}

// isErrorLine 判断摘要里的一行是不是报错信息（ODPS 的报错都带错误码）。
func isErrorLine(s string) bool {
	low := strings.ToLower(s)
	return strings.Contains(low, "odps-") || strings.Contains(low, "error") || strings.Contains(low, "失败") ||
		strings.Contains(low, "exception") || strings.Contains(low, "failed")
}

// prettyJSON 能格式化就格式化，不是 JSON 就原样返回。
func prettyJSON(s string) string {
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(s), "", "  "); err != nil {
		return s
	}
	return buf.String()
}

// taskDetailText 把 instancedetail 的原始字节整理成可读文本。
// 这个接口的坑比较集中：
//  1. 返回体可能是压缩过的（SDK 的 http client 关了自动解压，拿到的是原始字节）；
//  2. 编码不统一（UTF-8 / GBK / 带 BOM 的 UTF-16 都遇到过）；
//  3. 内容可能是 XML 也可能是 JSON，JSON 里还常把中文写成 \uXXXX。
//
// 顺序是「先解压 → 再定编码 → 最后按 JSON/XML 缩进」；实在解不出文本就输出十六进制预览，
// 不能再把二进制当 GBK 硬解成满屏生僻字。
func taskDetailText(raw []byte) string {
	text, ok := decodeODPSText(raw)
	if !ok {
		// 解不出来就留个头部字节，下次再遇到怪内容可以直接对照格式（1f 8b=gzip、50 4b=zip…）
		head := raw
		if len(head) > 16 {
			head = head[:16]
		}
		log.Printf("instancedetail 无法按文本解析 len=%d head=% x", len(raw), head)
		return binaryPreview(raw)
	}
	if s, ok := indentJSONText(text); ok {
		return s
	}
	if s, ok := indentXMLText(text); ok {
		return s
	}
	return strings.TrimSpace(text)
}

// decodeODPSText 把原始字节解成 UTF-8 文本；第二个返回值为 false 表示这不是文本。
func decodeODPSText(raw []byte) (string, bool) {
	data := raw
	if out, ok := inflateBytes(data); ok {
		data = out
	}
	// BOM 优先，UTF-16 在 Windows 侧的日志接口里很常见
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		data = data[3:]
	}
	if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE {
		return trimText(decodeUTF16(data[2:], false)), true
	}
	if len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF {
		return trimText(decodeUTF16(data[2:], true)), true
	}
	if utf8.Valid(data) {
		return trimText(string(data)), true
	}
	// GB18030（GBK 超集）兜底，但要过「像文本」的检查：
	// 二进制被 GB 解码也会返回成功，结果是满屏生僻字，这种必须拦住。
	if out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data); err == nil && looksLikeText(string(out)) {
		return trimText(string(out)), true
	}
	return "", false
}

// inflateBytes 处理 gzip / zlib 压缩的响应体。
func inflateBytes(raw []byte) ([]byte, bool) {
	if len(raw) < 2 {
		return nil, false
	}
	if raw[0] == 0x1f && raw[1] == 0x8b {
		if r, err := gzip.NewReader(bytes.NewReader(raw)); err == nil {
			defer r.Close()
			if out, err := io.ReadAll(r); err == nil && len(out) > 0 {
				return out, true
			}
		}
	}
	if raw[0] == 0x78 && (raw[1] == 0x01 || raw[1] == 0x9c || raw[1] == 0xda) {
		if r, err := zlib.NewReader(bytes.NewReader(raw)); err == nil {
			defer r.Close()
			if out, err := io.ReadAll(r); err == nil && len(out) > 0 {
				return out, true
			}
		}
	}
	return nil, false
}

func decodeUTF16(raw []byte, bigEndian bool) string {
	units := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		if bigEndian {
			units = append(units, uint16(raw[i])<<8|uint16(raw[i+1]))
		} else {
			units = append(units, uint16(raw[i+1])<<8|uint16(raw[i]))
		}
	}
	return string(utf16.Decode(units))
}

// looksLikeText 判断解码结果像不像文本：替换字符直接判否，
// 另外要求可打印 ASCII 占比够高——XML/JSON 的标签、属性名是 ASCII，
// 而二进制被 GB 解码出来的东西几乎全是生僻汉字，占比接近 0。
func looksLikeText(s string) bool {
	if s == "" {
		return false
	}
	total, ascii := 0, 0
	for _, r := range s {
		if r == utf8.RuneError {
			return false
		}
		total++
		if r == '\n' || r == '\r' || r == '\t' || (r >= 0x20 && r < 0x7f) {
			ascii++
		}
	}
	return total > 0 && float64(ascii)/float64(total) >= 0.2
}

func trimText(s string) string {
	return strings.TrimSpace(strings.TrimPrefix(s, "\uFEFF"))
}

// ---------- instancedetail 结构化 ----------
//
// instancedetail 返回的 JSON 里，真正有用的是每个阶段的 worker 明细：
// 每个 worker 的 GblCounter 带着它读了多少字节/多少行、写的输出落在哪。
// 原样铺一坨 JSON 谁也看不出来，这里解析成阶段 + worker 两层给界面直接用。

type instanceDetailDoc struct {
	Instance struct {
		Stages []struct {
			StageID   string `json:"StageId"`
			Status    string `json:"Status"`
			Progress  int    `json:"Progress"`
			StartTime int64  `json:"StartTime"`
			EndTime   int64  `json:"EndTime"`
			Workers   []struct {
				WorkerID   string `json:"WorkerID"`
				Status     string `json:"Status"`
				WorkerType string `json:"WorkerType"`
				StartTime  int64  `json:"StartTime"`
				EndTime    int64  `json:"EndTime"`
				GblCounter string `json:"GblCounter"`
			} `json:"Workers"`
		} `json:"Stages"`
	} `json:"Instance"`
}

// detailCounters 对应 GblCounter 里统计读写量的部分。
type detailCounters struct {
	InputCounters  map[string]detailCounter `json:"InputCounters"`
	OutputCounters map[string]detailCounter `json:"OutputCounters"`
}

type detailCounter struct {
	Bytes   int64  `json:"bytes"`
	Records int64  `json:"records"`
	Table   string `json:"table"`
	Cluster string `json:"cluster"`
}

// parseInstanceDetail 把明细 JSON 解析成阶段列表；不是 JSON 或结构对不上就返回 nil。
func parseInstanceDetail(text, taskName string) []model.StageInfo {
	var doc instanceDetailDoc
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		return nil
	}
	out := make([]model.StageInfo, 0, len(doc.Instance.Stages))
	for _, st := range doc.Instance.Stages {
		info := model.StageInfo{
			ID:        st.StageID,
			Short:     shortStageID(st.StageID, taskName),
			Status:    st.Status,
			Percent:   st.Progress,
			StartTime: unixStamp(st.StartTime),
			EndTime:   unixStamp(st.EndTime),
		}
		if st.StartTime > 0 && st.EndTime >= st.StartTime {
			info.DurationMs = (st.EndTime - st.StartTime) * 1000
		}
		outOps := map[string]bool{}
		tables := map[string]bool{}
		for _, w := range st.Workers {
			wi := model.WorkerInfo{
				ID:        shortWorkerID(w.WorkerID),
				Status:    w.Status,
				Type:      w.WorkerType,
				StartTime: unixStamp(w.StartTime),
				EndTime:   unixStamp(w.EndTime),
			}
			if w.StartTime > 0 && w.EndTime >= w.StartTime {
				wi.DurationMs = (w.EndTime - w.StartTime) * 1000
			}
			var cs detailCounters
			if w.GblCounter != "" && json.Unmarshal([]byte(w.GblCounter), &cs) == nil {
				wi.InputOps, wi.InputRecords, wi.InputBytes, wi.Tables, wi.Cluster = sumCounters(cs.InputCounters)
				wi.OutputOps, wi.OutputRecords, wi.OutputBytes, _, _ = sumCounters(cs.OutputCounters)
			}
			for _, tb := range wi.Tables {
				tables[tb] = true
			}
			for _, op := range wi.InputOps {
				info.InputOps = appendUnique(info.InputOps, op)
			}
			for _, op := range wi.OutputOps {
				outOps[op] = true
			}
			info.InputRecords += wi.InputRecords
			info.InputBytes += wi.InputBytes
			info.OutputRecords += wi.OutputRecords
			info.OutputBytes += wi.OutputBytes
			if strings.EqualFold(w.Status, "RUNNING") {
				info.RunningWorkers++
			}
			info.Workers = append(info.Workers, wi)
		}
		for op := range outOps {
			info.OutputOps = appendUnique(info.OutputOps, op)
		}
		for tb := range tables {
			info.InputTables = append(info.InputTables, tb)
		}
		sort.Strings(info.InputTables)
		sort.SliceStable(info.Workers, func(i, j int) bool {
			return workerSeq(info.Workers[i].ID) < workerSeq(info.Workers[j].ID)
		})
		if info.TotalWorkers == 0 {
			info.TotalWorkers = len(info.Workers)
		}
		out = append(out, info)
	}
	return out
}

// sumCounters 汇总一组算子计数器：算子名、总记录数、总字节数、涉及的表与集群。
func sumCounters(m map[string]detailCounter) (ops []string, records, bytesCount int64, tables []string, cluster string) {
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	seen := map[string]bool{}
	for _, k := range names {
		c := m[k]
		ops = append(ops, k)
		records += c.Records
		bytesCount += c.Bytes
		if c.Cluster != "" {
			cluster = c.Cluster
		}
		if c.Table != "" && !seen[c.Table] {
			seen[c.Table] = true
			tables = append(tables, c.Table)
		}
	}
	return
}

// mergeStages 以 instancedetail 解析结果为准，用 instanceprogress 补运行中 worker 数
// （只有进度接口知道「正在跑几个」，明细快照里状态可能是旧的）。
func mergeStages(progress, detail []model.StageInfo) []model.StageInfo {
	byID := make(map[string]model.StageInfo, len(progress))
	for _, s := range progress {
		byID[s.ID] = s
	}
	for i := range detail {
		p, ok := byID[detail[i].ID]
		if !ok {
			continue
		}
		if p.RunningWorkers > 0 {
			detail[i].RunningWorkers = p.RunningWorkers
		}
		if p.Percent > 0 {
			detail[i].Percent = p.Percent
		}
	}
	return detail
}

// shortStageID 去掉阶段 ID 里的任务名后缀：M1_dwd_xxx_job_0 → M1。
func shortStageID(id, taskName string) string {
	s := id
	if taskName != "" {
		s = strings.TrimSuffix(s, taskName)
		s = strings.TrimSuffix(s, "_")
	}
	if s == "" || s == id {
		// 没有可去的后缀就只保留第一段，避免整条 ID 把表格撑开
		if i := strings.Index(id, "_"); i > 0 {
			return id[:i]
		}
		return id
	}
	return s
}

// shortWorkerID 只留 worker 序号部分：Odps/xxx_job_0/M1#3_0 → M1#3_0。
func shortWorkerID(id string) string {
	if i := strings.LastIndex(id, "/"); i >= 0 && i+1 < len(id) {
		return id[i+1:]
	}
	return id
}

// workerSeq 取 worker 编号里的序号，用于按 M1#2 在 M1#10 之前排序。
func workerSeq(id string) int {
	i := strings.Index(id, "#")
	if i < 0 {
		return 0
	}
	n := 0
	for _, r := range id[i+1:] {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func appendUnique(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

func unixStamp(sec int64) string {
	if sec <= 0 {
		return ""
	}
	return time.Unix(sec, 0).Local().Format("2006-01-02 15:04:05")
}

// binaryPreview 给无法按文本解析的内容一个能看懂的兜底展示：
// 长度 + 头部十六进制，一眼就能看出是 gzip（1f 8b）、zip（50 4b）还是别的格式。
func binaryPreview(raw []byte) string {
	const head = 256
	n := len(raw)
	show := n
	if show > head {
		show = head
	}
	var b strings.Builder
	fmt.Fprintf(&b, "该内容不是文本（压缩或二进制数据），共 %d 字节，下面是前 %d 字节：\n\n", n, show)
	for i := 0; i < show; i += 16 {
		end := i + 16
		if end > show {
			end = show
		}
		fmt.Fprintf(&b, "%08x  ", i)
		for j := i; j < end; j++ {
			fmt.Fprintf(&b, "%02x ", raw[j])
		}
		for j := end; j < i+16; j++ {
			b.WriteString("   ")
		}
		b.WriteString(" |")
		for j := i; j < end; j++ {
			if c := raw[j]; c >= 0x20 && c < 0x7f {
				b.WriteByte(c)
			} else {
				b.WriteByte('.')
			}
		}
		b.WriteString("|\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// indentJSONText 解析后重新序列化：Unmarshal 会把 \uXXXX 还原成中文，
// SetEscapeHTML(false) 避免 < > & 被写成实体。
func indentJSONText(s string) (string, bool) {
	t := strings.TrimSpace(s)
	if t == "" || (t[0] != '{' && t[0] != '[') {
		return "", false
	}
	var v any
	if err := json.Unmarshal([]byte(t), &v); err != nil {
		return "", false
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return "", false
	}
	return strings.TrimRight(buf.String(), "\n"), true
}

// indentXMLText 缩进 XML。内容已经被转成 UTF-8，声明里的原始编码要跟着改，
// 否则复制出去再打开还是错的；CharsetReader 直接透传，避免解码器因声明不是 UTF-8 报错。
func indentXMLText(s string) (string, bool) {
	t := strings.TrimSpace(s)
	if !strings.HasPrefix(t, "<") {
		return "", false
	}
	dec := xml.NewDecoder(strings.NewReader(t))
	dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	var buf bytes.Buffer
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "  ")
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", false
		}
		if pi, ok := tok.(xml.ProcInst); ok && pi.Target == "xml" {
			pi.Inst = normalizeXMLDecl(pi.Inst)
			tok = pi
		}
		if err := enc.EncodeToken(tok); err != nil {
			return "", false
		}
	}
	if err := enc.Flush(); err != nil {
		return "", false
	}
	return buf.String(), true
}

// normalizeXMLDecl 把 <?xml ... encoding="xxx"?> 的编码值改成 UTF-8。
func normalizeXMLDecl(inst []byte) []byte {
	s := string(inst)
	i := strings.Index(s, "encoding")
	if i < 0 {
		return inst
	}
	j := strings.IndexAny(s[i:], `"'`)
	if j < 0 {
		return inst
	}
	q := s[i+j]
	k := strings.IndexByte(s[i+j+1:], q)
	if k < 0 {
		return inst
	}
	return []byte(s[:i+j+1] + "UTF-8" + s[i+j+1+k:])
}

func clipText(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	head := limit
	for head > 0 && !utf8.RuneStart(s[head]) {
		head--
	}
	return s[:head] + fmt.Sprintf("\n…（已截断，原长 %d 字节）", len(s))
}

func atoiSafe(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return n
}

// shortStamp "2006-01-02 15:04:05" → "15:04:05"
func shortStamp(s string) string {
	if len(s) >= 19 {
		return s[11:19]
	}
	return s
}

func fmtDuration(d time.Duration) string {
	if d < time.Second {
		return d.Round(time.Millisecond).String()
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

func taskLevel(st odps.TaskStatus) string {
	switch st {
	case odps.TaskFailed:
		return "ERROR"
	case odps.TaskSuccess:
		return "SUCCESS"
	case odps.TaskRunning, odps.TaskWaiting:
		return "INFO"
	default:
		return "WARN"
	}
}

func (s *odpsSource) Logview(ctx context.Context, instanceID string) (string, error) {
	ins := s.ins.Instance(instanceID)
	return s.ins.GenerateLogViewContext(ctx, ins, 24*3)
}

// ---------------- 资源 ----------------

func (s *odpsSource) Resources(ctx context.Context) ([]model.ResourceInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var out []model.ResourceInfo
	var listErr error
	odps.NewResources(s.ins).List(func(r *odps.Resource, err error) {
		if err != nil {
			listErr = err
			return
		}
		out = append(out, model.ResourceInfo{
			Name:    r.Name(),
			Type:    strings.ToUpper(string(r.ResourceType())),
			Comment: r.Comment(),
		})
	})
	if listErr != nil {
		return nil, listErr
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *odpsSource) Functions(ctx context.Context) ([]model.FunctionInfo, error) {
	// SDK 未提供函数列表接口，这里返回空集合，界面显示「暂不支持浏览」。
	return []model.FunctionInfo{}, nil
}

func (s *odpsSource) DeleteResource(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return odps.NewResources(s.ins).Delete(name)
}

func (s *odpsSource) Close() {
	if s.client != nil {
		s.client.CloseIdleConnections()
	}
}
