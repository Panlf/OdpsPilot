// SQL 高亮：给编辑器叠层用的轻量分词器。
// 只处理注释 / 字符串 / 数字 / 关键字 / 函数 / 标点，输出转义后的 HTML 片段。

const KEYWORDS = new Set([
  'SELECT', 'FROM', 'WHERE', 'GROUP', 'BY', 'HAVING', 'ORDER', 'LIMIT', 'OFFSET',
  'INSERT', 'OVERWRITE', 'INTO', 'VALUES', 'UPDATE', 'DELETE', 'CREATE', 'TABLE',
  'EXTERNAL', 'IF', 'NOT', 'EXISTS', 'DROP', 'ALTER', 'ADD', 'COLUMNS', 'PARTITION',
  'PARTITIONED', 'AS', 'AND', 'OR', 'IN', 'IS', 'NULL', 'LIKE', 'RLIKE', 'BETWEEN',
  'JOIN', 'LEFT', 'RIGHT', 'INNER', 'OUTER', 'FULL', 'ON', 'USING', 'UNION', 'ALL',
  'DISTINCT', 'CASE', 'WHEN', 'THEN', 'ELSE', 'END', 'CAST', 'WITH', 'LATERAL',
  'VIEW', 'SEMI', 'ANTI', 'CLUSTER', 'DISTRIBUTE', 'SORT', 'WINDOW', 'OVER', 'DESC',
  'ASC', 'TRUE', 'FALSE', 'TRUNCATE', 'COMMENT', 'CROSS', 'SET', 'SHOW', 'DESCRIBE',
  'EXPLAIN', 'MSCK', 'REPAIR', 'LIFECYCLE', 'STORED', 'ROW', 'FORMAT', 'TBLPROPERTIES',
])

const FUNCS = new Set([
  'COUNT', 'SUM', 'AVG', 'MAX', 'MIN', 'CONCAT', 'SUBSTR', 'SUBSTRING', 'COALESCE',
  'NVL', 'DATEDIFF', 'DATEADD', 'TO_DATE', 'TO_CHAR', 'ROW_NUMBER', 'RANK',
  'DENSE_RANK', 'GET_JSON_OBJECT', 'REGEXP_REPLACE', 'SPLIT_PART', 'WM_CONCAT',
  'GROUP_CONCAT', 'PERCENTILE', 'LENGTH', 'TRIM', 'UPPER', 'LOWER', 'ROUND',
  'ABS', 'FLOOR', 'CEIL', 'IFNULL', 'GREATEST', 'LEAST', 'DATE_FORMAT', 'UNIX_TIMESTAMP',
])

function esc(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
}

function isWordChar(c: string): boolean {
  return /[A-Za-z0-9_$@:.\\]/.test(c) || c.charCodeAt(0) > 127
}

const cache = new Map<string, string>()

// 缓存按「字符预算」而不是条数淘汰：条数相同的情况下，40 条 20 万字符的 SQL
// 能占几十 MB，几条小 SQL 却几乎不占。高亮结果通常比原文长 2~3 倍，
// 6M 字符 ≈ 12MB 上下（UTF-16），对桌面端是可接受的上限。
const CACHE_BUDGET = 6_000_000
let cacheChars = 0

function cachePut(sql: string, html: string) {
  // Map 保持插入顺序：超预算时从最旧的开始淘汰，命中时会重新插入（近似 LRU）
  cache.set(sql, html)
  cacheChars += sql.length + html.length
  while (cacheChars > CACHE_BUDGET && cache.size > 1) {
    const oldest = cache.keys().next()
    if (oldest.done) break
    const v = cache.get(oldest.value)
    cacheChars -= oldest.value.length + (v ? v.length : 0)
    cache.delete(oldest.value)
  }
}

function cacheGet(sql: string): string | undefined {
  const hit = cache.get(sql)
  if (hit === undefined) return undefined
  // 命中后挪到队尾，别被当成最旧的淘汰掉
  cache.delete(sql)
  cache.set(sql, hit)
  return hit
}

export function highlightSql(sql: string): string {
  if (sql.length > 200_000) return esc(sql)
  const hit = cacheGet(sql)
  if (hit !== undefined) return hit

  let out = ''
  let i = 0
  const n = sql.length

  while (i < n) {
    const c = sql[i]
    if (c === '-' && sql[i + 1] === '-') {
      let j = i
      while (j < n && sql[j] !== '\n') j++
      out += `<span class="cm">${esc(sql.slice(i, j))}</span>`
      i = j
      continue
    }
    if (c === '/' && sql[i + 1] === '*') {
      let j = i + 2
      while (j + 1 < n && !(sql[j] === '*' && sql[j + 1] === '/')) j++
      j = Math.min(n, j + 2)
      out += `<span class="cm">${esc(sql.slice(i, j))}</span>`
      i = j
      continue
    }
    if (c === "'" || c === '"') {
      let j = i + 1
      while (j < n) {
        if (sql[j] === '\\') {
          j += 2
          continue
        }
        if (sql[j] === c) {
          if (sql[j + 1] === c) {
            j += 2
            continue
          }
          j++
          break
        }
        j++
      }
      j = Math.min(j, n)
      out += `<span class="str">${esc(sql.slice(i, j))}</span>`
      i = j
      continue
    }
    if (c >= '0' && c <= '9') {
      let j = i
      while (j < n && /[0-9.eE]/.test(sql[j])) j++
      out += `<span class="num">${esc(sql.slice(i, j))}</span>`
      i = j
      continue
    }
    if (isWordChar(c) && !/[0-9]/.test(c)) {
      let j = i
      while (j < n && isWordChar(sql[j])) j++
      const word = sql.slice(i, j)
      const up = word.toUpperCase()
      if (KEYWORDS.has(up)) out += `<span class="kw">${esc(word)}</span>`
      else if (FUNCS.has(up)) out += `<span class="fn">${esc(word)}</span>`
      else out += esc(word)
      i = j
      continue
    }
    out += esc(c)
    i++
  }

  cachePut(sql, out)
  return out
}

export function lineCount(sql: string): number {
  return sql.split('\n').length
}
