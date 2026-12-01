package sqlutil

import (
	"fmt"
	"regexp"
	"strings"

	"OdpsPilot/internal/model"
)

var (
	reSelectStar   = regexp.MustCompile(`(?i)\bselect\s+(distinct\s+)?(?:[\w` + "`" + `]+\.)?\*`)
	reFrom         = regexp.MustCompile(`(?i)\bfrom\b`)
	reWhere        = regexp.MustCompile(`(?i)\bwhere\b`)
	rePartFilter   = regexp.MustCompile(`(?i)\b(ds|dt|pt|partition)\s*(=|>=|<=|>|<|\bin\b|\bbetween\b)`)
	reOrderBy      = regexp.MustCompile(`(?i)\border\s+by\b`)
	reLimit        = regexp.MustCompile(`(?i)\blimit\b`)
	reLikePrefix   = regexp.MustCompile(`(?i)\blike\s+'%`)
	reCrossJoin    = regexp.MustCompile(`(?i)\bcross\s+join\b`)
	reDeleteUpdate = regexp.MustCompile(`(?i)^\s*(delete|update)\b`)
	reDanger       = regexp.MustCompile(`(?i)^\s*(drop|truncate)\b`)
)

// Precheck 对 SQL 做静态预检，不访问服务端。
// 分区数与费用是按经验值估算，用于提示风险，不是账单。
func Precheck(sql string) model.PrecheckResult {
	res := model.PrecheckResult{OK: true, Issues: []model.PrecheckIssue{}}
	trimmed := strings.TrimSpace(sql)
	noComment := stripComments(trimmed)
	lower := strings.ToLower(noComment)

	if noComment == "" {
		res.OK = false
		res.Issues = append(res.Issues, model.PrecheckIssue{Level: "error", Title: "SQL 为空", Hint: "请输入要执行的语句"})
		res.Summary = "没有可执行的语句"
		return res
	}

	add := func(level, title, hint string) {
		res.Issues = append(res.Issues, model.PrecheckIssue{Level: level, Title: title, Hint: hint})
		if level == "error" {
			res.OK = false
		}
	}

	firstWord := strings.ToUpper(firstToken(noComment))
	switch firstWord {
	case "SELECT", "WITH", "SHOW", "DESC", "DESCRIBE", "EXPLAIN", "INSERT", "CREATE", "DROP", "ALTER", "UPDATE", "DELETE", "TRUNCATE", "SET", "ADD", "MSCK", "LOAD":
	default:
		add("warn", "语句类型未识别", "首关键字为 "+firstWord+"，预检只覆盖常见 DDL/DML")
	}

	isQuery := firstWord == "SELECT" || firstWord == "WITH"

	if reDanger.MatchString(noComment) {
		add("error", "高危语句："+firstWord, "DROP / TRUNCATE 会直接删除数据，建议先在测试项目验证")
	}
	if reDeleteUpdate.MatchString(noComment) && !reWhere.MatchString(noComment) {
		add("error", "缺少 WHERE 条件", "DELETE / UPDATE 没有 WHERE 会作用到全表")
	}
	if isQuery && reSelectStar.MatchString(noComment) {
		add("warn", "使用了 SELECT *", "列裁剪可以显著减少 IO，建议显式列出字段")
	}
	if isQuery && reFrom.MatchString(noComment) && !reWhere.MatchString(noComment) {
		add("warn", "没有 WHERE 条件", "可能触发全表扫描，请确认是否需要限制分区")
	}
	if isQuery && reFrom.MatchString(noComment) && reWhere.MatchString(noComment) && !rePartFilter.MatchString(noComment) {
		add("warn", "未指定分区条件", "分区表缺少 ds/dt 过滤会扫描全部历史分区")
	}
	if reLikePrefix.MatchString(noComment) {
		add("info", "LIKE 以 % 开头", "前置通配符无法走索引，数据量大时考虑 REGEXP 或倒排")
	}
	if reOrderBy.MatchString(noComment) && !reLimit.MatchString(noComment) {
		add("info", "ORDER BY 没有 LIMIT", "全局排序会把结果收敛到单点，数据量大时耗时明显")
	}
	if reCrossJoin.MatchString(noComment) {
		add("warn", "存在 CROSS JOIN", "确认笛卡尔积规模，避免结果爆炸")
	}
	if strings.Contains(lower, "not in (select") {
		add("info", "NOT IN 子查询", "含 NULL 时结果可能为空，建议改为 NOT EXISTS / LEFT JOIN")
	}
	if !strings.HasSuffix(strings.TrimSpace(noComment), ";") {
		add("info", "语句末尾缺少分号", "提交时会自动补上，不影响执行")
	}
	if idx := strings.Index(strings.TrimSpace(noComment), ";"); idx >= 0 && idx < len(strings.TrimSpace(noComment))-1 {
		add("info", "包含多条语句", "顶部运行会整段提交（只返回最后一条的结果），想单条执行用编辑器左侧的按钮")
	}

	// 扫描量与费用估算
	parts := len(rePartFilter.FindAllStringSubmatch(noComment, -1))
	if parts == 0 && isQuery {
		parts = 1
	}
	if parts > 0 {
		res.ScannedParts = parts
		res.EstimatedMB = float64(parts) * 128
		res.EstimatedCost = res.EstimatedMB / 1024 * 0.3
	}

	if res.OK {
		if len(res.Issues) == 0 {
			res.Summary = "未发现明显风险"
		} else {
			res.Summary = fmt.Sprintf("发现 %d 条提示，无阻断项", len(res.Issues))
		}
		if res.ScannedParts > 0 {
			res.Summary += fmt.Sprintf("；预计扫描 %d 个分区 / %.0f MB / 约 %.2f 元",
				res.ScannedParts, res.EstimatedMB, res.EstimatedCost)
		}
	} else {
		res.Summary = "存在阻断项，建议修正后再执行"
	}

	// 排序：error → warn → info
	order := map[string]int{"error": 0, "warn": 1, "info": 2}
	for i := 1; i < len(res.Issues); i++ {
		for j := i; j > 0 && order[res.Issues[j].Level] < order[res.Issues[j-1].Level]; j-- {
			res.Issues[j], res.Issues[j-1] = res.Issues[j-1], res.Issues[j]
		}
	}
	return res
}

func firstToken(s string) string {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

func stripComments(sql string) string {
	toks := tokenize(sql)
	var b strings.Builder
	for _, t := range toks {
		if t.kind == tkComment {
			continue
		}
		b.WriteString(t.text)
		b.WriteString(" ")
	}
	return strings.TrimSpace(b.String())
}
