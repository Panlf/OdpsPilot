<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import Icon from '../components/Icon.vue'
import { api } from '../lib/api'
import { openInEditor, state, switchPage } from '../lib/store'
import DropSelect from '../components/DropSelect.vue'
import { askConfirm, copyText, errText, fmtDateGroup, fmtDuration, fmtTime, statusClass, statusText, summarize, toast } from '../lib/util'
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

const filtered = computed(() =>
  statusFilter.value ? entries.value.filter((e) => e.status === statusFilter.value) : entries.value,
)

const groups = computed(() => {
  const out: { label: string; items: HistoryEntry[] }[] = []
  for (const e of filtered.value) {
    const label = fmtDateGroup(e.startedAt)
    const last = out[out.length - 1]
    if (last && last.label === label) last.items.push(e)
    else out.push({ label, items: [e] })
  }
  return out
})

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
  if (!(await askConfirm({ title: '清空执行历史', text: '清空全部执行历史？\n仅删除本地记录，不影响服务端作业。', okText: '清空' }))) return
  try {
    await api.clearHistory()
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
        <p>本地记录每次执行，可一键重跑或查看日志，默认保留最近 {{ state.settings.historyKeepDays }} 天</p>
      </div>
      <span class="spacer" />
      <DropSelect v-model="statusFilter" :options="statusOptions" :min-width="112" />
      <button class="btn sm" @click="load"><Icon name="refresh" :size="14" />刷新</button>
      <button class="btn sm danger" @click="clearAll"><Icon name="trash" :size="14" />清空</button>
    </div>

    <div class="lib">
      <div v-if="loading" class="loading"><span class="spin" />读取中…</div>
      <div v-else-if="filtered.length === 0" class="empty" style="flex: 1">
        <div class="big">◷</div>
        <div>还没有执行记录</div>
        <div class="faint" style="font-size: 11px">执行过的 SQL 会自动记录在这里</div>
      </div>
      <template v-else>
        <template v-for="g in groups" :key="g.label">
          <div class="empty-hint">{{ g.label }} · {{ g.items.length }} 条</div>
          <div class="table-wrap">
            <table class="grid">
              <thead>
                <tr>
                  <th style="width: 110px">执行时间</th>
                  <th>SQL 摘要<span class="faint" style="font-weight: 400; margin-left: 6px">双击行看全文</span></th>
                  <th style="width: 84px">状态</th>
                  <th style="width: 92px">耗时</th>
                  <th style="width: 76px">结果</th>
                  <th style="width: 140px">操作</th>
                </tr>
              </thead>
              <tbody>
                <template v-for="e in g.items" :key="e.id">
                  <tr class="hist-row" :class="{ on: expanded[e.id] }" @dblclick="toggleSql(e.id)">
                    <td class="dim mono nowrap">{{ fmtTime(e.startedAt) }}</td>
                    <td>
                      <div class="mono" style="max-width: 620px; overflow: hidden; text-overflow: ellipsis">{{ e.summary }}</div>
                      <div v-if="e.error" class="faint" style="font-size: 10.5px; max-width: 620px; overflow: hidden; text-overflow: ellipsis">{{ e.error }}</div>
                    </td>
                    <td><span class="st" :class="statusClass(e.status)">{{ statusText(e.status) }}</span></td>
                    <td class="num">{{ fmtDuration(e.durationMs) }}</td>
                    <td class="dim">{{ e.rowCount ? e.rowCount + ' 行' : '—' }}</td>
                    <td>
                      <button class="btn primary sm" @click="rerun(e)">重跑</button>
                      <button class="btn ghost sm" title="查看日志" @click="showLog(e)"><Icon name="log" :size="13" /></button>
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
        </template>
      </template>
    </div>
  </section>
</template>
