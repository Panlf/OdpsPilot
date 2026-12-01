package engine

import (
	"strings"
	"testing"

	"OdpsPilot/internal/importer"
)

func cols(names ...string) []importer.Column {
	out := make([]importer.Column, len(names))
	for i, n := range names {
		out[i] = importer.Column{Name: n, Type: "string"}
	}
	return out
}

func TestResolveOrderByName(t *testing.T) {
	c := cols("order_id", "amount", "create_time")
	header := []string{"order_id", "extra", "amount", "create_time"}

	order, err := resolveOrder(c, header, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	// order_id→0, amount→2, create_time→3
	want := []int{0, 2, 3}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("order = %v, 期望 %v", order, want)
		}
	}
}

func TestResolveOrderKeepsUnmatchedEmpty(t *testing.T) {
	// 表头里有匹配不上的列，对应目标列应保持 -1（补 NULL），不能按位置硬塞
	c := cols("order_id", "dept_code")
	header := []string{"order_id", "dept_name"}

	order, err := resolveOrder(c, header, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if order[0] != 0 {
		t.Errorf("order_id 应映射到第 0 列，实际 %d", order[0])
	}
	if order[1] != -1 {
		t.Errorf("dept_code 无对应来源，应为 -1，实际 %d", order[1])
	}
}

func TestResolveOrderExplicitMapping(t *testing.T) {
	c := cols("a", "b")
	// 文件第 0 列写入 b，第 1 列忽略
	order, err := resolveOrder(c, nil, []string{"b", ""}, false)
	if err != nil {
		t.Fatal(err)
	}
	if order[1] != 0 || order[0] != -1 {
		t.Fatalf("order = %v，期望 b→0、a→-1", order)
	}
}

func TestResolveOrderRejectsDuplicate(t *testing.T) {
	c := cols("a", "b")
	if _, err := resolveOrder(c, nil, []string{"a", "a"}, false); err == nil {
		t.Fatal("同一目标列被映射两次应报错")
	}
}

func TestResolveOrderRejectsUnknownColumn(t *testing.T) {
	c := cols("a")
	_, err := resolveOrder(c, nil, []string{"nope"}, false)
	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("未知列应报错并指明列名，实际: %v", err)
	}
}

func TestResolveOrderNoHeaderByPosition(t *testing.T) {
	c := cols("a", "b", "c")
	order, err := resolveOrder(c, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	for i := range order {
		if order[i] != i {
			t.Fatalf("无表头应按位置对应，实际 %v", order)
		}
	}
}

func TestResolveOrderHeaderNotMatched(t *testing.T) {
	c := cols("a", "b")
	if _, err := resolveOrder(c, []string{"x", "y"}, nil, true); err == nil {
		t.Fatal("表头与目标列全不匹配时应报错，而不是静默按位置")
	}
}
