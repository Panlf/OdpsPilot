// 把编辑器内容按顶层分号切成一条条语句，供“单条执行”用。
// 只做切分，不做语法校验：字符串、反引号、行注释、块注释里的分号不算分隔符。

export interface SqlStatement {
  /** 1 起的顺序号 */
  no: number
  /** 去掉首尾空白的语句文本（不含结尾分号） */
  text: string
  /** 在原文中的起止偏移（含首尾，不含分号） */
  start: number
  end: number
  /** 0 起的行号区间 */
  startLine: number
  endLine: number
  /** 首行内容，用于悬浮提示 */
  preview: string
}

function lineIndex(sql: string): number[] {
  const starts = [0]
  for (let i = 0; i < sql.length; i++) {
    if (sql[i] === '\n') starts.push(i + 1)
  }
  return starts
}

function lineAt(starts: number[], offset: number): number {
  let lo = 0
  let hi = starts.length - 1
  while (lo < hi) {
    const mid = (lo + hi + 1) >> 1
    if (starts[mid] <= offset) lo = mid
    else hi = mid - 1
  }
  return lo
}

export function splitStatements(sql: string): SqlStatement[] {
  const out: SqlStatement[] = []
  if (!sql.trim()) return out

  const starts = lineIndex(sql)
  const n = sql.length

  let segStart = 0
  let i = 0
  let state: 'normal' | 'line' | 'block' | 'sq' | 'dq' | 'bt' = 'normal'

  const flush = (endExclusive: number) => {
    const raw = sql.slice(segStart, endExclusive)
    const text = raw.trim()
    if (!text) return
    const lead = raw.length - raw.trimStart().length
    const start = segStart + lead
    const end = start + text.length
    out.push({
      no: out.length + 1,
      text,
      start,
      end,
      startLine: lineAt(starts, start),
      endLine: lineAt(starts, end - 1),
      preview: text.split('\n')[0].trim().slice(0, 80),
    })
  }

  while (i < n) {
    const c = sql[i]
    if (state === 'normal') {
      if (c === '-' && sql[i + 1] === '-') {
        state = 'line'
        i += 2
        continue
      }
      if (c === '/' && sql[i + 1] === '*') {
        state = 'block'
        i += 2
        continue
      }
      if (c === "'") state = 'sq'
      else if (c === '"') state = 'dq'
      else if (c === '`') state = 'bt'
      else if (c === ';') {
        flush(i)
        segStart = i + 1
      }
      i++
      continue
    }
    if (state === 'line') {
      if (c === '\n') state = 'normal'
      i++
      continue
    }
    if (state === 'block') {
      if (c === '*' && sql[i + 1] === '/') {
        state = 'normal'
        i += 2
        continue
      }
      i++
      continue
    }
    if (state === 'bt') {
      if (c === '`') state = 'normal'
      i++
      continue
    }
    // 单/双引号：反斜杠转义、连续两个引号都按字面处理
    const quote = state === 'sq' ? "'" : '"'
    if (c === '\\') {
      i += 2
      continue
    }
    if (c === quote) {
      if (sql[i + 1] === quote) {
        i += 2
        continue
      }
      state = 'normal'
    }
    i++
  }
  flush(n)
  return out
}
