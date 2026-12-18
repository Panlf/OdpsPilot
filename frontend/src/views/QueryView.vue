<script setup lang="ts">
import { computed, nextTick, onActivated, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import DropSelect from '../components/DropSelect.vue'
import Icon from '../components/Icon.vue'
import Modal from '../components/Modal.vue'
import ResultTable from '../components/ResultTable.vue'
import SqlEditor from '../components/SqlEditor.vue'
import StageChain from '../components/StageChain.vue'
import { api } from '../lib/api'
import { activeConn, activeTab, closeTab, newTab, refreshSQLFiles, state, switchPage, updateTabSql } from '../lib/store'
import { copyText, errText, fmtDuration, toast } from '../lib/util'
import type { Column, PrecheckResult, RunState, StageInfo } from '../types'

interface LoadedSet {
  columns: Column[]
  rows: string[][]
  total: number
  truncated: boolean
}

// 一次执行 = 一个结果面板。新查询追加面板，不再覆盖上一次的结果，
// 关闭哪一个由用户自己决定（后端 runs 管理器按 runId 保留结果，前端只管展示）。
interface Panel {
  id: string
  no: number
  connName: string
  sqlText: string
  createdAt: number
  activeSet: number
  showMessages: boolean
  loading: boolean
  loaded: Record<number, LoadedSet>
  // 运行中的执行阶段快照（执行链路图数据），由 poll 定时刷新
  stages: StageInfo[]
}

// 界面同时保留的结果面板上限。后端 Manager 的 maxRuns 是 40，但它会按需裁剪，
// 且关掉面板时前端会调 DropRun 立刻释放，所以这里的上限只约束「同时看几个结果」。
const MAX_PANELS = 10

const panels = ref<Panel[]>([])
const activePanelId = ref('')
// 结果面板条会横向滚动：面板多了以后右侧的 chip 会被裁到容器外，
// 必须能把当前面板滚进视野，否则它的 × 点在容器外，会落到「清空」按钮上。
const runsScrollRef = ref<HTMLElement | null>(null)

function scrollChipIntoView(id: string) {
  void nextTick(() => {
    const box = runsScrollRef.value
    if (!box || box.scrollWidth <= box.clientWidth) return
    const el = box.querySelector<HTMLElement>(`[data-chip="${id}"]`)
    if (!el) return
    const pad = 6
    const left = el.offsetLeft - pad
    const right = el.offsetLeft + el.offsetWidth + pad
    if (left < box.scrollLeft) box.scrollTo({ left, behavior: 'smooth' })
    else if (right > box.scrollLeft + box.clientWidth) box.scrollTo({ left: right - box.clientWidth, behavior: 'smooth' })
  })
}

// 溢出的 chip 没法用纵向滚轮滚到（滚动条被隐藏），这里把滚轮映射成横向滚动
function onRunsWheel(e: WheelEvent) {
  const box = runsScrollRef.value
  if (!box || box.scrollWidth <= box.clientWidth) return
  if (Math.abs(e.deltaY) > Math.abs(e.deltaX)) {
    box.scrollLeft += e.deltaY
    e.preventDefault()
  }
}

// 编号跟着现有面板走：取最大编号 +1，面板全关掉后重新从 #1 开始
function nextPanelNo(): number {
  return panels.value.reduce((max, p) => (p.no > max ? p.no : max), 0) + 1
}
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

const activePanel = computed<Panel | undefined>(() => panels.value.find((p) => p.id === activePanelId.value))
const run = computed<RunState | undefined>(() => (activePanel.value ? state.runs[activePanel.value.id] : undefined))
const sets = computed(() => run.value?.resultSets ?? [])
const activeSet = computed(() => activePanel.value?.activeSet ?? 0)
const showMessages = computed(() => activePanel.value?.showMessages ?? false)
const loadingRows = computed(() => activePanel.value?.loading ?? false)
const currentSet = computed<LoadedSet | undefined>(() => activePanel.value?.loaded[activeSet.value])
// 当前面板是否在跑：只决定「终止」按钮显示与否
const activeRunning = computed(() => run.value?.status === 'running')
// 有任意面板在跑时，编辑器上方给一条轻提示，但不再阻止新作业提交
const runningPanels = computed(() => panels.value.filter((p) => state.runs[p.id]?.status === 'running').length)
const canRun = computed(() => Boolean(activeConn.value) && sql.value.trim().length > 0)
// 正在提交（RunSQL 还没返回）：只防重复点击，不影响其他面板继续跑
const submitting = ref(false)

// 编辑区与结果区之间可拖动分隔：只调整页面内部两块的高度，窗口尺寸不变。
// 拖动期间直接改 DOM 上的 CSS 变量，不走响应式 —— 结果表格可能有几千行，
// 每次 pointermove 触发组件重渲染会掉帧。
const SPLIT_KEY = 'odpspilot.querySplitRatio'
const SPLIT_DEFAULT = 0.42
const SPLIT_MIN_EDITOR = 120
// 结果区高度下限：要能放下 面板条 + tab + 工具条 + 底栏 + 一条滚动条 + 一行数据。
// 之前给 150px，实际只剩 7px 给表格，横向滚动条被压得几乎按不到（表现为拖不动、只能点一下翻页）
const SPLIT_MIN_RESULT = 205
const pageRef = ref<HTMLElement | null>(null)
const splitRatio = ref(SPLIT_DEFAULT)

function applySplit(ratio: number) {
  pageRef.value?.style.setProperty('--editor-basis', (ratio * 100).toFixed(2) + '%')
}

function ratioBounds(total: number) {
  const min = SPLIT_MIN_EDITOR / total
  const max = 1 - SPLIT_MIN_RESULT / total
  return { lo: Math.min(min, max), hi: Math.max(min, max) }
}

function clampRatio(ratio: number): number {
  const total = pageRef.value?.clientHeight ?? 0
  if (total <= 0) return ratio
  const { lo, hi } = ratioBounds(total)
  return Math.min(Math.max(ratio, lo), hi)
}

let dragY = 0
let dragRatio = 0
let dragCur = SPLIT_DEFAULT
let dragging = false

function onSplitDown(e: PointerEvent) {
  if (e.button !== 0) return
  dragging = true
  dragY = e.clientY
  dragRatio = splitRatio.value
  dragCur = dragRatio
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
  document.body.classList.add('row-resizing')
}

function onSplitMove(e: PointerEvent) {
  if (!dragging) return
  const total = pageRef.value?.clientHeight ?? 0
  if (total <= 0) return
  const { lo, hi } = ratioBounds(total)
  dragCur = Math.min(Math.max(dragRatio + (e.clientY - dragY) / total, lo), hi)
  applySplit(dragCur)
}

function onSplitUp(e: PointerEvent) {
  if (!dragging) return
  dragging = false
  const el = e.currentTarget as HTMLElement
  if (el.hasPointerCapture?.(e.pointerId)) el.releasePointerCapture(e.pointerId)
  document.body.classList.remove('row-resizing')
  splitRatio.value = dragCur
  try { localStorage.setItem(SPLIT_KEY, dragCur.toFixed(4)) } catch { /* 忽略隐私模式 */ }
}

function resetSplit() {
  splitRatio.value = SPLIT_DEFAULT
  dragCur = SPLIT_DEFAULT
  applySplit(SPLIT_DEFAULT)
  // 不做 toast：高度变化本身就是反馈，弹窗会正好盖住刚点的「复制 / 导出」
  try { localStorage.removeItem(SPLIT_KEY) } catch { /* ignore */ }
}

function loadSplit() {
  let v = SPLIT_DEFAULT
  try {
    const raw = Number(localStorage.getItem(SPLIT_KEY))
    if (Number.isFinite(raw) && raw > 0.05 && raw < 0.95) v = raw
  } catch { /* ignore */ }
  splitRatio.value = v
  dragCur = v
  applySplit(clampRatio(v))
}

// 窗口变矮时，已保存的比例可能把结果区压没，这里按边界纠正一次。
// resize 事件可能比 WebView 完成重排早一帧，那时 clientHeight 还是旧值，
// 算出来的比例也是错的；放进 rAF，读到的就是稳定后的布局。
let resizeRaf = 0
function onWindowResize() {
  cancelAnimationFrame(resizeRaf)
  resizeRaf = requestAnimationFrame(() => {
    const v = clampRatio(splitRatio.value)
    splitRatio.value = v
    dragCur = v
    applySplit(v)
    // 改完编辑区高度后容器的滚动位置会被钳制，让高亮层重新对齐输入层
    editorRef.value?.syncScroll()
  })
}

function statusText(s?: string) {
  if (s === 'success') return '成功'
  if (s === 'failed') return '失败'
  if (s === 'cancelled') return '已取消'
  if (s === 'running') return '执行中'
  return s || '—'
}

const footStatus = computed(() => {
  const r = run.value
  if (!r) return { cls: '', text: '就绪', detail: 'Ctrl+Enter 或 F5 执行' }
  if (r.status === 'running') return { cls: 'warn', text: `执行中 ${r.progress}%`, detail: r.stage || '运行中' }
  if (r.status === 'failed') return { cls: 'bad', text: '执行失败', detail: fmtDuration(r.durationMs) }
  if (r.status === 'cancelled') return { cls: 'warn', text: '已取消', detail: fmtDuration(r.durationMs) }
  // DDL / DML 没有结果集时，别写「0 个结果集 · 共 0 行」，容易被读成没查到数据
  if (!r.resultSets.length) return { cls: 'ok', text: '执行成功', detail: `该语句不返回结果集 · ${fmtDuration(r.durationMs)}` }
  const total = r.resultSets.reduce((s, x) => s + x.rowCount, 0)
  return { cls: 'ok', text: '执行成功', detail: `${r.resultSets.length} 个结果集 · 共 ${total} 行 · ${fmtDuration(r.durationMs)}` }
})

function sleep(ms: number) {
  return new Promise<void>((resolve) => {
    window.setTimeout(resolve, ms)
  })
}

// 面板时间：当天只显示时分秒，跨天的补上「月-日」，
// 否则隔夜回看结果集时，两个 09:12:03 分不清是哪天跑的。
function clockOf(ts: number): string {
  const d = new Date(ts)
  const now = new Date()
  const sameDay =
    d.getFullYear() === now.getFullYear() && d.getMonth() === now.getMonth() && d.getDate() === now.getDate()
  const hms = d.toTimeString().slice(0, 8)
  if (sameDay) return hms
  const md = `${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
  return `${md} ${hms.slice(0, 5)}`
}

// 状态点颜色：执行中闪烁，失败红、取消黄、完成绿
function dotCls(p: Panel): string {
  const s = state.runs[p.id]?.status
  if (s === 'running') return 'run'
  if (s === 'failed') return 'bad'
  if (s === 'cancelled') return 'warn'
  return 'ok'
}

// text / no 由编辑器的「单条执行」按钮或选中片段执行传入，缺省则跑整个编辑器
// 允许并行：每提交一次就多一个独立面板，后端按 runId 各跑各的，互不影响
async function startRun(text?: string, no?: number) {
  if (submitting.value) return
  const conn = activeConn.value
  if (!conn) {
    toast('请先在连接管理中添加并选择连接', 'warn')
    return
  }
  const stmt = (typeof text === 'string' && text.trim()) ? text.trim() : sql.value
  if (!stmt.trim()) return
  // 先判上限再提交，避免后端已经跑起来却因界面满员拿不到结果
  if (panels.value.length >= MAX_PANELS) {
    toast(`结果面板最多保留 ${MAX_PANELS} 个，先关掉不用的再执行`, 'warn')
    return
  }
  submitting.value = true
  let id = ''
  try {
    id = await api.runSQL(conn.id, stmt)
  } catch (e) {
    toast(errText(e), 'err')
    return
  } finally {
    submitting.value = false
  }
  const panel: Panel = {
    id, no: nextPanelNo(), connName: conn.name, sqlText: stmt, createdAt: Date.now(),
    activeSet: 0, showMessages: false, loading: false, loaded: {}, stages: [],
  }
  panels.value.push(panel)
  activePanelId.value = id
  exportOpen.value = false
  scrollChipIntoView(id)
  state.runs[id] = {
    runId: id, connId: conn.id, connName: conn.name, project: conn.project, instanceId: '',
    sql: stmt, status: 'running', progress: 1, stage: '提交作业', message: '', startedAt: '',
    durationMs: 0, resultSets: [], affectedRows: 0, logview: '', error: '',
  }
  if (no) toast(`已提交第 ${no} 条语句`, 'info', 1800)
  void poll(id)
}

// 运行中的执行阶段查询单独节流、不阻塞主状态轮询；并发请求用 Set 挡住。
const STAGE_POLL_MS = 2000
const stagePolling = new Set<string>()

async function refreshStages(id: string) {
  if (stagePolling.has(id)) return
  stagePolling.add(id)
  try {
    const stages = await api.getRunStages(id)
    const p = panels.value.find((x) => x.id === id)
    if (p) p.stages = Array.isArray(stages) ? stages : []
  } catch {
    // 阶段接口偶发超时就保留上一份快照，下一轮再试，不打断主状态轮询
  } finally {
    stagePolling.delete(id)
  }
}

async function poll(id: string) {
  const deadline = Date.now() + 30 * 60 * 1000
  let lastStageAt = 0
  while (!disposed && Date.now() < deadline) {
    await sleep(600)
    // 面板被用户关掉后就不再轮询，避免把已删除的记录写回来
    const panel = panels.value.find((p) => p.id === id)
    if (!panel) return
    try {
      const st = await api.getRun(id)
      // 请求发出后用户可能刚好删掉了这个面板，这里再确认一次，别把记录写回来
      if (!panels.value.some((p) => p.id === id)) return
      state.runs[id] = st
      // 有 instanceId 后每 2 秒拉一次执行阶段（执行链路图）
      if (st.status === 'running' && st.instanceId && Date.now() - lastStageAt >= STAGE_POLL_MS - 200) {
        lastStageAt = Date.now()
        void refreshStages(id)
      }
      if (st.status !== 'running') {
        if (activePanelId.value === id && st.resultSets.length > 0) await loadSet(panel, 0)
        return
      }
    } catch (e) {
      // 单个面板出错不打断其他面板的轮询，但要把原因说出来：
      // 只把状态改成 failed，用户只会看到「执行失败」却不知道发生了什么。
      const cur = state.runs[id]
      const why = errText(e)
      if (cur) {
        cur.status = 'failed'
        cur.error = why
      }
      toast(`读取执行状态失败：${why}`, 'err', 5000)
      return
    }
  }
}

async function loadSet(p: Panel, idx: number) {
  const limit = Math.min(state.settings.maxDisplayRows || 5000, 5000)
  p.loading = true
  try {
    const page = await api.getResultPage(p.id, idx, 0, limit)
    const meta = state.runs[p.id]?.resultSets[idx]
    p.loaded[idx] = {
      columns: page.columns,
      rows: page.rows,
      total: page.total,
      truncated: Boolean(meta?.truncated),
    }
  } catch (e) {
    toast(errText(e), 'err')
  } finally {
    p.loading = false
  }
}

// 切面板时按需加载：后台跑完但没被选中的面板，第一次点开才拉结果
async function activate(id: string) {
  scrollChipIntoView(id)
  if (activePanelId.value === id) return
  activePanelId.value = id
  exportOpen.value = false
  const p = panels.value.find((x) => x.id === id)
  if (!p) return
  const st = state.runs[id]
  if (st && st.status !== 'running' && st.resultSets.length > 0 && !p.loaded[0]) {
    if (p.activeSet !== 0) p.activeSet = 0
    await loadSet(p, 0)
  }
}

async function pickSet(idx: number) {
  const p = activePanel.value
  if (!p) return
  p.showMessages = false
  p.activeSet = idx
  if (!p.loaded[idx]) await loadSet(p, idx)
}

function showMessageTab() {
  if (activePanel.value) activePanel.value.showMessages = true
}

// 关掉单个结果面板：先摘界面再通知后端丢弃，保证点一下就消失。
// 之前是先 await cancelRun 再 splice，只要那次调用慢一点（正在跑的长作业、
// 网络卡）按钮就像死了一样，这次把顺序反过来。
let lastDropAt = 0
function deletePanel(id: string) {
  // × 走 pointerdown 按下即删（click 要按下与抬起落在同一元素上，轮询重排版时会丢）。
  // 代价是「以为没删掉、再点一下」时会连点：第一下删完面板左移，第二下就落到
  // 相邻 chip 的 × 上，一次误删两个。用一个很短的时间窗把连点吞掉。
  const now = Date.now()
  if (now - lastDropAt < 260) return
  const idx = panels.value.findIndex((p) => p.id === id)
  if (idx < 0) return
  lastDropAt = now
  panels.value.splice(idx, 1)
  delete state.runs[id]
  if (activePanelId.value === id) {
    activePanelId.value = panels.value[Math.min(idx, panels.value.length - 1)]?.id ?? ''
    if (activePanelId.value) scrollChipIntoView(activePanelId.value)
  }
  if (panels.value.length === 0) exportOpen.value = false
  // 后端丢弃这条执行记录：跑着的会先被取消，否则结果行会一直留在内存里
  void api.dropRun(id).catch(() => undefined)
}

function clearPanels() {
  if (!panels.value.length) return
  const ids = panels.value.map((p) => p.id)
  for (const id of ids) delete state.runs[id]
  panels.value = []
  activePanelId.value = ''
  exportOpen.value = false
  for (const id of ids) void api.dropRun(id).catch(() => undefined)
  toast('已清空结果面板', 'ok', 1600)
}

async function stopRun() {
  const id = activePanel.value?.id
  if (!id) return
  try {
    await api.cancelRun(id)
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
  const tab = activeTab.value
  if (!tab) return
  // 已经存过库里的，预填原来的文件名 / 目录 / 说明，避免「保存」变成把文件改名搬家
  const meta = tab.fileId ? state.files.find((f) => f.id === tab.fileId) : undefined
  saveForm.name = meta?.name || (tab.title.endsWith('.sql') ? tab.title : `${tab.title || '未命名查询'}.sql`)
  saveForm.folder = meta?.folder || state.folders[0] || '未分类'
  saveForm.desc = meta?.desc || ''
  saveOpen.value = true
}

// 真正落盘的动作，doSave（弹窗确认后）与 quickSave（Ctrl+S 快速保存）共用
async function persistFile(payload: { id: string; name: string; folder: string; desc: string }) {
  try {
    const saved = await api.saveSQLFile({
      id: payload.id,
      name: payload.name,
      folder: payload.folder,
      desc: payload.desc,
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
    return saved
  } catch (e) {
    toast(errText(e), 'err')
    return null
  }
}

async function doSave() {
  if (!saveForm.name.trim()) {
    toast('文件名不能为空', 'warn')
    return
  }
  const saved = await persistFile({
    id: activeTab.value?.fileId || '',
    name: saveForm.name,
    folder: saveForm.folder,
    desc: saveForm.desc,
  })
  if (!saved) return
  saveOpen.value = false
  toast(`已保存：${saved.name}`, 'ok')
}

// Ctrl+S：保存过（tab 上挂着 fileId 且文件还在库里）就直接覆盖原文件，
// 没保存过则打开「保存 SQL 到库」的弹窗让用户补文件名与目录。
async function quickSave() {
  if (saveOpen.value) return
  const tab = activeTab.value
  if (!tab) return
  if (!tab.fileId) {
    openSave()
    return
  }
  const meta = state.files.find((f) => f.id === tab.fileId)
  if (!meta) {
    // 原文件已被删除，目录与说明没处可查，回到弹窗重新确认
    openSave()
    return
  }
  if (!tab.dirty) {
    toast(`《${meta.name}》没有改动`, 'info', 1400)
    return
  }
  const saved = await persistFile({ id: meta.id, name: meta.name, folder: meta.folder, desc: meta.desc })
  if (saved) toast(`已保存：${saved.name}`, 'ok', 1600)
}

function onSaveKey(e: KeyboardEvent) {
  if (state.page !== 'query') return
  if (!(e.ctrlKey || e.metaKey) || e.key.toLowerCase() !== 's') return
  e.preventDefault()
  void quickSave()
}

async function doExport(fmt: string) {
  exportOpen.value = false
  const p = activePanel.value
  if (!p || !sets.value.length) {
    toast('还没有可导出的结果集', 'warn')
    return
  }
  try {
    const path = await api.exportResult(p.id, p.activeSet, fmt)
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
  // Ctrl+S 挂在 document 上：焦点在编辑器、在结果表格、在页面任意处都能保存
  document.addEventListener('keydown', onSaveKey)
  window.addEventListener('resize', onWindowResize)
  // 等首帧布局完成再算比例，此时容器才有真实高度
  void nextTick(loadSplit)
  editorRef.value?.focus()
})

// 从别的页面切回来时窗口可能已经最大化/还原过，容器高度变了，再纠正一次
onActivated(onWindowResize)

onBeforeUnmount(() => {
  disposed = true
  cancelAnimationFrame(resizeRaf)
  document.removeEventListener('click', onDocClick)
  document.removeEventListener('keydown', onSaveKey)
  window.removeEventListener('resize', onWindowResize)
})

</script>

<template>
  <section ref="pageRef" class="view on query-page">
    <div class="editor-card" style="flex: 0 0 var(--editor-basis, 42%)">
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
          <button class="btn sm" title="保存到 SQL 库；Ctrl+S 快速保存（已保存过的直接覆盖原文件）" @click="openSave"><Icon name="down" :size="14" />保存</button>
          <span class="kbd">F5</span>
          <button v-if="activeRunning" class="btn stop sm" title="终止当前面板的作业" @click="stopRun">
            <Icon name="stop" :size="14" />终止
          </button>
          <button
            class="btn primary sm"
            :disabled="!canRun || submitting"
            :title="'执行整个编辑器（F5）；选中片段时只跑选中部分。可同时运行多个作业，每次单独占用一个结果面板'"
            @click="startRun()"
          >
            <Icon name="play" :size="14" />{{ submitting ? '提交中…' : '运行' }}
          </button>
        </div>
      </div>
      <SqlEditor
        ref="editorRef"
        v-model="sql"
        :placeholder="'在此输入 ODPS SQL，Ctrl+Enter 或 F5 执行；选中片段时只执行选中部分；多条语句时左侧的按钮可单条执行。支持同时运行多个作业，每次执行单独占一个结果面板'"
        @run="startRun"
        @run-statement="startRun"
      />
    </div>

    <!-- 上下拖动调整编辑区与结果区高度；双击分隔条或点结果区底部「默认高度」恢复 -->
    <div
      class="split-bar"
      title="拖动调整编辑区与结果区高度（双击恢复默认）"
      @pointerdown="onSplitDown"
      @pointermove="onSplitMove"
      @pointerup="onSplitUp"
      @pointercancel="onSplitUp"
      @dblclick="resetSplit"
    >
      <span class="grip" />
    </div>

    <div class="result-card">
      <!-- 结果面板条：每次执行保留一格，新查询追加而不是覆盖 -->
      <div v-if="panels.length" class="res-runs">
        <div ref="runsScrollRef" class="runs-scroll" @wheel="onRunsWheel">
          <div
            v-for="p in panels"
            :key="p.id"
            :data-chip="p.id"
            class="run-chip"
            :class="{ on: p.id === activePanelId }"
            :title="`#${p.no} · ${p.connName} · ${clockOf(p.createdAt)}\n\n${p.sqlText}`"
            @click="activate(p.id)"
          >
            <span class="dot" :class="dotCls(p)" />
            <span class="no">#{{ p.no }}</span>
            <span class="tm">{{ clockOf(p.createdAt) }}</span>
            <!-- 按下即删：click 要求按下与抬起落在同一元素上，轮询频繁重渲染时
                 抬起前 chip 若被重新排版，click 就不会派发，表现为「点几下才删得掉」 -->
            <span class="x" title="关闭这个结果" @pointerdown.stop="deletePanel(p.id)" @click.stop="deletePanel(p.id)">×</span>
          </div>
        </div>
        <span v-if="runningPanels" class="run-count" :title="`当前有 ${runningPanels} 个作业在执行`">
          <span class="spin sm" />{{ runningPanels }} 个执行中
        </span>
        <button class="btn ghost sm" title="关闭全部结果面板（运行中的作业会被终止）" @click="clearPanels">清空</button>
      </div>

      <!-- 运行中隐藏这行标签：此时还没有结果集，只剩一个「执行详情」空标签，
           和下面的「执行阶段」标题重复，还会把链路图往下挤一行 -->
      <div v-if="panels.length && !activeRunning" class="res-tabs">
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
          {{ sets.length ? '消息' : '执行详情' }} <span v-if="run.error" class="pill" style="color: var(--bad)">1</span>
        </div>
      </div>

      <!-- 运行中：中间是执行阶段链路图（定时刷新），进度条挪到结果区左下角 -->
      <div v-if="activeRunning" class="run-view">
        <div class="rv-head">
          <span class="rv-title"><span class="live-dot" />执行阶段</span>
          <span class="rv-legend">
            <span class="lg k-m"><i />Map</span>
            <span class="lg k-r"><i />Reduce</span>
            <span class="lg k-j"><i />Join</span>
          </span>
          <span class="rv-sync"><span class="spin sm" />每 2 秒刷新</span>
        </div>
        <StageChain v-if="activePanel?.stages.length" :stages="activePanel.stages" />
        <div v-else class="rv-wait">
          <span class="spin" />
          <div>{{ run?.instanceId ? '正在读取执行阶段…' : '正在提交作业…' }}</div>
          <div class="faint" style="font-size: 11px">{{ run?.stage || '提交作业' }} · {{ run?.progress || 0 }}%</div>
        </div>
        <!-- 实例 ID 弱化放在右下角：需要复制时 hover 有完整 title，不抢视觉 -->
        <span v-if="run?.instanceId" class="rv-inst" :title="run.instanceId">{{ run.instanceId }}</span>
      </div>

      <template v-else-if="showMessages && run">
        <div class="table-wrap" style="padding: 12px; display: flex; flex-direction: column; gap: 8px">
          <div class="kv"><span>状态</span><span>{{ statusText(run.status) }}</span></div>
          <div class="kv"><span>Instance</span><span>{{ run.instanceId || '—' }}</span></div>
          <div class="kv"><span>耗时</span><span>{{ fmtDuration(run.durationMs) }}</span></div>
          <div class="kv"><span>说明</span><span>{{ run.message || '—' }}</span></div>
          <div v-if="run.error" class="err-box">{{ run.error }}</div>
        </div>
      </template>

      <template v-else-if="currentSet">
        <ResultTable
          :key="`${activePanelId}:${activeSet}`"
          :columns="currentSet.columns"
          :rows="currentSet.rows"
          :total="currentSet.total"
          :truncated="currentSet.truncated"
        />
      </template>

      <div v-else-if="loadingRows" class="loading"><span class="spin" />正在读取结果…</div>

      <div v-else-if="run && run.status === 'failed'" class="err-box">{{ run.error || '执行失败' }}</div>

      <!-- DDL / DML（TRUNCATE、INSERT、DROP 等）不返回结果集：显示执行成功，而不是「没有返回结果集」 -->
      <div v-else-if="run && run.status === 'success'" class="empty" style="flex: 1">
        <div class="big ok">✓</div>
        <div class="ok-title">执行成功</div>
        <div class="faint" style="font-size: 11px">
          该语句不返回结果集（DDL / DML，如 TRUNCATE、INSERT、DROP）{{ run.instanceId ? ` · ${run.instanceId}` : '' }}
        </div>
      </div>

      <div v-else-if="run && run.status === 'cancelled'" class="empty" style="flex: 1">
        <div class="big">⊘</div>
        <div>执行已取消</div>
        <div class="faint" style="font-size: 11px">作业未跑完，没有结果集</div>
      </div>

      <div v-else class="empty" style="flex: 1">
        <div class="big">⌘</div>
        <div>运行 SQL 查看结果</div>
        <div class="faint" style="font-size: 11px">每次执行单独保留一个结果面板，可自行关闭；支持多结果集、列排序、结果筛选与四种格式导出</div>
      </div>

      <div class="res-foot">
        <!-- 运行中：进度条固定在左下角（替代原来居中加载块里的进度条） -->
        <div v-if="activeRunning" class="run-progress" :title="`${run?.stage || '执行中'} · ${run?.progress || 0}%`">
          <span class="spin sm" />
          <span class="rp-stage">{{ run?.stage || '执行中' }}</span>
          <div class="prog rp-bar"><i :style="{ width: Math.max(0, Math.min(100, run?.progress || 0)) + '%' }" /></div>
          <span class="rp-pct">{{ run?.progress || 0 }}%</span>
        </div>
        <template v-else>
          <span :class="footStatus.cls">● {{ footStatus.text }}</span>
          <span>{{ footStatus.detail }}</span>
        </template>
        <span
          v-if="run?.autoLimit"
          class="pill"
          :title="`该查询没写 LIMIT，已按设置自动追加 LIMIT ${run.autoLimit}（设置 > 查询与历史 可改）`"
        >已自动 LIMIT {{ run.autoLimit }}</span>
        <a v-if="run?.instanceId" @click="openLogview">
          <Icon name="extern" :size="12" />Logview
        </a>
        <div class="right">
          <button
            class="btn ghost sm"
            title="恢复默认高度（编辑区占 42%），也可以双击中间的分隔条"
            @click="resetSplit"
          ><Icon name="refresh" :size="13" />默认高度</button>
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
        <button class="btn primary sm" @click="runAnyway">仍要执行</button>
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
