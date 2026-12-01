package sqlutil

import (
	"strconv"
	"strings"
)

// ApplyLimit 给单条查询在末尾补一个 LIMIT n，避免手滑 SELECT * 拉回几十万行。
//
// 只在「单条语句 + 首关键字是 SELECT/WITH + 顶层没有 LIMIT」时追加：
//   - 写语句（INSERT / OVERWRITE / CREATE / DROP ...）一律不动
//   - 多条语句不动（工作台本来就按单条提交，拼一起容易出事）
//   - 子查询里的 LIMIT 不算，外层照样补
//
// 返回追加后的 SQL 与实际追加的行数，0 表示原样返回、未做改动。
func ApplyLimit(sql string, n int) (string, int) {
	if n <= 0 {
		return sql, 0
	}
	toks := tokenize(sql)
	if len(toks) == 0 {
		return sql, 0
	}

	var (
		firsts     []string // 每条顶层语句的首关键字
		depth      int
		semis      int
		hasLimit   bool
		hasWrite   bool
		curFirst   string
		curIsWrite bool
	)
	// strongWrite 全句任何位置出现都算写语句（不可能当列别名）；
	// weakWrite 只在语句首判定，否则 SELECT 列表里叫 add/set/if 的列别名会被误判
	strongWrite := map[string]bool{
		"INSERT": true, "OVERWRITE": true, "UPDATE": true, "DELETE": true,
		"CREATE": true, "DROP": true, "ALTER": true, "TRUNCATE": true,
		"MSCK": true, "GRANT": true, "REVOKE": true,
	}
	weakWrite := map[string]bool{"SET": true, "ADD": true}
	flushStmt := func() {
		if curFirst != "" {
			firsts = append(firsts, curFirst)
			if curIsWrite {
				hasWrite = true
			}
		}
		curFirst = ""
		curIsWrite = false
	}
	for _, t := range toks {
		if t.kind == tkComment {
			continue
		}
		switch t.text {
		case "(":
			depth++
		case ")":
			if depth > 0 {
				depth--
			}
		case ";":
			if depth == 0 {
				semis++
				flushStmt()
			}
		default:
			if depth != 0 || t.kind != tkWord {
				continue
			}
			up := strings.ToUpper(t.text)
			if curFirst == "" {
				curFirst = up
				if weakWrite[up] {
					curIsWrite = true
				}
			}
			if strongWrite[up] {
				hasWrite = true
			}
			if up == "LIMIT" {
				hasLimit = true
			}
		}
	}
	flushStmt()

	if len(firsts) == 0 || (firsts[0] != "SELECT" && firsts[0] != "WITH") {
		return sql, 0
	}
	if hasWrite || hasLimit || semis > 1 {
		return sql, 0
	}
	// 只接受「结尾就是那个分号」的情况，分号后面还跟注释之类的就不去猜了
	body := strings.TrimRight(sql, " \t\r\n")
	if semis == 1 && !strings.HasSuffix(body, ";") {
		return sql, 0
	}

	add := "LIMIT " + strconv.Itoa(n)
	if semis == 1 {
		body = strings.TrimRight(body[:len(body)-1], " \t\r\n")
		return body + "\n" + add + ";", n
	}
	return body + "\n" + add, n
}

// EnsureSemicolon 保证 SQL 以分号结尾。
//
// MaxCompute 提交 SQLTask 时要求语句以 ';' 结束，否则服务端直接返回
// 400 InvalidParameter: Query must ends with ';'。
// 编辑器里执行单条语句时切分结果不带分号，整个编辑器里也可能漏写，
// 所以统一在提交前补齐。
//
// 分号单独放一行：语句以 `-- 注释` 结尾时，跟在行尾的分号会被注释掉。
func EnsureSemicolon(sql string) string {
	body := strings.TrimRight(sql, " \t\r\n")
	if body == "" {
		return sql
	}
	// 看最后一个非注释 token 是不是分号："select 1; -- note" 也算已有，
	// 不然会补成两个分号，多出一条空语句。
	toks := tokenize(body)
	for i := len(toks) - 1; i >= 0; i-- {
		if toks[i].kind == tkComment {
			continue
		}
		if toks[i].text == ";" {
			return body
		}
		break
	}
	return body + "\n;"
}
