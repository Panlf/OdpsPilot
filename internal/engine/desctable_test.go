package engine

import (
	"testing"

	"OdpsPilot/internal/model"
)

func TestReshapeDescTables(t *testing.T) {
	_, rows := descMockResult()
	out := reshapeDescTables(toOutcomeCols(rows))

	if len(out.ResultSets) != 3 {
		t.Fatalf("结果集数量 = %d, want 3（表信息/列定义/分区列）", len(out.ResultSets))
	}
	if got := out.ResultSets[0].Title; got != "表信息" {
		t.Errorf("set0 title = %q, want 表信息", got)
	}
	if got := out.ResultSets[1].Title; got != "列定义" {
		t.Errorf("set1 title = %q, want 列定义", got)
	}
	if got := out.ResultSets[2].Title; got != "分区列" {
		t.Errorf("set2 title = %q, want 分区列", got)
	}

	// 表信息：Owner / Project 在同一行，要拆成两条
	kv := out.Data[0]
	wantKV := [][2]string{
		{"Owner", "RAM$ascm-org-1605517819814:sjj_sxmgsjjc_sjc"},
		{"Project", "sjj_sxmgsjjc_sjc"},
		{"TableComment", "档案馆讲座相关信息"},
		{"CreateTime", "2025-06-16 15:41:27"},
		{"LastDDLTime", "2025-06-16 15:41:27"},
		{"LastModifiedTime", "2026-11-24 04:42:37"},
		{"InternalTable", "YES"},
		{"Size", "2512"},
	}
	if len(kv) != len(wantKV) {
		t.Fatalf("表信息行数 = %d, want %d: %v", len(kv), len(wantKV), kv)
	}
	for i, w := range wantKV {
		if kv[i][0] != w[0] || kv[i][1] != w[1] {
			t.Errorf("表信息第 %d 行 = %v, want %v", i+1, kv[i], w)
		}
	}

	cols := out.ResultSets[1].Columns
	if len(cols) != 3 || cols[0].Name != "列名" || cols[1].Name != "类型" || cols[2].Name != "注释" {
		t.Fatalf("列定义表头 = %v, want 列名/类型/注释", cols)
	}
	if len(out.Data[1]) != 5 {
		t.Fatalf("列定义行数 = %d, want 5", len(out.Data[1]))
	}
	if r := out.Data[1][0]; r[0] != "dagjzxx_id" || r[1] != "bigint" || r[2] != "主键" {
		t.Errorf("首行 = %v", r)
	}
	if len(out.Data[2]) != 1 || out.Data[2][0][0] != "ds" {
		t.Errorf("分区列 = %v", out.Data[2])
	}
}

func TestReshapeDescWithoutPartition(t *testing.T) {
	lines := []string{
		"+-------------------------------+",
		"| TableComment: 测试表          |",
		"+-------------------------------+",
		"| Native Columns:               |",
		"+-------------------------------+",
		"| Column | Type | Comment       |",
		"+--------+------+---------------+",
		"| id     | bigint |             |",
		"+--------+------+---------------+",
	}
	out := reshapeDescTables(toOutcomeCols(toLines(lines)))
	if len(out.ResultSets) != 2 {
		t.Fatalf("结果集数量 = %d, want 2", len(out.ResultSets))
	}
	if out.Data[0][0][0] != "TableComment" || out.Data[0][0][1] != "测试表" {
		t.Errorf("表信息 = %v", out.Data[0])
	}
	if len(out.Data[1]) != 1 || out.Data[1][0][2] != "" {
		t.Errorf("列定义 = %v", out.Data[1])
	}
}

// desc 视图：定义那段文本不能丢
func TestReshapeDescView(t *testing.T) {
	lines := []string{
		"+--------------------------------------------------+",
		"| Owner: RAM$xxx | Project: prj                     |",
		"| TableComment: 视图测试                            |",
		"+--------------------------------------------------+",
		"| CreateTime: 2025-06-16 15:41:27                  |",
		"+--------------------------------------------------+",
		"| IsView: YES | IsMaterialized: NO                 |",
		"+--------------------------------------------------+",
		"| Native Columns:                                  |",
		"+--------------------------------------------------+",
		"| Column | Type | Comment                          |",
		"+--------+------+----------------------------------+",
		"| a      | bigint |                                |",
		"+--------+------+----------------------------------+",
		"| View Text:                                       |",
		"+--------------------------------------------------+",
		"| select a from t where dt = '20260101'            |",
		"+--------------------------------------------------+",
	}
	out := reshapeDescTables(toOutcomeCols(toLines(lines)))
	if len(out.ResultSets) != 3 {
		t.Fatalf("结果集数量 = %d, want 3", len(out.ResultSets))
	}
	if out.ResultSets[2].Title != "视图定义" {
		t.Errorf("set2 title = %q, want 视图定义", out.ResultSets[2].Title)
	}
	if got := out.Data[2][0][0]; got != "select a from t where dt = '20260101'" {
		t.Errorf("视图定义 = %q", got)
	}
	var isView bool
	for _, r := range out.Data[0] {
		if r[0] == "IsView" && r[1] == "YES" {
			isView = true
		}
	}
	if !isView {
		t.Errorf("表信息里应包含 IsView: YES，实际 %v", out.Data[0])
	}
}

