package exporter

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"OdpsPilot/internal/model"
)

func testCols() []model.Column {
	return []model.Column{{Name: "id"}, {Name: "amount"}, {Name: "name"}}
}

func TestJSONKeepsLongIDAsString(t *testing.T) {
	rows := [][]string{
		{"1234567890123456789", "12.50", "张三"}, // 19 位订单号，超过 float64 精度
		{"123456789012345", "0.10", "李四"},      // 15 位，可安全转数字
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "r.json")
	if _, err := Write(out, "json", testCols(), rows); err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got[0]["id"] != "1234567890123456789" {
		t.Fatalf("长数字被改值: %v", got[0]["id"])
	}
	if n, ok := got[1]["id"].(float64); !ok || n != 123456789012345 {
		t.Fatalf("短整数应按数字导出: %#v", got[1]["id"])
	}
	if got[0]["amount"] != 12.5 {
		t.Fatalf("小数应按数字导出: %#v", got[0]["amount"])
	}
}

func TestCSVHasBOMAndAllRows(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "r.csv")
	if _, err := Write(out, "csv", testCols(), [][]string{{"1", "2", "a,b"}}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(raw), "\ufeff") {
		t.Fatal("CSV 缺少 UTF-8 BOM，Excel 会乱码")
	}
	if !strings.Contains(string(raw), `"a,b"`) {
		t.Fatalf("逗号未转义: %s", raw)
	}
}

func TestXLSXIsValidZip(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "r.xlsx")
	n, err := Write(out, "xlsx", testCols(), [][]string{{"1", "2.5", "文本"}})
	if err != nil || n == 0 {
		t.Fatalf("导出失败: %v", err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw[:2]) != "PK" {
		t.Fatal("xlsx 不是合法 zip")
	}
}

func TestNumericPrecisionGuard(t *testing.T) {
	cases := map[string]bool{
		"123456789012345":   true,  // 15 位整数
		"1234567890123456":  false, // 16 位开始丢精度
		"-1234567890123456": false,
		"9821347.55":        true,
		"007":               false,
		"0.5":               true,
		"abc":               false,
		"":                  false,
	}
	for in, want := range cases {
		if got := isNumeric(in); got != want {
			t.Fatalf("isNumeric(%q)=%v，期望 %v", in, got, want)
		}
	}
}

// 以 = + - @ 开头的单元格必须加引号前缀，否则 Excel 打开导出文件会当公式执行。
func TestCSVFormulaInjectionGuard(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "r.csv")
	rows := [][]string{
		{"=cmd|'/c calc'!A1", "1", "正常文本"},
		{"@SUM(1+1)", "2", "  =1+1"}, // 前导空格也要防
	}
	if _, err := Write(out, "csv", testCols(), rows); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, bad := range []string{"\n=cmd", ",=cmd", "\n@SUM", ",@SUM", ",  =1+1"} {
		if strings.Contains(text, bad) {
			t.Fatalf("公式未转义，出现 %q：\n%s", bad, text)
		}
	}
	if !strings.Contains(text, `'=cmd`) || !strings.Contains(text, `'@SUM`) || !strings.Contains(text, `'  =1+1`) {
		t.Fatalf("公式前缀缺失：\n%s", text)
	}
}

// 负数不是注入，不能被加上引号变成文本，否则导出的金额没法求和。
func TestCSVKeepsNegativeNumbers(t *testing.T) {
	if got := safeCSVCell("-1234.50"); got != "-1234.50" {
		t.Fatalf("负数被改写: %q", got)
	}
	if got := safeCSVCell("-1+1"); got != "'-1+1" {
		t.Fatalf("非数字的负号开头仍应防护: %q", got)
	}
}
