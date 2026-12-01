package engine

import (
	"strings"
	"testing"
	"time"

	"OdpsPilot/internal/model"
)

func TestSortLinesKeepsLocalLinesFirst(t *testing.T) {
	lines := []model.LogLine{
		{Time: "03:12:52", Level: "SUCCESS", Text: "完成"},
		{Time: "", Level: "INFO", Text: "无时间的提示"},
		{Time: "03:12:44", Level: "INFO", Text: "提交"},
	}
	sortLines(lines)
	want := []string{"无时间的提示", "提交", "完成"}
	for i, w := range want {
		if lines[i].Text != w {
			t.Fatalf("第 %d 行应为 %q，实际 %q", i, w, lines[i].Text)
		}
	}
}

func TestClipTextKeepsRunes(t *testing.T) {
	s := strings.Repeat("数据库", 100) // 300 字节
	got := clipText(s, 10)
	if !strings.HasPrefix(got, "数据") {
		t.Fatalf("截断后开头应保持完整字符: %q", got)
	}
	if strings.ContainsRune(got[:strings.Index(got, "…")], '\uFFFD') {
		t.Fatalf("截断产生了半个字符: %q", got)
	}
	if !strings.Contains(got, "已截断") {
		t.Fatalf("截断后应带说明: %q", got)
	}
	if clipText("短", 10) != "短" {
		t.Fatal("未超长时不应改动")
	}
}

func TestPrettyJSONAndErrorLine(t *testing.T) {
	if got := prettyJSON(`{"a":1}`); !strings.Contains(got, "\n") {
		t.Fatalf("合法 JSON 应被格式化: %q", got)
	}
	if got := prettyJSON("not json"); got != "not json" {
		t.Fatalf("非 JSON 应原样返回: %q", got)
	}
	for _, s := range []string{"ODPS-0130071:[1,15] Semantic analysis exception", "Failed with 1 error(s)"} {
		if !isErrorLine(s) {
			t.Fatalf("%q 应识别为报错行", s)
		}
	}
	if isErrorLine("Records: 1,842,300 in / 3,261 out") {
		t.Fatal("统计行不应被当成报错")
	}
}

func TestFetchWithTimeout(t *testing.T) {
	v, err := fetchWithTimeout(time.Second, func() (int, error) { return 7, nil })
	if err != nil || v != 7 {
		t.Fatalf("正常返回: v=%d err=%v", v, err)
	}
	if _, err := fetchWithTimeout(10*time.Millisecond, func() (int, error) {
		time.Sleep(300 * time.Millisecond)
		return 0, nil
	}); err == nil {
		t.Fatal("超时应返回错误")
	}
}

func TestFmtDuration(t *testing.T) {
	cases := map[time.Duration]string{
		500 * time.Millisecond:  "500ms",
		7200 * time.Millisecond: "7.2s",
		95 * time.Second:        "1m35s",
	}
	for d, want := range cases {
		if got := fmtDuration(d); got != want {
			t.Fatalf("%v 应为 %q，实际 %q", d, want, got)
		}
	}
}
