// 直接使用 Wails 注入的 window.go.main.App，不依赖生成的 wailsjs 目录，
// 这样前端可以在绑定重新生成之前先编译。

import type {
  Bootstrap, Connection, ConnectionInput, DataDirInfo, FunctionInfo, HistoryEntry, InstanceInfo,
  InstanceLog, LogLine, MetaCacheInfo, PrecheckResult, ResourceInfo, ResultPage, RunState, SQLFile,
  Settings, StageInfo, TableDetail, TableGrants, TableListResult,
  ImportOptions, ImportPreview, ImportRequest, ImportResult, ImportConnectionsResult,
} from '../types'

interface WailsApp {
  Bootstrap(): Promise<Bootstrap>
  GetAppInfo(): Promise<unknown>
  ListConnections(): Promise<Connection[]>
  SaveConnection(input: ConnectionInput): Promise<Connection>
  DeleteConnection(id: string): Promise<void>
  DisconnectConnection(id: string): Promise<Connection>
  TestConnection(id: string): Promise<Connection>
  ActivateConnection(id: string): Promise<void>
  ExportConnections(includeSecrets: boolean): Promise<string>
  ImportConnections(): Promise<ImportConnectionsResult>
  RunSQL(connId: string, sql: string): Promise<string>
  CancelRun(runId: string): Promise<void>
  DropRun(runId: string): Promise<void>
  GetRun(runId: string): Promise<RunState>
  GetRunStages(runId: string): Promise<StageInfo[]>
  GetResultPage(runId: string, setIndex: number, offset: number, limit: number): Promise<ResultPage>
  GetRunLogs(runId: string): Promise<LogLine[]>
  RecentRuns(): Promise<RunState[]>
  FormatSQL(sql: string): Promise<string>
  PrecheckSQL(sql: string): Promise<PrecheckResult>
  ExportResult(runId: string, setIndex: number, format: string): Promise<string>
  ListHistory(): Promise<HistoryEntry[]>
  ClearHistory(connId: string): Promise<void>
  DeleteHistory(id: string): Promise<void>
  ListSQLFiles(): Promise<SQLFile[]>
  ListFolders(): Promise<string[]>
  SaveSQLFile(file: SQLFile): Promise<SQLFile>
  DeleteSQLFile(id: string): Promise<void>
  CreateFolder(name: string): Promise<void>
  DeleteFolder(name: string): Promise<void>
  ImportSQLFile(folder: string): Promise<SQLFile>
  ChooseImportFile(): Promise<ImportPreview | null>
  PreviewImport(path: string, opt: ImportOptions): Promise<ImportPreview>
  ImportTableData(req: ImportRequest): Promise<ImportResult>
  CancelImport(): void
  ListTables(connId: string, keyword: string, force: boolean): Promise<TableListResult>
  RefreshTables(connId: string): Promise<TableListResult>
  GetTable(connId: string, name: string, force: boolean): Promise<TableDetail>
  GetTableGrants(connId: string, name: string): Promise<TableGrants>
  PreviewTable(connId: string, name: string, limit: number): Promise<ResultPage>
  ListFavorites(): Promise<string[]>
  ToggleFavorite(name: string): Promise<boolean>
  GetMetaCacheInfo(connId: string): Promise<MetaCacheInfo>
  ClearMetaCache(): Promise<void>
  GetDataDirInfo(): Promise<DataDirInfo>
  ChooseDataDir(): Promise<string>
  ApplyDataDir(path: string, migrate: boolean): Promise<string>
  ResetDataDir(): Promise<void>
  OpenDataDir(): Promise<void>
  OpenLogDir(): Promise<void>
  RestartApp(): void
  ListRunning(connId: string): Promise<InstanceInfo[]>
  TerminateInstance(connId: string, instanceId: string): Promise<void>
  GetInstanceLog(connId: string, instanceId: string): Promise<InstanceLog>
  GetLogviewURL(connId: string, instanceId: string): Promise<string>
  ListResources(connId: string): Promise<ResourceInfo[]>
  ListFunctions(connId: string): Promise<FunctionInfo[]>
  DeleteResource(connId: string, name: string): Promise<void>
  GetSettings(): Promise<Settings>
  SaveSettings(settings: Settings): Promise<void>
  Minimise(): void
  ToggleMaximise(): void
  IsMaximised(): Promise<boolean>
  CloseApp(): void
  OpenExternal(url: string): Promise<void>
}

