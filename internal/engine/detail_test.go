package engine

import (
	"bytes"
	"compress/gzip"
	"strings"
	"testing"
	"unicode/utf16"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// 阿里云 instancedetail 在部分地域返回 GBK 的 XML，直接 string() 就是乱码。
func TestTaskDetailTextGBKXML(t *testing.T) {
	src := `<?xml version="1.0" encoding="GBK"?><Instance><Task type="SQL" name="订单汇总"><Status>SUCCESS</Status></Task></Instance>`
	raw, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(src))
	if err != nil {
		t.Fatalf("构造 GBK 样本失败: %v", err)
	}
	got := taskDetailText(raw)
	if !strings.Contains(got, "订单汇总") {
		t.Fatalf("GBK 中文没有还原: %s", got)
	}
	if strings.Contains(got, `encoding="GBK"`) {
		t.Fatalf("XML 声明的编码应改成 UTF-8: %s", got)
	}
	if !strings.Contains(got, "\n") {
		t.Fatalf("XML 应该被缩进: %s", got)
	}
}

// SDK 关了自动解压，响应体可能是 gzip，必须先解压再判断编码。
func TestTaskDetailTextGzipXML(t *testing.T) {
	src := `<?xml version="1.0" encoding="UTF-8"?><Instance><Task name="汇总任务" type="SQL"/></Instance>`
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte(src)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	got := taskDetailText(buf.Bytes())
	if !strings.Contains(got, "汇总任务") {
		t.Fatalf("gzip 解压后中文异常: %s", got)
	}
}

// UTF-16LE + BOM 的 XML。
func TestTaskDetailTextUTF16XML(t *testing.T) {
	src := `<Instance><Task name="分区巡检"/></Instance>`
	units := utf16.Encode([]rune(src))
	raw := []byte{0xFF, 0xFE}
	for _, u := range units {
		raw = append(raw, byte(u), byte(u>>8))
	}
	got := taskDetailText(raw)
	if !strings.Contains(got, "分区巡检") {
		t.Fatalf("UTF-16 中文异常: %s", got)
	}
}

// JSON 里把中文写成 \uXXXX 也常被当成乱码，解析后应还原成中文。
func TestTaskDetailTextJSONUnicodeEscape(t *testing.T) {
	raw := []byte(`{"taskName":"\u8ba2\u5355\u6c47\u603b","sql":"select a<b","ok":true}`)
	got := taskDetailText(raw)
	if !strings.Contains(got, "订单汇总") {
		t.Fatalf("\\uXXXX 没有还原: %s", got)
	}
	if !strings.Contains(got, "a<b") {
		t.Fatalf("< 不应被转成 HTML 实体: %s", got)
	}
}

// 正常 UTF-8 的 XML 不能被改坏。
func TestTaskDetailTextUTF8XML(t *testing.T) {
	raw := []byte(`<?xml version="1.0" encoding="UTF-8"?><Instance><Task name="汇总" type="SQL"/></Instance>`)
	got := taskDetailText(raw)
	if !strings.Contains(got, "汇总") || !strings.Contains(got, `type="SQL"`) {
		t.Fatalf("UTF-8 XML 被改坏: %s", got)
	}
}

// 纯文本兜底：原样返回（去掉首尾空白），不要因为解析失败就丢内容。
func TestTaskDetailTextPlainFallback(t *testing.T) {
	got := taskDetailText([]byte("  没有结构化格式的明细\n第二行  "))
	if !strings.HasPrefix(got, "没有结构化格式的明细") || !strings.Contains(got, "第二行") {
		t.Fatalf("纯文本兜底异常: %q", got)
	}
}

// 真正的二进制不能被 GB18030 硬解成满屏生僻字，要给十六进制预览。
func TestTaskDetailTextBinaryPreview(t *testing.T) {
	raw := []byte{0x00, 0x01, 0x02, 0xff, 0xfe, 0x7f, 0x80, 0x90, 0xa0, 0x00, 0x00, 0x00}
	got := taskDetailText(raw)
	if !strings.Contains(got, "不是文本") {
		t.Fatalf("二进制应给预览提示: %s", got)
	}
	if !strings.Contains(got, "00000000") {
		t.Fatalf("二进制应带十六进制偏移: %s", got)
	}
}
