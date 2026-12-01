package engine

import (
	"testing"

	"OdpsPilot/internal/model"
)

func TestApplyColumnComments(t *testing.T) {
	out := &Outcome{
		ResultSets: []model.ResultSetMeta{{
			Columns: []model.Column{
				{Name: "projid"},
				{Name: "ACCEPT_TIME"},        // 大小写不同也要匹配
				{Name: "gmv", Label: "已有注释"}, // 已有注释不覆盖
				{Name: "unknown_col"},        // 元数据里没有就留空
			},
		}},
	}
	applyColumnComments(out, map[string]string{
		"projid":      "申报号",
		"accept_time": "受理时间: 时间格式 yyyy-mm-dd hh24:mi:ss",
		"gmv":         "成交额",
	})
	cols := out.ResultSets[0].Columns
	if cols[0].Label != "申报号" {
		t.Errorf("projid 注释 = %q", cols[0].Label)
	}
	if cols[1].Label != "受理时间: 时间格式 yyyy-mm-dd hh24:mi:ss" {
		t.Errorf("ACCEPT_TIME 注释 = %q", cols[1].Label)
	}
	if cols[2].Label != "已有注释" {
		t.Errorf("已有注释被覆盖 = %q", cols[2].Label)
	}
	if cols[3].Label != "" {
		t.Errorf("对不上的列不该有注释 = %q", cols[3].Label)
	}
	// 空入参不应 panic
	applyColumnComments(nil, nil)
	applyColumnComments(out, nil)
}