function proxy(): WailsApp {
  const w = window as unknown as { go?: { main?: { App?: WailsApp } } }
  const app = w.go?.main?.App
  if (!app) {
    throw new Error('未检测到桌面运行时，请通过 OdpsPilot 应用或 wails dev 打开')
  }
  return app
}

// Wails 方法返回 Promise；错误会被 reject 成 Error。
function call<K extends keyof WailsApp>(name: K, ...args: unknown[]): Promise<unknown> {
  const app = proxy()
  const fn = app[name] as unknown as (...a: unknown[]) => Promise<unknown>
  return fn.apply(app, args)
}

// 后端空列表可能被序列化成 null（Go nil 切片的老问题），这里统一兜底成空数组，
// 避免页面直接读 .length 抛错、整页渲染中断。
function list<T>(p: Promise<T[]>): Promise<T[]> {
  return p.then((v) => (Array.isArray(v) ? v : []))
}

export const api = {
  bootstrap: () => call('Bootstrap') as Promise<Bootstrap>,
  listConnections: () => list(call('ListConnections') as Promise<Connection[]>),
  saveConnection: (input: ConnectionInput) => call('SaveConnection', input) as Promise<Connection>,
  deleteConnection: (id: string) => call('DeleteConnection', id) as Promise<void>,
  disconnectConnection: (id: string) => call('DisconnectConnection', id) as Promise<Connection>,
  testConnection: (id: string) => call('TestConnection', id) as Promise<Connection>,
  activateConnection: (id: string) => call('ActivateConnection', id) as Promise<void>,
  exportConnections: (includeSecrets: boolean) => call('ExportConnections', includeSecrets) as Promise<string>,
  importConnections: () => call('ImportConnections') as Promise<ImportConnectionsResult>,

  runSQL: (connId: string, sql: string) => call('RunSQL', connId, sql) as Promise<string>,
  cancelRun: (runId: string) => call('CancelRun', runId) as Promise<void>,
  dropRun: (runId: string) => call('DropRun', runId) as Promise<void>,
  getRun: (runId: string) => call('GetRun', runId) as Promise<RunState>,
  getRunStages: (runId: string) => list(call('GetRunStages', runId) as Promise<StageInfo[]>),
  getResultPage: (runId: string, setIndex: number, offset: number, limit: number) =>
    call('GetResultPage', runId, setIndex, offset, limit) as Promise<ResultPage>,
  getRunLogs: (runId: string) => list(call('GetRunLogs', runId) as Promise<LogLine[]>),
  recentRuns: () => list(call('RecentRuns') as Promise<RunState[]>),

  formatSQL: (sql: string) => call('FormatSQL', sql) as Promise<string>,
  precheckSQL: (sql: string) => call('PrecheckSQL', sql) as Promise<PrecheckResult>,
  exportResult: (runId: string, setIndex: number, format: string) =>
    call('ExportResult', runId, setIndex, format) as Promise<string>,

  listHistory: () => list(call('ListHistory') as Promise<HistoryEntry[]>),
  clearHistory: (connId = '') => call('ClearHistory', connId) as Promise<void>,
  deleteHistory: (id: string) => call('DeleteHistory', id) as Promise<void>,

  listSQLFiles: () => list(call('ListSQLFiles') as Promise<SQLFile[]>),
  listFolders: () => list(call('ListFolders') as Promise<string[]>),
  saveSQLFile: (file: SQLFile) => call('SaveSQLFile', file) as Promise<SQLFile>,
  deleteSQLFile: (id: string) => call('DeleteSQLFile', id) as Promise<void>,
  createFolder: (name: string) => call('CreateFolder', name) as Promise<void>,
  deleteFolder: (name: string) => call('DeleteFolder', name) as Promise<void>,
  importSQLFile: (folder: string) => call('ImportSQLFile', folder) as Promise<SQLFile>,

  chooseImportFile: () => call('ChooseImportFile') as Promise<ImportPreview | null>,
  previewImport: (path: string, opt: ImportOptions) =>
    call('PreviewImport', path, opt) as Promise<ImportPreview>,
  importTableData: (req: ImportRequest) => call('ImportTableData', req) as Promise<ImportResult>,
  cancelImport: () => call('CancelImport') as Promise<void>,

  listTables: (connId: string, keyword = '', force = false) =>
    call('ListTables', connId, keyword, force) as Promise<TableListResult>,
  refreshTables: (connId: string) => call('RefreshTables', connId) as Promise<TableListResult>,
  getTable: (connId: string, name: string, force = false) =>
    call('GetTable', connId, name, force) as Promise<TableDetail>,
  getTableGrants: (connId: string, name: string) =>
    call('GetTableGrants', connId, name) as Promise<TableGrants>,
  previewTable: (connId: string, name: string, limit: number) =>
    call('PreviewTable', connId, name, limit) as Promise<ResultPage>,
  listFavorites: () => list(call('ListFavorites') as Promise<string[]>),
  toggleFavorite: (name: string) => call('ToggleFavorite', name) as Promise<boolean>,

  getMetaCacheInfo: (connId: string) => call('GetMetaCacheInfo', connId) as Promise<MetaCacheInfo>,
  clearMetaCache: () => call('ClearMetaCache') as Promise<void>,

  getDataDirInfo: () => call('GetDataDirInfo') as Promise<DataDirInfo>,
  chooseDataDir: () => call('ChooseDataDir') as Promise<string>,
  applyDataDir: (path: string, migrate: boolean) =>
    call('ApplyDataDir', path, migrate) as Promise<string>,
  resetDataDir: () => call('ResetDataDir') as Promise<void>,
  openDataDir: () => call('OpenDataDir') as Promise<void>,
  openLogDir: () => call('OpenLogDir') as Promise<void>,
  restartApp: () => call('RestartApp'),

  listRunning: (connId: string) => list(call('ListRunning', connId) as Promise<InstanceInfo[]>),
  terminateInstance: (connId: string, instanceId: string) =>
    call('TerminateInstance', connId, instanceId) as Promise<void>,
  getInstanceLog: (connId: string, instanceId: string) =>
    call('GetInstanceLog', connId, instanceId) as Promise<InstanceLog>,
  getLogviewURL: (connId: string, instanceId: string) =>
    call('GetLogviewURL', connId, instanceId) as Promise<string>,

  listResources: (connId: string) => list(call('ListResources', connId) as Promise<ResourceInfo[]>),
  listFunctions: (connId: string) => list(call('ListFunctions', connId) as Promise<FunctionInfo[]>),
  deleteResource: (connId: string, name: string) => call('DeleteResource', connId, name) as Promise<void>,

  getSettings: () => call('GetSettings') as Promise<Settings>,
  saveSettings: (settings: Settings) => call('SaveSettings', settings) as Promise<void>,
  minimise: () => call('Minimise'),
  toggleMaximise: () => call('ToggleMaximise'),
  isMaximised: () => call('IsMaximised') as Promise<boolean>,
  closeApp: () => call('CloseApp'),
  openExternal: (url: string) => call('OpenExternal', url) as Promise<void>,
}

// 事件订阅（Wails runtime 注入）
interface WailsRuntime {
  EventsOn(name: string, cb: (...data: unknown[]) => void): void
  EventsOff(name: string): void
}

export function onEvent(name: string, cb: (...data: unknown[]) => void): () => void {
  const w = window as unknown as { runtime?: WailsRuntime }
  if (!w.runtime) return () => undefined
  w.runtime.EventsOn(name, cb)
  return () => w.runtime?.EventsOff(name)
}

export function isDesktop(): boolean {
  const w = window as unknown as { go?: unknown }
  return Boolean(w.go)
}
