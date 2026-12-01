package sqlutil

import "testing"

func TestApplyLimit(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
		n    int
	}{
		{"plain select", "select * from t", "select * from t\nLIMIT 1000", 1000},
		{"with semicolon", "select * from t;", "select * from t\nLIMIT 1000;", 1000},
		{"has limit", "select * from t limit 10", "select * from t limit 10", 0},
		{"subquery limit still outer", "select * from (select * from t limit 5) x",
			"select * from (select * from t limit 5) x\nLIMIT 1000", 1000},
		{"insert select", "insert overwrite table a select * from b", "insert overwrite table a select * from b", 0},
		{"create table", "create table a (id bigint)", "create table a (id bigint)", 0},
		{"multi statements", "select 1; select 2;", "select 1; select 2;", 0},
		{"trailing comment after semicolon", "select 1; -- note", "select 1; -- note", 0},
		{"line comment at end", "select 1 -- note", "select 1 -- note\nLIMIT 1000", 1000},
		{"cte", "with a as (select 1) select * from a", "with a as (select 1) select * from a\nLIMIT 1000", 1000},
		{"cte insert", "with a as (select 1) insert overwrite table b select * from a",
			"with a as (select 1) insert overwrite table b select * from a", 0},
		{"show", "show tables", "show tables", 0},
		{"limit disabled", "select * from t", "select * from t", 0},
		{"trailing spaces", "select * from t\n\n", "select * from t\nLIMIT 1000", 1000},
	}
	for _, c := range cases {
		limit := 1000
		if c.name == "limit disabled" {
			limit = 0
		}
		got, n := ApplyLimit(c.in, limit)
		if got != c.want || n != c.n {
			t.Errorf("%s: ApplyLimit(%q) = (%q, %d), want (%q, %d)", c.name, c.in, got, n, c.want, c.n)
		}
	}
}

func TestEnsureSemicolon(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"already ends", "select 1;", "select 1;"},
		{"already ends with spaces", "select 1;  \n", "select 1;"},
		{"missing", "select 1", "select 1\n;"},
		{"missing with spaces", "select 1\n\n", "select 1\n;"},
		{"semicolon in string", "select 'a;b'", "select 'a;b'\n;"},
		{"line comment at end", "select 1 -- note", "select 1 -- note\n;"},
		{"multi statements without last semicolon", "select 1;\nselect 2", "select 1;\nselect 2\n;"},
		{"semicolon then comment", "select 1; -- note", "select 1; -- note"},
		{"semicolon then block comment", "select 1; /* x */", "select 1; /* x */"},
		{"empty", "", ""},
	}
	for _, c := range cases {
		if got := EnsureSemicolon(c.in); got != c.want {
			t.Errorf("%s: EnsureSemicolon(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

// 补分号后再补 LIMIT，两者不能互相破坏
func TestEnsureSemicolonThenLimit(t *testing.T) {
	got, n := ApplyLimit(EnsureSemicolon("select * from t"), 1000)
	if want := "select * from t\nLIMIT 1000;"; got != want || n != 1000 {
		t.Fatalf("got (%q, %d), want (%q, 1000)", got, n, want)
	}
	got, n = ApplyLimit(EnsureSemicolon("select 1 -- note"), 1000)
	if want := "select 1 -- note\nLIMIT 1000;"; got != want || n != 1000 {
		t.Fatalf("comment: got (%q, %d), want (%q, 1000)", got, n, want)
	}
}
