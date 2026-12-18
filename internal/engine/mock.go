package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"OdpsPilot/internal/importer"
	"OdpsPilot/internal/model"
)

// mockSource 是离线数据源：无需任何账号，用于试用界面与验证流程。
// 数据在内存中构造，行数、耗时都按真机规模缩放，不做真实 SQL 解析。
type mockSource struct {
	id   string
	name string

	mu        sync.Mutex
	tables    map[string]*mockTable
	order     []string
	instances map[string]*mockInstance
	logs      map[string][]model.LogLine
	resources []model.ResourceInfo
	functions []model.FunctionInfo
}

type mockTable struct {
	info  model.TableInfo
	cols  []model.ColumnInfo
	rows  [][]string
	parts []model.PartitionInfo
}

type mockInstance struct {
	info     model.InstanceInfo
	progress int
	logs     []model.LogLine
}

// NewMockSource 构造本地模拟数据源。
func NewMockSource(id, name string) DataSource {
	m := &mockSource{
		id:        id,
		name:      name,
		tables:    map[string]*mockTable{},
		instances: map[string]*mockInstance{},
		logs:      map[string][]model.LogLine{},
	}
	m.seed()
	return m
}

func (m *mockSource) ID() string { return m.id }

func (m *mockSource) seed() {
	days := []string{"20261129", "20261128", "20261127", "20261126", "20261125", "20261124", "20261123"}
	channels := []string{"APP", "WECHAT", "H5"}
	regions := []string{"华东", "华南", "华北", "西南", "华中"}

	// 订单明细
	orderRows := make([][]string, 0, len(days)*len(channels))
	base := map[string]float64{"APP": 3928450, "WECHAT": 2614902.5, "H5": 905331}
	baseCnt := map[string]int64{"APP": 48201, "WECHAT": 31760, "H5": 12408}
	for di, ds := range days {
		decay := 1 - float64(di)*0.028
		for _, ch := range channels {
			gmv := base[ch] * decay
			cnt := int64(float64(baseCnt[ch]) * decay)
			orderRows = append(orderRows, []string{ds, ch, strconv.FormatInt(cnt, 10), fmt.Sprintf("%.2f", gmv)})
		}
	}
	m.addTable(&mockTable{
		info: model.TableInfo{Name: "dwd_order_detail_di", Comment: "订单明细（日增量）", Type: "MANAGED_TABLE", Partitioned: true, Rows: 1284920, Size: 148923847, LastModified: "2026-11-29 06:12:41"},
		cols: []model.ColumnInfo{
			{Name: "order_id", Type: "STRING", Comment: "订单 ID"},
			{Name: "user_id", Type: "STRING", Comment: "用户 ID"},
			{Name: "channel", Type: "STRING", Comment: "成交渠道"},
			{Name: "pay_amount", Type: "DECIMAL(18,2)", Comment: "支付金额"},
			{Name: "pay_status", Type: "STRING", Comment: "支付状态"},
			{Name: "ds", Type: "STRING", Comment: "日期分区 yyyymmdd", IsPart: true},
		},
		rows:  orderRows,
		parts: mockParts(days, 1203911, 13434880),
	})

	// 渠道汇总列
	statRows := make([][]string, 0, len(days)*len(regions))
	for di, ds := range days {
		for ri, rg := range regions {
			gmv := 680000.0 + float64(ri*51000) + float64(len(days)-di)*9200
			statRows = append(statRows, []string{ds, rg, channels[ri%len(channels)], strconv.FormatInt(int64(gmv/88), 10), fmt.Sprintf("%.2f", gmv)})
		}
	}
	m.addTable(&mockTable{
		info: model.TableInfo{Name: "dws_channel_stats_di", Comment: "渠道成交汇总（日）", Type: "MANAGED_TABLE", Partitioned: true, Rows: 486210, Size: 41238912, LastModified: "2026-11-29 07:03:12"},
		cols: []model.ColumnInfo{
			{Name: "ds", Type: "STRING", Comment: "日期分区", IsPart: true},
			{Name: "region", Type: "STRING", Comment: "区域"},
			{Name: "channel", Type: "STRING", Comment: "渠道"},
			{Name: "order_cnt", Type: "BIGINT", Comment: "订单数"},
			{Name: "gmv", Type: "DECIMAL(18,2)", Comment: "成交额"},
		},
		rows:  statRows,
		parts: mockParts(days, 69458, 5890560),
	})

	// 用户维表
	users := []string{"U10023891", "U10023892", "U10023893", "U10023894", "U10023895", "U10023896", "U10023897", "U10023898"}
	nicks := []string{"晴天", "风起", "阿泽", "小满", "木木", "苍耳", "子墨", "拾光"}
	lv := []string{"5", "3", "7", "2", "4", "6", "1", "8"}
	userRows := make([][]string, 0, len(users))
	for i := range users {
		userRows = append(userRows, []string{
			users[i], "20261129", nicks[i], regions[i%len(regions)],
			channels[i%len(channels)], lv[i],
			fmt.Sprintf("2026-0%d-1%d 09:2%d:11", (i%9)+1, i%9, i%6),
			"2026-11-29 06:12:41",
		})
	}
	m.addTable(&mockTable{
		info: model.TableInfo{Name: "dim_user_info_df", Comment: "用户基础信息维表", Type: "MANAGED_TABLE", Partitioned: true, Rows: 8201345, Size: 612345678, LastModified: "2026-11-29 06:12:41"},
		cols: []model.ColumnInfo{
			{Name: "user_id", Type: "STRING", Comment: "用户 ID"},
			{Name: "ds", Type: "STRING", Comment: "日期分区 yyyymmdd", IsPart: true},
			{Name: "nick_name", Type: "STRING", Comment: "昵称"},
			{Name: "region", Type: "STRING", Comment: "所属区域"},
			{Name: "reg_channel", Type: "STRING", Comment: "注册渠道"},
			{Name: "level", Type: "BIGINT", Comment: "用户等级"},
			{Name: "create_time", Type: "DATETIME", Comment: "注册时间"},
			{Name: "dt", Type: "DATETIME", Comment: "ETL 写入时间"},
		},
		rows:  userRows,
		parts: mockParts(days, 1203911, 134348800),
	})

	// 日志明细
	logRows := make([][]string, 0, len(days))
	for i, ds := range days {
		logRows = append(logRows, []string{ds, fmt.Sprintf("%d", 8421300+i*37211), fmt.Sprintf("%d", 731200+i*1290)})
	}
	m.addTable(&mockTable{
		info: model.TableInfo{Name: "ods_user_log_di", Comment: "用户行为日志原始表", Type: "MANAGED_TABLE", Partitioned: true, Rows: 58931221, Size: 3841920384, LastModified: "2026-11-29 05:40:02"},
		cols: []model.ColumnInfo{
			{Name: "ds", Type: "STRING", Comment: "日期分区", IsPart: true},
			{Name: "user_id", Type: "STRING", Comment: "用户 ID"},
			{Name: "event", Type: "STRING", Comment: "事件名"},
			{Name: "page", Type: "STRING", Comment: "页面"},
			{Name: "duration_ms", Type: "BIGINT", Comment: "停留时长"},
		},
		rows:  logRows,
		parts: mockParts(days, 8421300, 548719360),
	})

	m.addTable(&mockTable{
		info: model.TableInfo{Name: "ads_gmv_dashboard", Comment: "GMV 看板结果表", Type: "MANAGED_TABLE", Partitioned: true, Rows: 3650, Size: 421888, LastModified: "2026-11-29 08:01:55"},
		cols: []model.ColumnInfo{
			{Name: "ds", Type: "STRING", Comment: "日期分区", IsPart: true},
			{Name: "region", Type: "STRING", Comment: "区域"},
			{Name: "gmv", Type: "DECIMAL(18,2)", Comment: "成交额"},
			{Name: "order_cnt", Type: "BIGINT", Comment: "订单数"},
		},
		rows:  statRows[:min(len(statRows), 10)],
		parts: mockParts(days, 521, 60211),
	})

	m.addTable(&mockTable{
		info: model.TableInfo{Name: "dim_region_code", Comment: "行政区划维表", Type: "MANAGED_TABLE", Rows: 3412, Size: 92160, LastModified: "2026-10-02 11:20:10"},
		cols: []model.ColumnInfo{
			{Name: "region_code", Type: "STRING", Comment: "区域编码"},
			{Name: "region_name", Type: "STRING", Comment: "区域名称"},
			{Name: "parent_code", Type: "STRING", Comment: "上级编码"},
		},
		rows: [][]string{
			{"310000", "上海市", "0"}, {"310101", "黄浦区", "310000"},
			{"310104", "徐汇区", "310000"}, {"440000", "广东省", "0"},
			{"440300", "深圳市", "440000"}, {"110000", "北京市", "0"},
		},
	})

	m.addTable(&mockTable{
		info: model.TableInfo{Name: "dwd_user_active_di", Comment: "用户活跃日表", Type: "MANAGED_TABLE", Partitioned: true, Rows: 9120344, Size: 812340000, LastModified: "2026-11-29 06:30:12"},
		cols: []model.ColumnInfo{
			{Name: "user_id", Type: "STRING", Comment: "用户 ID"},
			{Name: "reg_ds", Type: "STRING", Comment: "注册日期"},
			{Name: "active_days", Type: "BIGINT", Comment: "活跃天数"},
			{Name: "ds", Type: "STRING", Comment: "日期分区", IsPart: true},
		},
		rows: [][]string{
			{"20261101", "18240", "9210"}, {"20261102", "19112", "9588"},
			{"20261103", "17804", "8902"}, {"20261104", "20112", "10061"},
			{"20261105", "21330", "10712"},
		},
		parts: mockParts(days, 502118, 45239011),
	})

	m.addTable(&mockTable{
		info: model.TableInfo{Name: "dwd_funnel_di", Comment: "下单支付转化漏斗", Type: "MANAGED_TABLE", Partitioned: true, Rows: 2210333, Size: 210394881, LastModified: "2026-11-29 06:31:44"},
		cols: []model.ColumnInfo{
			{Name: "step", Type: "STRING", Comment: "漏斗步骤"},
			{Name: "user_id", Type: "STRING", Comment: "用户 ID"},
			{Name: "ds", Type: "STRING", Comment: "日期分区", IsPart: true},
		},
		rows: [][]string{
			{"浏览", "182034", "20261129"}, {"加购", "94210", "20261129"},
			{"下单", "61330", "20261129"}, {"支付", "48201", "20261129"},
		},
		parts: mockParts(days, 315762, 30056411),
	})

	m.addTable(&mockTable{
		info: model.TableInfo{Name: "dws_order_summary_di", Comment: "订单日汇总", Type: "MANAGED_TABLE", Partitioned: true, Rows: 991233, Size: 104857600, LastModified: "2026-11-29 07:12:03"},
		cols: []model.ColumnInfo{
			{Name: "ds", Type: "STRING", Comment: "日期分区", IsPart: true},
			{Name: "channel", Type: "STRING", Comment: "渠道"},
			{Name: "order_cnt", Type: "BIGINT", Comment: "订单数"},
			{Name: "gmv", Type: "DECIMAL(18,2)", Comment: "成交额"},
		},
		rows:  orderRows,
		parts: mockParts(days, 141604, 14979508),
	})

	// 视图：演示详情页的「视图定义」
	m.addTable(&mockTable{
		info: model.TableInfo{Name: "vw_order_summary", Comment: "订单汇总视图（按天×渠道）", Type: "VIRTUAL_VIEW", LastModified: "2026-11-29 07:20:44"},
		cols: []model.ColumnInfo{
			{Name: "ds", Type: "STRING", Comment: "日期"},
			{Name: "channel", Type: "STRING", Comment: "渠道"},
			{Name: "order_cnt", Type: "BIGINT", Comment: "订单数"},
			{Name: "pay_amount", Type: "DECIMAL(18,2)", Comment: "支付金额"},
		},
	})

	m.resources = []model.ResourceInfo{
		{Name: "udf_mask_name.jar", Type: "JAR", Size: 25190, Created: "2026-10-14 11:23:10", Comment: "姓名脱敏 UDF"},
		{Name: "udf_date_util.jar", Type: "JAR", Size: 110797, Created: "2026-09-28 09:40:22", Comment: "日期工具 UDF"},
		{Name: "udp_clean_rules.py", Type: "PY", Size: 8294, Created: "2026-08-03 16:02:41", Comment: "清洗规则"},
		{Name: "dict_region.csv", Type: "FILE", Size: 1363149, Created: "2026-07-19 14:55:09", Comment: "区域字典"},
		{Name: "udf_hash_id.jar", Type: "JAR", Size: 34211, Created: "2026-06-11 10:02:33", Comment: "ID 哈希 UDF"},
		{Name: "etl_common.py", Type: "PY", Size: 15220, Created: "2026-05-20 17:31:02", Comment: "ETL 公共方法"},
	}
	m.functions = []model.FunctionInfo{
		{Name: "MaskName", Class: "com.dw.udf.MaskName", Resources: []string{"udf_mask_name.jar"}, Created: "2026-10-14 11:30:02"},
		{Name: "HashId", Class: "com.dw.udf.HashId", Resources: []string{"udf_hash_id.jar"}, Created: "2026-06-11 10:11:41"},
		{Name: "DateUtil", Class: "com.dw.udf.DateUtil", Resources: []string{"udf_date_util.jar"}, Created: "2026-09-28 09:52:19"},
		{Name: "clean_phone", Class: "udp_clean_rules.clean_phone", Resources: []string{"udp_clean_rules.py"}, Created: "2026-08-03 16:10:00"},
	}

	// 预设两个运行中的作业
	now := time.Now()
	for i, q := range []struct {
		sql, owner string
		sec        int64
	}{{"INSERT OVERWRITE TABLE dws_order_summary_di SELECT ds, channel, COUNT(1), SUM(pay_amount) FROM dwd_order_detail_di GROUP BY ds, channel", "panlf", 138},
		{"SELECT * FROM ods_user_log_di WHERE ds = '20261129' LIMIT 1000", "wangq", 381}} {
		id := fmt.Sprintf("%s%03d", now.Format("20060102150405"), i)
		m.instances[id] = &mockInstance{
			info: model.InstanceInfo{
				ID: id, ConnID: m.id, Owner: q.owner, SQL: q.sql, Status: "RUNNING",
				StartedAt: now.Add(-time.Duration(q.sec) * time.Second).Format("2006-01-02 15:04:05"),
			},
			logs: []model.LogLine{
				{Time: now.Add(-time.Duration(q.sec) * time.Second).Format("15:04:05"), Level: "INFO", Text: "Instance created, id=" + id},
				{Time: now.Add(-time.Duration(q.sec) * time.Second).Format("15:04:05"), Level: "INFO", Text: "Submitting SQL job to project mock"},
				{Time: now.Add(-time.Duration(q.sec) * time.Second).Format("15:04:05"), Level: "WARN", Text: "Table scan without partition filter detected"},
			},
		}
	}
}

