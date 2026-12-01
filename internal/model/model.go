// Package model 定义前后端共享的数据结构。
// 所有字段使用 camelCase json tag，Wails 生成 TS 模型时直接沿用。
package model

// Connection 是暴露给界面的连接信息，不含密钥明文。
type Connection struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Project      string `json:"project"`
	Endpoint     string `json:"endpoint"`
	TunnelHost   string `json:"tunnelHost,omitempty"`
	AccessID     string `json:"accessId"`
	AccessIDMask string `json:"accessIdMask"`
	HasKey       bool   `json:"hasKey"`
	Desc         string `json:"desc"`
	Mock         bool   `json:"mock"`
	Status       string `json:"status"` // connected | unknown | error
	LastTestedAt string `json:"lastTestedAt"`
	LastError    string `json:"lastError"`
}

// ConnectionInput 新建/更新连接时由界面提交。
// AccessKey 为空表示沿用已保存的密钥。
type ConnectionInput struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Project    string `json:"project"`
	Endpoint   string `json:"endpoint"`
	TunnelHost string `json:"tunnelHost"`
	AccessID   string `json:"accessId"`
	AccessKey  string `json:"accessKey"`
	Desc       string `json:"desc"`
	Mock       bool   `json:"mock"`
}

// Column 结果集列定义。
type Column struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Label string `json:"label,omitempty"`
}

// ResultSetMeta 结果集元信息（行数据按页拉取）。
type ResultSetMeta struct {
	Index int `json:"index"`
	// Title 是给界面看的标签名（如 desc 拆出来的「表信息」「列定义」），空则显示「结果集 N」
	Title     string   `json:"title,omitempty"`
	Columns   []Column `json:"columns"`
	RowCount  int      `json:"rowCount"`
	Truncated bool     `json:"truncated"`
}

// ResultPage 一页结果数据。
type ResultPage struct {
	Columns []Column   `json:"columns"`
	Rows    [][]string `json:"rows"`
	Offset  int        `json:"offset"`
	Total   int        `json:"total"`
}

// RunState 一次执行的完整状态。
type RunState struct {
	RunID        string          `json:"runId"`
	ConnID       string          `json:"connId"`
	ConnName     string          `json:"connName"`
	Project      string          `json:"project"`
	InstanceID   string          `json:"instanceId"`
	SQL          string          `json:"sql"`
	Status       string          `json:"status"` // running | success | failed | cancelled
	Progress     int             `json:"progress"`
	Stage        string          `json:"stage"`
	Message      string          `json:"message"`
	StartedAt    string          `json:"startedAt"`
	DurationMs   int64           `json:"durationMs"`
	ResultSets   []ResultSetMeta `json:"resultSets"`
	AffectedRows int64           `json:"affectedRows"`
	Logview      string          `json:"logview"`
	Error        string          `json:"error"`
	// AutoLimit 本次执行自动追加的 LIMIT 行数，0 表示没追加
	AutoLimit int `json:"autoLimit"`
}

// HistoryEntry 执行历史条目。
type HistoryEntry struct {
	ID         string `json:"id"`
	RunID      string `json:"runId"`
	ConnID     string `json:"connId"`
	ConnName   string `json:"connName"`
	InstanceID string `json:"instanceId"`
	SQL        string `json:"sql"`
	Summary    string `json:"summary"`
	Status     string `json:"status"`
	StartedAt  string `json:"startedAt"`
	DurationMs int64  `json:"durationMs"`
	RowCount   int    `json:"rowCount"`
	Error      string `json:"error"`
	Logview    string `json:"logview"`
}

// SQLFile 本地 SQL 脚本。
type SQLFile struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Folder    string `json:"folder"`
	Desc      string `json:"desc"`
	Content   string `json:"content"`
	UpdatedAt string `json:"updatedAt"`
	CreatedAt string `json:"createdAt"`
}

// TableInfo 表列表项。
type TableInfo struct {
	Name         string `json:"name"`
	Comment      string `json:"comment"`
	Type         string `json:"type"`
	Partitioned  bool   `json:"partitioned"`
	Rows         int64  `json:"rows"`
	Size         int64  `json:"size"`
	LastModified string `json:"lastModified"`
	Schema       string `json:"schema,omitempty"`
}

// ColumnInfo 表字段。
type ColumnInfo struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Comment string `json:"comment"`
	NotNull bool   `json:"notNull"`
	IsPart  bool   `json:"isPart"`
}

