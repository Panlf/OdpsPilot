<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import Icon from '../components/Icon.vue'
import DropSelect from '../components/DropSelect.vue'
import { api } from '../lib/api'
import { activeConn, state } from '../lib/store'
import { askConfirm, errText, fmtBytes, toast } from '../lib/util'
import type { DataDirInfo, MetaCacheInfo, Settings } from '../types'

const dir = ref<DataDirInfo | null>(null)
const cache = ref<MetaCacheInfo | null>(null)
const migrate = ref(true)
const loadingDir = ref(false)
const refreshing = ref(false)
const saving = ref(false)

// 表单与全局状态解耦，点保存才写回，避免误改立即生效
const form = reactive<Settings>({ ...state.settings })

const keepOptions = [
  { value: '7', label: '7 天' },
  { value: '30', label: '30 天' },
  { value: '90', label: '90 天' },
  { value: '365', label: '365 天' },
]

const rowOptions = [
  { value: '1000', label: '1,000 行' },
  { value: '2000', label: '2,000 行' },
  { value: '5000', label: '5,000 行' },
  { value: '20000', label: '20,000 行' },
  { value: '50000', label: '50,000 行' },
]

const limitOptions = [
  { value: '0', label: '不限制' },
  { value: '100', label: '100 行' },
  { value: '500', label: '500 行' },
  { value: '1000', label: '1,000 行' },
  { value: '2000', label: '2,000 行' },
  { value: '5000', label: '5,000 行' },
]

const refreshOptions = [
  { value: '0', label: '关闭自动刷新' },
  { value: '10', label: '每 10 分钟' },
  { value: '30', label: '每 30 分钟' },
  { value: '60', label: '每 1 小时' },
  { value: '180', label: '每 3 小时' },
]

// 存量配置里的值可能不在预设选项里（比如 3000 行），补一个选项，
// 否则下拉框会显示成空白
function ensureOption(opts: { value: string; label: string }[], cur: number, unit: string) {
  if (!cur || opts.some((o) => o.value === String(cur))) return opts
  return [...opts, { value: String(cur), label: `${cur.toLocaleString()} ${unit}` }].sort(
    (a, b) => Number(a.value) - Number(b.value),
  )
}

const keepOpts = computed(() => ensureOption(keepOptions, Number(form.historyKeepDays), '天'))
const rowOpts = computed(() => ensureOption(rowOptions, Number(form.maxDisplayRows), '行'))
const refreshOpts = computed(() => ensureOption(refreshOptions, Number(form.metaAutoRefreshMin), '分钟'))
const limitOpts = computed(() => ensureOption(limitOptions, Number(form.defaultLimit), '行'))

onMounted(async () => {
  await Promise.all([loadDir(), loadCache()])
})

async function loadDir() {
  loadingDir.value = true
  try {
    dir.value = await api.getDataDirInfo()
  } catch (e) {
    toast(errText(e), 'err')
  } finally {
    loadingDir.value = false
  }
}

async function loadCache() {
  try {
    cache.value = await api.getMetaCacheInfo(state.activeConnId)
  } catch {
    cache.value = null
  }
}

