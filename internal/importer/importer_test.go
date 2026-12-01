package importer

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("写临时文件失败: %v", err)
	}
	return p
}

func TestSniffCSVWithHeader(t *testing.T) {
	p := writeTemp(t, "a.csv", "id,name,amount\n1,张三,10.5\n2,李四,20\n")
	opt, err := Sniff(p)
	if err != nil {
		t.Fatal(err)
	}
	if opt.Delimiter != "," {
		t.Errorf("分隔符 = %q, 期望逗号", opt.Delimiter)
	}
	if opt.Encoding != "utf-8" {
		t.Errorf("编码 = %q, 期望 utf-8", opt.Encoding)
	}
	if !opt.HasHeader {
		t.Error("应识别出表头")
	}
}

func TestSniffNoHeader(t *testing.T) {
	p := writeTemp(t, "b.csv", "1,张三,10.5\n2,李四,20\n3,王五,30\n")
	opt, err := Sniff(p)
	if err != nil {
		t.Fatal(err)
	}
	if opt.HasHeader {
		t.Error("数据行首列是数字，不应判为表头")
	}
}

func TestSniffTSV(t *testing.T) {
	p := writeTemp(t, "c.tsv", "id\tname\tdt\n1\ta\t20261129\n2\tb\t20261129\n")
	opt, err := Sniff(p)
	if err != nil {
		t.Fatal(err)
	}
	if opt.Delimiter != "\t" {
		t.Errorf("分隔符 = %q, 期望制表符", opt.Delimiter)
	}
}

func TestSniffGBK(t *testing.T) {
	raw, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte("编号,名称\n1,中文\n2,测试\n"))
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "gbk.csv")
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	opt, err := Sniff(p)
	if err != nil {
		t.Fatal(err)
	}
	if opt.Encoding != "gbk" {
		t.Errorf("编码 = %q, 期望 gbk", opt.Encoding)
	}

	// 用识别出的参数读取，中文不能是乱码
	r, err := Open(p, Options{Delimiter: opt.Delimiter, Encoding: opt.Encoding, HasHeader: true})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if h := r.Header(); len(h) != 2 || h[1] != "名称" {
		t.Fatalf("表头解码错误: %v", h)
	}
	row, err := r.Next()
	if err != nil {
		t.Fatal(err)
	}
	if row[1] != "中文" {
		t.Errorf("中文解码错误: %q", row[1])
	}
}

func TestOpenStripsBOM(t *testing.T) {
	p := writeTemp(t, "bom.csv", "\ufeffid,name\n1,a\n")
	r, err := Open(p, Options{Delimiter: ",", Encoding: "utf-8", HasHeader: true})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if h := r.Header(); h[0] != "id" {
		t.Errorf("BOM 未剥除，首列 = %q", h[0])
	}
}

func TestNextSkipsBlankLines(t *testing.T) {
	p := writeTemp(t, "blank.csv", "id,name\n1,a\n\n\n2,b\n")
	r, err := Open(p, Options{Delimiter: ",", Encoding: "utf-8", HasHeader: true})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	var rows [][]string
	for {
		row, err := r.Next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	if len(rows) != 2 {
		t.Fatalf("空行未被跳过，读到 %d 行: %v", len(rows), rows)
	}
}

func TestConvertScalarTypes(t *testing.T) {
	cases := []struct {
		raw, typ string
		want     string
	}{
		{"42", "bigint", "42"},
		// SDK 的 Double.String() 是科学计数法，值本身正确
		{"3.5", "double", "3.500000E+00"},
		{"true", "boolean", "true"},
		{"1", "boolean", "true"},
		{"否", "boolean", "false"},
		{"20261129", "datetime", "2026-11-29 00:00:00"},
		{"2026-11-29 13:45:00", "datetime", "2026-11-29 13:45:00"},
		{"2026/11/29", "date", "2026-11-29"},
		{"", "bigint", "NULL"},
		{"NULL", "bigint", "NULL"},
	}
	for _, c := range cases {
		got, err := Convert(c.raw, c.typ)
		if err != nil {
			t.Errorf("Convert(%q,%s) 报错: %v", c.raw, c.typ, err)
			continue
		}
		if got.String() != c.want {
			t.Errorf("Convert(%q,%s) = %q, 期望 %q", c.raw, c.typ, got.String(), c.want)
		}
	}
}

func TestConvertStringKeepsNullWord(t *testing.T) {
	// 字符串列的 "null" 是真实数据，不能当空值丢掉
	v, err := Convert("null", "string")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "null" {
		t.Errorf("字符串列被误判为空值: %q", v.String())
	}
}

func TestConvertInvalidNumber(t *testing.T) {
	if _, err := Convert("abc", "bigint"); err == nil {
		t.Fatal("非法数字应报错")
	}
	if _, err := Convert("2026-13-45", "datetime"); err == nil {
		t.Fatal("非法日期应报错")
	}
}

func TestBuildRecordPadsAndTruncates(t *testing.T) {
	cols := []Column{{"a", "bigint"}, {"b", "string"}, {"c", "double"}}

	rec, err := BuildRecord(cols, []string{"1", "x"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rec) != 3 {
		t.Fatalf("记录长度 = %d, 期望 3", len(rec))
	}
	if rec[0].String() != "1" || rec[1].String() != "x" || rec[2].String() != "NULL" {
		t.Errorf("补 NULL 结果不对: %v / %v / %v", rec[0].String(), rec[1].String(), rec[2].String())
	}

	// 多出来的字段直接丢弃
	rec2, err := BuildRecord(cols, []string{"1", "x", "2.5", "多余"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rec2) != 3 || rec2[2].String() != "2.500000E+00" {
		t.Errorf("多余字段处理不对: %v", rec2)
	}
}

func TestBuildRecordReportsColumn(t *testing.T) {
	_, err := BuildRecord([]Column{{"a", "bigint"}, {"bad_col", "bigint"}}, []string{"1", "x"})
	if err == nil || !strings.Contains(err.Error(), "bad_col") {
		t.Fatalf("错误信息应指明列名，实际: %v", err)
	}
}