// PartitionInfo 分区信息。
type PartitionInfo struct {
	Spec     string `json:"spec"`
	Rows     int64  `json:"rows"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
}

// TableDetail 表详情。
type TableDetail struct {
	Name         string          `json:"name"`
	Comment      string          `json:"comment"`
	Owner        string          `json:"owner"`
	Type         string          `json:"type"`
	Lifecycle    int             `json:"lifecycle"`
	Rows         int64           `json:"rows"`
	Size         int64           `json:"size"`
	LastModified string          `json:"lastModified"`
	Partitioned  bool            `json:"partitioned"`
	Columns      []ColumnInfo    `json:"columns"`
	Partitions   []PartitionInfo `json:"partitions"`

	// 以下为补充元信息，多数来自 tables?extended（FileNum 只有 extended 才有）
	Project      string `json:"project"`
	Created      string `json:"created"`      // 建表时间
	LastDDL      string `json:"lastDdl"`      // 最后一次 DDL 时间
	LastAccess   string `json:"lastAccess"`   // 最后一次读写时间
	FileNum      int64  `json:"fileNum"`      // 底层文件数
	PhysicalSize int64  `json:"physicalSize"` // 物理存储（压缩后）
	IsView       bool   `json:"isView"`
	ViewText     string `json:"viewText"` // 视图定义（仅视图）
}

// TableGrant 表的一条对外授权。
type TableGrant struct {
	Principal  string   `json:"principal"`  // 原始标识，如 user/RAM$123:proj
	Kind       string   `json:"kind"`       // USER / ROLE / PACKAGE / GROUP
	Name       string   `json:"name"`       // 冒号后面那段（多数是 project）
	Source     string   `json:"source"`     // ACL / POLICY / PACKAGE
	Privileges []string `json:"privileges"` // Select / Describe / Alter ...
}

// TableGrants 表授权查询结果。
type TableGrants struct {
	Table  string       `json:"table"`
	Grants []TableGrant `json:"grants"`
	// Raw 是服务端原始返回，解析不出结构化条目时给前端兜底展示
	Raw   string `json:"raw"`
	Error string `json:"error"`
}

// InstanceInfo 运行中实例。
type InstanceInfo struct {
	ID         string `json:"id"`
	ConnID     string `json:"connId"`
	Owner      string `json:"owner"`
	SQL        string `json:"sql"`
	Status     string `json:"status"`
	StartedAt  string `json:"startedAt"`
	RunningSec int64  `json:"runningSec"`
	Progress   int    `json:"progress"`
	Stage      string `json:"stage"`
}

// LogLine 作业日志行。
type LogLine struct {
	Time  string `json:"time"`
	Level string `json:"level"` // INFO | WARN | ERROR | SUCCESS
	Text  string `json:"text"`
}

// TaskInfo 实例内的任务（一个 SQL 通常只有一个 AnonymousSQLTask）。
type TaskInfo struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Status     string `json:"status"`
	StartTime  string `json:"startTime"`
	EndTime    string `json:"endTime"`
	DurationMs int64  `json:"durationMs"`
}

// StageInfo 任务执行阶段（Map/Reduce 的进度统计）。
// 前半段字段来自 instanceprogress，后半段（字节数、表、worker 明细）来自 instancedetail，
// 后者拿不到时保持零值。
type StageInfo struct {
	ID             string       `json:"id"`
	Short          string       `json:"short"` // 去掉任务名后缀的阶段名，如 M1 / R2_1
	Status         string       `json:"status"`
	TotalWorkers   int          `json:"totalWorkers"`
	RunningWorkers int          `json:"runningWorkers"`
	InputRecords   int64        `json:"inputRecords"`
	OutputRecords  int64        `json:"outputRecords"`
	InputBytes     int64        `json:"inputBytes"`
	OutputBytes    int64        `json:"outputBytes"`
	InputOps       []string     `json:"inputOps"`
	OutputOps      []string     `json:"outputOps"`
	InputTables    []string     `json:"inputTables"`
	StartTime      string       `json:"startTime"`
	EndTime        string       `json:"endTime"`
	DurationMs     int64        `json:"durationMs"`
	Percent        int          `json:"percent"`
	Workers        []WorkerInfo `json:"workers,omitempty"`
}

// WorkerInfo 阶段下的单个 worker 明细，对应 instancedetail 的 Stages[].Workers[]。
type WorkerInfo struct {
	ID            string   `json:"id"`
	Status        string   `json:"status"`
	Type          string   `json:"type"`
	StartTime     string   `json:"startTime"`
	EndTime       string   `json:"endTime"`
	DurationMs    int64    `json:"durationMs"`
	InputOps      []string `json:"inputOps"`
	InputRecords  int64    `json:"inputRecords"`
	InputBytes    int64    `json:"inputBytes"`
	OutputOps     []string `json:"outputOps"`
	OutputRecords int64    `json:"outputRecords"`
	OutputBytes   int64    `json:"outputBytes"`
	Tables        []string `json:"tables"`
	Cluster       string   `json:"cluster"`
}

// InstanceLog 日志详情。除事件行外，还带任务、阶段、作业摘要与执行明细，
// 这些都来自不同的 REST 接口，只取任务状态就只有一行「SUCCESS」。
type InstanceLog struct {
	InstanceID string      `json:"instanceId"`
	TaskName   string      `json:"taskName"`
	Status     string      `json:"status"`
	Owner      string      `json:"owner"`
	StartTime  string      `json:"startTime"`
	EndTime    string      `json:"endTime"`
	DurationMs int64       `json:"durationMs"`
	Logview    string      `json:"logview"`
	Tasks      []TaskInfo  `json:"tasks"`
	Stages     []StageInfo `json:"stages"`
	// Summary 作业摘要原文（SQL、输入输出表、资源用量，失败时含报错栈）
	Summary string `json:"summary"`
	// Detail 任务明细原文（instancedetail，通常是 JSON）
	Detail string `json:"detail"`
	// Plan 执行计划 JSON（instancesummary 的 JsonSummary）
	Plan  string    `json:"plan"`
	Lines []LogLine `json:"lines"`
}

// ResourceInfo 项目资源。
type ResourceInfo struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Size    int64  `json:"size"`
	Created string `json:"created"`
	Comment string `json:"comment"`
}

// FunctionInfo 注册的 UDF。
type FunctionInfo struct {
	Name      string   `json:"name"`
	Class     string   `json:"class"`
	Resources []string `json:"resources"`
	Created   string   `json:"created"`
}

// Settings 应用设置。
type Settings struct {
	Theme              string `json:"theme"`
	ActiveConnID       string `json:"activeConnId"`
	HistoryKeepDays    int    `json:"historyKeepDays"`
	AutoRefreshSec     int    `json:"autoRefreshSec"`
	MaxDisplayRows     int    `json:"maxDisplayRows"`
	ConfirmDestructive bool   `json:"confirmDestructive"`
	// 表元数据缓存：生产仓表多，默认开启并每 30 分钟自动刷新一次
	MetaCacheEnabled   bool `json:"metaCacheEnabled"`
	MetaAutoRefreshMin int  `json:"metaAutoRefreshMin"`
	// 默认 LIMIT：查询没写 LIMIT 时自动在末尾补一个，0 表示不补
	DefaultLimit int `json:"defaultLimit"`
}

// TableListResult 表列表结果，带缓存来源信息。
type TableListResult struct {
	Tables    []TableInfo `json:"tables"`
	Total     int         `json:"total"`
	FetchedAt string      `json:"fetchedAt"`
	FromCache bool        `json:"fromCache"`
	AgeSec    int         `json:"ageSec"`
	// 刷新失败但仍有旧缓存时给出提示，界面同时展示旧数据
	Warning string `json:"warning"`
}

// PrecheckIssue 预检问题项。
type PrecheckIssue struct {
	Level string `json:"level"` // info | warn | error
	Title string `json:"title"`
	Hint  string `json:"hint"`
}

// PrecheckResult 预检结果。
type PrecheckResult struct {
	OK            bool            `json:"ok"`
	ScannedParts  int             `json:"scannedParts"`
	EstimatedMB   float64         `json:"estimatedMb"`
	EstimatedCost float64         `json:"estimatedCost"`
	Issues        []PrecheckIssue `json:"issues"`
	Summary       string          `json:"summary"`
}

// AppInfo 关于信息。
type AppInfo struct {
	Version   string `json:"version"`
	GoVersion string `json:"goVersion"`
	DataDir   string `json:"dataDir"`
	Platform  string `json:"platform"`
}

// ImportOptions 描述本地文件的解析方式。
type ImportOptions struct {
	Delimiter string `json:"delimiter"`
	HasHeader bool   `json:"hasHeader"`
	Encoding  string `json:"encoding"`
}

// ImportPreview 文件预览，供导入弹窗显示列与样例行。
type ImportPreview struct {
	Path      string     `json:"path"`
	Name      string     `json:"name"`
	Size      int64      `json:"size"`
	Delimiter string     `json:"delimiter"`
	Encoding  string     `json:"encoding"`
	HasHeader bool       `json:"hasHeader"`
	Header    []string   `json:"header"`
	Rows      [][]string `json:"rows"`
	ScanLines int64      `json:"scanLines"`
}

// ImportRequest 一次导入的完整参数。
type ImportRequest struct {
	ConnID  string        `json:"connId"`
	Table   string        `json:"table"`
	Path    string        `json:"path"`
	Options ImportOptions `json:"options"`
	// Partition 分区表必填，形如 dt=20261129；多级分区用逗号分隔。
	Partition string `json:"partition"`
	// CreatePartition 分区不存在时自动创建。
	CreatePartition bool `json:"createPartition"`
	// Overwrite 覆盖目标分区（非分区表为整表覆盖），默认追加。
	Overwrite bool `json:"overwrite"`
	// Columns 目标列顺序，按位置对应文件字段；为空则按列名匹配表头。
	Columns []string `json:"columns"`
}

// ImportResult 导入结果。
type ImportResult struct {
	Table     string `json:"table"`
	Rows      int64  `json:"rows"`
	Skipped   int64  `json:"skipped"`
	ElapsedMs int64  `json:"elapsedMs"`
	Partition string `json:"partition"`
	Message   string `json:"message"`
}
