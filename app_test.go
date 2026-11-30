package main

import (
	"encoding/json"
	"strings"
	"testing"

	"OdpsPilot/internal/model"
)

// 前端读 .length 崩溃的根因是 Go 的 nil 切片序列化成 null，
// 这里锁住 nonNil 的行为，避免以后又被改回去。
func TestNonNilSerializesAsEmptyArray(t *testing.T) {
	var nilInts []int
	got := nonNil(nilInts)
	if got == nil {
		t.Fatal("nil 切片应被规范成空切片")
	}
	b, err := json.Marshal(struct {
		X []int `json:"x"`
	}{X: got})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"x":[]}` {
		t.Fatalf(`期望 {"x":[]}，实际 %s`, b)
	}

	// 非空切片必须原样返回，不能重建底层数组
	src := []int{1, 2}
	if &src[0] != &nonNil(src)[0] {
		t.Fatal("不应重建非空切片")
	}
}

// 执行记录的 resultSets 为空时也必须是数组，否则结果区标签页读 length 会崩。
func TestNormalizeRunFillsResultSets(t *testing.T) {
	st := normalizeRun(model.RunState{RunID: "r1", Status: "running"})
	if st.ResultSets == nil {
		t.Fatal("ResultSets 应被规范成空切片")
	}
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	want := `"resultSets":[]`
	if !strings.Contains(string(b), want) {
		t.Fatalf("序列化后应包含 %s，实际 %s", want, b)
	}
	// 其他字段不能被改动
	if st.RunID != "r1" || st.Status != "running" {
		t.Fatalf("normalizeRun 不应改动其他字段: %+v", st)
	}
}
