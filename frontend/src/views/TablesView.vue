<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import Icon from '../components/Icon.vue'
import ImportModal from './ImportModal.vue'
import { api, onEvent } from '../lib/api'
import { activeConn, openInEditor, refreshFavorites, state } from '../lib/store'
import { copyText, errText, fmtBytes, fmtCompact, fmtNumber, fmtTime, toast } from '../lib/util'
import type { ResultPage, TableDetail, TableGrants, TableInfo } from '../types'

const PAGE = 200

type Tab = 'fields' | 'preview' | 'partitions' | 'grants' | 'view'

const allTables = ref<TableInfo[]>([])
const keyword = ref('')
const loading = ref(false)
const refreshing = ref(false)
const error = ref('')
const selected = ref('')
const detail = ref<TableDetail | null>(null)
const detailLoading = ref(false)
const preview = ref<ResultPage | null>(null)
const previewLoading = ref(false)
const tab = ref<Tab>('fields')
const grants = ref<TableGrants | null>(null)
const grantsLoading = ref(false)
const importOpen = ref(false)
const visibleCount = ref(PAGE)
const meta = ref({ fetchedAt: '', fromCache: false, ageSec: 0, total: 0, warning: '' })

const favorites = computed(() => new Set(state.favorites))

// 本地过滤：表多的时候每次输入都打一次远程会卡，缓存全量后本地筛更快
const filtered = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  if (!kw) return allTables.value
  return allTables.value.filter(
    (t) => t.name.toLowerCase().includes(kw) || (t.comment || '').toLowerCase().includes(kw),
  )
})
const visible = computed(() => filtered.value.slice(0, visibleCount.value))
const favTables = computed(() => allTables.value.filter((t) => favorites.value.has(t.name)))
const hasMore = computed(() => visibleCount.value < filtered.value.length)

// 后端可能返回 null 切片，这里统一兜底：模板里直接读 .length 抛错会导致整页空白
const columns = computed(() => detail.value?.columns || [])
const partitions = computed(() => detail.value?.partitions || [])
const previewColumns = computed(() => preview.value?.columns || [])
const previewRows = computed(() => preview.value?.rows || [])

const cacheText = computed(() => {
  if (!meta.value.fetchedAt) return ''
  return meta.value.fromCache
    ? `缓存于 ${fmtTime(meta.value.fetchedAt)}（${ageText(meta.value.ageSec)}）`
    : `刚刚刷新 ${fmtTime(meta.value.fetchedAt)}`
})

const detailMeta = computed(() => {
  const d = detail.value
  if (!d) return ''
  const parts = [
    `项目 ${d.project || activeConn.value?.project || ''}`,
    d.type || '',
    d.lifecycle ? `生命周期 ${d.lifecycle} 天` : '无生命周期',
  ]
  return parts.filter(Boolean).join(' · ')
})

// 表属性：文件数/字节数/时间这类信息以前一个都没有，统一放成网格
const attrs = computed(() => {
  const d = detail.value
  if (!d) return []
  return [
    { k: '文件数', v: d.fileNum ? fmtNumber(d.fileNum) : '—', mono: true },
    { k: '存储大小', v: d.size ? fmtBytes(d.size) : '0 B', mono: false },
    { k: '物理存储', v: d.physicalSize ? fmtBytes(d.physicalSize) : '—', mono: false },
    { k: '行数', v: fmtCompact(d.rows || 0), mono: false },
    { k: '创建时间', v: fmtDay(d.created), mono: true },
    { k: '更新时间', v: fmtDay(d.lastModified), mono: true },
    { k: '最后 DDL', v: fmtDay(d.lastDdl), mono: true },
    { k: 'Owner', v: d.owner || '—', mono: true },
  ]
})

// 表属性的时间要看得到年份，fmtTime 只到分钟且省年份，这里单独处理
function fmtDay(s: string): string {
  if (!s) return '—'
  return s.length >= 16 ? s.slice(0, 16) : s
}

const grantList = computed(() => grants.value?.grants || [])

