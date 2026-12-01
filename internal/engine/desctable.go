package engine

import (
	"fmt"
	"strings"

	"OdpsPilot/internal/model"
)

// desc / describe 系列命令的结果不是普通表格，而是 odpscmd 风格的 ASCII 边框文本，
// 一行一条塞在单列结果集里，界面上就是一大坨竖线和加号。
//
// 这里把它拆成几块真正的多列结果集：
//
//	表信息（属性 / 值）、列定义（列名 / 类型 / 注释）、分区列（分区名 / 类型 / 注释）
//
// 只在 SQL 是 desc/describe 且文本确实长得像边框表格时才动手，其他结果原样返回。

// isDescStatement 判断 SQL 是不是 desc / describe（含 desc extended、desc t partition(...)）。
// 前面带注释的行也算，只看第一个真正的关键字。
func isDescStatement(sql string) bool {
	f := strings.Fields(strings.ToUpper(stripLeadingComments(strings.TrimSpace(sql))))
	if len(f) == 0 {
		return false
	}
	return f[0] == "DESC" || f[0] == "DESCRIBE"
}

func stripLeadingComments(s string) string {
	for {
		s = strings.TrimSpace(s)
		switch {
		case strings.HasPrefix(s, "--"):
			i := strings.IndexByte(s, '\n')
			if i < 0 {
				return ""
			}
			s = s[i+1:]
		case strings.HasPrefix(s, "/*"):
			i := strings.Index(s, "*/")
			if i < 0 {
				return ""
			}
			s = s[i+2:]
		default:
			return s
		}
	}
}

// reshapeDescTables 把 desc 的单列文本结果重排成多列结果集；不像就原样返回。
func reshapeDescTables(out *Outcome) *Outcome {
	if out == nil || len(out.ResultSets) != 1 || len(out.Data) != 1 {
		return out
	}
	lines := make([]string, 0, len(out.Data[0]))
	for _, r := range out.Data[0] {
		if len(r) == 0 {
			continue
		}
		// 内联结果按 CSV 解析，注释里带逗号会被切成多格，这里再拼回去
		lines = append(lines, strings.Join(r, ","))
	}
	info, ok := parseDescText(lines)
	if !ok {
		return out
	}
	sets, data := info.resultSets()
	if len(sets) == 0 {
		return out
	}
	total := 0
	for _, s := range sets {
		total += s.RowCount
	}
	return &Outcome{
		InstanceID: out.InstanceID,
		ResultSets: sets,
		Data:       data,
		Affected:   out.Affected,
		Logview:    out.Logview,
		Message:    fmt.Sprintf("执行成功，desc 结果已整理为 %d 个部分，共 %d 行", len(sets), total),
	}
}

type descPair struct{ key, value string }

// descColSet 一段列定义（普通列或分区列）。
type descColSet struct {
	title  string
	header []string
	rows   [][]string
}

// descTextBlock 无法当表格解析的大段文本（视图定义、扩展信息等），原样保留。
type descTextBlock struct {
	title string
	lines []string
}

type descInfo struct {
	kv      []descPair
	colSets []descColSet
	texts   []descTextBlock
}

// 识别「Native Columns:」这类小标题。标题行一定是单格且以冒号结尾，
// 但单格冒号结尾也可能是 `TableComment:` 这种空值 KV，所以按白名单认。
var descSectionTitles = []string{
	"native columns", "partition columns", "extended info", "columns", "partitions",
	"view text", "sql", "ddl", "create table",
	"普通列", "分区列", "扩展信息", "列信息", "视图定义", "建表语句",
}

// desc 的表头有两代格式：
//
//	Field | Type | Label | Comment   （新版，4 列，Label 多为空）
//	Column | Type | Comment           （旧版，3 列）
//
// 都要认，否则整段列定义会被当成普通文本，注释自然就没了。
var descHeaderWords = map[string]bool{
	"COLUMN": true, "FIELD": true, "NAME": true, "COLUMN_NAME": true,
	"TYPE": true, "DATA_TYPE": true,
	"LABEL": true, "COMMENT": true,
	"NULLABLE": true, "DEFAULT": true, "PARTITION": true, "INDEX": true,
}