func mockParts(days []string, rowsPerDay int, sizePerDay int) []model.PartitionInfo {
	out := make([]model.PartitionInfo, 0, len(days))
	size := sizePerDay
	for i, ds := range days {
		out = append(out, model.PartitionInfo{
			Spec:     "ds=" + ds,
			Rows:     int64(rowsPerDay - i*1377),
			Size:     int64(size - i*524288),
			Modified: fmt.Sprintf("2026-11-%02d 0%d:%02d:11", 29-i, 3+i%3, 12+i*3),
		})
	}
	return out
}

func (m *mockSource) addTable(t *mockTable) {
	if t.info.LastModified == "" {
		t.info.LastModified = time.Now().Format("2006-01-02 15:04:05")
	}
	m.tables[t.info.Name] = t
	m.order = append(m.order, t.info.Name)
}

// ---------------- 执行 ----------------

// tick 模拟一次耗时步骤，可被 ctx 取消。
func tick(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (m *mockSource) Execute(ctx context.Context, sql string, p Progress, log LogSink) (*Outcome, error) {
	upper := strings.ToUpper(strings.TrimSpace(sql))
	if upper == "" {
		return nil, errors.New("SQL 不能为空")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	instanceID := time.Now().Format("20060102150405") + fmt.Sprintf("%03d", time.Now().Nanosecond()/1e6)
	notifySubmitted(ctx, instanceID)
	p("提交作业", 5, "提交到 mock")
	log(model.LogLine{Level: "INFO", Text: "Submitting SQL job to project mock"})
	if err := tick(ctx, 140*time.Millisecond); err != nil {
		return nil, err
	}

	// 非查询语句走"执行成功"分支
	first := strings.Fields(upper)[0]
	isQuery := first == "SELECT" || first == "WITH" || first == "SHOW" || first == "DESC" || first == "DESCRIBE" || first == "EXPLAIN"
	if !isQuery {
		steps := []struct {
			stage string
			pct   int
			msg   string
		}{{"排队", 18, "Quota 排队中"}, {"编译", 42, "生成执行计划"}, {"执行", 78, "MapReduce 任务运行中"}}
		for _, s := range steps {
			if err := tick(ctx, 190*time.Millisecond); err != nil {
				return nil, err
			}
			p(s.stage, s.pct, s.msg)
		}
		return &Outcome{InstanceID: instanceID, Message: "语句执行成功"}, nil
	}

	lower := strings.ToLower(sql)
	p("编译", 22, "解析 SQL / 生成执行计划")
	if err := tick(ctx, 170*time.Millisecond); err != nil {
		return nil, err
	}

	if strings.Contains(lower, "not_a_table") || strings.Contains(lower, "不存在") {
		return nil, fmt.Errorf("ODPS-0130131: Table not found - table does not exist (instance %s)", instanceID)
	}

	p("执行", 46, "读取数据")
	log(model.LogLine{Level: "INFO", Text: "Task 0: SQLTask is running..."})
	if err := tick(ctx, 220*time.Millisecond); err != nil {
		return nil, err
	}

	if !strings.Contains(lower, " where ") {
		log(model.LogLine{Level: "WARN", Text: "Full table scan detected: no partition filter in WHERE clause"})
	}

	p("执行", 74, "汇总结果")
	if err := tick(ctx, 200*time.Millisecond); err != nil {
		return nil, err
	}

	cols, rows := m.query(lower)
	p("下载结果", 92, fmt.Sprintf("返回 %d 行", len(rows)))
	log(model.LogLine{Level: "INFO", Text: fmt.Sprintf("Reading %d rows from result", len(rows))})
	if err := tick(ctx, 120*time.Millisecond); err != nil {
		return nil, err
	}

	return &Outcome{
		InstanceID: instanceID,
		ResultSets: []model.ResultSetMeta{{Index: 0, Columns: cols, RowCount: len(rows)}},
		Data:       [][][]string{rows},
		Message:    "执行成功",
	}, nil
}

var reCountDistinctChannel = regexp.MustCompile(`count\s*\(\s*distinct\s+channel\s*\)`)

// query 按 SQL 特征路由到预置结果集。
func (m *mockSource) query(lower string) ([]model.Column, [][]string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// desc 走 odpscmd 风格的文本输出，交给 runner 里的 reshapeDescTables 重排
	if f := strings.Fields(lower); len(f) > 0 && (f[0] == "desc" || f[0] == "describe") {
		return descMockResult()
	}

	if strings.Contains(lower, "information_schema.instances") {
		cols := []model.Column{{Name: "instance_id", Type: "STRING"}, {Name: "owner", Type: "STRING"}, {Name: "start_time", Type: "DATETIME"}, {Name: "status", Type: "STRING"}}
		rows := make([][]string, 0, len(m.instances))
		for id, ins := range m.instances {
			rows = append(rows, []string{id, ins.info.Owner, ins.info.StartedAt, ins.info.Status})
		}
		return cols, rows
	}
	if reCountDistinctChannel.MatchString(lower) {
		return []model.Column{{Name: "channel_cnt", Type: "BIGINT"}}, [][]string{{"3"}}
	}
	if strings.Contains(lower, "dwd_funnel_di") {
		cols := []model.Column{{Name: "step", Type: "STRING"}, {Name: "uv", Type: "BIGINT"}}
		t := m.tables["dwd_funnel_di"]
		rows := make([][]string, 0, len(t.rows))
		for _, r := range t.rows {
			rows = append(rows, []string{r[0], r[1]})
		}
		return cols, rows
	}
	if strings.Contains(lower, "dwd_user_active_di") {
		cols := []model.Column{{Name: "reg_ds", Type: "STRING"}, {Name: "reg_uv", Type: "BIGINT"}, {Name: "d1_uv", Type: "BIGINT"}}
		t := m.tables["dwd_user_active_di"]
		rows := make([][]string, 0, len(t.rows))
		for _, r := range t.rows {
			rows = append(rows, []string{r[0], r[1], r[2]})
		}
		return cols, rows
	}
	if strings.Contains(lower, "group by region") {
		cols := []model.Column{{Name: "region", Type: "STRING"}, {Name: "gmv", Type: "DECIMAL(18,2)"}}
		rows := [][]string{
			{"华东", "8412930.50"}, {"华南", "6218340.00"}, {"华北", "5102771.25"}, {"西南", "3218904.80"}, {"华中", "2874011.00"},
		}
		return cols, rows
	}
	if strings.Contains(lower, "ods_user_log_di") && strings.Contains(lower, "group by ds") {
		cols := []model.Column{{Name: "ds", Type: "STRING"}, {Name: "cnt", Type: "BIGINT"}}
		t := m.tables["ods_user_log_di"]
		rows := make([][]string, 0, len(t.rows))
		for _, r := range t.rows {
			rows = append(rows, []string{r[0], r[1]})
		}
		return cols, rows
	}
	// 按表名匹配，返回该表数据（最多 50 行）
	for _, name := range m.order {
		if strings.Contains(lower, name) {
			t := m.tables[name]
			cols := make([]model.Column, 0, len(t.cols))
			for _, c := range t.cols {
				cols = append(cols, model.Column{Name: c.Name, Type: c.Type, Label: c.Comment})
			}
			n := min(len(t.rows), 50)
			rows := make([][]string, n)
			for i := 0; i < n; i++ {
				row := make([]string, len(cols))
				for j := range cols {
					if j < len(t.rows[i]) {
						row[j] = t.rows[i][j]
					}
				}
				rows[i] = row
			}
			return cols, rows
		}
	}
	// 兜底：通用结果集
	return []model.Column{
			{Name: "col_1", Type: "STRING"}, {Name: "col_2", Type: "BIGINT"}, {Name: "col_3", Type: "DOUBLE"},
		}, [][]string{
			{"mock_row_1", "1024", "0.98"}, {"mock_row_2", "2048", "0.87"}, {"mock_row_3", "4096", "0.76"},
		}
}

func (m *mockSource) Ping(ctx context.Context) error {
	return tick(ctx, 120*time.Millisecond)
}

// ---------------- 元数据 ----------------

func (m *mockSource) Tables(ctx context.Context, keyword string) ([]model.TableInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	kw := strings.ToLower(strings.TrimSpace(keyword))
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.TableInfo, 0, len(m.order))
	for _, name := range m.order {
		t := m.tables[name]
		if kw != "" && !strings.Contains(strings.ToLower(name), kw) && !strings.Contains(strings.ToLower(t.info.Comment), kw) {
			continue
		}
		out = append(out, t.info)
	}
	return out, nil
}

func (m *mockSource) Table(ctx context.Context, name string) (*model.TableDetail, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tables[name]
	if !ok {
		return nil, fmt.Errorf("表 %s 不存在", name)
	}
	return &model.TableDetail{
		Name:         t.info.Name,
		Comment:      t.info.Comment,
		Owner:        "panlf",
		Type:         t.info.Type,
		Lifecycle:    365,
		Rows:         t.info.Rows,
		Size:         t.info.Size,
		LastModified: t.info.LastModified,
		Partitioned:  t.info.Partitioned,
		Columns:      t.cols,
		Partitions:   t.parts,

		Project:      "demo_project",
		Created:      "2026-01-08 10:12:33",
		LastDDL:      t.info.LastModified,
		LastAccess:   t.info.LastModified,
		FileNum:      mockFileNum(t.info.Rows),
		PhysicalSize: t.info.Size * 2 / 5,
		IsView:       t.info.Type == "VIRTUAL_VIEW",
		ViewText:     mockViewText(t.info.Type, t.info.Name),
	}, nil
}

// mockFileNum 造一个和行数量级相当的假文件数，让预览页看起来像真数据。
func mockFileNum(rows int64) int64 {
	if rows <= 0 {
		return 0
	}
	return rows/12000 + 3
}

func mockViewText(typ, name string) string {
	if typ != "VIRTUAL_VIEW" {
		return ""
	}
	return "SELECT ds,\n       channel,\n       COUNT(*) AS order_cnt,\n       SUM(pay_amount) AS pay_amount\nFROM dwd_order_detail_di\nWHERE ds >= '20261125'\nGROUP BY ds, channel;"
}

func (m *mockSource) TableGrants(ctx context.Context, name string) (*model.TableGrants, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.tables[name]; !ok {
		return nil, fmt.Errorf("表 %s 不存在", name)
	}
	return &model.TableGrants{
		Table: name,
		Grants: []model.TableGrant{
			{Principal: "user/RAM$1805893180:sjj_sxmgsjjc_sjc", Kind: "USER", Name: "sjj_sxmgsjjc_sjc", Source: "ACL", Privileges: []string{"Select", "Describe"}},
			{Principal: "role/role_project_admin", Kind: "ROLE", Name: "role_project_admin", Source: "POLICY", Privileges: []string{"odps:*"}},
			{Principal: "package/package_share_read", Kind: "PACKAGE", Name: "package_share_read", Source: "PACKAGE", Privileges: []string{"Select"}},
		},
	}, nil
}

func (m *mockSource) Preview(ctx context.Context, name string, limit int) (*model.ResultPage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tables[name]
	if !ok {
		return nil, fmt.Errorf("表 %s 不存在", name)
	}
	if limit <= 0 || limit > 500 {
		limit = 20
	}
	n := min(len(t.rows), limit)
	cols := make([]model.Column, 0, len(t.cols))
	for _, c := range t.cols {
		cols = append(cols, model.Column{Name: c.Name, Type: c.Type})
	}
	rows := make([][]string, n)
	for i := 0; i < n; i++ {
		row := make([]string, len(cols))
		for j := range cols {
			if j < len(t.rows[i]) {
				row[j] = t.rows[i][j]
			}
		}
		rows[i] = row
	}
	return &model.ResultPage{Columns: cols, Rows: rows, Total: len(t.rows)}, nil
}

// ---------------- 作业 ----------------

func (m *mockSource) RunningInstances(ctx context.Context) ([]model.InstanceInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	out := make([]model.InstanceInfo, 0, len(m.instances))
	for _, ins := range m.instances {
		if ins.info.Status != "RUNNING" {
			continue
		}
		started, err := time.ParseInLocation("2006-01-02 15:04:05", ins.info.StartedAt, time.Local)
		if err != nil {
			started = now
		}
		info := ins.info
		info.RunningSec = int64(now.Sub(started).Seconds())
		// 进度随时间推进，封顶 96%
		prog := int(math.Min(96, float64(info.RunningSec)*100/420))
		if prog > ins.progress {
			ins.progress = prog
		}
		info.Progress = ins.progress
		switch {
		case info.Progress < 30:
			info.Stage = "Map 阶段"
		case info.Progress < 70:
			info.Stage = "Reduce 阶段"
		default:
			info.Stage = "结果写出"
		}
		out = append(out, info)
	}
	return out, nil
}

func (m *mockSource) Terminate(ctx context.Context, instanceID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	ins, ok := m.instances[instanceID]
	if !ok {
		return fmt.Errorf("实例 %s 不存在", instanceID)
	}
	ins.info.Status = "TERMINATED"
	ins.logs = append(ins.logs, model.LogLine{Time: time.Now().Format("15:04:05"), Level: "ERROR", Text: "Instance terminated by user"})
	return nil
}

func (m *mockSource) InstanceLog(ctx context.Context, instanceID string) (*model.InstanceLog, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if ins, ok := m.instances[instanceID]; ok {
		return &model.InstanceLog{InstanceID: instanceID, Status: ins.info.Status, Lines: ins.logs}, nil
	}
	// 历史实例：给出可读的概要日志
	lines := []model.LogLine{
		{Time: time.Now().Format("2006-01-02 15:04:05"), Level: "INFO", Text: "Instance " + instanceID + " (本地模拟) 无持久化日志"},
		{Time: time.Now().Format("2006-01-02 15:04:05"), Level: "INFO", Text: "连接 local-mock 不会向服务端提交作业"},
	}
	return &model.InstanceLog{InstanceID: instanceID, Status: "SUCCESS", Lines: lines}, nil
}

func (m *mockSource) Logview(ctx context.Context, instanceID string) (string, error) {
	return "https://logview.aliyun.com/logview/?h=local&project=mock&instance=" + instanceID, nil
}

// InstanceStages 本地模拟的阶段进度：给查询页执行链路图一个可看的形状。
func (m *mockSource) InstanceStages(ctx context.Context, instanceID string) ([]model.StageInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return []model.StageInfo{
		{ID: "M1_" + instanceID, Short: "M1", Status: "TERMINATED", TotalWorkers: 8, Percent: 100},
		{ID: "R2_" + instanceID, Short: "R2", Status: "RUNNING", TotalWorkers: 6, RunningWorkers: 6, Percent: 58},
		{ID: "J3_" + instanceID, Short: "J3", Status: "WAITING", TotalWorkers: 4, Percent: 0},
	}, nil
}

// ---------------- 资源 ----------------

func (m *mockSource) Resources(ctx context.Context) ([]model.ResourceInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.ResourceInfo, len(m.resources))
	copy(out, m.resources)
	return out, nil
}

