// Package sqlutil 提供 SQL 格式化与上线前静态预检。
package sqlutil

import (
	"strings"
)

var keywords = map[string]bool{
	"SELECT": true, "FROM": true, "WHERE": true, "GROUP": true, "BY": true, "HAVING": true,
	"ORDER": true, "LIMIT": true, "OFFSET": true, "INSERT": true, "OVERWRITE": true,
	"INTO": true, "VALUES": true, "UPDATE": true, "DELETE": true, "CREATE": true,
	"TABLE": true, "EXTERNAL": true, "IF": true, "NOT": true, "EXISTS": true, "DROP": true,
	"ALTER": true, "ADD": true, "COLUMNS": true, "PARTITION": true, "PARTITIONED": true,
	"AS": true, "AND": true, "OR": true, "IN": true, "IS": true, "NULL": true, "LIKE": true,
	"RLIKE": true, "BETWEEN": true, "JOIN": true, "LEFT": true, "RIGHT": true, "INNER": true,
	"OUTER": true, "FULL": true, "ON": true, "USING": true, "UNION": true, "ALL": true,
	"DISTINCT": true, "CASE": true, "WHEN": true, "THEN": true, "ELSE": true, "END": true,
	"CAST": true, "WITH": true, "LATERAL": true, "VIEW": true, "SEMI": true, "ANTI": true,
	"CLUSTER": true, "DISTRIBUTE": true, "SORT": true, "WINDOW": true, "OVER": true,
	"DESC": true, "ASC": true, "TRUE": true, "FALSE": true, "TRUNCATE": true, "COMMENT": true,
}

var funcs = map[string]bool{
	"COUNT": true, "SUM": true, "AVG": true, "MAX": true, "MIN": true, "CONCAT": true,
	"SUBSTR": true, "SUBSTRING": true, "COALESCE": true, "NVL": true, "DATEDIFF": true,
	"DATEADD": true, "TO_DATE": true, "TO_CHAR": true, "ROW_NUMBER": true, "RANK": true,
	"DENSE_RANK": true, "IF": true, "GET_JSON_OBJECT": true, "REGEXP_REPLACE": true,
	"SPLIT_PART": true, "WM_CONCAT": true, "GROUP_CONCAT": true, "PERCENTILE": true,
}

type tokKind int

const (
	tkWord tokKind = iota
	tkString
	tkNumber
	tkComment
	tkPunct
)

type token struct {
	kind tokKind
	text string
}