func parseDescText(lines []string) (*descInfo, bool) {
	borders, rows := 0, 0
	for _, l := range lines {
		t := strings.TrimSpace(l)
		switch {
		case t == "":
		case isBorderLine(t):
			borders++
		case strings.HasPrefix(t, "|"):
			rows++
		}
	}
	// 至少两条分隔线 + 三行内容，才当成边框表格
	if borders < 2 || rows < 3 {
		return nil, false
	}

	blocks := []descBlock{{}}
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" || isBorderLine(t) || !strings.HasPrefix(t, "|") {
			continue
		}
		cs := splitBorderCells(t)
		if len(cs) == 0 {
			continue
		}
		if len(cs) == 1 && isDescSectionTitle(cs[0]) {
			blocks = append(blocks, descBlock{title: strings.TrimSuffix(cs[0], ":")})
			continue
		}
		b := &blocks[len(blocks)-1]
		b.rows = append(b.rows, cs)
		b.raw = append(b.raw, t)
	}

	info := &descInfo{}
	var lastHeader []string
	for _, b := range blocks {
		hdr := -1
		for i, row := range b.rows {
			if isDescHeader(row) {
				hdr = i
				break
			}
		}
		if hdr < 0 && isColumnSection(b.title) && len(b.rows) > 0 {
			// 分区列那种只有标题、没重复表头的段，沿用上一段表头
			head := lastHeader
			if len(head) == 0 {
				head = []string{"Column", "Type", "Comment"}
			}
			info.colSets = append(info.colSets, descColSet{title: b.title, header: head, rows: b.rows})
			continue
		}
		if hdr < 0 {
			if isTextSection(b.title) {
				info.texts = append(info.texts, descTextBlock{title: b.title, lines: b.raw})
				continue
			}
			// 拼不成 KV 的行（视图定义、扩展内容）不能丢，原样留着
			var rest []string
			for i, row := range b.rows {
				if ps := kvFromRow(row); len(ps) > 0 {
					info.kv = append(info.kv, ps...)
					continue
				}
				if i < len(b.raw) {
					rest = append(rest, b.raw[i])
				}
			}
			if len(rest) > 0 {
				info.texts = append(info.texts, descTextBlock{title: b.title, lines: rest})
			}
			continue
		}
		// 表头之前零星出现的行仍按 KV 收，别丢
		for _, row := range b.rows[:hdr] {
			info.kv = append(info.kv, kvFromRow(row)...)
		}
		lastHeader = b.rows[hdr]
		info.colSets = append(info.colSets, descColSet{
			title:  b.title,
			header: b.rows[hdr],
			rows:   b.rows[hdr+1:],
		})
	}
	if len(info.kv) == 0 && len(info.colSets) == 0 && len(info.texts) == 0 {
		return nil, false
	}
	return info, true
}

type descBlock struct {
	title string
	rows  [][]string
	raw   []string // 对应的原始行（去掉首尾空白），文本段原样输出用
}

func isBorderLine(s string) bool {
	if len(s) < 3 || s[0] != '+' {
		return false
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '+', '-', '=', ' ', '\t':
		default:
			return false
		}
	}
	return true
}

func splitBorderCells(s string) []string {
	t := strings.TrimSpace(s)
	t = strings.TrimPrefix(t, "|")
	t = strings.TrimSuffix(t, "|")
	if t == "" {
		return nil
	}
	parts := strings.Split(t, "|")
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = strings.TrimSpace(p)
	}
	return out
}

func isDescSectionTitle(cell string) bool {
	if !strings.HasSuffix(cell, ":") {
		return false
	}
	name := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(cell, ":")))
	for _, t := range descSectionTitles {
		if name == t {
			return true
		}
	}
	return false
}

// isColumnSection 判断小标题是不是列定义段（Native Columns / 分区列 / 普通列 …）。
func isColumnSection(title string) bool {
	if title == "" {
		return false
	}
	return strings.Contains(strings.ToLower(title), "column") || strings.Contains(title, "列")
}

// isTextSection 判断小标题下的内容是整段文本（视图定义、DDL），不能按 KV 拆。
func isTextSection(title string) bool {
	t := strings.ToLower(title)
	return strings.Contains(t, "view text") || strings.Contains(t, "ddl") ||
		strings.Contains(t, "create table") || strings.Contains(title, "视图") || strings.Contains(title, "建表")
}

