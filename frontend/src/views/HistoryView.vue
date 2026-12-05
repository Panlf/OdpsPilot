<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import Icon from '../components/Icon.vue'
import { api } from '../lib/api'
import { activeConn, openInEditor, state, switchPage } from '../lib/store'
import DropSelect from '../components/DropSelect.vue'
import { askConfirm, copyText, errText, fmtDuration, statusClass, statusText, summarize, toast } from '../lib/util'
import type { HistoryEntry } from '../types'

const entries = ref<HistoryEntry[]>([])
const loading = ref(false)
const statusFilter = ref('')
// 双击行展开该条的完整 SQL（摘要列宽度有限，正文常常看不全）
const expanded = reactive<Record<string, boolean>>({})

function toggleSql(id: string): void {
  expanded[id] = !expanded[id]
}

async function copySql(sql: string): Promise<void> {
  const ok = await copyText(sql)
  toast(ok ? 'SQL 已复制' : '复制失败', ok ? 'ok' : 'err')
}

const statusOptions = [
  { value: '', label: '全部状态' },
  { value: 'success', label: '成功' },
  { value: 'failed', label: '失败' },
  { value: 'cancelled', label: '已取消' },
]

const pageSizeOptions = [
  { value: '20', label: '每页 20 条' },
  { value: '50', label: '每页 50 条' },
  { value: '100', label: '每页 100 条' },
]

