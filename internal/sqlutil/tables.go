package sqlutil

import "strings"

// maxTables 一次最多解析多少张表，防止超长 SQL 拖着一堆元数据请求。
const maxTables = 12

// Tables 从 SQL 里挑出 FROM / JOIN 引用的表名，去重并保持出现顺序。
//
// 只用于给结果列补中文注释：认错最多多查一次元数据，不影响 SQL 执行，
// 所以这里宁可漏也不要瞎猜——子查询、UNION、函数调用都直接跳过。
func Tables(sql string) []string {
	toks := tokenize(sql)
	var out []string
	seen := map[string]bool{}
	for i := 0; i < len(toks); i++ {
		if toks[i].kind != tkWord {
			continue
		}
		switch strings.ToUpper(toks[i].text) {
		case "FROM", "JOIN":
		default:
			continue
		}
		j := i + 1
		for {
			name, next := readTableRef(toks, j)
			if name == "" {
				break
			}
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
				if len(out) >= maxTables {
					return out
				}
			}
			j = next
			// FROM a, b, c：逗号后面还是表名
			k := skipTrivia(toks, j)
			if k < len(toks) && toks[k].kind == tkPunct && toks[k].text == "," {
				j = k + 1
				continue
			}
			break
		}
	}
	return out
}

func skipTrivia(toks []token, i int) int {
	for i < len(toks) && toks[i].kind == tkComment {
		i++
	}
	return i
}

// readTableRef 读一个表名（可带 . 与反引号），返回名字和下一个待读位置。
func readTableRef(toks []token, i int) (string, int) {
	start := skipTrivia(toks, i)
	j := start
	var parts []string
	for j < len(toks) {
		t := toks[j]
		if t.kind == tkPunct && t.text == "`" {
			j++
			continue
		}
		if t.kind != tkWord {
			break
		}
		parts = append(parts, t.text)
		j++
		// 只有后面跟着点号，才认为还有下一段（db.tbl / proj.schema.tbl）
		k := j
		for k < len(toks) && toks[k].kind == tkPunct && toks[k].text == "`" {
			k++
		}
		if k < len(toks) && toks[k].kind == tkPunct && toks[k].text == "." {
			j = k + 1
			continue
		}
		break
	}
	if len(parts) == 0 {
		return "", start
	}
	if isStopWord(parts[0]) {
		return "", start
	}
	return strings.Join(parts, "."), j
}

// isStopWord FROM 后面紧跟这些词时说明不是表名（子查询、视图语法等）。
func isStopWord(w string) bool {
	switch strings.ToUpper(w) {
	case "SELECT", "WHERE", "GROUP", "ORDER", "HAVING", "LIMIT", "UNION", "AS",
		"ON", "USING", "LATERAL", "VIEW", "VALUES", "TABLE", "DISTINCT", "ALL":
		return true
	}
	return false
}
