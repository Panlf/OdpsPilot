import { reactive } from 'vue'

export interface ToastItem {
  id: number
  text: string
  kind: 'info' | 'ok' | 'warn' | 'err'
}

export const toasts = reactive<ToastItem[]>([])

let seq = 1

export function toast(text: string, kind: ToastItem['kind'] = 'info', ms = 2600): void {
  const id = seq++
  toasts.push({ id, text, kind })
  window.setTimeout(() => {
    const idx = toasts.findIndex((t) => t.id === id)
    if (idx >= 0) toasts.splice(idx, 1)
  }, ms)
}

export function fmtNumber(n: number | null | undefined): string {
  if (n === null || n === undefined || Number.isNaN(n)) return '—'
  return n.toLocaleString('en-US')
}

export function fmtCompact(n: number): string {
  if (!n) return '0'
  if (n >= 1e8) return (n / 1e8).toFixed(2) + ' 亿'
  if (n >= 1e4) return (n / 1e4).toFixed(1) + ' 万'
  return fmtNumber(n)
}

export function fmtBytes(n: number): string {
  if (!n) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let v = n
  let i = 0
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v.toFixed(v >= 100 || i === 0 ? 0 : 1)} ${units[i]}`
}

export function fmtDuration(ms: number): string {
  if (!ms && ms !== 0) return '—'
  if (ms < 1000) return `${Math.round(ms)}ms`
  if (ms < 60000) return `${(ms / 1000).toFixed(2)}s`
  const m = Math.floor(ms / 60000)
  const s = Math.round((ms % 60000) / 1000)
  return `${m}m ${s}s`
}

export function fmtSeconds(sec: number): string {
  if (sec < 60) return `${sec}s`
  const m = Math.floor(sec / 60)
  return `${m}m ${sec % 60}s`
}

// 后端时间格式为 "2006-01-02 15:04:05"
export function parseLocal(s: string): Date | null {
  if (!s) return null
  const m = s.match(/^(\d{4})-(\d{2})-(\d{2})[ T](\d{2}):(\d{2}):(\d{2})/)
  if (!m) return null
  return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]), Number(m[4]), Number(m[5]), Number(m[6]))
}

export function fmtTime(s: string): string {
  const d = parseLocal(s)
  if (!d) return s || '—'
  const pad = (v: number) => String(v).padStart(2, '0')
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

export function fmtDateGroup(s: string): string {
  const d = parseLocal(s)
  if (!d) return '未知时间'
  const now = new Date()
  const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime()
  const t = d.getTime()
  if (t >= startOfToday) return '今天'
  if (t >= startOfToday - 86400000) return '昨天'
  const pad = (v: number) => String(v).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

export function summarize(sql: string, max = 90): string {
  const flat = sql.replace(/\s+/g, ' ').trim()
  return flat.length > max ? flat.slice(0, max) + '…' : flat
}

export function statusText(status: string): string {
  switch (status) {
    case 'success': return '成功'
    case 'failed': return '失败'
    case 'cancelled': return '已取消'
    case 'running': return '运行中'
    case 'RUNNING': return '运行中'
    case 'TERMINATED': return '已终止'
    case 'SUCCESS': return '成功'
    case 'FAILED': return '失败'
    case 'SUSPENDED': return '挂起'
    default: return status || '—'
  }
}

export function statusClass(status: string): string {
  switch (status) {
    case 'success':
    case 'SUCCESS': return 'ok'
    case 'failed':
    case 'FAILED': return 'err'
    case 'running':
    case 'RUNNING':
    case 'SUSPENDED': return 'run'
    default: return ''
  }
}

export function errText(e: unknown): string {
  if (typeof e === 'string') return e
  if (e instanceof Error) return e.message
  return String(e ?? '未知错误')
}

export function debounce<T extends (...args: never[]) => void>(fn: T, wait = 260): T {
  let timer = 0
  return ((...args: never[]) => {
    window.clearTimeout(timer)
    timer = window.setTimeout(() => fn(...args), wait)
  }) as T
}

export async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    return false
  }
}

// ---------------- 应用内确认框 ----------------

export interface ConfirmOptions {
  title?: string
  text: string
  /** 影响范围说明，逐条列出，渲染成弹窗里的列表 */
  notes?: string[]
  okText?: string
  cancelText?: string
  danger?: boolean
}

export const confirmState = reactive({
  open: false,
  title: '确认操作',
  text: '',
  notes: [] as string[],
  okText: '确定',
  cancelText: '取消',
  danger: true,
})

let confirmResolver: ((ok: boolean) => void) | null = null

/** askConfirm 弹出应用内确认框，返回用户是否确认。 */
export function askConfirm(opts: ConfirmOptions): Promise<boolean> {
  // 前一个还没回答就被新弹窗覆盖时，按取消处理，避免 Promise 永远悬挂
  if (confirmResolver) confirmResolver(false)
  confirmState.title = opts.title || '确认操作'
  confirmState.text = opts.text
  confirmState.notes = opts.notes || []
  confirmState.okText = opts.okText || '确定'
  confirmState.cancelText = opts.cancelText || '取消'
  confirmState.danger = opts.danger !== false
  confirmState.open = true
  return new Promise((resolve) => {
    confirmResolver = resolve
  })
}

/** resolveConfirm 由确认框组件调用，关闭并回传结果。 */
export function resolveConfirm(ok: boolean): void {
  confirmState.open = false
  const fn = confirmResolver
  confirmResolver = null
  fn?.(ok)
}
