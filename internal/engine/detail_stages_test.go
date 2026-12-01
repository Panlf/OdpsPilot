package engine

import (
	"testing"

	"OdpsPilot/internal/model"
)

// 取自真实实例的 instancedetail（只保留一个阶段两个 worker，字段结构与线上一致）。
const sampleInstanceDetail = `{
  "Instance": {
    "JsonSummary": "{\"Inputs\":{}}",
    "Stages": [
      {
        "EndTime": 1796093931,
        "FatalWorkers": [],
        "Progress": 100,
        "StageId": "M1_dwd_convergedata_produce_20261201025817765gjomgzw4_SQL_0_1_0_job_0",
        "StartTime": 1796093907,
        "Status": "Terminated",
        "Workers": [
          {
            "EndTime": 1796093931,
            "GblCounter": "{\"Counters\":[],\"CustomInfo\":{\"UserCounters\":\"{}\"},\"InputCounters\":{\"TableScan1\":{\"bytes\":450682077,\"cluster\":\"HybridOdpsCluster-A\",\"records\":5008590,\"table\":\"ods_convergedata_produce.biz_06003033_his_jktjxxb\"}},\"OutputCounters\":{\"StreamLineWrite1\":{\"bytes\":727513236,\"records\":5008590}},\"PanguReadBytes\":[0,0,0,0]}",
            "LogID": "PU1UQXVNVEV1TVRBM0xq",
            "StartTime": 1796093910,
            "Status": "Terminated",
            "WorkerID": "Odps/dwd_convergedata_produce_20261201025817765gjomgzw4_SQL_0_1_0_job_0/M1#0_0",
            "WorkerType": "Normal"
          },
          {
            "EndTime": 1796093921,
            "GblCounter": "{\"Counters\":[],\"InputCounters\":{\"TableScan1\":{\"bytes\":135201508,\"cluster\":\"HybridOdpsCluster-A\",\"records\":3013094,\"table\":\"ods_convergedata_produce.biz_06003033_his_jktjxxb\"}},\"OutputCounters\":{\"StreamLineWrite1\":{\"bytes\":234555697,\"records\":3013094}}}",
            "LogID": "PU1UQXVNVEV1TVRBM0xq",
            "StartTime": 1796093910,
            "Status": "Terminated",
            "WorkerID": "Odps/dwd_convergedata_produce_20261201025817765gjomgzw4_SQL_0_1_0_job_0/M1#10_0",
            "WorkerType": "Normal"
          }
        ]
      },
      {
        "EndTime": 1796094029,
        "Progress": 100,
        "StageId": "R3_2_dwd_convergedata_produce_20261201025817765gjomgzw4_SQL_0_1_0_job_0",
        "StartTime": 1796094026,
        "Status": "Terminated",
        "Workers": [
          {
            "EndTime": 1796094029,
            "GblCounter": "{\"InputCounters\":{\"StreamLineRead2\":{\"bytes\":66297,\"records\":1000}},\"OutputCounters\":{\"AdhocSink1\":{\"bytes\":41387,\"raw_size\":144250,\"records\":1000}}}",
            "StartTime": 1796094028,
            "Status": "Terminated",
            "WorkerID": "Odps/dwd_convergedata_produce_20261201025817765gjomgzw4_SQL_0_1_0_job_0/R3_2#0_0",
            "WorkerType": "Normal"
          }
        ]
      }
    ],
    "Summary": "Inputs:\n\tods_convergedata_produce.biz_06003033_his_jktjxxb: 109148458\n"
  }
}`

