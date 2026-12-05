// Package exporter 把结果集导出为 CSV / JSON / TXT / XLSX。
// XLSX 用标准 OOXML 手写，不引入第三方依赖，避免离线环境拉包。
package exporter

import (
	"archive/zip"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"OdpsPilot/internal/model"
)

// Write 按格式导出到 path，返回实际写入的字节数。
func Write(path, format string, cols []model.Column, rows [][]string) (int64, error) {
	if path == "" {
		return 0, fmt.Errorf("导出路径为空")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, err
	}
	switch strings.ToLower(format) {
	case "csv":
		return writeCSV(path, cols, rows)
	case "json":
		return writeJSON(path, cols, rows)
	case "txt":
		return writeTXT(path, cols, rows)
	case "xlsx", "excel":
		return writeXLSX(path, cols, rows)
	default:
		return 0, fmt.Errorf("不支持的导出格式: %s", format)
	}
}

func headerOf(cols []model.Column) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = c.Name
	}
	return out
}

func writeCSV(path string, cols []model.Column, rows [][]string) (int64, error) {
	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	// BOM 让 Excel 正确识别 UTF-8
	if _, err := f.WriteString("\ufeff"); err != nil {
		return 0, err
	}
	w := csv.NewWriter(f)
	w.UseCRLF = true
	if err := w.Write(safeCSVRow(headerOf(cols))); err != nil {
		return 0, err
	}
	for _, r := range rows {
		if err := w.Write(safeCSVRow(fitRow(r, len(cols)))); err != nil {
			return 0, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return 0, err
	}
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
}

// safeCSVRow 逐格做公式注入防护。
func safeCSVRow(cells []string) []string {
	out := make([]string, len(cells))
	for i, v := range cells {
		out[i] = safeCSVCell(v)
	}
	return out
}

// safeCSVCell 防 CSV 公式注入。
// encoding/csv 只处理引号、逗号和换行，不防范以 = + - @ 开头的单元格：
// 表里若存在 =cmd|'/c calc'!A1 这样的字符串，用户用 Excel 打开导出文件时
// 会被当成公式执行（DDE / HYPERLINK 一类）。前缀一个单引号即可让它保持文本。
// 空白开头的（如 " =1+1"）Excel 也会忽略前导空格后当公式，所以先判断首个非空白字符。
func safeCSVCell(v string) string {
	trimmed := strings.TrimLeft(v, " \t")
	if trimmed == "" {
		return v
	}
	switch trimmed[0] {
	case '=', '+', '-', '@', '\t', '\r':
		// 负数不是注入，加引号反而会把数字变成文本，破坏求和排序
		if isNumeric(trimmed) {
			return v
		}
		return "'" + v
	}
	return v
}

func writeJSON(path string, cols []model.Column, rows [][]string) (int64, error) {
	headers := headerOf(cols)
	list := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		item := make(map[string]any, len(headers))
		for i, h := range headers {
			var v string
			if i < len(r) {
				v = r[i]
			}
			if n, err := strconv.ParseFloat(v, 64); err == nil && isNumeric(v) {
				item[h] = n
			} else {
				item[h] = v
			}
		}
		list = append(list, item)
	}
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return 0, err
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return 0, err
	}
	return int64(len(raw)), nil
}

func writeTXT(path string, cols []model.Column, rows [][]string) (int64, error) {
	headers := headerOf(cols)
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = runeLen(h)
	}
	for _, r := range rows {
		for i := range headers {
			if i < len(r) {
				if n := runeLen(r[i]); n > widths[i] {
					widths[i] = n
				}
			}
		}
	}
	for i := range widths {
		if widths[i] > 40 {
			widths[i] = 40
		}
	}

	var b strings.Builder
	writeLine := func(cells []string) {
		for i := range headers {
			v := ""
			if i < len(cells) {
				v = cells[i]
			}
			b.WriteString(v)
			if i < len(headers)-1 {
				pad := widths[i] - runeLen(v)
				if pad < 0 {
					pad = 0
				}
				b.WriteString(strings.Repeat(" ", pad))
				b.WriteString("  ")
			}
		}
		b.WriteString("\n")
	}
	writeLine(headers)
	b.WriteString(strings.Repeat("-", minInt(totalWidth(widths), 400)) + "\n")
	for _, r := range rows {
		writeLine(r)
	}
	data := b.String()
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		return 0, err
	}
	return int64(len(data)), nil
}

func totalWidth(w []int) int {
	sum := 0
	for _, v := range w {
		sum += v + 2
	}
	return sum
}

func runeLen(s string) int { return len([]rune(s)) }

// ---------------- XLSX ----------------

