// Package engine 定义数据源抽象与执行管理。
package engine

import (
	"context"

	"OdpsPilot/internal/model"
)

// Progress 进度回调：阶段、百分比、说明。
type Progress func(stage string, pct int, msg string)

// LogSink 追加一行作业日志。
type LogSink func(model.LogLine)

// Outcome 一次执行的产出。
type Outcome struct {
	InstanceID string
	ResultSets []model.ResultSetMeta
	Data       [][][]string
	Affected   int64
	Logview    string
	Message    string
}

// DataSource 抽象一个可执行 SQL 的数据源（真实 ODPS 或本地模拟）。
type DataSource interface {
	ID() string
	Ping(ctx context.Context) error
	Execute(ctx context.Context, sql string, p Progress, log LogSink) (*Outcome, error)
	Tables(ctx context.Context, keyword string) ([]model.TableInfo, error)
	Table(ctx context.Context, name string) (*model.TableDetail, error)
	// TableGrants 查表的对外授权（SHOW GRANTS）
	TableGrants(ctx context.Context, name string) (*model.TableGrants, error)
	Preview(ctx context.Context, name string, limit int) (*model.ResultPage, error)
	RunningInstances(ctx context.Context) ([]model.InstanceInfo, error)
	Terminate(ctx context.Context, instanceID string) error
	InstanceLog(ctx context.Context, instanceID string) (*model.InstanceLog, error)
	Logview(ctx context.Context, instanceID string) (string, error)
	Resources(ctx context.Context) ([]model.ResourceInfo, error)
	Functions(ctx context.Context) ([]model.FunctionInfo, error)
	DeleteResource(ctx context.Context, name string) error
	// ImportTable 把本地文件写入表，供「表浏览 → 导入数据」使用
	ImportTable(ctx context.Context, req model.ImportRequest, p Progress, log LogSink) (*model.ImportResult, error)
	Close()
}

// RowLimiter 让数据源感知单次执行最多保留多少行（与设置「最大显示行数」一致）。
// 实现方应在拉取结果时就按上限截断，避免白拉一堆注定被丢弃的行。
type RowLimiter interface {
	SetRowCap(n int)
}

// StageSource 按实例轻量查询阶段进度（查询页执行链路图定时刷新用）。
// 只取流程进度与明细，不拉任务结果/摘要/Logview，轮询开销远小于完整日志。
// 实现是可选的：没有实现的数据源就无法画链路图，界面降级为等待提示。
type StageSource interface {
	InstanceStages(ctx context.Context, instanceID string) ([]model.StageInfo, error)
}

// submitHookKey 是 ctx 上「作业已提交」回调的键。
type submitHookKey struct{}

// withSubmitHook 把「服务端确实受理了作业」的回调挂到 ctx 上。
// 之所以用 ctx 传递而不是改 Execute 的签名：这个信号只有真正发请求的数据源
// 才知道，Manager 又是先返回 runId、后异步执行的，没法自己判断。
func withSubmitHook(ctx context.Context, fn func(instanceID string)) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, submitHookKey{}, fn)
}

// notifySubmitted 由数据源在拿到 instanceID 后调用。
// 有 instanceID 说明请求已经到了服务端并被受理，这条连接是活的。
func notifySubmitted(ctx context.Context, instanceID string) {
	if instanceID == "" {
		return
	}
	if fn, ok := ctx.Value(submitHookKey{}).(func(string)); ok && fn != nil {
		fn(instanceID)
	}
}