// tokenize 保留字符串、注释、标识符原样，只按空白和符号切分。
func tokenize(sql string) []token {
	var out []token
	i := 0
	n := len(sql)
	for i < n {
		c := sql[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			i++
		case c == '-' && i+1 < n && sql[i+1] == '-':
			j := i
			for j < n && sql[j] != '\n' {
				j++
			}
			out = append(out, token{tkComment, strings.TrimRight(sql[i:j], " \t\r")})
			i = j
		case c == '/' && i+1 < n && sql[i+1] == '*':
			j := i + 2
			for j+1 < n && !(sql[j] == '*' && sql[j+1] == '/') {
				j++
			}
			if j+1 < n {
				j += 2
			}
			out = append(out, token{tkComment, sql[i:j]})
			i = j
		case c == '\'':
			j := i + 1
			for j < n {
				if sql[j] == '\\' {
					j += 2
					continue
				}
				if sql[j] == '\'' {
					if j+1 < n && sql[j+1] == '\'' {
						j += 2
						continue
					}
					j++
					break
				}
				j++
			}
			if j > n {
				j = n
			}
			out = append(out, token{tkString, sql[i:j]})
			i = j
		case c >= '0' && c <= '9':
			j := i
			for j < n && (isDigit(sql[j]) || sql[j] == '.' || sql[j] == 'e' || sql[j] == 'E') {
				j++
			}
			out = append(out, token{tkNumber, sql[i:j]})
			i = j
		case isWordChar(c):
			j := i
			for j < n && isWordChar(sql[j]) {
				j++
			}
			out = append(out, token{tkWord, sql[i:j]})
			i = j
		default:
			out = append(out, token{tkPunct, string(c)})
			i++
		}
	}
	return out
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isWordChar(c byte) bool {
	return c == '_' || c == '$' || c == '@' || c == ':' || c >= 0x80 ||
		(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

var clauseWords = map[string]bool{
	"SELECT": true, "FROM": true, "WHERE": true, "HAVING": true, "LIMIT": true,
	"UNION": true, "INSERT": true, "OVERWRITE": true, "CREATE": true, "DROP": true,
	"ALTER": true, "DELETE": true, "UPDATE": true, "TRUNCATE": true, "WITH": true,
	"GROUP": true, "ORDER": true, "CLUSTER": true, "DISTRIBUTE": true, "SORT": true,
}

var joinWords = map[string]bool{
	"JOIN": true, "LEFT": true, "RIGHT": true, "INNER": true, "FULL": true, "CROSS": true, "SEMI": true, "ANTI": true,
}

// Format 做保守格式化：关键字大写、主子句换行、SELECT 列表与 AND/OR 缩进。
// 不改变语义，不重排子查询，遇到无法确定的写法宁可少动。
func Format(sql string) string {
	toks := tokenize(sql)
	if len(toks) == 0 {
		return sql
	}

	var b strings.Builder
	cur := ""
	lineIndent := 0
	pendingIndent := 0
	depth := 0
	inSelectList := false
	prevWord := ""

	flush := func() {
		if strings.TrimSpace(cur) != "" {
			if lineIndent > 0 {
				b.WriteString(strings.Repeat("  ", lineIndent))
			}
			b.WriteString(strings.TrimRight(cur, " "))
			b.WriteString("\n")
		}
		cur = ""
		lineIndent = pendingIndent
	}
	emit := func(s string) {
		if cur == "" {
			cur = s
			return
		}
		needSpace := true
		switch s {
		case "(":
			needSpace = keywords[prevWord]
		case ")", ",", ";":
			needSpace = false
		}
		if strings.HasSuffix(cur, "(") || strings.HasSuffix(cur, ".") {
			needSpace = false
		}
		if s == "." {
			needSpace = false
		}
		if needSpace {
			cur += " "
		}
		cur += s
	}

	for i := 0; i < len(toks); i++ {
		t := toks[i]
		upper := strings.ToUpper(t.text)

		if t.kind == tkComment {
			pendingIndent = 0
			flush()
			emit(t.text)
			flush()
			continue
		}

		if t.kind == tkWord && keywords[upper] {
			phrase := upper
			if (upper == "GROUP" || upper == "ORDER" || upper == "CLUSTER" || upper == "DISTRIBUTE" || upper == "SORT") &&
				i+1 < len(toks) && strings.EqualFold(toks[i+1].text, "BY") {
				phrase = upper + " BY"
				i++
			} else if upper == "INSERT" && i+1 < len(toks) && strings.EqualFold(toks[i+1].text, "OVERWRITE") {
				phrase = "INSERT OVERWRITE"
				i++
			}

			if depth == 0 && joinWords[upper] {
				pendingIndent = 0
				flush()
				emit(phrase)
				prevWord = upper
				continue
			}

			if depth == 0 && clauseWords[upper] {
				pendingIndent = 0
				flush()
				emit(phrase)
				prevWord = upper
				inSelectList = upper == "SELECT"
				if inSelectList {
					pendingIndent = 1
					flush()
					lineIndent = 1
				}
				continue
			}

			if upper == "AND" || upper == "OR" {
				if inSelectList && depth == 0 {
					emit(phrase)
				} else {
					pendingIndent = 1
					flush()
					emit(phrase)
					lineIndent = 1
				}
				prevWord = upper
				continue
			}

			emit(phrase)
			prevWord = upper
			continue
		}

		switch t.text {
		case ",":
			emit(",")
			prevWord = ""
			if depth == 0 && inSelectList {
				pendingIndent = 1
				flush()
				lineIndent = 1
			}
			continue
		case "(":
			depth++
			emit("(")
			prevWord = ""
			continue
		case ")":
			if depth > 0 {
				depth--
			}
			emit(")")
			prevWord = ""
			continue
		case ";":
			emit(";")
			prevWord = ""
			pendingIndent = 0
			flush()
			inSelectList = false
			continue
		case ".":
			emit(".")
			prevWord = ""
			continue
		}

		if t.kind == tkWord && funcs[upper] {
			emit(upper)
			prevWord = upper
			continue
		}
		emit(t.text)
		if t.kind == tkWord {
			prevWord = upper
		} else {
			prevWord = ""
		}
	}
	flush()

	return strings.TrimRight(b.String(), "\n")
}