func (m *mockSource) Functions(ctx context.Context) ([]model.FunctionInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.FunctionInfo, len(m.functions))
	copy(out, m.functions)
	return out, nil
}

func (m *mockSource) DeleteResource(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.resources[:0]
	found := false
	for _, r := range m.resources {
		if r.Name == name {
			found = true
			continue
		}
		out = append(out, r)
	}
	if !found {
		return fmt.Errorf("资源 %s 不存在", name)
	}
	m.resources = out
	return nil
}

func (m *mockSource) Close() {}

// ImportTable 离线模式下真实解析文件（行数、类型校验都照跑），只跳过上传。
func (m *mockSource) ImportTable(ctx context.Context, req model.ImportRequest, p Progress, log LogSink) (*model.ImportResult, error) {
	if p == nil {
		p = func(string, int, string) {}
	}
	started := time.Now()
	if strings.TrimSpace(req.Table) == "" {
		return nil, errors.New("未指定目标表")
	}
	p("解析文件", 6, "离线模式：仅校验文件格式，不会真的上传")
	rd, err := importer.Open(req.Path, importer.Options{
		Delimiter: req.Options.Delimiter,
		Encoding:  req.Options.Encoding,
		HasHeader: req.Options.HasHeader,
	})
	if err != nil {
		return nil, fmt.Errorf("打开文件失败: %w", err)
	}
	defer rd.Close()

	var rows int64
	lastPct := 0
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		fields, err := rd.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("第 %d 行解析失败: %w", rows+1, err)
		}
		_ = fields
		rows++
		// 离线模式放慢一点，让进度条能被看到
		if pct := rd.Percent(); pct > lastPct+10 {
			lastPct = pct
			p("写入数据", 8+pct*87/100, fmt.Sprintf("已处理 %d 行", rows))
			time.Sleep(90 * time.Millisecond)
		}
	}
	if rows == 0 {
		return nil, errors.New("文件里没有可导入的数据行")
	}
	elapsed := time.Since(started).Milliseconds()
	msg := fmt.Sprintf("离线模式校验通过：%d 行（未实际上传）", rows)
	p("完成", 100, msg)
	if log != nil {
		log(model.LogLine{Level: "SUCCESS", Text: msg})
	}
	return &model.ImportResult{
		Table:     req.Table,
		Rows:      rows,
		ElapsedMs: elapsed,
		Partition: req.Partition,
		Message:   msg,
	}, nil
}
