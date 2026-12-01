package sqlutil

import (
	"strings"
	"testing"
)

func TestFormatKeepsSemantics(t *testing.T) {
	in := "select ds, channel, count(distinct order_id) as order_cnt from dwd_order_detail_di where ds='20261129' and pay_status='SUCCESS' group by ds, channel order by order_cnt desc;"
	out := Format(in)

	for _, want := range []string{"SELECT", "FROM", "WHERE", "GROUP BY", "ORDER BY", "COUNT(DISTINCT order_id)"} {
		if !strings.Contains(out, want) {
			t.Fatalf("格式化结果缺少 %q：\n%s", want, out)
		}
	}
	if strings.Contains(out, "\nFROM") == false {
		t.Fatalf("FROM 应该独立成行：\n%s", out)
	}
	// 字符串字面量必须原样保留
	if !strings.Contains(out, "'20261129'") || !strings.Contains(out, "'SUCCESS'") {
		t.Fatalf("字符串字面量被改动：\n%s", out)
	}
	// 去掉空白后应与原文完全一致（只允许改空白）
	squeeze := func(v string) string {
		v = strings.ToLower(v)
		return strings.Join(strings.Fields(v), "")
	}
	if squeeze(in) != squeeze(out) {
		t.Fatalf("格式化改动了非空白内容：\n原文 %s\n结果 %s", squeeze(in), squeeze(out))
	}
}

func TestFormatComments(t *testing.T) {
	out := Format("-- 订单日报\nselect a from t where x=1")
	if !strings.HasPrefix(out, "-- 订单日报") {
		t.Fatalf("注释未保留：\n%s", out)
	}
}

func TestPrecheckFlags(t *testing.T) {
	res := Precheck("select * from dwd_order_detail_di")
	if res.OK != true {
		t.Fatalf("SELECT * 不应阻断执行")
	}
	levels := map[string]bool{}
	for _, is := range res.Issues {
		levels[is.Title] = true
	}
	if !levels["使用了 SELECT *"] {
		t.Fatalf("未检出 SELECT *：%+v", res.Issues)
	}
	if !levels["没有 WHERE 条件"] {
		t.Fatalf("未检出缺少 WHERE：%+v", res.Issues)
	}
}

func TestPrecheckDanger(t *testing.T) {
	res := Precheck("drop table dwd_order_detail_di")
	if res.OK {
		t.Fatalf("DROP 应判定为阻断")
	}
	res = Precheck("delete from t where ds='20261129'")
	if !res.OK {
		t.Fatalf("带 WHERE 的 DELETE 不应阻断")
	}
	res = Precheck("delete from t")
	if res.OK {
		t.Fatalf("无 WHERE 的 DELETE 应阻断")
	}
}

func TestPrecheckPartitionCost(t *testing.T) {
	res := Precheck("select a from t where ds = '20261129' and ds >= '20261101'")
	if res.ScannedParts != 2 {
		t.Fatalf("分区数应为 2，实际 %d", res.ScannedParts)
	}
	if res.EstimatedMB <= 0 {
		t.Fatalf("扫描量估算异常: %v", res.EstimatedMB)
	}
}
