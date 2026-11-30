<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import Icon from '../components/Icon.vue'
import { api } from '../lib/api'
import { state } from '../lib/store'
import { copyText, errText, fmtDuration, fmtTime, statusClass, statusText, summarize, toast } from '../lib/util'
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

const filtered = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  if (!kw) return targets.value
  return targets.value.filter((t) => t.instanceId.toLowerCase().includes(kw) || (t.sql || '').toLowerCase().includes(kw))
})

const selected = computed(() => targets.value.find((t) => t.key === selectedKey.value))
const tasks = computed(() => current.value?.tasks ?? [])
const stages = computed(() => current.value?.stages ?? [])
const lines = computed(() => current.value?.lines ?? [])
const hasExtra = computed(() => Boolean(current.value?.detail || current.value?.plan))

function levelClass(level: LogLine['level']): string {
  switch (level) {
    case 'ERROR': return 'lv-err'
    case 'WARN': return 'lv-warn'
    case 'SUCCESS': return 'lv-ok'
    default: return 'lv-info'
  }
}

function taskCls(status: string): string {
  const s = status.toUpperCase()
  if (s === 'SUCCESS') return 'lv-ok'
  if (s === 'FAILED' || s === 'CANCELLED') return 'lv-err'
  if (s === 'RUNNING' || s === 'WAITING') return 'lv-info'
  return 'lv-warn'
}

function num(v: number | undefined): string {
  return (v ?? 0).toLocaleString('en-US')
}

async function load() {
  loading.value = true
  try {
    const history = await api.listHistory()
    const list: LogTarget[] = []
    const seen = new Set<string>()
    for (const h of history as HistoryEntry[]) {
      if (!h.instanceId || !h.connId) continue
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
    // 本次会话里还没有落历史的运行也放进来
    for (const r of Object.values(state.runs)) {
      if (!r.instanceId || seen.has(r.instanceId)) continue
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
      const pending = state.pendingLog
      state.pendingLog = null
      const hit = list.find((t) => t.instanceId === pending.instanceId)
      if (hit) await pick(hit.key)
      else if (pending.instanceId) await openLog(pending.connId, pending.instanceId)
    } else if (!selectedKey.value && list.length) {
      await pick(list[0].key)
    }
  } catch (e) {
    error.value = errText(e)
  } finally {
    loading.value = false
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
  if (log.tasks.length) {
    out.push('', '== 任务 ==')
    for (const t of log.tasks) {
      out.push(`${t.name}\t${t.type}\t${t.status}\t${t.startTime}\t${t.endTime}\t${fmtDuration(t.durationMs)}`)
    }
  }
  if (log.stages.length) {
    out.push('', '== 阶段 ==')
    for (const s of log.stages) {
      out.push(`${s.id}\t${s.status}\tworkers ${s.runningWorkers}/${s.totalWorkers}\tin ${s.inputRecords}\tout ${s.outputRecords}\t${s.percent}%`)
    }
  }
  if (log.summary) out.push('', '== 作业摘要 ==', log.summary)
  if (log.lines.length) {
    out.push('', '== 事件 ==')
    for (const l of log.lines) out.push(`${l.time} ${l.level} ${l.text}`)
  }
  if (log.plan) out.push('', '== 执行计划 ==', log.plan)
  if (log.detail) out.push('', '== 执行明细 ==', log.detail)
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
        <div class="l2">{{ summarize(t.sql, 80) }}</div>
      </div>
    </div>

    <div class="log-detail">
      <div class="bar">
        <b>{{ selected?.instanceId || current?.instanceId || '未选择实例' }}</b>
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

        <section v-if="stages.length" class="log-sec">
          <div class="sec-head">执行阶段<span class="faint">{{ stages.length }} 个</span></div>
          <table class="grid">
            <thead>
              <tr><th>阶段</th><th>状态</th><th>Workers</th><th>输入记录</th><th>输出记录</th><th>完成度</th></tr>
            </thead>
            <tbody>
              <tr v-for="s in stages" :key="s.id">
                <td class="mono">{{ s.id }}</td>
                <td :class="taskCls(s.status)">{{ s.status }}</td>
                <td class="mono faint">{{ s.runningWorkers }} / {{ s.totalWorkers }}</td>
                <td class="mono">{{ num(s.inputRecords) }}</td>
                <td class="mono">{{ num(s.outputRecords) }}</td>
                <td class="mono">{{ s.percent }}%</td>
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

        <section class="log-sec">
          <div class="sec-head">事件<span class="faint">{{ lines.length }} 条</span></div>
          <div class="log-lines">
            <div v-for="(l, i) in lines" :key="i">
              <span class="ts">{{ l.time }}</span>
              <span :class="levelClass(l.level)">{{ l.level }}</span>
              <span> {{ l.text }}</span>
            </div>
            <div v-if="lines.length === 0" class="faint">该实例没有返回事件内容</div>
          </div>
        </section>

        <details v-if="hasExtra" class="log-sec">
          <summary class="sec-head" style="cursor: pointer">执行明细与计划<span class="faint">点击展开</span></summary>
          <template v-if="current.plan">
            <div class="sub-head">
              执行计划
              <button class="btn sm ghost" @click="copyPart(current.plan)"><Icon name="copy" :size="12" />复制</button>
            </div>
            <pre class="log-pre">{{ current.plan }}</pre>
          </template>
          <template v-if="current.detail">
            <div class="sub-head">
              任务明细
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
