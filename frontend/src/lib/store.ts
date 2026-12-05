import { computed, reactive } from 'vue'
import { api } from './api'
import type { AppInfo, Connection, PageKey, RunState, SQLFile, Settings } from '../types'
import { errText } from './util'

export interface EditorTab {
  id: string
  title: string
  sql: string
  fileId: string
  dirty: boolean
}

export const pageNames: Record<PageKey, string> = {
  query: 'SQL 查询',
  sqllib: 'SQL 库',
  history: '执行历史',
  running: '运行中作业',
  conn: '连接管理',
  tables: '表浏览',
  logs: '作业日志',
  res: '资源 / UDF',
  settings: '设置',
}

const dataPages: PageKey[] = ['conn', 'tables', 'logs', 'res']

let tabSeq = 1

export interface AppState {
  ready: boolean
  bootError: string
  page: PageKey
  connections: Connection[]
  activeConnId: string
  settings: Settings
  folders: string[]
  files: SQLFile[]
  favorites: string[]
  app: AppInfo
  tabs: EditorTab[]
  activeTabId: string
  connMenuOpen: boolean
  themeMenuOpen: boolean
  runningCount: number
  runs: Record<string, RunState>
  pendingLog: { connId: string; instanceId: string } | null
}

export const state = reactive<AppState>({
  ready: false,
  bootError: '',
  page: 'query',
  connections: [],
  activeConnId: '',
  settings: {
    theme: 'sky',
    activeConnId: '',
    historyKeepDays: 30,
    autoRefreshSec: 10,
    maxDisplayRows: 5000,
    confirmDestructive: true,
    metaCacheEnabled: true,
    metaAutoRefreshMin: 30,
    defaultLimit: 1000,
  },
  folders: [],
  files: [],
  favorites: [],
  app: { version: '', goVersion: '', dataDir: '', platform: '' },
  tabs: [],
  activeTabId: '',
  connMenuOpen: false,
  themeMenuOpen: false,
  runningCount: 0,
  runs: {},
  pendingLog: null,
})

export const activeConn = computed<Connection | undefined>(() =>
  state.connections.find((c) => c.id === state.activeConnId),
)

export const activeTab = computed<EditorTab | undefined>(() =>
  state.tabs.find((t) => t.id === state.activeTabId),
)

export const crumbGroup = computed(() => {
  if (state.page === 'settings') return '系统'
  return dataPages.includes(state.page) ? '数据与运维' : '工作区'
})

export async function bootstrap(): Promise<void> {
  try {
    const data = await api.bootstrap()
    state.connections = data.connections
    state.activeConnId = data.activeConnId || data.connections[0]?.id || ''
    state.settings = data.settings
    state.folders = data.folders
    state.files = data.sqlFiles
    state.favorites = data.favorites
    state.app = data.app
    applyTheme(state.settings.theme || 'sky')
    if (state.tabs.length === 0) newTab()
    state.ready = true
  } catch (e) {
    state.bootError = errText(e)
  }
}

export function newTab(sql = '', title = '未命名查询', fileId = ''): EditorTab {
  const id = `t${tabSeq++}`
  const tab: EditorTab = { id, title, sql, fileId, dirty: false }
  state.tabs.push(tab)
  state.activeTabId = id
  return tab
}

export function closeTab(id: string): void {
  const idx = state.tabs.findIndex((t) => t.id === id)
  if (idx < 0) return
  state.tabs.splice(idx, 1)
  if (state.tabs.length === 0) {
    newTab()
    return
  }
  if (state.activeTabId === id) {
    state.activeTabId = state.tabs[Math.max(0, idx - 1)].id
  }
}

export function updateTabSql(id: string, sql: string): void {
  const tab = state.tabs.find((t) => t.id === id)
  if (tab) {
    tab.sql = sql
    tab.dirty = true
  }
}

export function renameTab(id: string, title: string): void {
  const tab = state.tabs.find((t) => t.id === id)
  if (tab) tab.title = title
}

export function openInEditor(sql: string, title: string, fileId = ''): void {
  // 已有同名标签则复用
  const existing = state.tabs.find((t) => t.title === title)
  if (existing) {
    existing.sql = sql
    existing.fileId = fileId
    existing.dirty = false
    state.activeTabId = existing.id
  } else {
    newTab(sql, title, fileId)
  }
  state.page = 'query'
}

export async function switchPage(page: PageKey): Promise<void> {
  state.page = page
  state.connMenuOpen = false
  state.themeMenuOpen = false
}

export async function switchConnection(id: string): Promise<void> {
  if (id === state.activeConnId) return
  try {
    await api.activateConnection(id)
    state.activeConnId = id
    state.settings.activeConnId = id
    // 侧边栏的「运行中」徽标是上一个仓的数字，切仓后先清零，
    // 等运行中作业页下一次轮询再填当前仓的真实数量
    state.runningCount = 0
  } catch (e) {
    throw new Error(errText(e))
  }
}

export function applyTheme(theme: string): void {
  state.settings.theme = theme
  document.documentElement.dataset.theme = theme
}

export async function saveTheme(theme: string): Promise<void> {
  applyTheme(theme)
  try {
    await api.saveSettings({ ...state.settings, theme })
  } catch {
    /* 主题失败不影响使用 */
  }
}

export async function refreshConnections(): Promise<void> {
  state.connections = await api.listConnections()
  if (!state.connections.some((c) => c.id === state.activeConnId)) {
    state.activeConnId = state.connections[0]?.id || ''
  }
}

export async function refreshSQLFiles(): Promise<void> {
  state.files = await api.listSQLFiles()
  state.folders = await api.listFolders()
}

export async function refreshFavorites(): Promise<void> {
  state.favorites = await api.listFavorites()
}

// 开发预览时把状态挂到 window，方便排查界面与数据不一致的问题。
if (import.meta.env.DEV) {
  ;(window as unknown as { __store: typeof state }).__store = state
}
