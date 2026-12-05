package engine

import "testing"

// 真实 desc 输出（sx_dw.dsc_sx_ads_share_pre_accept_s_h，65 行）：
// 新版 4 列表头 Field | Type | Label | Comment，注释在第 4 列且大量带冒号/中文标点。
func TestReshapeDescRealSample(t *testing.T) {
	lines := []string{
		"+------------------------------------------------------------------------------------+",
		"| Owner: RAM$dtdep-203-1563373856029:guwj | Project: sx_dw                                       |",
		"| TableComment: 省回流_政务服务_浙江省办件数据-办件受理表         |",
		"+------------------------------------------------------------------------------------+",
		"| CreateTime:               2025-10-27 10:45:59                                      |",
		"| LastDDLTime:              2025-10-27 10:45:59                                      |",
		"| LastModifiedTime:         2026-11-30 11:25:00                                      |",
		"+------------------------------------------------------------------------------------+",
		"| InternalTable: YES      | Size: 4523795647                                         |",
		"+------------------------------------------------------------------------------------+",
		"| Native Columns:                                                                    |",
		"+------------------------------------------------------------------------------------+",
		"| Field           | Type       | Label | Comment                                     |",
		"+------------------------------------------------------------------------------------+",
		"| projid          | string     |       | 申报号                                   |",
		"| accept_man      | string     |       | 受理人员                                |",
		"| accept_time     | string     |       | 受理时间: 时间格式 yyyy-mm-dd hh24:mi:ss |",
		"| promisevalue    | string     |       | 承诺期限                                |",
		"| promisetype     | string     |       | 承诺期限单位: 工作日、工作小时 |",
		"| promise_etime   | string     |       | 承诺办结时间: 日期格式yyyy-mm-dd hh24:mi:ss |",
		"| belongsystem    | string     |       | 所属系统                                |",
		"| in_time         | string     |       |                                             |",
		"| sync_status     | string     |       | 同步状态: 插入：I，更新：U，删除：D，已同步：S |",
		"| create_time     | string     |       | 数据产生时间                          |",
		"| extend          | string     |       | 备用字段                                |",
		"| dataversion     | string     |       | 数据版本                                |",
		"| deptid          | string     |       | 收件部门标识 如浙江省发改委：易和001002 |",
		"| areacode        | string     |       | 所属地区编码33或00开头             |",
		"| hander_deptname | string     |       |                                             |",
		"| hander_deptid   | string     |       |                                             |",
		"| servicecode     | string     |       | 权力事项编码                          |",
		"| service_deptid  | string     |       | 事项终审部门编码                    |",
		"| lead_dept_code  | string     |       | 牵头部门编码                          |",
		"| lead_dept_name  | string     |       | 牵头部门名称                          |",
		"| lead_item_code  | string     |       | 牵头事项编码                          |",
		"| lead_item_name  | string     |       | 牵头事项名称                          |",
		"| xk_lydw         | string     |       | 数据来源单位                          |",
		"| xk_lydwdm       | string     |       | 数据来源单位统一社会信用代码  |",
		"| pro_deptid      | string     |       | 省级部门编码                          |",
		"| pro_deptname    | string     |       | 省级部门名称                          |",
		"| entry_hall_id   | string     |       | 收件大厅编码                          |",
		"| entry_hall_name | string     |       | 收件大厅名称                          |",
		"| is_ydsb         | string     |       | 是否异地收办（收件与办件区划不符）1是0否 |",
		"| entry_city_code | string     |       | 收件地市代码 （默认为0）         |",
		"| entry_city      | string     |       | 收件地市 （默认为空）             |",
		"| entry_xzqhdm    | string     |       | 收件行政区划代码（默认为0）    |",
		"| entry_adm_region | string     |       | 收件所属区/县 （默认为空）      |",
		"| dsc_city_code   | string     |       | 审核地市编码 （默认为0）         |",
		"| dsc_city        | string     |       | 审核办件所属地市 （默认为空） |",
		"| dsc_xzqhdm      | string     |       | 审核办件所属行政区划代码 （默认为0） |",
		"| dsc_adm_region  | string     |       | 审核办件所属区/县（默认为空） |",
		"| dsc_sydep_code  | string     |       | 数源单位代码                          |",
		"| dsc_sydep_name  | string     |       | 数源单位                                |",
		"| dsc_sydep_sys   | string     |       | 数据所属系统名称                    |",
		"| dsc_sydep_tblname | string     |       | 数源单位表名                          |",
		"| dsc_biz_record_id | string     |       | 唯一自增序列号                       |",
		"| dsc_biz_operation | string     |       | I 插入 U 更新 D 删除                  |",
		"| dsc_biz_timestamp | string     |       | 源表数据同步时间                    |",
		"| dsc_datasr_tblname | string     |       | 数据来源表名                          |",
		"| dsc_hash_unique | string     |       | 业务主键MD5值（清洗增加）        |",
		"| dsc_clean_timestamp | string     |       | 清洗时间（清洗增加）              |",
		"| dsc_dw_rksj     | datetime   |       | 数据入库时间                          |",
		"| ds              | string     |       | 当前日期时间 yyyymmdd                 |",
		"| hh              | string     |       | 小时h24                                   |",
		"+------------------------------------------------------------------------------------+",
	}
	out := reshapeDescTables(toOutcomeCols(toLines(lines)))
	if len(out.ResultSets) != 2 {
		t.Fatalf("结果集数量 = %d, want 2", len(out.ResultSets))
	}
	if got := out.ResultSets[0].Title; got != "表信息" {
		t.Errorf("set0 = %q", got)
	}
	if got := out.ResultSets[1].Title; got != "列定义" {
		t.Errorf("set1 = %q，整段没被认成列定义", got)
	}
	cols := out.ResultSets[1].Columns
	if len(cols) != 4 || cols[3].Name != "注释" {
		t.Fatalf("表头 = %v", cols)
	}
	rows := out.Data[1]
	if len(rows) != 50 {
		t.Fatalf("列数 = %d, want 50", len(rows))
	}
	byName := map[string][]string{}
	for _, r := range rows {
		byName[r[0]] = r
	}
	cases := map[string]string{
		"projid":       "申报号",
		"accept_time":  "受理时间: 时间格式 yyyy-mm-dd hh24:mi:ss",
		"promisevalue": "承诺期限",
		"dsc_dw_rksj":  "数据入库时间",
	}
	for name, want := range cases {
		r, ok := byName[name]
		if !ok {
			t.Fatalf("没解析到列 %s", name)
		}
		if r[3] != want {
			t.Errorf("%s 注释 = %q, want %q", name, r[3], want)
		}
	}
	// 真正没写注释的列保持空
	if got := byName["in_time"][3]; got != "" {
		t.Errorf("in_time 注释 = %q, want 空", got)
	}
}
