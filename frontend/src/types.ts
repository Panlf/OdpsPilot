// 与 internal/model 一一对应的前端类型。
// 后端字段统一 camelCase json tag，这里保持同名，避免映射层。

export interface Connection {
  id: string
  name: string
  project: string
  endpoint: string
  tunnelHost?: string
  accessId: string
  accessIdMask: string
  hasKey: boolean
  desc: string
  mock: boolean
  status: 'connected' | 'unknown' | 'error' | 'disconnected'
  lastTestedAt: string
  lastError: string
}

export interface ConnectionInput {
  id?: string
  name: string
  project: string
  endpoint: string
  tunnelHost?: string
  accessId: string
  accessKey?: string
  desc?: string
  mock?: boolean
}

export interface Column {
  name: string
  type: string
  label?: string
}

export interface ResultSetMeta {
  index: number
  /** 标签名，desc 拆出来的「表信息」「列定义」等，空则显示「结果集 N」 */
  title?: string
  columns: Column[]
  rowCount: number
  truncated: boolean
}

export interface ResultPage {
  columns: Column[]
  rows: string[][]
  offset: number
  total: number
}

export type RunStatus = 'running' | 'success' | 'failed' | 'cancelled'

export interface RunState {
  runId: string
  connId: string
  connName: string
  project: string
  instanceId: string
  sql: string
  status: RunStatus
  progress: number
  stage: string
  message: string
  startedAt: string
  durationMs: number
  resultSets: ResultSetMeta[]
  affectedRows: number
  logview: string
  error: string
  // 本次执行自动追加的 LIMIT 行数，0 表示没追加
  autoLimit?: number
}

export interface HistoryEntry {
  id: string
  runId: string
  connId: string
  connName: string
  instanceId: string
  sql: string
  summary: string
  status: RunStatus
  startedAt: string
  durationMs: number
  rowCount: number
  error: string
  logview: string
}

export interface SQLFile {
  id: string
  name: string
  folder: string
  desc: string
  content: string
  updatedAt: string
  createdAt: string
}

export interface TableInfo {
  name: string
  comment: string
  type: string
  partitioned: boolean
  rows: number
  size: number
  lastModified: string
  schema?: string
}

export interface ColumnInfo {
  name: string
  type: string
  comment: string
  notNull: boolean
  isPart: boolean
}

export interface PartitionInfo {
  spec: string
  rows: number
  size: number
  modified: string
}

export interface TableDetail {
  name: string
  comment: string
  owner: string
  type: string
  lifecycle: number
  rows: number
  size: number
  lastModified: string
  partitioned: boolean
  columns: ColumnInfo[]
  partitions: PartitionInfo[]
  // 补充元信息
  project: string
  created: string
  lastDdl: string
  lastAccess: string
  fileNum: number
  physicalSize: number
  isView: boolean
  viewText: string
}

export interface TableGrant {
  principal: string
  kind: string
  name: string
  source: string
  privileges: string[]
}

export interface TableGrants {
  table: string
  grants: TableGrant[]
  raw: string
  error: string
}

export interface InstanceInfo {
  id: string
  connId: string
  owner: string
  sql: string
  status: string
  startedAt: string
  runningSec: number
  progress: number
  stage: string
}

export interface LogLine {
  time: string
  level: 'INFO' | 'WARN' | 'ERROR' | 'SUCCESS'
  text: string
}

export interface TaskInfo {
  name: string
  type: string
  status: string
  startTime: string
  endTime: string
  durationMs: number
}

export interface WorkerInfo {
  id: string
  status: string
  type: string
  startTime: string
  endTime: string
  durationMs: number
  inputOps: string[]
  inputRecords: number
  inputBytes: number
  outputOps: string[]
  outputRecords: number
  outputBytes: number
  tables: string[]
  cluster: string
}

export interface StageInfo {
  id: string
  short: string
  status: string
  totalWorkers: number
  runningWorkers: number
  inputRecords: number
  outputRecords: number
  inputBytes: number
  outputBytes: number
  inputOps: string[]
  outputOps: string[]
  inputTables: string[]
  startTime: string
  endTime: string
  durationMs: number
  percent: number
  workers?: WorkerInfo[]
}

export interface InstanceLog {
  instanceId: string
  taskName: string
  status: string
  owner: string
  startTime: string
  endTime: string
  durationMs: number
  logview: string
  tasks: TaskInfo[]
  stages: StageInfo[]
  summary: string
  detail: string
  plan: string
  lines: LogLine[]
}

export interface ResourceInfo {
  name: string
  type: string
  size: number
  created: string
  comment: string
}

export interface FunctionInfo {
  name: string
  class: string
  resources: string[]
  created: string
}

export interface Settings {
  theme: string
  activeConnId: string
  historyKeepDays: number
  autoRefreshSec: number
  maxDisplayRows: number
  confirmDestructive: boolean
  metaCacheEnabled: boolean
  metaAutoRefreshMin: number
  // 查询默认补的 LIMIT 行数，0 表示不补
  defaultLimit: number
}

// 表列表结果，带缓存来源信息。
export interface TableListResult {
  tables: TableInfo[]
  total: number
  fetchedAt: string
  fromCache: boolean
  ageSec: number
  warning: string
}

// 数据目录概况。
export interface DataDirInfo {
  current: string
  default: string
  custom: boolean
  configFile: string
  cacheDir: string
  logDir: string
  writable: boolean
  exists: boolean
}

// 元数据缓存概况。
export interface MetaCacheInfo {
  connId: string
  tables: number
  fetchedAt: string
  ageSeconds: number
  fileBytes: number
  detailCount: number
}

export interface PrecheckIssue {
  level: 'info' | 'warn' | 'error'
  title: string
  hint: string
}

export interface PrecheckResult {
  ok: boolean
  scannedParts: number
  estimatedMb: number
  estimatedCost: number
  issues: PrecheckIssue[]
  summary: string
}

export interface AppInfo {
  version: string
  goVersion: string
  dataDir: string
  platform: string
}

export interface Bootstrap {
  connections: Connection[]
  activeConnId: string
  settings: Settings
  folders: string[]
  sqlFiles: SQLFile[]
  favorites: string[]
  app: AppInfo
}

export type PageKey =
  | 'query'
  | 'sqllib'
  | 'history'
  | 'running'
  | 'conn'
  | 'tables'
  | 'logs'
  | 'res'
  | 'settings'

// ---------------- 数据导入 ----------------

// 连接配置导入结果
export interface ImportConnectionsResult {
  imported: number
  failed: string[]
}

export interface ImportOptions {
  delimiter: string
  hasHeader: boolean
  encoding: string
}

export interface ImportPreview {
  path: string
  name: string
  size: number
  delimiter: string
  encoding: string
  hasHeader: boolean
  header: string[]
  rows: string[][]
  scanLines: number
}

export interface ImportRequest {
  connId: string
  table: string
  path: string
  options: ImportOptions
  partition: string
  createPartition: boolean
  overwrite: boolean
  columns: string[]
}

export interface ImportResult {
  table: string
  rows: number
  skipped: number
  elapsedMs: number
  partition: string
  message: string
}