// ---------- 筛选：日期区间（默认当天）+ SQL 关键字 ----------
function isoDay(d: Date): string {
  const p = (v: number) => String(v).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

const today = isoDay(new Date())
const dayFrom = ref(today)
const dayTo = ref(today)
const keyword = ref('')
const pageSize = ref('20')
const page = ref(0)

const DAY = 86400000

// 记录里最早的一天，作为「全部」区间的起点：比留空好——留空会让原生日期框
// 露出 yyyy/mm/日 的占位符，且区间范围反而看不出来
// 只看当前数据仓的记录：和顶栏「数据仓」联动，切仓后列表跟着换，
// 不把上一个仓的痕迹留在页面上（作业日志页是同样的口径）
const scoped = computed(() => {
  const id = state.activeConnId
  return id ? entries.value.filter((e) => e.connId === id) : entries.value
})

// 记录里最早的一天，作为「全部」区间的起点：比留空好——留空会让原生日期框
// 露出 yyyy/mm/日 的占位符，且区间范围反而看不出来
const earliestDay = computed(() => {
  const last = scoped.value[scoped.value.length - 1]
  const day = (last?.startedAt || '').slice(0, 10)
  return day || today
})

// 区间预置按钮的选中态，靠区间值反推，不额外存状态
const preset = computed(() => {
  if (!dayFrom.value && !dayTo.value) return 'all'
  if (dayFrom.value === today && dayTo.value === today) return 'today'
  if (dayTo.value === today && dayFrom.value === isoDay(new Date(Date.now() - 6 * DAY))) return '7d'
  if (dayTo.value === today && dayFrom.value === isoDay(new Date(Date.now() - 29 * DAY))) return '30d'
  if (dayTo.value === today && dayFrom.value === earliestDay.value) return 'all'
  return ''
})

function pickToday(): void {
  dayFrom.value = today
  dayTo.value = today
}

function pickRecent(days: number): void {
  dayFrom.value = isoDay(new Date(Date.now() - (days - 1) * DAY))
  dayTo.value = today
}

function pickAll(): void {
  dayFrom.value = earliestDay.value
  dayTo.value = today
}

// 关键字按空格拆词，全部命中才算匹配（多词即「既是 A 又含 B」）
const terms = computed(() => {
  const raw = keyword.value.trim().toLowerCase()
  return raw ? raw.split(/\s+/).filter(Boolean) : []
})

const filtered = computed(() =>
  scoped.value.filter((e) => {
    if (statusFilter.value && e.status !== statusFilter.value) return false
    const day = (e.startedAt || '').slice(0, 10)
    if (dayFrom.value && day < dayFrom.value) return false
    if (dayTo.value && day > dayTo.value) return false
    if (terms.value.length) {
      const hay = e.sql.toLowerCase()
      if (!terms.value.every((t) => hay.includes(t))) return false
    }
    return true
  }),
)

const size = computed(() => Number(pageSize.value) || 20)
const pageCount = computed(() => Math.max(1, Math.ceil(filtered.value.length / size.value)))
const paged = computed(() => filtered.value.slice(page.value * size.value, (page.value + 1) * size.value))

// 没筛掉东西时不重复写一遍「筛出 N 条」
const countText = computed(() =>
  filtered.value.length === scoped.value.length
    ? `共 ${scoped.value.length} 条`
    : `共 ${scoped.value.length} 条 · 筛出 ${filtered.value.length} 条`,
)

// 条件一变就回到第一页，否则会停在一个可能已经不存在的页码上
watch([dayFrom, dayTo, keyword, statusFilter, pageSize], () => {
  page.value = 0
})
watch(pageCount, (n) => {
  if (page.value > n - 1) page.value = n - 1
})

// 顶部切换数据仓：列表换成本仓的记录，展开态与页码一起归零
watch(
  () => state.activeConnId,
  () => {
    for (const k of Object.keys(expanded)) delete expanded[k]
    page.value = 0
  },
)

function goPage(p: number): void {
  page.value = Math.max(0, Math.min(pageCount.value - 1, p))
}

// 后端时间格式固定为 "2026-12-03 17:49:13"，去掉年份只留 月-日 时:分:秒
function fmtHist(s: string): string {
  if (!s) return '—'
  const t = s.replace('T', ' ')
  return t.length >= 19 ? t.slice(5, 19) : t
}

async function load() {
  loading.value = true
  try {
    entries.value = await api.listHistory()
  } catch (e) {
    toast(errText(e), 'err')
  } finally {
    loading.value = false
  }
}

function rerun(e: HistoryEntry) {
  openInEditor(e.sql, summarize(e.sql, 40))
  void switchPage('query')
  toast('已载入编辑器，确认后按 F5 执行', 'warn')
}

async function showLog(e: HistoryEntry) {
  if (!e.instanceId) {
    toast('该次执行没有 Instance 记录', 'warn')
    return
  }
  state.pendingLog = { connId: e.connId, instanceId: e.instanceId }
  await switchPage('logs')
}

async function clearAll() {
  const conn = activeConn.value
  const ok = await askConfirm({
    title: '清空执行历史',
    text: conn ? `确认清空数据仓「${conn.name}」的全部执行历史？` : '确认清空全部执行历史？',
    notes: [
      conn ? '只清除该数据仓的本地记录，其他数据仓的记录保留' : '将清除所有数据仓的本地记录',
      '不影响 MaxCompute 服务端的作业',
      '该操作不可撤销',
    ],
    okText: '清空历史',
  })
  if (!ok) return
  try {
    await api.clearHistory(conn?.id || '')
    await load()
    toast('历史已清空', 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function removeOne(e: HistoryEntry) {
  try {
    await api.deleteHistory(e.id)
    await load()
  } catch (err) {
    toast(errText(err), 'err')
  }
}

onMounted(load)
</script>

<template>
  <section class="view">
    <div class="view-head">
      <div>
        <h1>执行历史</h1>
        <p>
          本地记录每次执行，可一键重跑或查看日志，默认保留最近 {{ state.settings.historyKeepDays }} 天<template
            v-if="activeConn"
          >
            · 当前数据仓「{{ activeConn.name }}」</template
          >
        </p>
      </div>
      <span class="spacer" />
      <DropSelect v-model="statusFilter" :options="statusOptions" :min-width="112" />
      <button class="btn sm" @click="load"><Icon name="refresh" :size="14" />刷新</button>
      <button class="btn sm danger" @click="clearAll"><Icon name="trash" :size="14" />清空</button>
    </div>

    <div class="lib">
      <!-- 筛选条：日期区间 + SQL 模糊查询 -->
      <div class="hist-tools">
        <Icon name="clock" :size="14" />
        <input v-model="dayFrom" class="hist-date" type="date" :max="dayTo || undefined" title="起始日期" />
        <span class="faint">至</span>
        <input v-model="dayTo" class="hist-date" type="date" :min="dayFrom || undefined" title="结束日期" />
        <div class="hchips">
          <button class="hchip" :class="{ on: preset === 'today' }" @click="pickToday">今天</button>
          <button class="hchip" :class="{ on: preset === '7d' }" @click="pickRecent(7)">近 7 天</button>
          <button class="hchip" :class="{ on: preset === '30d' }" @click="pickRecent(30)">近 30 天</button>
          <button class="hchip" :class="{ on: preset === 'all' }" @click="pickAll">全部</button>
        </div>
        <span class="spacer" />
        <span class="faint hist-count">{{ countText }}</span>
        <div class="hist-search">
          <Icon name="search" :size="13" />
          <input v-model="keyword" class="input" placeholder="SQL 关键字，空格分词" />
          <button v-if="keyword" class="hist-clear" title="清空关键字" @click="keyword = ''">
            <Icon name="close" :size="11" />
          </button>
        </div>
        <DropSelect v-model="pageSize" :options="pageSizeOptions" :min-width="112" />
      </div>

      <div v-if="loading" class="loading"><span class="spin" />读取中…</div>
      <div v-else-if="filtered.length === 0" class="empty" style="flex: 1">
        <div class="big">◷</div>
        <template v-if="scoped.length === 0">
          <div v-if="activeConn">数据仓「{{ activeConn.name }}」还没有执行记录</div>
          <div v-else>还没有执行记录</div>
          <div class="faint" style="font-size: 11px">执行过的 SQL 会自动记录在这里</div>
        </template>
        <template v-else>
          <div>当前筛选条件下没有记录</div>
          <div class="faint" style="font-size: 11px">
            {{ dayFrom || dayTo ? `${dayFrom || '最早'} 至 ${dayTo || '最新'}` : '全部时间' }} ·
            {{ statusFilter ? statusText(statusFilter) : '全部状态' }}
            <template v-if="keyword"> · 含「{{ keyword }}」</template>
          </div>
          <div style="display: flex; gap: 8px; margin-top: 4px">
            <button class="btn sm" @click="pickToday">回到今天</button>
            <button class="btn sm" @click="pickAll">查看全部时间</button>
          </div>
        </template>
      </div>
      <template v-else>
        <div class="table-wrap">
          <table class="grid">
            <thead>
              <tr>
                <th style="width: 130px">执行时间</th>
                <th>SQL 摘要<span class="faint" style="font-weight: 400; margin-left: 6px">双击行看全文</span></th>
                <th style="width: 92px">状态</th>
                <th style="width: 84px">耗时</th>
                <th style="width: 72px">结果</th>
                <th style="width: 134px">操作</th>
              </tr>
            </thead>
            <tbody>
              <template v-for="e in paged" :key="e.id">
                <tr class="hist-row" :class="{ on: expanded[e.id] }" @dblclick="toggleSql(e.id)">
                  <td class="dim mono nowrap">{{ fmtHist(e.startedAt) }}</td>
                  <td>
                    <div class="mono" style="max-width: 620px; overflow: hidden; text-overflow: ellipsis">{{ e.summary }}</div>
                    <div v-if="e.error" class="faint" style="font-size: 10.5px; max-width: 620px; overflow: hidden; text-overflow: ellipsis">{{ e.error }}</div>
                  </td>
                  <td><span class="st" :class="statusClass(e.status)">{{ statusText(e.status) }}</span></td>
                  <td class="num">{{ fmtDuration(e.durationMs) }}</td>
                  <td class="dim">{{ e.rowCount ? e.rowCount + ' 行' : '—' }}</td>
                  <td>
                    <button class="btn primary sm" @click="rerun(e)">重跑</button>
                    <button class="btn ghost sm" title="查看作业详情" @click="showLog(e)"><Icon name="extern" :size="13" /></button>
                    <button class="btn ghost sm danger" title="删除记录" @click="removeOne(e)"><Icon name="trash" :size="13" /></button>
                  </td>
                </tr>
                <tr v-if="expanded[e.id]" class="sql-detail">
                  <td colspan="6">
                    <div class="sql-detail-head">
                      <span class="faint">完整 SQL</span>
                      <span class="faint">· {{ e.sql.split('\n').length }} 行</span>
                      <span style="flex: 1" />
                      <button class="btn sm ghost" @click="copySql(e.sql)"><Icon name="copy" :size="12" />复制</button>
                      <button class="btn sm ghost" @click="rerun(e)"><Icon name="play" :size="12" />载入编辑器</button>
                    </div>
                    <pre class="log-pre sql-pre">{{ e.sql }}</pre>
                  </td>
                </tr>
              </template>
            </tbody>
          </table>
        </div>
        <div class="pager">
          <button class="btn ghost sm" :disabled="page === 0" @click="goPage(0)">«</button>
          <button class="btn ghost sm" :disabled="page === 0" @click="goPage(page - 1)">上一页</button>
          <span class="faint">第 {{ page + 1 }} / {{ pageCount }} 页</span>
          <button class="btn ghost sm" :disabled="page >= pageCount - 1" @click="goPage(page + 1)">下一页</button>
          <button class="btn ghost sm" :disabled="page >= pageCount - 1" @click="goPage(pageCount - 1)">»</button>
        </div>
      </template>
    </div>
  </section>
</template>
