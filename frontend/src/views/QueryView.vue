<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import DropSelect from '../components/DropSelect.vue'
import Icon from '../components/Icon.vue'
import Modal from '../components/Modal.vue'
import ResultTable from '../components/ResultTable.vue'
import SqlEditor from '../components/SqlEditor.vue'
import { api } from '../lib/api'
import { activeConn, activeTab, closeTab, newTab, refreshSQLFiles, state, switchPage, updateTabSql } from '../lib/store'
import { copyText, errText, fmtDuration, toast } from '../lib/util'
import type { Column, PrecheckResult, RunState } from '../types'

interface LoadedSet {
  columns: Column[]
  rows: string[][]
  total: number
  truncated: boolean
}

const runId = ref('')
const activeSet = ref(0)
const loaded = reactive<Record<number, LoadedSet>>({})
const loadingRows = ref(false)
const showMessages = ref(false)
const exportOpen = ref(false)
const editorRef = ref<InstanceType<typeof SqlEditor> | null>(null)

const precheckOpen = ref(false)
const precheck = ref<PrecheckResult | null>(null)
const saveOpen = ref(false)
const saveForm = reactive({ name: '', folder: '', desc: '' })

// 目录下拉：已有目录 + 未分类（去重）
const folderOptions = computed(() => {
  const names = [...state.folders]
  if (!names.includes('未分类')) names.push('未分类')
  return names.map((f) => ({ value: f, label: f }))
})

let disposed = false

const sql = computed({
  get: () => activeTab.value?.sql ?? '',
  set: (v: string) => {
    if (activeTab.value) updateTabSql(activeTab.value.id, v)
  },
})

const run = computed<RunState | undefined>(() => (runId.value ? state.runs[runId.value] : undefined))
const running = computed(() => run.value?.status === 'running')
const sets = computed(() => run.value?.resultSets ?? [])
const currentSet = computed<LoadedSet | undefined>(() => loaded[activeSet.value])
const canRun = computed(() => Boolean(activeConn.value) && sql.value.trim().length > 0)

const footStatus = computed(() => {
  const r = run.value
  if (!r) return { cls: '', text: '就绪', detail: 'Ctrl+Enter 或 F5 执行' }
  if (r.status === 'running') return { cls: 'warn', text: `执行中 ${r.progress}%`, detail: r.stage || '运行中' }
  if (r.status === 'failed') return { cls: 'bad', text: '执行失败', detail: fmtDuration(r.durationMs) }
  if (r.status === 'cancelled') return { cls: 'warn', text: '已取消', detail: fmtDuration(r.durationMs) }
  const total = r.resultSets.reduce((s, x) => s + x.rowCount, 0)
  return { cls: 'ok', text: '执行成功', detail: `${r.resultSets.length} 个结果集 · 共 ${total} 行 · ${fmtDuration(r.durationMs)}` }
})

function sleep(ms: number) {
  return new Promise<void>((resolve) => {
    window.setTimeout(resolve, ms)
  })
}

// text / no 由编辑器的「单条执行」按钮或选中片段执行传入，缺省则跑整个编辑器
async function startRun(text?: string, no?: number) {
  if (running.value) return
  const conn = activeConn.value
  if (!conn) {
    toast('请先在连接管理中添加并选择连接', 'warn')
    return
  }
  const stmt = (typeof text === 'string' && text.trim()) ? text.trim() : sql.value
  if (!stmt.trim()) return
  const id = await api.runSQL(conn.id, stmt)
  runId.value = id
  activeSet.value = 0
  showMessages.value = false
  Object.keys(loaded).forEach((k) => delete loaded[Number(k)])
  state.runs[id] = {
    runId: id, connId: conn.id, connName: conn.name, project: conn.project, instanceId: '',
    sql: stmt, status: 'running', progress: 1, stage: '提交作业', message: '', startedAt: '',
    durationMs: 0, resultSets: [], affectedRows: 0, logview: '', error: '',
  }
  if (no) toast(`已提交第 ${no} 条语句`, 'info', 1800)
  void poll(id)
}