func TestParseInstanceDetail(t *testing.T) {
	taskName := "dwd_convergedata_produce_20261201025817765gjomgzw4_SQL_0_1_0_job_0"
	stages := parseInstanceDetail(sampleInstanceDetail, taskName)
	if len(stages) != 2 {
		t.Fatalf("阶段数 = %d, want 2", len(stages))
	}

	m1 := stages[0]
	if m1.Short != "M1" {
		t.Errorf("阶段短名 = %q, want M1", m1.Short)
	}
	if m1.TotalWorkers != 2 {
		t.Errorf("worker 数 = %d, want 2", m1.TotalWorkers)
	}
	// 两个 worker 的输入记录相加
	if want := int64(5008590 + 3013094); m1.InputRecords != want {
		t.Errorf("输入记录 = %d, want %d", m1.InputRecords, want)
	}
	if want := int64(450682077 + 135201508); m1.InputBytes != want {
		t.Errorf("输入字节 = %d, want %d", m1.InputBytes, want)
	}
	if want := int64(727513236 + 234555697); m1.OutputBytes != want {
		t.Errorf("输出字节 = %d, want %d", m1.OutputBytes, want)
	}
	if len(m1.InputTables) != 1 || m1.InputTables[0] != "ods_convergedata_produce.biz_06003033_his_jktjxxb" {
		t.Errorf("输入表 = %v", m1.InputTables)
	}
	if len(m1.InputOps) != 1 || m1.InputOps[0] != "TableScan1" {
		t.Errorf("输入算子 = %v", m1.InputOps)
	}
	if len(m1.OutputOps) != 1 || m1.OutputOps[0] != "StreamLineWrite1" {
		t.Errorf("输出算子 = %v", m1.OutputOps)
	}
	if m1.DurationMs != (1796093931-1796093907)*1000 {
		t.Errorf("阶段耗时 = %d", m1.DurationMs)
	}
	if m1.Percent != 100 {
		t.Errorf("进度 = %d", m1.Percent)
	}
	// worker 按编号自然序：M1#0 在 M1#10 前（字符串序会反过来）
	if got := m1.Workers[0].ID; got != "M1#0_0" {
		t.Errorf("首个 worker = %q, want M1#0_0", got)
	}
	if m1.Workers[0].Cluster != "HybridOdpsCluster-A" {
		t.Errorf("集群 = %q", m1.Workers[0].Cluster)
	}
	if m1.Workers[0].Tables[0] != "ods_convergedata_produce.biz_06003033_his_jktjxxb" {
		t.Errorf("worker 表 = %v", m1.Workers[0].Tables)
	}

	r3 := stages[1]
	if r3.Short != "R3_2" {
		t.Errorf("阶段短名 = %q, want R3_2", r3.Short)
	}
	if r3.InputRecords != 1000 || r3.OutputRecords != 1000 {
		t.Errorf("R3 输入输出 = %d/%d", r3.InputRecords, r3.OutputRecords)
	}
	if r3.DurationMs != 3000 {
		t.Errorf("R3 耗时 = %d, want 3000", r3.DurationMs)
	}
}

func TestParseInstanceDetailNotJSON(t *testing.T) {
	if got := parseInstanceDetail("not a json", "task"); got != nil {
		t.Errorf("非 JSON 应返回 nil, got %d 个阶段", len(got))
	}
	if got := parseInstanceDetail("", ""); got != nil {
		t.Errorf("空串应返回 nil, got %d 个阶段", len(got))
	}
}

func TestMergeStagesKeepsRunningWorkers(t *testing.T) {
	detail := []model.StageInfo{{ID: "M1_task", Short: "M1", TotalWorkers: 4, Percent: 0}}
	progress := []model.StageInfo{{ID: "M1_task", TotalWorkers: 4, RunningWorkers: 2, Percent: 55}}
	got := mergeStages(progress, detail)
	if len(got) != 1 {
		t.Fatalf("合并后阶段数 = %d", len(got))
	}
	if got[0].RunningWorkers != 2 {
		t.Errorf("运行中 worker = %d, want 2", got[0].RunningWorkers)
	}
	if got[0].Percent != 55 {
		t.Errorf("进度 = %d, want 55", got[0].Percent)
	}

	// 进度接口没匹配上时，明细自成一体，不能被清空
	only := mergeStages(nil, detail)
	if len(only) != 1 || only[0].TotalWorkers != 4 {
		t.Errorf("无进度数据时丢了明细: %+v", only)
	}
}
