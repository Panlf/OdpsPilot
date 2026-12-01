<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import Icon from '../components/Icon.vue'
import { api } from '../lib/api'
import { activeConn, state, switchConnection } from '../lib/store'
import { copyText, errText, fmtBytes, fmtCompact, fmtDuration, fmtNumber, fmtTime, statusClass, statusText, toast } from '../lib/util'
import type { HistoryEntry, InstanceLog, LogLine } from '../types'

interface LogTarget {
  key: string
  connId: string
  instanceId: string
  sql: string
  status: string
  startedAt: string
  durationMs: number
  logview: string
}

const targets = ref<LogTarget[]>([])
const keyword = ref('')
const selectedKey = ref('')
const current = ref<InstanceLog | null>(null)
const loading = ref(false)
const error = ref('')
// 阶段默认折叠：阶段行本身已经带了输入输出和耗时，展开再去看 worker 明细
const opened = reactive<Record<string, boolean>>({})
// 切换数据仓时可能并发触发两次 load，用序号丢弃旧的那次，避免列表闪一下又变回去
let loadSeq = 0

const filtered = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  if (!kw) return targets.value
  return targets.value.filter((t) => t.instanceId.toLowerCase().includes(kw) || (t.sql || '').toLowerCase().includes(kw))
})

const selected = computed(() => targets.value.find((t) => t.key === selectedKey.value))
const tasks = computed(() => current.value?.tasks ?? [])
const stages = computed(() => current.value?.stages ?? [])
const lines = computed(() => current.value?.lines ?? [])
// 事件流里真正值得看的是报错和告警，INFO 那一堆「提交成功/排队中」纯占地方
const alerts = computed(() => lines.value.filter((l) => l.level === 'ERROR' || l.level === 'WARN'))
const hasExtra = computed(() => Boolean(current.value?.plan || current.value?.detail))

const totals = computed(() => {
  const t = { inputRecords: 0, inputBytes: 0, outputRecords: 0, outputBytes: 0, workers: 0 }
  for (const s of stages.value) {
    t.inputRecords += s.inputRecords || 0
    t.inputBytes += s.inputBytes || 0
    t.outputRecords += s.outputRecords || 0
    t.outputBytes += s.outputBytes || 0
    t.workers += s.totalWorkers || 0
  }
  return t
})
const hasTotals = computed(() => totals.value.inputBytes > 0 || totals.value.outputBytes > 0)

const tables = computed(() => {
  const set = new Set<string>()
  for (const s of stages.value) for (const t of s.inputTables || []) set.add(t)
  return [...set]
})

const connName = computed(() => activeConn.value?.name || '')

// 详情顶部的 SQL：优先用本地执行记录里的原文，其次是本会话的运行态，
// 都没有就从作业摘要里把 "SQL: ..." 那段抠出来（历史实例只有摘要时兜底）。
const logSql = computed(() => {
  const fromTarget = selected.value?.sql
  if (fromTarget) return fromTarget
  const id = current.value?.instanceId
  if (id) {
    const run = state.runs[id]
    if (run?.sql) return run.sql
  }
  return extractSQL(current.value?.summary || '')
})

/** extractSQL 从作业摘要文本里取出 SQL 段：以 "SQL:" 开头，到空行或下一个字段为止。 */
function extractSQL(summary: string): string {
  if (!summary) return ''
  const lines = summary.split('\n')
  const start = lines.findIndex((l) => /^\s*SQL\s*:/i.test(l))
  if (start < 0) return ''
  const out = [lines[start].replace(/^\s*SQL\s*:\s*/i, '')]
  for (let i = start + 1; i < lines.length; i++) {
    const l = lines[i]
    if (!l.trim()) break
    if (/^\s*(Task Type|Input|Output|Records|Cost)\s*:/i.test(l)) break
    out.push(l)
  }
  return out.join('\n').trim()
}

function levelClass(level: LogLine['level']): string {
  switch (level) {
    case 'ERROR': return 'lv-err'
    case 'WARN': return 'lv-warn'
    case 'SUCCESS': return 'lv-ok'
    default: return 'lv-info'
  }
}

/** 阶段 / worker 的状态：ODPS 里 TERMINATED 就是正常跑完，别显示成「终止」。 */
function stageText(status: string): string {
  const s = (status || '').toUpperCase()
  if (s === 'SUCCESS' || s === 'TERMINATED' || s === 'DONE') return '完成'
  if (s === 'RUNNING') return '运行中'
  if (s === 'WAITING') return '等待'
  if (s === 'FAILED') return '失败'
  if (s === 'KILLED' || s === 'CANCELLED') return '已取消'
  return status || '—'
}