// 注释里有逗号时，CSV 会把一行切成多格，拼回来还得能解析
func TestReshapeDescWithComma(t *testing.T) {
	out := &Outcome{
		ResultSets: []model.ResultSetMeta{{Index: 0, Columns: []model.Column{{Name: "col_1", Type: "STRING"}, {Name: "col_2", Type: "STRING"}}}},
		Data: [][][]string{{
			{"+-------------------------+"},
			{"| TableComment: 测试, 含逗号"},
			{"+-------------------------+"},
			{"| Native Columns:"},
			{"+-------------------------+"},
			{"| Column | Type | Comment"},
			{"+--------+------+--------+"},
			{"| a      | bigint | 主键,自增"},
			{"+--------+------+--------+"},
		}},
	}
	got := reshapeDescTables(out)
	if len(got.ResultSets) != 2 {
		t.Fatalf("结果集数量 = %d, want 2", len(got.ResultSets))
	}
	if got.Data[0][0][1] != "测试, 含逗号" {
		t.Errorf("表信息 = %v", got.Data[0])
	}
	if got.Data[1][0][2] != "主键,自增" {
		t.Errorf("列定义 = %v", got.Data[1])
	}
}

func TestReshapeSkipsNormalResult(t *testing.T) {
	out := &Outcome{
		ResultSets: []model.ResultSetMeta{{Index: 0, Columns: []model.Column{{Name: "a", Type: "STRING"}, {Name: "b", Type: "STRING"}}}},
		Data:       [][][]string{{{"1", "2"}}},
	}
	got := reshapeDescTables(out)
	if len(got.ResultSets) != 1 || len(got.ResultSets[0].Columns) != 2 {
		t.Fatalf("普通结果被改了: %+v", got.ResultSets)
	}
	// 单列但内容不是边框表格，也不能动
	textOut := toOutcomeCols([][]string{{"dt=20260101"}, {"dt=20260102"}, {"dt=20260103"}})
	got = reshapeDescTables(textOut)
	if len(got.ResultSets) != 1 || len(got.Data[0]) != 3 {
		t.Fatalf("分区列表被改了: %+v", got.Data)
	}
}

// 真实环境的新版 desc：表头是 4 列 Field | Type | Label | Comment，
// Label 基本为空，注释在第 4 列；注释里还带冒号。
func TestReshapeDescFourColumnHeader(t *testing.T) {
	lines := []string{
		"+------------------------------------------------------------------------------------+",
		"| Owner: RAM$dtdep-203-1563373856029:guwj | Project: sx_dw                                       |",
		"| TableComment: 省回流_政务服务_浙江省办件数据-办件受理表         |",
		"+------------------------------------------------------------------------------------+",
		"| CreateTime:               2025-10-27 10:45:59                                      |",
		"| LastModifiedTime:         2026-11-30 10:29:29                                      |",
		"+------------------------------------------------------------------------------------+",
		"| InternalTable: YES      | Size: 4643676814                                         |",
		"+------------------------------------------------------------------------------------+",
		"| Native Columns:                                                                    |",
		"+------------------------------------------------------------------------------------+",
		"| Field           | Type       | Label | Comment                                     |",
		"+------------------------------------------------------------------------------------+",
		"| projid          | string     |       | 申报号                                   |",
		"| accept_time     | string     |       | 受理时间: 时间格式 yyyy-mm-dd hh24:mi:ss |",
		"| in_time         | string     |       |                                             |",
		"+------------------------------------------------------------------------------------+",
	}
	out := reshapeDescTables(toOutcomeCols(toLines(lines)))
	if len(out.ResultSets) != 2 {
		t.Fatalf("结果集数量 = %d, want 2（表信息/列定义）", len(out.ResultSets))
	}
	cols := out.ResultSets[1].Columns
	if len(cols) != 4 {
		t.Fatalf("列定义表头 = %v, want 4 列", cols)
	}
	wantHead := []string{"列名", "类型", "标签", "注释"}
	for i, w := range wantHead {
		if cols[i].Name != w {
			t.Errorf("表头第 %d 列 = %q, want %q", i+1, cols[i].Name, w)
		}
	}
	if len(out.Data[1]) != 3 {
		t.Fatalf("列定义行数 = %d, want 3", len(out.Data[1]))
	}
	if got := out.Data[1][0]; got[0] != "projid" || got[1] != "string" || got[3] != "申报号" {
		t.Errorf("首行 = %v", got)
	}
	if got := out.Data[1][1][3]; got != "受理时间: 时间格式 yyyy-mm-dd hh24:mi:ss" {
		t.Errorf("带冒号的注释被拆坏了: %q", got)
	}
	if got := out.Data[1][2][3]; got != "" {
		t.Errorf("空注释应为空串: %q", got)
	}
	// 表信息不能被列定义污染（注释里的冒号以前会被当成 KV）
	for _, r := range out.Data[0] {
		if r[0] == "受理时间" {
			t.Fatalf("列定义行被误当成表信息: %v", out.Data[0])
		}
	}
}

func TestIsDescStatement(t *testing.T) {
	yes := []string{"desc t", "DESC biz_06001001_dagjzxx;", "describe t", "  desc extended t ",
		"-- 看下表结构\ndesc t", "/* x */ desc t"}
	no := []string{"select * from t", "", "select desc from t"}
	for _, s := range yes {
		if !isDescStatement(s) {
			t.Errorf("%q 应识别为 desc", s)
		}
	}
	for _, s := range no {
		if isDescStatement(s) {
			t.Errorf("%q 不应识别为 desc", s)
		}
	}
}

func toLines(s []string) [][]string {
	out := make([][]string, len(s))
	for i, l := range s {
		out[i] = []string{l}
	}
	return out
}

func toOutcomeCols(rows [][]string) *Outcome {
	return &Outcome{
		ResultSets: []model.ResultSetMeta{{Index: 0, Columns: []model.Column{{Name: "col_1", Type: "STRING"}}, RowCount: len(rows)}},
		Data:       [][][]string{rows},
	}
}