func isDescHeader(row []string) bool {
	if len(row) < 2 {
		return false
	}
	for _, c := range row {
		if !descHeaderWords[strings.ToUpper(strings.TrimSpace(c))] {
			return false
		}
	}
	return true
}

// kvFromRow 一行里可能塞了多组 "K: V"（`Owner: x | Project: y`），逐个拆出来。
func kvFromRow(row []string) []descPair {
	var out []descPair
	for _, c := range row {
		idx := strings.Index(c, ":")
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(c[:idx])
		val := strings.TrimSpace(c[idx+1:])
		if key == "" {
			continue
		}
		out = append(out, descPair{key: key, value: val})
	}
	return out
}

func (d *descInfo) resultSets() ([]model.ResultSetMeta, [][][]string) {
	sets := make([]model.ResultSetMeta, 0, 3)
	data := make([][][]string, 0, 3)

	if len(d.kv) > 0 {
		rows := make([][]string, 0, len(d.kv))
		for _, p := range d.kv {
			rows = append(rows, []string{p.key, p.value})
		}
		sets = append(sets, model.ResultSetMeta{
			Index:    len(sets),
			Title:    "表信息",
			Columns:  []model.Column{{Name: "属性"}, {Name: "值"}},
			RowCount: len(rows),
		})
		data = append(data, rows)
	}

	for _, cs := range d.colSets {
		if len(cs.rows) == 0 {
			continue
		}
		cols := make([]model.Column, len(cs.header))
		for i, h := range cs.header {
			cols[i] = model.Column{Name: headerLabel(h)}
		}
		rows := make([][]string, 0, len(cs.rows))
		for _, r := range cs.rows {
			rows = append(rows, fitRow(r, len(cols)))
		}
		title := "列定义"
		if isPartitionSection(cs.title) {
			title = "分区列"
		}
		sets = append(sets, model.ResultSetMeta{
			Index:    len(sets),
			Title:    title,
			Columns:  cols,
			RowCount: len(rows),
		})
		data = append(data, rows)
	}
	for _, t := range d.texts {
		rows := make([][]string, 0, len(t.lines))
		for _, l := range t.lines {
			cells := splitBorderCells(l)
			if len(cells) == 0 {
				continue
			}
			rows = append(rows, []string{strings.Join(cells, " | ")})
		}
		if len(rows) == 0 {
			continue
		}
		sets = append(sets, model.ResultSetMeta{
			Index:    len(sets),
			Title:    textSetTitle(t.title),
			Columns:  []model.Column{{Name: "内容"}},
			RowCount: len(rows),
		})
		data = append(data, rows)
	}
	return sets, data
}

// textSetTitle 给文本段起个中文标签，认不出来就叫「其他内容」。
func textSetTitle(title string) string {
	t := strings.ToLower(title)
	switch {
	case strings.Contains(t, "view text") || strings.Contains(title, "视图"):
		return "视图定义"
	case strings.Contains(t, "ddl") || strings.Contains(t, "create table") || strings.Contains(title, "建表"):
		return "建表语句"
	}
	return "其他内容"
}

func isPartitionSection(title string) bool {
	t := strings.ToLower(title)
	return strings.Contains(t, "partition") || strings.Contains(title, "分区")
}

// headerLabel 把 odpscmd 的英文表头换成中文，认不出来的保持原样。
func headerLabel(h string) string {
	switch strings.ToUpper(strings.TrimSpace(h)) {
	case "COLUMN", "NAME", "COLUMN_NAME", "FIELD":
		return "列名"
	case "TYPE", "DATA_TYPE":
		return "类型"
	case "COMMENT":
		return "注释"
	case "LABEL":
		return "标签"
	case "NULLABLE":
		return "可空"
	case "DEFAULT":
		return "默认值"
	case "PARTITION":
		return "分区"
	case "INDEX":
		return "索引"
	}
	if s := strings.TrimSpace(h); s != "" {
		return s
	}
	return "值"
}

// fitRow 行宽和表头对齐，少了补空、多了截断，避免前端渲染时越界。
func fitRow(row []string, n int) []string {
	out := make([]string, n)
	for i := 0; i < n && i < len(row); i++ {
		out[i] = row[i]
	}
	return out
}
