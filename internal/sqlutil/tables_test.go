package sqlutil

import "testing"

func TestTables(t *testing.T) {
	cases := map[string][]string{
		"select * from dsc_sx_ads_share_pre_accept_s_h limit 100": {"dsc_sx_ads_share_pre_accept_s_h"},
		"SELECT a FROM t1 JOIN t2 ON t1.id = t2.id":               {"t1", "t2"},
		"select * from db1.t1 a left join db2.t2 b on a.id=b.id":  {"db1.t1", "db2.t2"},
		"select * from `db`.`tbl`":                                {"db.tbl"},
		"select * from t1, t2 where t1.id = t2.id":                {"t1", "t2"},
		"select * from (select 1 from inner_t) x":                 {"inner_t"},
		"-- 注释\nselect * from t3":                                 {"t3"},
		"select * from t3 union all select * from t4":             {"t3", "t4"},
		"insert into t5 select * from t6":                         {"t6"},
		"select from_unixtime(a) from t7":                         {"t7"},
		"select 1":                                                {},
		"desc t8":                                                 {},
	}
	for sql, want := range cases {
		got := Tables(sql)
		if len(got) != len(want) {
			t.Fatalf("%q → %v, want %v", sql, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%q → %v, want %v", sql, got, want)
			}
		}
	}
}