function ageText(sec: number): string {
  if (!sec || sec < 5) return '刚刚'
  if (sec < 60) return `${sec} 秒前`
  if (sec < 3600) return `${Math.floor(sec / 60)} 分钟前`
  if (sec < 86400) return `${Math.floor(sec / 3600)} 小时前`
  return `${Math.floor(sec / 86400)} 天前`
}

async function loadTables(force = false) {
  const conn = activeConn.value
  if (!conn) {
    error.value = '还没有选择连接，请先在「连接管理」里添加并激活一个数据仓'
    allTables.value = []
    return
  }
  if (force) refreshing.value = true
  else loading.value = true
  try {
    const res = await api.listTables(conn.id, '', force)
    allTables.value = res.tables || []
    meta.value = {
      fetchedAt: res.fetchedAt || '',
      fromCache: !!res.fromCache,
      ageSec: res.ageSec || 0,
      total: res.total || allTables.value.length,
      warning: res.warning || '',
    }
    error.value = ''
    visibleCount.value = PAGE
    if (res.warning) toast(res.warning, 'warn', 6000)
    if (!selected.value && filtered.value.length) await select(filtered.value[0].name)
  } catch (e) {
    error.value = errText(e)
    // 失败时保留上一次的列表，至少还能看结构；没有旧数据才清空
    if (!allTables.value.length) meta.value.fetchedAt = ''
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

async function select(name: string) {
  const conn = activeConn.value
  if (!conn) return
  selected.value = name
  detail.value = null
  preview.value = null
  grants.value = null
  tab.value = 'fields'
  detailLoading.value = true
  try {
    detail.value = await api.getTable(conn.id, name, false)
    // 视图的字段是从定义里推导的，直接落到「视图定义」比看字段更有用
    if (detail.value?.isView) tab.value = 'view'
  } catch (e) {
    toast(errText(e), 'err')
  } finally {
    detailLoading.value = false
  }
}

// 从仓里重新读表结构，跳过缓存（用于表刚被改过的情况）
async function reloadDetail() {
  const conn = activeConn.value
  if (!conn || !selected.value || detailLoading.value) return
  detailLoading.value = true
  try {
    detail.value = await api.getTable(conn.id, selected.value, true)
    if (detail.value?.isView && tab.value === 'partitions') tab.value = 'view'
    toast('表结构已更新', 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  } finally {
    detailLoading.value = false
  }
}

// 权限要跑一次 SHOW GRANTS，比较慢，切到「权限」页才拉
async function loadGrants() {
  const conn = activeConn.value
  if (!conn || !selected.value || grantsLoading.value) return
  grantsLoading.value = true
  try {
    grants.value = await api.getTableGrants(conn.id, selected.value)
  } catch (e) {
    toast(errText(e), 'err')
  } finally {
    grantsLoading.value = false
  }
}

async function copyGrant(principal: string) {
  await copyText(principal)
  toast('已复制授权主体', 'ok')
}

async function copyView() {
  if (!detail.value?.viewText) return
  await copyText(detail.value.viewText)
  toast('已复制视图定义', 'ok')
}

async function loadPreview() {
  const conn = activeConn.value
  if (!conn || !selected.value || previewLoading.value) return
  previewLoading.value = true
  try {
    preview.value = await api.previewTable(conn.id, selected.value, 50)
  } catch (e) {
    toast(errText(e), 'err')
  } finally {
    previewLoading.value = false
  }
}

async function switchTab(next: Tab) {
  tab.value = next
  if (next === 'preview' && !preview.value) await loadPreview()
  if (next === 'grants' && !grants.value) await loadGrants()
}

async function toggleStar(name: string) {
  try {
    await api.toggleFavorite(name)
    await refreshFavorites()
  } catch (e) {
    toast(errText(e), 'err')
  }
}

function onSearch() {
  visibleCount.value = PAGE
}

function onScroll(e: Event) {
  const el = e.target as HTMLElement
  if (!hasMore.value) return
  if (el.scrollHeight - el.scrollTop - el.clientHeight < 160) {
    visibleCount.value = Math.min(visibleCount.value + PAGE, filtered.value.length)
  }
}

// 导入结束：行数与分区都可能变化，重新拉一次详情与列表
async function onImported() {
  const name = selected.value
  if (!name) return
  try {
    detail.value = await api.getTable(activeConn.value?.id || '', name, true)
    if (tab.value === 'preview') await loadPreview()
    await loadTables(false)
  } catch (e) {
    toast(errText(e), 'err')
  }
}

function insertSelect() {
  if (!selected.value) return
  const sql = `SELECT *\nFROM ${selected.value}\nLIMIT 100;`
  openInEditor(sql, selected.value)
  toast('已插入查询编辑器', 'ok')
}

// 后台定时刷新完成后自动更新（只更新列表，不动当前选中项）
let offRefreshed: (() => void) | null = null

watch(
  () => state.activeConnId,
  () => {
    selected.value = ''
    detail.value = null
    preview.value = null
    grants.value = null
    allTables.value = []
    meta.value = { fetchedAt: '', fromCache: false, ageSec: 0, total: 0, warning: '' }
    void loadTables(false)
  },
)

onMounted(() => {
  offRefreshed = onEvent('tables:refreshed', (payload) => {
    const res = payload as { tables?: TableInfo[]; fetchedAt?: string; total?: number } | null
    if (!res || !res.tables) return
    allTables.value = res.tables
    meta.value = {
      fetchedAt: res.fetchedAt || '',
      fromCache: false,
      ageSec: 0,
      total: res.total || res.tables.length,
      warning: '',
    }
    toast('表结构缓存已在后台更新', 'info', 2200)
  })
  void loadTables(false)
})

onBeforeUnmount(() => offRefreshed?.())
</script>

<template>
  <section class="view">
    <div class="view-head">
      <div>
        <h1>表浏览</h1>
        <p>查看表结构、分区与数据预览，支持收藏与一键生成查询</p>
      </div>
      <span class="spacer" />
      <button class="btn sm" :disabled="refreshing" @click="loadTables(true)">
        <Icon name="refresh" :size="14" />{{ refreshing ? '刷新中…' : '刷新' }}
      </button>
    </div>

    <div class="split">
      <div class="list-pane">
        <div class="head">
          <input v-model="keyword" class="input" placeholder="搜索表名 / 注释…" @input="onSearch" />
          <div class="list-stat">
            <span :title="cacheText">
              {{ activeConn?.project || '未连接' }} · {{ meta.total || allTables.length }} 张表
            </span>
            <span v-if="meta.fromCache" class="tag-soft">缓存</span>
          </div>
        </div>
        <div class="list-scroll" @scroll="onScroll">
          <div v-if="loading && !allTables.length" class="empty">加载表结构…</div>
          <div v-else-if="error && !allTables.length" class="empty err">
            <div>{{ error }}</div>
            <button class="btn sm" @click="loadTables(true)">重试</button>
          </div>
          <template v-else>
            <template v-if="favTables.length && !keyword.trim()">
              <div class="list-row sec">★ 收藏 <small>{{ favTables.length }}</small></div>
              <div
                v-for="t in favTables"
                :key="'f-' + t.name"
                class="list-row"
                :class="{ on: selected === t.name }"
                @click="select(t.name)"
              >
                <span class="star on" @click.stop="toggleStar(t.name)">★</span>
                <Icon name="table" :size="14" class="t-ic" />
                <span class="t-name" :title="t.comment || t.name">{{ t.name }}</span>
              </div>
            </template>
            <div class="list-row sec">
              {{ keyword.trim() ? '◷ 搜索结果' : '◷ 全部表' }}
              <small v-if="keyword.trim()">{{ filtered.length }}</small>
            </div>
            <div
              v-for="t in visible"
              :key="t.name"
              class="list-row"
              :class="{ on: selected === t.name }"
              @click="select(t.name)"
            >
              <span class="star" :class="{ on: favorites.has(t.name) }" @click.stop="toggleStar(t.name)">
                {{ favorites.has(t.name) ? '★' : '☆' }}
              </span>
              <Icon name="table" :size="14" class="t-ic" />
              <span class="t-name" :title="t.comment ? t.name + ' — ' + t.comment : t.name">{{ t.name }}</span>
              <small v-if="t.partitioned">分区</small>
            </div>
            <div v-if="!filtered.length" class="empty">没有匹配的表</div>
            <div v-if="hasMore" class="list-more" @click="visibleCount += PAGE">
              已显示 {{ visible.length }} / {{ filtered.length }}，继续加载…
            </div>
          </template>
        </div>
        <div v-if="meta.fetchedAt" class="list-foot" :title="cacheText">{{ cacheText }}</div>
      </div>

      <div class="detail-pane">
        <div v-if="error && !selected" class="err-box">
          {{ error }}
          <button class="btn sm" style="margin-top: 8px" @click="loadTables(true)">重新加载</button>
        </div>
        <div v-else-if="!selected" class="empty" style="flex: 1">
          <div class="big">▦</div>
          <div>选择左侧的表查看结构</div>
        </div>
        <template v-else>
          <div class="detail-head">
            <h2>
              <Icon :name="detail?.isView ? 'file' : 'table'" :size="15" style="color: var(--purple)" />
              <span>{{ selected }}</span>
              <span v-if="detail?.isView" class="pill">视图</span>
              <span v-else-if="detail?.partitioned" class="pill">分区表</span>
            </h2>
            <div class="meta">{{ detailMeta || '读取中…' }}</div>
            <div v-if="detail?.comment" class="meta">注释：{{ detail.comment }}</div>
          </div>

          <div v-if="detail" class="tmeta">
            <div v-for="a in attrs" :key="a.k" class="tmeta-cell">
              <span class="k">{{ a.k }}</span>
              <span class="v" :class="{ mono: a.mono }" :title="a.v">{{ a.v }}</span>
            </div>
          </div>

          <div class="card-bar" style="height: 34px">
            <div class="tab" :class="{ on: tab === 'fields' }" @click="switchTab('fields')">
              字段（{{ columns.length }}）
            </div>
            <div v-if="detail?.isView" class="tab" :class="{ on: tab === 'view' }" @click="switchTab('view')">
              视图定义
            </div>
            <div class="tab" :class="{ on: tab === 'preview' }" @click="switchTab('preview')">数据预览</div>
            <div v-if="!detail?.isView" class="tab" :class="{ on: tab === 'partitions' }" @click="switchTab('partitions')">
              分区（{{ partitions.length }}）
            </div>
            <div class="tab" :class="{ on: tab === 'grants' }" @click="switchTab('grants')">权限</div>
            <div class="right">
              <button class="btn sm ghost" :disabled="detailLoading" @click="reloadDetail">
                <Icon name="refresh" :size="13" />重新读取
              </button>
              <button class="btn sm" @click="insertSelect"><Icon name="sql" :size="13" />插入 SELECT</button>
              <button class="btn sm primary" :disabled="!detail" @click="importOpen = true">
                <Icon name="up" :size="13" />导入数据
              </button>
            </div>
          </div>

          <div v-if="detailLoading" class="loading"><span class="spin" />读取表结构…</div>

          <div v-else-if="tab === 'fields'" class="table-wrap">
            <table class="grid">
              <thead><tr><th>字段名</th><th style="width: 190px">类型</th><th>注释</th><th style="width: 70px">分区</th></tr></thead>
              <tbody>
                <tr v-for="c in columns" :key="c.name">
                  <td class="mono">{{ c.name }}</td>
                  <td class="dim mono">{{ c.type }}</td>
                  <td class="dim">{{ c.comment || '—' }}</td>
                  <td><span v-if="c.isPart" class="pill" style="color: var(--warn)">PART</span></td>
                </tr>
                <tr v-if="!columns.length">
                  <td colspan="4" class="dim" style="text-align: center; padding: 24px">
                    没有读到字段信息，可点「重新读取」再试
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <div v-else-if="tab === 'view'" class="table-wrap">
            <div class="view-def-head">
              <span>视图定义</span>
              <button class="btn ghost sm" @click="copyView"><Icon name="copy" :size="13" />复制</button>
            </div>
            <pre class="view-pre">{{ detail?.viewText || '没有读到视图定义' }}</pre>
          </div>

          <div v-else-if="tab === 'grants'" class="table-wrap">
            <div v-if="grantsLoading" class="loading"><span class="spin" />执行 SHOW GRANTS…</div>
            <template v-else>
              <div v-if="grants?.error" class="err-box" style="margin: 12px">
                授权信息读取失败：{{ grants.error }}
              </div>
              <table v-else-if="grantList.length" class="grid">
                <thead>
                  <tr>
                    <th>授权对象</th>
                    <th style="width: 110px">类型</th>
                    <th style="width: 96px">来源</th>
                    <th>权限</th>
                    <th style="width: 60px"></th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="g in grantList" :key="g.principal + g.source">
                    <td class="mono" :title="g.principal">{{ g.name || g.principal }}</td>
                    <td><span class="pill">{{ g.kind }}</span></td>
                    <td class="dim">{{ g.source }}</td>
                    <td>
                      <span v-for="p in g.privileges" :key="p" class="priv-tag">{{ p }}</span>
                    </td>
                    <td>
                      <button class="btn ghost sm" title="复制授权主体" @click="copyGrant(g.principal)">
                        <Icon name="copy" :size="13" />
                      </button>
                    </td>
                  </tr>
                </tbody>
              </table>
              <div v-else class="empty">
                没有查到对外授权（只有 Owner 与项目内角色可见）
              </div>
              <details v-if="grants?.raw" class="raw-grants">
                <summary>原始返回</summary>
                <pre>{{ grants.raw }}</pre>
              </details>
            </template>
          </div>

          <div v-else-if="tab === 'preview'" class="table-wrap">
            <div v-if="previewLoading" class="loading"><span class="spin" />查询前 50 行…</div>
            <table v-else-if="previewColumns.length" class="grid">
              <thead><tr><th v-for="c in previewColumns" :key="c.name">{{ c.name }}<span class="ty">{{ c.type }}</span></th></tr></thead>
              <tbody>
                <tr v-for="(row, i) in previewRows" :key="i">
                  <td v-for="(cell, ci) in row" :key="ci" :class="{ null: !cell }">{{ cell || '(null)' }}</td>
                </tr>
              </tbody>
            </table>
            <div v-else class="empty">没有可预览的数据</div>
          </div>

          <div v-else class="table-wrap">
            <div v-if="!detail?.partitioned" class="empty">这是一张非分区表</div>
            <table v-else class="grid">
              <thead><tr><th>分区</th><th style="width: 160px">行数</th><th style="width: 130px">大小</th><th style="width: 150px">更新时间</th></tr></thead>
              <tbody>
                <tr v-for="p in partitions" :key="p.spec">
                  <td class="mono">{{ p.spec }}</td>
                  <td class="num">{{ fmtNumber(p.rows) }}</td>
                  <td class="dim">{{ fmtBytes(p.size) }}</td>
                  <td class="dim mono">{{ fmtTime(p.modified) }}</td>
                </tr>
                <tr v-if="!partitions.length">
                  <td colspan="4" class="dim" style="text-align: center; padding: 24px">没有读到分区信息</td>
                </tr>
              </tbody>
            </table>
          </div>

          <div class="res-foot">
            <span>
              文件数 {{ detail?.fileNum ? fmtNumber(detail.fileNum) : '—' }} · 行数 {{ fmtCompact(detail?.rows || 0) }} · 大小
              {{ fmtBytes(detail?.size || 0) }}
            </span>
            <div class="right">
              <button class="btn ghost sm" @click="loadPreview">刷新预览</button>
            </div>
          </div>
        </template>
      </div>
    </div>

    <ImportModal
      v-if="importOpen && detail"
      :conn-id="activeConn?.id || ''"
      :detail="detail"
      @close="importOpen = false"
      @done="onImported"
    />
  </section>
</template>