const (
	ctXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>
</Types>`

	relsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`

	workbookXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
<sheets><sheet name="结果集" sheetId="1" r:id="rId1"/></sheets>
</workbook>`

	wbRelsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`

	stylesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>
<fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill><fill><patternFill patternType="solid"><fgColor rgb="FFEFF3F8"/><bgColor indexed="64"/></patternFill></fill></fills>
<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>
<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>
<cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="0" fontId="1" fillId="2" borderId="0" xfId="0" applyFont="1" applyFill="1"/></cellXfs>
</styleSheet>`
)

func writeXLSX(path string, cols []model.Column, rows [][]string) (int64, error) {
	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	add := func(name, body string) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write([]byte(body))
		return err
	}

	if err := add("[Content_Types].xml", ctXML); err != nil {
		return 0, err
	}
	if err := add("_rels/.rels", relsXML); err != nil {
		return 0, err
	}
	if err := add("xl/workbook.xml", workbookXML); err != nil {
		return 0, err
	}
	if err := add("xl/_rels/workbook.xml.rels", wbRelsXML); err != nil {
		return 0, err
	}
	if err := add("xl/styles.xml", stylesXML); err != nil {
		return 0, err
	}

	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	sb.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	sb.WriteString(`<sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`)
	widths := make([]int, len(cols))
	for i, c := range cols {
		widths[i] = clampInt(runeLen(c.Name)+4, 10, 42)
	}
	sb.WriteString("<cols>")
	for i, w := range widths {
		sb.WriteString(fmt.Sprintf(`<col min="%d" max="%d" width="%d" customWidth="1"/>`, i+1, i+1, w))
	}
	sb.WriteString("</cols><sheetData>")

	sb.WriteString(`<row r="1">`)
	for i, c := range cols {
		sb.WriteString(cellInline(i, 1, c.Name, 1))
	}
	sb.WriteString(`</row>`)

	for ri, row := range rows {
		rn := ri + 2
		sb.WriteString(fmt.Sprintf(`<row r="%d">`, rn))
		for ci := 0; ci < len(cols); ci++ {
			v := ""
			if ci < len(row) {
				v = row[ci]
			}
			sb.WriteString(cellValue(ci, rn, v))
		}
		sb.WriteString(`</row>`)
	}
	sb.WriteString("</sheetData></worksheet>")

	if err := add("xl/worksheets/sheet1.xml", sb.String()); err != nil {
		return 0, err
	}
	if err := zw.Close(); err != nil {
		return 0, err
	}
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
}

func cellInline(col, row int, val string, style int) string {
	return fmt.Sprintf(`<c r="%s%d" t="inlineStr" s="%d"><is><t xml:space="preserve">%s</t></is></c>`,
		colName(col), row, style, escapeXML(truncateCell(val)))
}

func cellValue(col, row int, val string) string {
	ref := fmt.Sprintf("%s%d", colName(col), row)
	if val == "" {
		return ""
	}
	if isNumeric(val) {
		return fmt.Sprintf(`<c r="%s"><v>%s</v></c>`, ref, val)
	}
	return fmt.Sprintf(`<c r="%s" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, escapeXML(truncateCell(val)))
}

// isNumeric 判断是否可安全按数字导出。
// float64 只能精确表示 15 位十进制整数，超过就丢精度（订单号、身份证号会被改值），
// 所以整数部分超过 15 位的值一律按字符串导出。
func isNumeric(v string) bool {
	if len(v) == 0 || len(v) > 18 {
		return false
	}
	if strings.HasPrefix(v, "0") && len(v) > 1 && v[1] != '.' {
		return false
	}
	if _, err := strconv.ParseFloat(v, 64); err != nil {
		return false
	}
	body := strings.TrimPrefix(strings.TrimPrefix(v, "-"), "+")
	intPart := body
	if i := strings.IndexByte(body, '.'); i >= 0 {
		intPart = body[:i]
	}
	return len(intPart) <= 15
}

func truncateCell(v string) string {
	const maxLen = 32000
	if len(v) <= maxLen {
		return v
	}
	// 回退到 UTF-8 字符边界：硬切多字节字符会产生非法 XML，整个文件打不开
	head := maxLen
	for head > 0 && !utf8.RuneStart(v[head]) {
		head--
	}
	return v[:head] + "…"
}

func escapeXML(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// colName 0 → A, 25 → Z, 26 → AA
func colName(i int) string {
	name := ""
	i++
	for i > 0 {
		r := (i - 1) % 26
		name = string(rune('A'+r)) + name
		i = (i - 1) / 26
	}
	return name
}

func fitRow(r []string, n int) []string {
	if len(r) == n {
		return r
	}
	out := make([]string, n)
	copy(out, r)
	return out
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