async function changeDir() {
  try {
    const picked = await api.chooseDataDir()
    if (!picked) return
    const ok = await askConfirm({
      title: '切换数据保存位置',
      text: `确认将数据目录切换到 ${picked}？`,
      notes: [
        migrate.value ? '现有连接、SQL 库与密钥会一并复制到新目录' : '新目录为空，需要重新添加连接',
        '重启应用后生效',
      ],
      okText: '切换',
      danger: false,
    })
    if (!ok) return
    await api.applyDataDir(picked, migrate.value)
    await loadDir()
    const now = await askConfirm({
      title: '需要重启',
      text: '数据目录已记录，重启后生效。现在重启应用吗？',
      okText: '立即重启',
      cancelText: '稍后手动重启',
      danger: false,
    })
    if (now) api.restartApp()
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function resetDir() {
  const ok = await askConfirm({
    title: '恢复默认目录',
    text: '确认恢复默认数据目录？',
    notes: ['原目录中的数据不会被删除', '重启应用后生效'],
    okText: '恢复默认',
  })
  if (!ok) return
  try {
    await api.resetDataDir()
    await loadDir()
    toast('已恢复默认目录，重启后生效', 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function openDir(kind: 'data' | 'log') {
  try {
    if (kind === 'data') await api.openDataDir()
    else await api.openLogDir()
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function refreshCache() {
  const conn = activeConn.value
  if (!conn) {
    toast('还没有选择连接', 'err')
    return
  }
  refreshing.value = true
  try {
    const res = await api.refreshTables(conn.id)
    cache.value = await api.getMetaCacheInfo(conn.id)
    toast(`已刷新，共 ${res.total} 张表`, 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  } finally {
    refreshing.value = false
  }
}

async function clearCache() {
  const ok = await askConfirm({
    title: '清空元数据缓存',
    text: '确认清空表结构缓存？',
    notes: ['仅清除本机的表结构缓存，不影响数据仓库中的任何数据', '下次打开表浏览时会重新拉取'],
    okText: '清空缓存',
  })
  if (!ok) return
  try {
    await api.clearMetaCache()
    await loadCache()
    toast('缓存已清空', 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function save() {
  saving.value = true
  try {
    const next: Settings = {
      ...form,
      historyKeepDays: Number(form.historyKeepDays) || 30,
      maxDisplayRows: Number(form.maxDisplayRows) || 5000,
      metaAutoRefreshMin: Number(form.metaAutoRefreshMin) || 0,
    }
    await api.saveSettings(next)
    Object.assign(state.settings, next)
    await loadCache()
    toast('设置已保存', 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  } finally {
    saving.value = false
  }
}

function cacheAge(sec: number): string {
  if (!sec) return '刚刚'
  if (sec < 60) return `${sec} 秒前`
  if (sec < 3600) return `${Math.floor(sec / 60)} 分钟前`
  if (sec < 86400) return `${Math.floor(sec / 3600)} 小时前`
  return `${Math.floor(sec / 86400)} 天前`
}
</script>

<template>
  <section class="view">
    <div class="view-head">
      <div>
        <h1>设置</h1>
        <p>数据保存位置、表元数据缓存与查询默认值</p>
      </div>
      <span class="spacer" />
      <button class="btn sm primary" :disabled="saving" @click="save">
        <Icon name="check" :size="13" />{{ saving ? '保存中…' : '保存设置' }}
      </button>
    </div>

    <div class="settings-body">
      <!-- 数据目录 -->
      <div class="card set-card">
        <div class="card-top">
          <span class="ic"><Icon name="folder" :size="15" /></span>
          <b>数据保存位置</b>
          <span class="tag" :class="{ active: dir?.custom }">{{ dir?.custom ? '自定义目录' : '默认目录' }}</span>
        </div>
        <p class="set-desc">
          连接信息、SQL 库、执行历史、密钥与表结构缓存都存在这个目录，换电脑时整个目录拷走即可。
        </p>
        <div class="path-box" :class="{ bad: dir && !dir.writable }">
          {{ dir?.current || '读取中…' }}
        </div>
        <div v-if="dir && !dir.writable" class="set-warn">
          该目录当前不可写，配置可能无法保存，请改到有写入权限的目录。
        </div>
        <div class="card-acts">
          <button class="btn sm" @click="changeDir"><Icon name="edit" :size="13" />更改目录</button>
          <button class="btn sm" @click="openDir('data')"><Icon name="extern" :size="13" />打开目录</button>
          <button class="btn sm ghost" @click="openDir('log')">打开日志</button>
          <button class="btn sm ghost" :disabled="!dir?.custom" @click="resetDir">恢复默认</button>
          <label class="checkbox" style="margin-left: 4px">
            <input v-model="migrate" type="checkbox" />切换时复制现有数据
          </label>
        </div>
        <div class="set-foot">
          <div>配置文件 <code>{{ dir?.configFile || '—' }}</code></div>
          <div>日志目录 <code>{{ dir?.logDir || '—' }}</code></div>
        </div>
      </div>

      <!-- 元数据缓存 -->
      <div class="card set-card">
        <div class="card-top">
          <span class="ic"><Icon name="db" :size="15" /></span>
          <b>表元数据缓存</b>
          <span class="tag" :class="{ live: form.metaCacheEnabled }">
            {{ form.metaCacheEnabled ? '已开启' : '已关闭' }}
          </span>
        </div>
        <p class="set-desc">
          表多的仓一次全量拉取要几十秒。开启后表列表缓存在本地，进页面秒开，再按下面的间隔在后台自动更新。
        </p>

        <div class="set-row">
          <div class="lbl">启用缓存</div>
          <label class="checkbox">
            <input v-model="form.metaCacheEnabled" type="checkbox" />
            进入表浏览时优先用本地缓存
          </label>
        </div>
        <div class="set-row">
          <div class="lbl">自动刷新</div>
          <DropSelect
            :model-value="String(form.metaAutoRefreshMin)"
            :options="refreshOpts"
            :disabled="!form.metaCacheEnabled"
            @update:model-value="form.metaAutoRefreshMin = Number($event)"
          />
          <span class="set-hint">只刷新当前连接；关闭后仍可手动刷新</span>
        </div>

        <div class="cache-box">
          <div v-if="cache && cache.tables">
            <b>{{ cache.tables.toLocaleString() }}</b> 张表 · 缓存于 {{ cache.fetchedAt }}（{{ cacheAge(cache.ageSeconds) }}）
            · 占用 {{ fmtBytes(cache.fileBytes) }}
          </div>
          <div v-else class="dim">当前连接还没有缓存，打开一次表浏览或点「立即刷新」即可生成。</div>
        </div>

        <div class="card-acts">
          <button class="btn sm" :disabled="refreshing || !activeConn" @click="refreshCache">
            <Icon name="refresh" :size="13" />{{ refreshing ? '刷新中…' : '立即刷新当前连接' }}
          </button>
          <button class="btn sm danger" @click="clearCache"><Icon name="trash" :size="13" />清空缓存</button>
        </div>
      </div>

      <!-- 查询与历史 -->
      <div class="card set-card">
        <div class="card-top">
          <span class="ic"><Icon name="history" :size="15" /></span>
          <b>查询与历史</b>
        </div>
        <div class="set-row">
          <div class="lbl">历史保留</div>
          <DropSelect
            :model-value="String(form.historyKeepDays)"
            :options="keepOpts"
            @update:model-value="form.historyKeepDays = Number($event)"
          />
          <span class="set-hint">超过天数的执行记录自动清理</span>
        </div>
        <div class="set-row">
          <div class="lbl">默认 LIMIT</div>
          <DropSelect
            :model-value="String(form.defaultLimit)"
            :options="limitOpts"
            @update:model-value="form.defaultLimit = Number($event)"
          />
          <span class="set-hint">查询没写 LIMIT 时自动补在末尾；写语句、多条语句不动</span>
        </div>
        <div class="set-row">
          <div class="lbl">结果展示上限</div>
          <DropSelect
            :model-value="String(form.maxDisplayRows)"
            :options="rowOpts"
            @update:model-value="form.maxDisplayRows = Number($event)"
          />
          <span class="set-hint">单次查询最多加载到界面的行数，超出部分仍可导出</span>
        </div>
        <div class="set-row">
          <div class="lbl">危险操作确认</div>
          <label class="checkbox">
            <input v-model="form.confirmDestructive" type="checkbox" />
            DROP / TRUNCATE / INSERT OVERWRITE 执行前二次确认
          </label>
        </div>
      </div>

      <!-- 关于 -->
      <div class="card set-card">
        <div class="card-top">
          <span class="ic"><Icon name="shield" :size="15" /></span>
          <b>关于</b>
        </div>
        <div class="about-grid">
          <div><span>版本</span><b>v{{ state.app.version || '—' }}</b></div>
          <div><span>运行时</span><b>{{ state.app.goVersion || '—' }}</b></div>
          <div><span>平台</span><b>{{ state.app.platform || '—' }}</b></div>
        </div>
      </div>
    </div>
  </section>
</template>