function stageCls(status: string): string {
  const s = (status || '').toUpperCase()
  if (s === 'SUCCESS' || s === 'TERMINATED' || s === 'DONE') return 'lv-ok'
  if (s === 'FAILED' || s === 'KILLED' || s === 'CANCELLED') return 'lv-err'
  return 'lv-info'
}

function taskCls(status: string): string {
  const s = status.toUpperCase()
  if (s === 'SUCCESS') return 'lv-ok'
  if (s === 'FAILED' || s === 'CANCELLED') return 'lv-err'
  if (s === 'RUNNING' || s === 'WAITING') return 'lv-info'
  return 'lv-warn'
}

function toggle(id: string): void {
  opened[id] = !opened[id]
}

function ioText(records: number, bytes: number): string {
  if (!records && !bytes) return '—'
  return `${fmtCompact(records)} 行 · ${fmtBytes(bytes)}`
}

async function load() {
  const seq = ++loadSeq
  loading.value = true
  try {
    // 从执行历史点进来时可能带的是另一个数据仓的实例：先把连接切过去，
    // 否则列表按当前仓过滤会因为找不到这条记录而落空。
    const pending = state.pendingLog
    if (pending?.connId && pending.connId !== state.activeConnId) {
      try {
        await switchConnection(pending.connId)
      } catch {
        /* 切不过去就按当前仓显示，后面找不到会走 openLog 兜底 */
      }
    }
    if (seq !== loadSeq) return

    const history = await api.listHistory()
    if (seq !== loadSeq) return

    const connId = state.activeConnId
    const list: LogTarget[] = []
    const seen = new Set<string>()
    for (const h of history as HistoryEntry[]) {
      if (!h.instanceId || !h.connId) continue
      if (connId && h.connId !== connId) continue
      if (seen.has(h.instanceId)) continue
      seen.add(h.instanceId)
      list.push({
        key: h.instanceId,
        connId: h.connId,
        instanceId: h.instanceId,
        sql: h.sql,
        status: h.status,
        startedAt: h.startedAt,
        durationMs: h.durationMs,
        logview: h.logview,
      })
    }
    // 本次会话里还没有落历史的运行也放进来（同样只取当前数据仓）
    for (const r of Object.values(state.runs)) {
      if (!r.instanceId || seen.has(r.instanceId)) continue
      if (connId && r.connId !== connId) continue
      seen.add(r.instanceId)
      list.unshift({
        key: r.instanceId,
        connId: r.connId,
        instanceId: r.instanceId,
        sql: r.sql,
        status: r.status,
        startedAt: r.startedAt,
        durationMs: r.durationMs,
        logview: r.logview,
      })
    }
    targets.value = list

    if (state.pendingLog) {
      const pendingLog = state.pendingLog
      state.pendingLog = null
      const hit = list.find((t) => t.instanceId === pendingLog.instanceId)
      if (hit) await pick(hit.key)
      else if (pendingLog.instanceId) await openLog(pendingLog.connId, pendingLog.instanceId)
    } else if (!selectedKey.value || !list.some((t) => t.key === selectedKey.value)) {
      if (list.length) await pick(list[0].key)
      else current.value = null
    }
  } catch (e) {
    error.value = errText(e)
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

async function pick(key: string) {
  const t = targets.value.find((x) => x.key === key)
  if (!t) return
  selectedKey.value = key
  await openLog(t.connId, t.instanceId)
}

async function openLog(connId: string, instanceId: string) {
  current.value = null
  error.value = ''
  loading.value = true
  for (const k of Object.keys(opened)) delete opened[k]
  try {
    current.value = await api.getInstanceLog(connId, instanceId)
    selectedKey.value = instanceId
  } catch (e) {
    error.value = errText(e)
  } finally {
    loading.value = false
  }
}

function fullText(): string {
  const log = current.value
  if (!log) return ''
  const out: string[] = []
  out.push(`Instance: ${log.instanceId}`)
  if (log.taskName) out.push(`Task: ${log.taskName}`)
  out.push(`状态: ${log.status}`)
  if (log.owner) out.push(`Owner: ${log.owner}`)
  if (log.startTime) out.push(`开始: ${log.startTime}`)
  if (log.endTime) out.push(`结束: ${log.endTime}`)
  out.push(`耗时: ${fmtDuration(log.durationMs)}`)
  if (log.logview) out.push(`Logview: ${log.logview}`)
  if (logSql.value) out.push('', '== SQL ==', logSql.value)
  if (log.tasks.length) {
    out.push('', '== 任务 ==')
    for (const t of log.tasks) {
      out.push(`${t.name}\t${t.type}\t${t.status}\t${t.startTime}\t${t.endTime}\t${fmtDuration(t.durationMs)}`)
    }
  }
  if (log.stages.length) {
    out.push('', '== 执行阶段 ==')
    for (const s of log.stages) {
      out.push(
        `${s.short || s.id}\t${s.status}\tworkers ${s.totalWorkers}` +
        `\t输入 ${fmtNumber(s.inputRecords)} 行 ${fmtBytes(s.inputBytes)}` +
        `\t输出 ${fmtNumber(s.outputRecords)} 行 ${fmtBytes(s.outputBytes)}` +
        `\t${fmtDuration(s.durationMs)}\t${s.percent}%`,
      )
      for (const w of s.workers || []) {
        out.push(
          `  ${w.id}\t${w.status}` +
          `\t输入 ${fmtNumber(w.inputRecords)} 行 ${fmtBytes(w.inputBytes)}` +
          `\t输出 ${fmtNumber(w.outputRecords)} 行 ${fmtBytes(w.outputBytes)}\t${fmtDuration(w.durationMs)}`,
        )
      }
    }
  }
  if (log.summary) out.push('', '== 作业摘要 ==', log.summary)
  const bad = log.lines.filter((l) => l.level === 'ERROR' || l.level === 'WARN')
  if (bad.length) {
    out.push('', '== 告警与错误 ==')
    for (const l of bad) out.push(`${l.time} ${l.level} ${l.text}`)
  }
  if (log.plan) out.push('', '== 执行计划 ==', log.plan)
  if (log.detail) out.push('', '== 任务明细（原始 JSON）==', log.detail)
  return out.join('\n')
}

async function copyLog() {
  if (!current.value) return
  const ok = await copyText(fullText())
  toast(ok ? '日志已复制' : '复制失败', ok ? 'ok' : 'err')
}

async function copyPart(text: string) {
  const ok = await copyText(text)
  toast(ok ? '已复制' : '复制失败', ok ? 'ok' : 'err')
}

async function openLogview() {
  const t = selected.value
  const link = current.value?.logview || t?.logview
  if (link) {
    await api.openExternal(link)
    return
  }
  if (!t) return
  try {
    const url = await api.getLogviewURL(t.connId, t.instanceId)
    if (url) await api.openExternal(url)
    else toast('该实例没有可用的 Logview 链接', 'warn')
  } catch (e) {
    toast(errText(e), 'err')
  }
}

// 顶部切换数据仓后，列表跟着换成该仓的作业，不留上一个仓的内容
watch(
  () => state.activeConnId,
  async (_id, old) => {
    if (!old) return
    selectedKey.value = ''
    current.value = null
    error.value = ''
    keyword.value = ''
    await load()
  },
)

onMounted(load)
</script>

<template>
  <section class="view log-page">
    <div class="log-list">
      <div style="padding: 10px 13px; border-bottom: 1px solid var(--border); position: sticky; top: 0; background: var(--elev); z-index: 1">
        <input v-model="keyword" class="input" placeholder="搜索 Instance ID / SQL…" />
      </div>
      <div v-if="loading && targets.length === 0" class="empty">加载中…</div>
      <div v-else-if="filtered.length === 0" class="empty">还没有作业日志</div>
      <div
        v-for="t in filtered"
        :key="t.key"
        class="log-item"
        :class="{ on: selectedKey === t.key }"
        @click="pick(t.key)"
      >
        <div class="l1">
          <b>{{ t.instanceId }}</b>
          <span class="st" :class="statusClass(t.status)">{{ statusText(t.status) }}</span>
        </div>
        <div class="l2">
          <span>{{ t.startedAt ? fmtTime(t.startedAt) : '—' }}</span>
          <span v-if="t.durationMs" class="faint">· {{ fmtDuration(t.durationMs) }}</span>
        </div>
      </div>
    </div>

    <div class="log-detail">
      <div class="bar">
        <b>{{ selected?.instanceId || current?.instanceId || '未选择实例' }}</b>
        <span v-if="connName" class="pill" title="当前数据仓">{{ connName }}</span>
        <span v-if="current" class="pill" :class="statusClass(current.status)">{{ statusText(current.status) }}</span>
        <span v-if="current?.owner" class="pill">{{ current.owner }}</span>
        <span v-if="selected" class="pill">{{ fmtTime(selected.startedAt) }}</span>
        <span v-if="current" class="pill">耗时 {{ fmtDuration(current.durationMs) }}</span>
        <span style="flex: 1" />
        <button class="btn sm" :disabled="!selected" @click="openLogview"><Icon name="extern" :size="13" />Logview 网页</button>
        <button class="btn sm" :disabled="!current" @click="copyLog"><Icon name="copy" :size="13" />复制全部</button>
      </div>

      <div v-if="loading" class="loading"><span class="spin" />读取日志…</div>
      <div v-else-if="error" class="err-box">{{ error }}</div>
      <div v-else-if="current" class="log-body">
        <section v-if="logSql" class="log-sec">
          <div class="sec-head">
            SQL
            <span class="faint">{{ logSql.split('\n').length }} 行</span>
            <span style="flex: 1" />
            <button class="btn sm ghost" @click="copyPart(logSql)"><Icon name="copy" :size="12" />复制</button>
          </div>
          <pre class="log-pre sql-pre">{{ logSql }}</pre>
        </section>

        <div v-if="hasTotals" class="log-stats">
          <div class="stat">
            <span class="k">输入记录</span>
            <span class="v mono">{{ fmtNumber(totals.inputRecords) }}</span>
          </div>
          <div class="stat">
            <span class="k">输入大小</span>
            <span class="v mono">{{ fmtBytes(totals.inputBytes) }}</span>
          </div>
          <div class="stat">
            <span class="k">输出记录</span>
            <span class="v mono">{{ fmtNumber(totals.outputRecords) }}</span>
          </div>
          <div class="stat">
            <span class="k">输出大小</span>
            <span class="v mono">{{ fmtBytes(totals.outputBytes) }}</span>
          </div>
          <div class="stat">
            <span class="k">Workers</span>
            <span class="v mono">{{ totals.workers }}</span>
          </div>
          <div class="stat">
            <span class="k">阶段</span>
            <span class="v mono">{{ stages.length }}</span>
          </div>
        </div>

        <section v-if="stages.length" class="log-sec">
          <div class="sec-head">
            执行阶段
            <span class="faint">{{ stages.length }} 个 · 点击展开 worker 明细</span>
          </div>
          <table class="grid stage-grid">
            <thead>
              <tr>
                <th style="width: 22px" />
                <th>阶段</th>
                <th>状态</th>
                <th>Workers</th>
                <th>输入</th>
                <th>输出</th>
                <th>耗时</th>
                <th>完成度</th>
              </tr>
            </thead>
            <tbody>
              <template v-for="s in stages" :key="s.id">
                <tr class="stage-row" :class="{ open: opened[s.id] }" @click="toggle(s.id)">
                  <td class="chev"><Icon name="chev" :size="12" :class="{ cv: true, on: opened[s.id] }" /></td>
                  <td class="mono" :title="s.id">{{ s.short || s.id }}</td>
                  <td :class="stageCls(s.status)">{{ stageText(s.status) }}</td>
                  <td class="mono faint">{{ s.runningWorkers ? `${s.runningWorkers}/${s.totalWorkers}` : s.totalWorkers }}</td>
                  <td class="mono">{{ ioText(s.inputRecords, s.inputBytes) }}</td>
                  <td class="mono">{{ ioText(s.outputRecords, s.outputBytes) }}</td>
                  <td class="mono faint">{{ fmtDuration(s.durationMs) }}</td>
                  <td class="mono">{{ s.percent }}%</td>
                </tr>
                <tr v-if="opened[s.id]" class="stage-detail">
                  <td colspan="8">
                    <div v-if="s.inputTables?.length" class="stage-meta">
                      <span class="faint">读表</span>
                      <span v-for="(tb, i) in s.inputTables" :key="tb" class="mono">
                        {{ tb }}<template v-if="i < s.inputTables.length - 1">，</template>
                      </span>
                    </div>
                    <div v-if="s.inputOps?.length || s.outputOps?.length" class="stage-meta">
                      <span class="faint">算子</span>
                      <span class="mono">{{ s.inputOps.join(' + ') || '—' }}</span>
                      <span class="faint">→</span>
                      <span class="mono">{{ s.outputOps.join(' + ') || '—' }}</span>
                    </div>
                    <div v-if="!s.workers?.length" class="faint" style="padding: 6px 0">该阶段没有返回 worker 明细</div>
                    <div v-else class="worker-wrap">
                      <table class="grid worker-grid">
                        <thead>
                          <tr>
                            <th>Worker</th>
                            <th>状态</th>
                            <th>输入</th>
                            <th>输出</th>
                            <th>耗时</th>
                            <th>开始 → 结束</th>
                          </tr>
                        </thead>
                        <tbody>
                          <tr v-for="w in s.workers" :key="w.id">
                            <td class="mono">{{ w.id }}</td>
                            <td :class="stageCls(w.status)">{{ stageText(w.status) }}</td>
                            <td class="mono">{{ ioText(w.inputRecords, w.inputBytes) }}</td>
                            <td class="mono">{{ ioText(w.outputRecords, w.outputBytes) }}</td>
                            <td class="mono faint">{{ fmtDuration(w.durationMs) }}</td>
                            <td class="mono faint">{{ w.startTime ? w.startTime.slice(11) : '—' }} → {{ w.endTime ? w.endTime.slice(11) : '—' }}</td>
                          </tr>
                        </tbody>
                      </table>
                    </div>
                  </td>
                </tr>
              </template>
            </tbody>
          </table>
        </section>

        <section v-if="tables.length" class="log-sec">
          <div class="sec-head">读取表<span class="faint">{{ tables.length }} 张</span></div>
          <div class="table-chips">
            <span v-for="tb in tables" :key="tb" class="table-chip mono" :title="tb" @click="copyPart(tb)">{{ tb }}</span>
          </div>
        </section>

        <section v-if="tasks.length" class="log-sec">
          <div class="sec-head">任务<span class="faint">{{ tasks.length }} 个</span></div>
          <table class="grid">
            <thead>
              <tr><th>任务</th><th>类型</th><th>状态</th><th>开始</th><th>结束</th><th>耗时</th></tr>
            </thead>
            <tbody>
              <tr v-for="t in tasks" :key="t.name">
                <td class="mono">{{ t.name }}</td>
                <td>{{ t.type }}</td>
                <td :class="taskCls(t.status)">{{ t.status }}</td>
                <td class="mono faint">{{ t.startTime ? t.startTime.slice(11) : '—' }}</td>
                <td class="mono faint">{{ t.endTime ? t.endTime.slice(11) : '—' }}</td>
                <td class="mono">{{ fmtDuration(t.durationMs) }}</td>
              </tr>
            </tbody>
          </table>
        </section>

        <section v-if="current.summary" class="log-sec">
          <div class="sec-head">
            作业摘要
            <span style="flex: 1" />
            <button class="btn sm ghost" @click="copyPart(current.summary)"><Icon name="copy" :size="12" />复制</button>
          </div>
          <pre class="log-pre">{{ current.summary }}</pre>
        </section>

        <section v-if="alerts.length" class="log-sec">
          <div class="sec-head">告警与错误<span class="faint">{{ alerts.length }} 条</span></div>
          <div class="log-lines">
            <div v-for="(l, i) in alerts" :key="i">
              <span class="ts">{{ l.time }}</span>
              <span :class="levelClass(l.level)">{{ l.level }}</span>
              <span> {{ l.text }}</span>
            </div>
          </div>
        </section>

        <details v-if="hasExtra" class="log-sec">
          <summary class="sec-head" style="cursor: pointer">执行计划与原始明细<span class="faint">点击展开</span></summary>
          <template v-if="current.plan">
            <div class="sub-head">
              执行计划
              <button class="btn sm ghost" @click="copyPart(current.plan)"><Icon name="copy" :size="12" />复制</button>
            </div>
            <pre class="log-pre">{{ current.plan }}</pre>
          </template>
          <template v-if="current.detail">
            <div class="sub-head">
              任务明细 JSON
              <button class="btn sm ghost" @click="copyPart(current.detail)"><Icon name="copy" :size="12" />复制</button>
            </div>
            <pre class="log-pre">{{ current.detail }}</pre>
          </template>
        </details>
      </div>
      <div v-else class="empty" style="flex: 1">
        <div class="big">▤</div>
        <div>选择左侧实例查看日志</div>
      </div>
    </div>
  </section>
</template>