async function poll(id: string) {
  const deadline = Date.now() + 30 * 60 * 1000
  while (!disposed && runId.value === id && Date.now() < deadline) {
    await sleep(600)
    try {
      const st = await api.getRun(id)
      state.runs[id] = st
      if (st.status !== 'running') {
        await loadSet(0)
        return
      }
    } catch (e) {
      toast(errText(e), 'err')
      return
    }
  }
}

async function loadSet(idx: number) {
  const id = runId.value
  if (!id) return
  const limit = Math.min(state.settings.maxDisplayRows || 5000, 5000)
  loadingRows.value = true
  try {
    const page = await api.getResultPage(id, idx, 0, limit)
    const meta = run.value?.resultSets[idx]
    loaded[idx] = {
      columns: page.columns,
      rows: page.rows,
      total: page.total,
      truncated: Boolean(meta?.truncated),
    }
  } catch (e) {
    toast(errText(e), 'err')
  } finally {
    loadingRows.value = false
  }
}

async function pickSet(idx: number) {
  showMessages.value = false
  activeSet.value = idx
  if (!loaded[idx]) await loadSet(idx)
}

function showMessageTab() {
  showMessages.value = true
}

async function stopRun() {
  if (!runId.value) return
  try {
    await api.cancelRun(runId.value)
    toast('已请求终止作业', 'warn')
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function formatSql() {
  if (!sql.value.trim()) return
  try {
    sql.value = await api.formatSQL(sql.value)
    toast('SQL 已格式化', 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function doPrecheck() {
  if (!sql.value.trim()) {
    toast('先输入 SQL', 'warn')
    return
  }
  precheck.value = await api.precheckSQL(sql.value)
  precheckOpen.value = true
}

function runAnyway() {
  precheckOpen.value = false
  void startRun()
}

function openSave() {
  if (!activeTab.value) return
  saveForm.name = activeTab.value.title.endsWith('.sql') ? activeTab.value.title : `${activeTab.value.title || '未命名查询'}.sql`
  saveForm.folder = state.folders[0] || '未分类'
  saveForm.desc = ''
  saveOpen.value = true
}

async function doSave() {
  if (!saveForm.name.trim()) {
    toast('文件名不能为空', 'warn')
    return
  }
  try {
    const saved = await api.saveSQLFile({
      id: activeTab.value?.fileId || '',
      name: saveForm.name,
      folder: saveForm.folder,
      desc: saveForm.desc,
      content: sql.value,
      updatedAt: '',
      createdAt: '',
    })
    if (activeTab.value) {
      activeTab.value.fileId = saved.id
      activeTab.value.title = saved.name
      activeTab.value.dirty = false
    }
    await refreshSQLFiles()
    saveOpen.value = false
    toast(`已保存：${saved.name}`, 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function doExport(fmt: string) {
  exportOpen.value = false
  if (!runId.value || !sets.value.length) {
    toast('还没有可导出的结果集', 'warn')
    return
  }
  try {
    const path = await api.exportResult(runId.value, activeSet.value, fmt)
    toast(`已导出：${path}`, 'ok', 3600)
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function copyResult() {
  const set = currentSet.value
  if (!set) return
  const header = set.columns.map((c) => c.name).join('\t')
  const body = set.rows.map((r) => r.join('\t')).join('\n')
  const ok = await copyText(`${header}\n${body}`)
  toast(ok ? `已复制 ${set.rows.length} 行到剪贴板` : '复制失败，请检查剪贴板权限', ok ? 'ok' : 'err')
}

async function openLogview() {
  const r = run.value
  if (!r) return
  try {
    const url = r.logview || (r.instanceId ? await api.getLogviewURL(r.connId, r.instanceId) : '')
    if (!url) {
      toast('暂无可用的 Logview 链接', 'warn')
      return
    }
    await api.openExternal(url)
  } catch (e) {
    toast(errText(e), 'err')
  }
}

function onDocClick(e: MouseEvent) {
  const el = e.target as HTMLElement
  if (!el.closest('.dropdown')) exportOpen.value = false
}

function loadFromLibrary() {
  void switchPage('sqllib')
}

onMounted(() => {
  document.addEventListener('click', onDocClick)
  editorRef.value?.focus()
})

onBeforeUnmount(() => {
  disposed = true
  document.removeEventListener('click', onDocClick)
})

</script>

<template>
  <section class="view on query-page">
    <div class="editor-card">
      <div class="card-bar">
        <div class="tabs-scroll">
          <div
            v-for="tab in state.tabs"
            :key="tab.id"
            class="tab"
            :class="{ on: tab.id === state.activeTabId }"
            @click="state.activeTabId = tab.id"
          >
            {{ tab.title }}<span v-if="tab.dirty" style="color: var(--warn)">•</span>
            <span class="x" @click.stop="closeTab(tab.id)">×</span>
          </div>
        </div>
        <button class="btn ghost sm" title="新建查询" @click="newTab()"><Icon name="plus" :size="14" /></button>
        <div class="right">
          <button class="btn sm" @click="formatSql"><Icon name="wand" :size="14" />格式化</button>
          <button class="btn sm" @click="doPrecheck"><Icon name="shield" :size="14" />预检</button>
          <button class="btn sm" @click="loadFromLibrary"><Icon name="folder" :size="14" />SQL 库</button>
          <button class="btn sm" @click="openSave"><Icon name="down" :size="14" />保存</button>
          <span class="kbd">F5</span>
          <button
            v-if="!running"
            class="btn primary sm"
            :disabled="!canRun"
            title="执行整个编辑器（F5）；选中片段时只跑选中部分"
            @click="startRun()"
          >
            <Icon name="play" :size="14" />运行
          </button>
          <button v-else class="btn stop sm" @click="stopRun"><Icon name="stop" :size="14" />终止</button>
        </div>
      </div>
      <SqlEditor
        ref="editorRef"
        v-model="sql"
        :busy="running"
        :placeholder="'在此输入 ODPS SQL，Ctrl+Enter 或 F5 执行；选中片段时只执行选中部分；多条语句时左侧的按钮可单条执行'"
        @run="startRun"
        @run-statement="startRun"
      />
    </div>

    <div class="result-card">
      <div class="res-tabs">
        <div
          v-for="(s, i) in sets"
          :key="i"
          class="tab"
          :class="{ on: !showMessages && activeSet === i }"
          @click="pickSet(i)"
        >
          {{ s.title || `结果集 ${i + 1}` }} <span class="pill">{{ s.rowCount }} 行</span>
        </div>
        <div v-if="run" class="tab" :class="{ on: showMessages }" @click="showMessageTab">
          消息 <span v-if="run.error" class="pill" style="color: var(--bad)">1</span>
        </div>
      </div>

      <div v-if="running" class="loading">
        <span class="spin" />
        <div>{{ run?.stage || '正在执行' }} · {{ run?.progress }}%</div>
        <div class="prog" style="width: 220px"><i :style="{ width: (run?.progress || 0) + '%' }" /></div>
        <div class="faint" style="font-size: 11px">{{ run?.instanceId || '提交中…' }}</div>
      </div>

      <template v-else-if="showMessages && run">
        <div class="table-wrap" style="padding: 12px; display: flex; flex-direction: column; gap: 8px">
          <div class="kv"><span>状态</span><span>{{ run.status }}</span></div>
          <div class="kv"><span>Instance</span><span>{{ run.instanceId || '—' }}</span></div>
          <div class="kv"><span>耗时</span><span>{{ fmtDuration(run.durationMs) }}</span></div>
          <div class="kv"><span>说明</span><span>{{ run.message || '—' }}</span></div>
          <div v-if="run.error" class="err-box">{{ run.error }}</div>
        </div>
      </template>

      <template v-else-if="currentSet">
        <ResultTable
          :columns="currentSet.columns"
          :rows="currentSet.rows"
          :total="currentSet.total"
          :truncated="currentSet.truncated"
        />
      </template>

      <div v-else-if="loadingRows" class="loading"><span class="spin" />正在读取结果…</div>

      <div v-else-if="run && run.status === 'failed'" class="err-box">{{ run.error || '执行失败' }}</div>

      <div v-else class="empty" style="flex: 1">
        <div class="big">⌘</div>
        <div>{{ run ? '该语句没有返回结果集' : '运行 SQL 查看结果' }}</div>
        <div class="faint" style="font-size: 11px">支持多结果集、列排序、结果筛选与四种格式导出</div>
      </div>

      <div class="res-foot">
        <span :class="footStatus.cls">● {{ footStatus.text }}</span>
        <span>{{ footStatus.detail }}</span>
        <span
          v-if="run?.autoLimit"
          class="pill"
          :title="`该查询没写 LIMIT，已按设置自动追加 LIMIT ${run.autoLimit}（设置 > 查询与历史 可改）`"
        >已自动 LIMIT {{ run.autoLimit }}</span>
        <a v-if="run?.instanceId" @click="openLogview">
          <Icon name="extern" :size="12" />Logview
        </a>
        <div class="right">
          <button class="btn ghost sm" :disabled="!currentSet" @click="copyResult"><Icon name="copy" :size="13" />复制</button>
          <div class="dropdown">
            <button class="btn sm" :disabled="!sets.length" @click.stop="exportOpen = !exportOpen">
              导出 ▾
            </button>
            <div v-if="exportOpen" class="menu up">
              <button @click="doExport('xlsx')"><span class="mi xls">X</span>Excel 工作簿<small>.xlsx</small></button>
              <button @click="doExport('json')"><span class="mi json">{ }</span>JSON 数据<small>.json</small></button>
              <button @click="doExport('csv')"><span class="mi csv">C</span>CSV 表格<small>.csv</small></button>
              <button @click="doExport('txt')"><span class="mi txt">T</span>纯文本<small>.txt</small></button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <Modal v-if="precheckOpen && precheck" title="执行前预检" @close="precheckOpen = false">
      <div class="row" style="gap: 10px">
        <span class="st" :class="precheck.ok ? 'ok' : 'err'">{{ precheck.ok ? '可执行' : '存在阻断项' }}</span>
        <span class="dim" style="font-size: 11.5px">{{ precheck.summary }}</span>
      </div>
      <div v-if="precheck.scannedParts" class="row" style="gap: 18px; font-size: 11.5px">
        <span class="dim">预计扫描分区：<b>{{ precheck.scannedParts }}</b></span>
        <span class="dim">数据量：<b>{{ precheck.estimatedMb.toFixed(0) }} MB</b></span>
        <span class="dim">费用：<b>约 {{ precheck.estimatedCost.toFixed(2) }} 元</b></span>
      </div>
      <div v-if="precheck.issues.length" style="display: flex; flex-direction: column; gap: 8px">
        <div v-for="(is, i) in precheck.issues" :key="i" class="issue" :class="is.level">
          <span class="lv">{{ is.level.toUpperCase() }}</span>
          <div><b>{{ is.title }}</b><span>{{ is.hint }}</span></div>
        </div>
      </div>
      <div v-else class="empty" style="padding: 16px">没有发现问题</div>
      <template #footer>
        <button class="btn sm" @click="precheckOpen = false">关闭</button>
        <button class="btn primary sm" :disabled="running" @click="runAnyway">仍要执行</button>
      </template>
    </Modal>

    <Modal v-if="saveOpen" title="保存 SQL 到库" @close="saveOpen = false">
      <div class="field">
        <label>文件名</label>
        <input v-model="saveForm.name" class="input" placeholder="订单日报.sql" />
      </div>
      <div class="field-grid">
        <div class="field">
          <label>目录</label>
          <DropSelect v-model="saveForm.folder" :options="folderOptions" block placeholder="未分类" />
        </div>
        <div class="field">
          <label>说明</label>
          <input v-model="saveForm.desc" class="input" placeholder="用途备注" />
        </div>
      </div>
      <template #footer>
        <button class="btn sm" @click="saveOpen = false">取消</button>
        <button class="btn primary sm" @click="doSave">保存</button>
      </template>
    </Modal>
  </section>
</template>
