// 仅用于浏览器内查看界面（无 Wails 运行时）。
// 通过 preview.html 先于 main.ts 加载，向 window.go.main.App 注入假数据。
// 生产构建不会打包本文件。

import type {
  Connection, ConnectionInput, FunctionInfo, HistoryEntry, InstanceInfo, InstanceLog,
  LogLine, PrecheckResult, ResourceInfo, ResultPage, RunState, SQLFile, Settings, StageInfo,
  TableDetail, TableInfo,
} from '../types'

const now = () => new Date().toISOString()

const conns: Connection[] = [
  {
    id: 'c1', name: '生产集群 odps_prod', project: 'sx_data_center',
    endpoint: 'https://service.cn-shanghai.maxcompute.aliyun.com/api',
    tunnelHost: 'https://dt.cn-shanghai.maxcompute.aliyun.com',
    accessId: 'LTAI5tQ****9f2c', accessIdMask: 'LTAI5tQ****9f2c', hasKey: true,
    desc: '省级数据中台主库，只读查询', mock: false, status: 'connected',
    lastTestedAt: now(), lastError: '',
  },
  {
    id: 'c2', name: 'Mock 演示库', project: 'demo_project',
    endpoint: 'mock://local', accessId: 'mock', accessIdMask: 'mock', hasKey: true,
    desc: '离线演示数据，不连真实集群', mock: true, status: 'connected',
    lastTestedAt: now(), lastError: '',
  },
  {
    id: 'c3', name: '测试集群 odps_test', project: 'sx_test',
    endpoint: 'https://service.cn-beijing.maxcompute.aliyun.com/api',
    accessId: 'LTAI5tR****b71a', accessIdMask: 'LTAI5tR****b71a', hasKey: false,
    desc: '', mock: false, status: 'error',
    lastTestedAt: now(), lastError: 'InvalidAccessKeyId.NotFound: AccessKey 不存在',
  },
]

const settings: Settings = {
  theme: 'sky', activeConnId: 'c1', historyKeepDays: 30,
  autoRefreshSec: 5, maxDisplayRows: 2000, confirmDestructive: true,
  metaCacheEnabled: true, metaAutoRefreshMin: 30, defaultLimit: 1000,
}

const sqlFiles: SQLFile[] = [
  {
    id: 'f1', name: '日增量表行数核对', folder: '质量巡检',
    desc: '对比源表与目标表分区行数差异',
    content: `-- 日增量表行数核对
SELECT a.dt,
       a.src_cnt,
       b.dst_cnt,
       a.src_cnt - b.dst_cnt AS diff
FROM (
    SELECT dt, COUNT(1) AS src_cnt
    FROM ods_order_detail
    WHERE dt = '${'20261128'}'
    GROUP BY dt
) a
LEFT JOIN (
    SELECT dt, COUNT(1) AS dst_cnt
    FROM dwd_order_detail
    WHERE dt = '20261128'
    GROUP BY dt
) b ON a.dt = b.dt;`,
    updatedAt: now(), createdAt: now(),
  },
  {
    id: 'f2', name: '分区空值率巡检', folder: '质量巡检',
    desc: '核心字段空值率超过 5% 告警',
    content: `SELECT dt,
       COUNT(1) AS total,
       SUM(CASE WHEN id_card IS NULL THEN 1 ELSE 0 END) AS id_card_null
FROM dwd_person_info
WHERE dt = '20261128'
GROUP BY dt;`,
    updatedAt: now(), createdAt: now(),
  },
  {
    id: 'f3', name: '开放数据集导出', folder: '数据开放',
    desc: '按 irscode 导出开放目录清单',
    content: `SELECT irscode, dataset_name, update_cycle
FROM ods_open_dataset
WHERE irscode LIKE '11%'
LIMIT 1000;`,
    updatedAt: now(), createdAt: now(),
  },
  {
    id: 'f4', name: '临时排查', folder: '',
    desc: '',
    content: 'SELECT * FROM dwd_person_info LIMIT 20;',
    updatedAt: now(), createdAt: now(),
  },
]

// 预览用：label 就是表字段的中文注释，界面上渲染成「注释(字段名)」；
// 故意留一列没有注释，验证回落成纯字段名。
const columns = [
  { name: 'dt', type: 'string', label: '分区日期' },
  { name: 'dept_name', type: 'string', label: '部门名称' },
  { name: 'order_cnt', type: 'bigint', label: '订单量' },
  { name: 'amount', type: 'double', label: '金额' },
  { name: 'update_time', type: 'datetime', label: '数据更新时间' },
  { name: 'ext_info', type: 'string' },
]

const rawRows = [
  ['20261128', '省本级', '128934', '9821347.55', '2026-11-29 03:12:44', '{"province":"山西省","city":"省本级","biz_code":"06003041","channel":[{"code":"APP","cnt":98213},{"code":"WEB","cnt":21874},{"code":"MINI","cnt":8847}],"sync":{"batch":"20261129_0312","source":"ods_match_core_di","dirty":false,"trace_id":"5f2c1a7e-9c33-4a71-b0d8-1f7a2c6e9b41"}}'],
  ['20261128', '太原市', '88412', '6712098.10', '2026-11-29 03:12:44', '{"batch":"20261129_0312"}'],
  ['20261128', '大同市', '41207', '3120458.90', '2026-11-29 03:12:44', '{"batch":"20261129_0312"}'],
  ['20261128', '阳泉市', '19883', '1502334.25', '2026-11-29 03:12:44', '{"batch":"20261129_0312"}'],
  ['20261128', '长治市', '36711', '2789011.00', '2026-11-29 03:12:44', '{"batch":"20261129_0312"}'],
  ['20261128', '晋城市', '24310', '1877345.60', '2026-11-29 03:12:44', '{"batch":"20261129_0312"}'],
  ['20261128', '朔州市', '15920', '1201887.35', '2026-11-29 03:12:44', '{"batch":"20261129_0312"}'],
  ['20261128', '晋中市', '33108', '2534670.80', '2026-11-29 03:12:44', '{"batch":"20261129_0312"}'],
  ['20261128', '运城市', '39015', '2988110.45', '2026-11-29 03:12:44', '{"batch":"20261129_0312"}'],
  ['20261128', '忻州市', '22106', '1690223.15', '2026-11-29 03:12:44', '{"batch":"20261129_0312"}'],
  ['20261128', '临汾市', '35420', '2711560.70', '2026-11-29 03:12:44', '{"batch":"20261129_0312"}'],
  ['20261128', '吕梁市', '28904', '2204678.05', '2026-11-29 03:12:44', '{"batch":"20261129_0312"}'],
]

const history: HistoryEntry[] = [
  {
    id: 'h1', runId: 'r1', connId: 'c1', connName: '生产集群 odps_prod',
    instanceId: '20261129031244567gabcdef1', sql: "SELECT dt, dept_name, COUNT(1) FROM dwd_order_detail WHERE dt = '20261128' GROUP BY dt, dept_name;",
    summary: '按部门统计 2026-11-28 订单量', status: 'success',
    startedAt: now(), durationMs: 8420, rowCount: 12, error: '', logview: 'https://logview.odps.aliyun.com/logview/?h=x',
  },
  {
    id: 'h2', runId: 'r2', connId: 'c1', connName: '生产集群 odps_prod',
    instanceId: '20261129030512234gabcdef2', sql: 'SELECT * FROM ods_open_dataset WHERE irscode IS NULL LIMIT 100;',
    summary: '开放目录 irscode 缺失排查', status: 'failed',
    startedAt: now(), durationMs: 2310, rowCount: 0,
    error: 'ODPS-0130071: Semantic analysis exception - column irscode cannot be resolved',
    logview: '',
  },
  {
    id: 'h3', runId: 'r3', connId: 'c2', connName: 'Mock 演示库',
    instanceId: '20261129025500111gabcdef3', sql: 'SELECT COUNT(1) FROM demo_sales;',
    summary: '演示库计数', status: 'cancelled',
    startedAt: now(), durationMs: 1200, rowCount: 0, error: '用户取消', logview: '',
  },
]

const tables: TableInfo[] = [
  { name: 'dwd_order_detail', comment: '订单明细宽表', type: 'managed', partitioned: true, rows: 128934221, size: 48_233_472_000, lastModified: '2026-11-29 03:12', schema: 'sx_data_center' },
  { name: 'dwd_person_info', comment: '人口基础信息', type: 'managed', partitioned: true, rows: 43_882_110, size: 12_884_000_000, lastModified: '2026-11-29 02:58', schema: 'sx_data_center' },
  { name: 'ods_open_dataset', comment: '开放数据集目录', type: 'external', partitioned: false, rows: 1822, size: 1_204_000, lastModified: '2026-11-28 21:30', schema: 'sx_data_center' },
  { name: 'dws_dept_summary', comment: '部门日汇总', type: 'managed', partitioned: true, rows: 9_882_001, size: 2_100_000_000, lastModified: '2026-11-29 04:00', schema: 'sx_data_center' },
  { name: 'tmp_migration_check', comment: '', type: 'managed', partitioned: false, rows: 0, size: 0, lastModified: '2026-11-20 10:11', schema: 'sx_data_center' },
  { name: 'vw_dept_order_summary', comment: '部门订单汇总视图', type: 'VIRTUAL_VIEW', partitioned: false, rows: 0, size: 0, lastModified: '2026-11-29 05:20', schema: 'sx_data_center' },
]

// 造 1200 张表，用来验证「表特别多」时的列表渲染、搜索与刷新体验
for (let i = 1; i <= 1200; i++) {
  const n = String(i).padStart(4, '0')
  tables.push({
    name: `ods_open_dataset_${n}`,
    comment: i % 7 === 0 ? '' : `开放数据集 ${n} 同步表`,
    type: i % 11 === 0 ? 'external' : 'managed',
    partitioned: i % 3 !== 0,
    rows: (i * 137) % 900_000,
    size: ((i * 137) % 900_000) * 120,
    lastModified: `2026-11-${String(20 + (i % 9)).padStart(2, '0')} 0${i % 9}:12`,
    schema: 'sx_data_center',
  })
}

const tableDetail: TableDetail = {
  name: 'dwd_order_detail', comment: '订单明细宽表', owner: 'sx_data_center',
  type: 'MANAGED_TABLE', lifecycle: 365, rows: 128_934_221, size: 48_233_472_000,
  lastModified: '2026-11-29 03:12:41', partitioned: true,
  project: 'demo_project',
  created: '2025-08-14 09:22:10',
  lastDdl: '2026-11-20 17:41:02',
  lastAccess: '2026-11-29 03:12:41',
  fileNum: 12841,
  physicalSize: 19_293_388_800,
  isView: false,
  viewText: '',
  columns: [
    { name: 'order_id', type: 'string', comment: '订单号', notNull: true, isPart: false },
    { name: 'dept_code', type: 'string', comment: '部门编码', notNull: true, isPart: false },
    { name: 'amount', type: 'decimal(18,2)', comment: '金额', notNull: false, isPart: false },
    { name: 'create_time', type: 'datetime', comment: '创建时间', notNull: false, isPart: false },
    { name: 'dt', type: 'string', comment: '分区日期', notNull: true, isPart: true },
  ],
  partitions: [
    { spec: 'dt=20261129', rows: 421_883, size: 158_000_000, modified: '2026-11-29 03:12' },
    { spec: 'dt=20261128', rows: 468_112, size: 172_400_000, modified: '2026-11-28 03:12' },
    { spec: 'dt=20261127', rows: 455_209, size: 168_900_000, modified: '2026-11-27 03:12' },
  ],
}

const instances: InstanceInfo[] = [
  { id: '20261129031244567gabcdef1', connId: 'c1', owner: 'panlf', sql: "SELECT dt, dept_name, COUNT(1) FROM dwd_order_detail WHERE dt='20261128' GROUP BY dt, dept_name;", status: 'RUNNING', startedAt: now(), runningSec: 128, progress: 62, stage: 'SQLTask:MapReduce' },
  { id: '20261129030911234gabcdef9', connId: 'c1', owner: 'panlf', sql: 'INSERT OVERWRITE TABLE dws_dept_summary PARTITION (dt) SELECT ...', status: 'RUNNING', startedAt: now(), runningSec: 41, progress: 18, stage: 'SQLTask:Waiting' },
]

const resources: ResourceInfo[] = [
  { name: 'udf_mask.jar', type: 'jar', size: 1_884_221, created: '2026-11-20 09:11', comment: '脱敏 UDF' },
  { name: 'dim_city.csv', type: 'file', size: 88_120, created: '2026-11-18 14:02', comment: '城市维表' },
  { name: 'gen_report.py', type: 'py', size: 12_004, created: '2026-11-10 10:30', comment: '' },
]

const functions: FunctionInfo[] = [
  { name: 'MaskName', class: 'com.sx.udf.MaskName', resources: ['udf_mask.jar'], created: '2026-11-20 09:30' },
  { name: 'MaskIdCard', class: 'com.sx.udf.MaskIdCard', resources: ['udf_mask.jar'], created: '2026-11-20 09:30' },
]

const runStates = new Map<string, RunState>()
const runStages = new Map<string, StageInfo[]>()
let seq = 0

// 预览用：按执行进度造一份 M → R → J 的阶段快照，供执行链路图展示
function mockStages(step: number): StageInfo[] {
  const mk = (short: string, status: string, pct: number, workers: number, running: number, ir: number, or: number): StageInfo => ({
    id: `${short}_demo_job_0`, short, status, totalWorkers: workers, runningWorkers: running,
    inputRecords: ir, outputRecords: or, inputBytes: ir * 64, outputBytes: or * 48,
    inputOps: short.startsWith('M') ? ['TableScan'] : ['StreamLineRead'],
    outputOps: ['StreamLineWrite'], inputTables: ['demo.dwd_order_detail_di'],
    startTime: '', endTime: '', durationMs: pct >= 100 ? 3200 : 0, percent: pct,
  })
  const done = step >= 4
  if (done) {
    return [
      mk('M1', 'TERMINATED', 100, 8, 0, 1842300, 1842300),
      mk('M2', 'TERMINATED', 100, 6, 0, 902100, 902100),
      mk('R2_1', 'TERMINATED', 100, 6, 0, 1842300, 3261),
      mk('R2_2', 'TERMINATED', 100, 5, 0, 902100, 2140),
      mk('J3_1', 'TERMINATED', 100, 4, 0, 5401, 3261),
      mk('J3_2', 'TERMINATED', 100, 3, 0, 3261, 3261),
    ]
  }
  if (step <= 1) {
    return [
      mk('M1', 'RUNNING', 46 + step * 22, 8, 6, 1842300, 0),
      mk('M2', 'RUNNING', 30 + step * 22, 6, 4, 902100, 0),
      mk('R2_1', 'WAITING', 0, 6, 0, 0, 0),
      mk('R2_2', 'WAITING', 0, 5, 0, 0, 0),
      mk('J3_1', 'WAITING', 0, 4, 0, 0, 0),
      mk('J3_2', 'WAITING', 0, 3, 0, 0, 0),
    ]
  }
  if (step === 2) {
    return [
      mk('M1', 'TERMINATED', 100, 8, 0, 1842300, 1842300),
      mk('M2', 'TERMINATED', 100, 6, 0, 902100, 902100),
      mk('R2_1', 'RUNNING', 62, 6, 5, 1842300, 0),
      mk('R2_2', 'RUNNING', 41, 5, 3, 902100, 0),
      mk('J3_1', 'WAITING', 0, 4, 0, 0, 0),
      mk('J3_2', 'WAITING', 0, 3, 0, 0, 0),
    ]
  }
  return [
    mk('M1', 'TERMINATED', 100, 8, 0, 1842300, 1842300),
    mk('M2', 'TERMINATED', 100, 6, 0, 902100, 902100),
    mk('R2_1', 'TERMINATED', 100, 6, 0, 1842300, 3261),
    mk('R2_2', 'TERMINATED', 100, 5, 0, 902100, 2140),
    mk('J3_1', 'RUNNING', 74, 4, 4, 5401, 0),
    mk('J3_2', 'WAITING', 0, 3, 0, 0, 0),
  ]
}
// 预览里的窗口没有真实最大化，用一个开关模拟，方便看标题栏图标切换
let mockMaximised = false

// 预览用：按 runId 分开存分页数据，多面板切换时各自保持自己的结果集
// （真实后端按 runId 缓存，mock 若全局共用一个数组，旧面板会读到新查询的数据）
type MockSet = { title?: string; columns: { name: string; type: string; label?: string }[]; rows: string[][] }
const pageSetsByRun = new Map<string, MockSet[]>()
const plainSets = (): MockSet[] => [{ columns, rows: rawRows }]

const descSets = (): MockSet[] => [
  {
    title: '表信息',
    columns: [{ name: '属性', type: '' }, { name: '值', type: '' }],
    rows: [
      ['Owner', 'RAM$ascm-org-1605517819814:sjj_sxmgsjjc_sjc'],
      ['Project', 'sjj_sxmgsjjc_sjc'],
      ['TableComment', '档案馆讲座相关信息'],
      ['CreateTime', '2025-06-16 15:41:27'],
      ['LastDDLTime', '2025-06-16 15:41:27'],
      ['LastModifiedTime', '2026-11-24 04:42:37'],
      ['InternalTable', 'YES'],
      ['Size', '2512'],
    ],
  },
  {
    title: '列定义',
    columns: [{ name: '列名', type: '' }, { name: '类型', type: '' }, { name: '注释', type: '' }],
    rows: [
      ['dagjzxx_id', 'bigint', '主键'],
      ['dagjzxx_mc', 'string', '档案馆名称'],
      ['dagjzxx_dz', 'string', '地址'],
      ['dagjzxx_lxdh', 'string', '联系电话'],
      ['create_time', 'datetime', '创建时间'],
    ],
  },
  {
    title: '分区列',
    columns: [{ name: '列名', type: '' }, { name: '类型', type: '' }, { name: '注释', type: '' }],
    rows: [['ds', 'string', '分区日期']],
  },
]

function makeRun(sql: string, connId: string): RunState {
  seq += 1
  const conn = conns.find((c) => c.id === connId) ?? conns[0]
  const run: RunState = {
    runId: 'run' + seq, connId, connName: conn.name, project: conn.project,
    instanceId: '202611290' + String(seq).padStart(3, '0') + 'gabcdef',
    sql, status: 'running', progress: 12, stage: '提交作业',
    message: 'Instance ' + seq, startedAt: now(), durationMs: 0,
    resultSets: [], affectedRows: 0, logview: '', error: '', autoLimit: 1000,
  }
  runStates.set(run.runId, run)
  pageSetsByRun.set(run.runId, [])
  runStages.set(run.runId, mockStages(0))
  // 模拟异步推进
  let step = 0
  const timer = window.setInterval(() => {
    step += 1
    const cur = runStates.get(run.runId)
    if (!cur) { window.clearInterval(timer); return }
    runStages.set(run.runId, mockStages(step))
    if (step <= 3) {
      cur.progress = 12 + step * 26
      cur.stage = ['提交作业', 'SQLTask:Queue', 'SQLTask:Running', 'SQLTask:Fetching'][step] ?? 'Running'
      cur.durationMs = step * 1800
      return
    }
    window.clearInterval(timer)
    if (sql.toLowerCase().includes('error')) {
      cur.status = 'failed'
      cur.error = 'ODPS-0130071: Semantic analysis exception - column xxx cannot be resolved'
      cur.progress = 100
      cur.durationMs = 6400
      return
    }
    cur.status = 'success'
    cur.progress = 100
    cur.durationMs = 7400
    const isDesc = /^\s*(desc|describe)\b/i.test(sql)
    // DDL / DML 不发结果集，与真实 ODPS 行为一致
    const noResult = /^\s*(truncate|insert|create|drop|alter|delete|update|msck|grant|revoke|analyze|set)\b/i.test(sql)
    const sets = noResult ? [] : isDesc ? descSets() : plainSets()
    pageSetsByRun.set(run.runId, sets)
    cur.autoLimit = isDesc || noResult ? 0 : 1000
    cur.resultSets = sets.map((s, i) => ({
      index: i, title: s.title, columns: s.columns, rowCount: s.rows.length, truncated: false,
    }))
  }, 900)
  return run
}

function page(runId: string, setIndex: number, offset: number, limit: number): ResultPage {
  const sets = pageSetsByRun.get(runId) ?? []
  const s = sets[setIndex] ?? (sets.length ? sets[0] : plainSets()[0])
  return { columns: s.columns, rows: s.rows.slice(offset, offset + limit), offset, total: s.rows.length }
}

const app = {
  Bootstrap: async () => ({
    connections: conns, activeConnId: settings.activeConnId, settings,
    folders: ['质量巡检', '数据开放'], sqlFiles, favorites: ['dwd_order_detail'],
    app: { version: '1.0.0-mock', goVersion: 'go1.26', dataDir: 'C:\\AppData\\OdpsPilot', platform: 'windows/amd64' },
  }),
  GetAppInfo: async () => ({ version: '1.0.0-mock', goVersion: 'go1.26', dataDir: 'C:\\AppData\\OdpsPilot', platform: 'windows/amd64' }),
  ListConnections: async () => conns,
  SaveConnection: async (input: ConnectionInput) => {
    const idx = conns.findIndex((c) => c.id === input.id)
    const item: Connection = {
      id: input.id || 'c' + (conns.length + 1), name: input.name, project: input.project,
      endpoint: input.endpoint, tunnelHost: input.tunnelHost, accessId: input.accessId,
      accessIdMask: input.accessId.slice(0, 6) + '****', hasKey: true,
      desc: input.desc ?? '', mock: !!input.mock, status: 'unknown', lastTestedAt: now(), lastError: '',
    }
    if (idx >= 0) { conns[idx] = item } else { conns.push(item) }
    return item
  },
  DeleteConnection: async (id: string) => {
    const i = conns.findIndex((c) => c.id === id)
    if (i >= 0) conns.splice(i, 1)
  },
  DisconnectConnection: async (id: string) => {
    const c = conns.find((x) => x.id === id)!
    c.status = 'disconnected'
    c.lastError = ''
    return c
  },
  TestConnection: async (id: string) => {
    const c = conns.find((x) => x.id === id)!
    c.status = 'connected'
    c.lastTestedAt = now()
    c.lastError = ''
    return c
  },
  ActivateConnection: async (id: string) => { settings.activeConnId = id },
  ExportConnections: async () => 'C:\\Temp\\odpspilot-connections.json',
  ImportConnections: async () => ({ imported: 2, failed: [] }),
  RunSQL: async (connId: string, sql: string) => makeRun(sql, connId).runId,
  CancelRun: async (runId: string) => {
    const r = runStates.get(runId)
    if (r && r.status === 'running') { r.status = 'cancelled'; r.error = '用户取消' }
  },
  DropRun: async (runId: string) => { runStates.delete(runId); runStages.delete(runId) },
  GetRun: async (runId: string) => runStates.get(runId) ?? makeRun('', 'c1'),
  GetRunStages: async (runId: string): Promise<StageInfo[]> => runStages.get(runId) ?? [],
  GetResultPage: async (runId: string, setIndex: number, offset: number, limit: number) => page(runId, setIndex, offset, limit),
  GetRunLogs: async (): Promise<LogLine[]> => [
    { time: '03:12:44', level: 'INFO', text: 'Instance 提交成功' },
    { time: '03:12:46', level: 'INFO', text: 'SQLTask 进入队列' },
    { time: '03:13:02', level: 'WARN', text: '分区裁剪生效，扫描 1 个分区' },
    { time: '03:13:20', level: 'SUCCESS', text: '执行完成，返回 12 行' },
  ],
  RecentRuns: async () => [...runStates.values()],
  FormatSQL: async (sql: string) => sql,
  PrecheckSQL: async (): Promise<PrecheckResult> => ({
    ok: true, scannedParts: 1, estimatedMb: 172.4, estimatedCost: 0.0035,
    issues: [
      { level: 'info', title: '分区裁剪生效', hint: 'WHERE 条件命中 1 个分区 dt=20261128' },
      { level: 'warn', title: '全表扫描风险', hint: '建议补充 dt 条件以缩小扫描范围' },
    ],
    summary: '预计扫描 1 个分区 / 172.4 MB',
  }),
  ExportResult: async () => 'C:\\Temp\\odps-result-20261129.csv',
  ListHistory: async () => history,
  ClearHistory: async (connId: string) => {
    if (!connId) { history.length = 0; return }
    for (let i = history.length - 1; i >= 0; i--) if (history[i].connId === connId) history.splice(i, 1)
  },
  DeleteHistory: async (id: string) => {
    const i = history.findIndex((h) => h.id === id)
    if (i >= 0) history.splice(i, 1)
  },
  ListSQLFiles: async () => sqlFiles,
  ListFolders: async () => ['质量巡检', '数据开放'],
  SaveSQLFile: async (f: SQLFile) => {
    // 与后端一致：新建时补 id 与 .sql 后缀，前端拿到的必须是最终落盘的那份
    const name = f.name.trim().toLowerCase().endsWith('.sql') ? f.name : f.name + '.sql'
    const i = sqlFiles.findIndex((x) => x.id === f.id)
    if (i >= 0) {
      sqlFiles[i] = { ...f, name }
      return sqlFiles[i]
    }
    const item: SQLFile = { ...f, id: f.id || 'f' + (sqlFiles.length + 1), name }
    sqlFiles.push(item)
    return item
  },
  DeleteSQLFile: async (id: string) => {
    const i = sqlFiles.findIndex((x) => x.id === id)
    if (i >= 0) sqlFiles.splice(i, 1)
  },
  CreateFolder: async () => undefined,
  DeleteFolder: async () => undefined,
  ImportSQLFile: async () => sqlFiles[0],
  ListTables: async (_connId: string, keyword: string, force: boolean) => {
    const kw = (keyword || '').trim().toLowerCase()
    const filtered = kw
      ? tables.filter((t) => t.name.toLowerCase().includes(kw) || t.comment.includes(kw))
      : tables
    return {
      tables: filtered,
      total: tables.length,
      fetchedAt: '2026-11-30 08:12:00',
      fromCache: !force,
      ageSec: force ? 0 : 1680,
      warning: '',
    }
  },
  RefreshTables: async (_connId: string) => ({
    tables,
    total: tables.length,
    fetchedAt: '2026-11-30 08:39:00',
    fromCache: false,
    ageSec: 0,
    warning: '',
  }),
  GetTable: async (_connId: string, name: string) => {
    // 名字里带 vw_ 的当视图，方便预览「视图定义」页
    if (name.startsWith('vw_')) {
      return {
        ...tableDetail, name, type: 'VIRTUAL_VIEW', isView: true, partitioned: false,
        rows: 0, size: 0, fileNum: 0, physicalSize: 0,
        viewText: "SELECT dt,\n       dept_code,\n       COUNT(1) AS order_cnt,\n       SUM(amount) AS total_amount\nFROM dwd_order_detail\nWHERE dt >= '20261125'\nGROUP BY dt, dept_code;",
        partitions: [],
      }
    }
    return { ...tableDetail, name }
  },
  GetTableGrants: async (_connId: string, name: string) => ({
    table: name,
    grants: [
      { principal: 'user/RAM$1805893180:sjj_sxmgsjjc_sjc', kind: 'USER', name: 'sjj_sxmgsjjc_sjc', source: 'ACL', privileges: ['Select', 'Describe'] },
      { principal: 'role/role_project_admin', kind: 'ROLE', name: 'role_project_admin', source: 'POLICY', privileges: ['odps:*'] },
      { principal: 'package/package_share_read', kind: 'PACKAGE', name: 'package_share_read', source: 'PACKAGE', privileges: ['Select'] },
    ],
    raw: '',
    error: '',
  }),
  GetMetaCacheInfo: async () => ({
    connId: 'c1', tables: tables.length, fetchedAt: '2026-11-30 08:12:00',
    ageSeconds: 1680, fileBytes: 268_400, detailCount: 2,
  }),
  ClearMetaCache: async () => undefined,
  GetDataDirInfo: async () => ({
    current: 'C:\\Users\\Breeze\\AppData\\Roaming\\OdpsPilot',
    default: 'C:\\Users\\Breeze\\AppData\\Roaming\\OdpsPilot',
    custom: false,
    configFile: 'C:\\Users\\Breeze\\AppData\\Roaming\\OdpsPilot\\config.json',
    cacheDir: 'C:\\Users\\Breeze\\AppData\\Roaming\\OdpsPilot\\cache',
    logDir: 'C:\\Users\\Breeze\\AppData\\Roaming\\OdpsPilot\\logs',
    writable: true,
    exists: true,
  }),
  ChooseDataDir: async () => 'D:\\OdpsPilotData',
  ApplyDataDir: async (p: string) => p,
  ResetDataDir: async () => undefined,
  OpenDataDir: async () => undefined,
  OpenLogDir: async () => undefined,
  RestartApp: () => undefined,
  PreviewTable: async (_c: string, _n: string, limit: number) => {
    const s = plainSets()[0]
    return { columns: s.columns, rows: s.rows.slice(0, limit), offset: 0, total: s.rows.length }
  },
  ListFavorites: async () => ['dwd_order_detail'],
  ToggleFavorite: async () => true,
  ListRunning: async () => instances,
  TerminateInstance: async () => undefined,
  GetInstanceLog: async (_connId: string, instanceId: string): Promise<InstanceLog> => ({
    instanceId: instanceId || '20261129031244567gabcdef1',
    taskName: 'AnonymousSQLTask',
    status: instanceId === '20261129030512234gabcdef2' ? 'TERMINATED' : 'SUCCESS',
    owner: 'sxmgsjjc_sjc', startTime: '2026-11-29 03:12:44', endTime: '2026-11-29 03:12:52',
    durationMs: 8420,
    logview: 'https://logview.odps.aliyun.com/logview/?h=x',
    tasks: [
      {
        name: 'AnonymousSQLTask', type: 'SQL',
        status: instanceId === '20261129030512234gabcdef2' ? 'FAILED' : 'SUCCESS',
        startTime: '2026-11-29 03:12:45', endTime: '2026-11-29 03:12:52', durationMs: 7120,
      },
    ],
    stages: instanceId === '20261129030512234gabcdef2'
      ? [{
          id: 'M1_dwd_order_detail_di_20261129031244567gabcdef1_SQL_0_1_0_job_0', short: 'M1',
          status: 'KILLED', totalWorkers: 6, runningWorkers: 4,
          inputRecords: 320400, outputRecords: 0, inputBytes: 142068314, outputBytes: 0,
          inputOps: ['TableScan1'], outputOps: ['StreamLineWrite1'],
          inputTables: ['sjj_sxmgsjjc_sjc.dwd_order_detail_di'],
          startTime: '2026-11-29 03:12:47', endTime: '2026-11-29 03:12:52', durationMs: 5120, percent: 17,
          workers: [0, 1, 2, 3].map((i) => ({
            id: `M1#${i}_0`, status: 'RUNNING', type: 'Normal',
            startTime: '2026-11-29 03:12:47', endTime: '2026-11-29 03:12:52', durationMs: 5120,
            inputOps: ['TableScan1'], inputRecords: 53400, inputBytes: 23678052,
            outputOps: ['StreamLineWrite1'], outputRecords: 0, outputBytes: 0,
            tables: ['sjj_sxmgsjjc_sjc.dwd_order_detail_di'], cluster: 'HybridOdpsCluster-A',
          })),
        }]
      : [
          {
            id: 'R2_1_dwd_order_detail_di_20261129031244567gabcdef1_SQL_0_1_0_job_0', short: 'R2_1',
            status: 'TERMINATED', totalWorkers: 12, runningWorkers: 0,
            inputRecords: 1842300, outputRecords: 3261, inputBytes: 716038144, outputBytes: 1284096,
            inputOps: ['StreamLineRead1'], outputOps: ['StreamLineWrite2'],
            inputTables: ['sjj_sxmgsjjc_sjc.dwd_order_detail_di'],
            startTime: '2026-11-29 03:12:47', endTime: '2026-11-29 03:12:51', durationMs: 4120, percent: 100,
            workers: [0, 1, 2].map((i) => ({
              id: `R2_1#${i}_0`, status: 'Terminated', type: 'Normal',
              startTime: '2026-11-29 03:12:47', endTime: '2026-11-29 03:12:51', durationMs: 3800 + i * 90,
              inputOps: ['StreamLineRead1'], inputRecords: 614100 - i * 1200, inputBytes: 238679381,
              outputOps: ['StreamLineWrite2'], outputRecords: 1087, outputBytes: 428032,
              tables: [], cluster: 'HybridOdpsCluster-A',
            })),
          },
          {
            id: 'M1_dwd_order_detail_di_20261129031244567gabcdef1_SQL_0_1_0_job_0', short: 'M1',
            status: 'TERMINATED', totalWorkers: 6, runningWorkers: 0,
            inputRecords: 1842300, outputRecords: 1842300, inputBytes: 4281043200, outputBytes: 716038144,
            inputOps: ['TableScan1'], outputOps: ['StreamLineWrite1'],
            inputTables: ['sjj_sxmgsjjc_sjc.dwd_order_detail_di'],
            startTime: '2026-11-29 03:12:45', endTime: '2026-11-29 03:12:47', durationMs: 2140, percent: 100,
            workers: [0, 1, 2, 3, 4, 5].map((i) => ({
              id: `M1#${i}_0`, status: 'Terminated', type: 'Normal',
              startTime: '2026-11-29 03:12:45', endTime: '2026-11-29 03:12:47', durationMs: 2000 + i * 20,
              inputOps: ['TableScan1'], inputRecords: 307050, inputBytes: 713507200,
              outputOps: ['StreamLineWrite1'], outputRecords: 307050, outputBytes: 119339690,
              tables: ['sjj_sxmgsjjc_sjc.dwd_order_detail_di'], cluster: 'HybridOdpsCluster-A',
            })),
          },
        ],
    summary: instanceId === '20261129030512234gabcdef2'
      ? [
          'SQL: SELECT * FROM ods_open_dataset WHERE irscode IS NULL LIMIT 100;',
          '',
          'ODPS-0130071:[1,15] Semantic analysis exception - column irscode cannot be resolved',
          'Failed with 1 error(s) in 0.42s',
        ].join('\n')
      : [
          'SQL: SELECT ds, channel, COUNT(DISTINCT order_id) AS order_cnt, SUM(pay_amount) AS gmv',
          'FROM dwd_order_detail_di WHERE ds = \'20261129\' GROUP BY ds, channel;',
          '',
          'Task Type: SQL',
          'Input: sjj_sxmgsjjc_sjc.dwd_order_detail_di(ds=20261129)',
          'Output: sjj_sxmgsjjc_sjc.anonymous_result_1',
          'Records: 1,842,300 in / 3,261 out',
          'Cost: CPU 12.4s, Memory 3.1 GB, CU 1.83',
        ].join('\n'),
    plan: '{\n  "stages": [\n    { "id": "M1_1", "type": "MAP", "workers": 6 },\n    { "id": "R2_1", "type": "REDUCE", "workers": 12 }\n  ]\n}',
    detail: '{\n  "taskname": "AnonymousSQLTask",\n  "type": "SQL",\n  "status": "SUCCESS",\n  "settings": { "odps.sql.mapper.split.size": "256" },\n  "cost": { "cpu": 12.4, "memoryGB": 3.1 }\n}',
    lines: instanceId === '20261129030512234gabcdef2'
      ? [
          { time: '03:12:45', level: 'INFO', text: 'Task AnonymousSQLTask (SQL) RUNNING' },
          { time: '03:12:52', level: 'ERROR', text: 'Task AnonymousSQLTask (SQL) FAILED · 耗时 7.1s' },
          { time: '03:12:52', level: 'ERROR', text: 'ODPS-0130071:[1,15] Semantic analysis exception - column irscode cannot be resolved' },
          { time: '03:12:52', level: 'WARN', text: 'Instance 20261129030512234gabcdef2 已终止，未产出结果集' },
        ]
      : [
          { time: '03:12:44', level: 'INFO', text: '提交 SQL 作业到项目 sjj_sxmgsjjc_sjc' },
          { time: '03:12:45', level: 'INFO', text: 'Task AnonymousSQLTask (SQL) RUNNING' },
          { time: '03:12:47', level: 'INFO', text: 'Stage M1_1 完成，输入 1,842,300 条' },
          { time: '03:12:52', level: 'SUCCESS', text: 'Task AnonymousSQLTask (SQL) SUCCESS · 耗时 7.1s' },
          { time: '03:12:52', level: 'SUCCESS', text: 'Instance 20261129031244567gabcdef1 执行完成' },
        ],
  }),
  GetLogviewURL: async () => 'https://logview.odps.aliyun.com/logview/?h=x',
  ListResources: async () => resources,
  ListFunctions: async () => functions,
  DeleteResource: async () => undefined,
  GetSettings: async () => settings,
  SaveSettings: async (s: Settings) => { Object.assign(settings, s) },
  Minimise: () => undefined,
  ToggleMaximise: () => { mockMaximised = !mockMaximised },
  IsMaximised: async () => mockMaximised,
  CloseApp: () => undefined,
  OpenExternal: async () => undefined,

  // ---- 数据导入（浏览器预览用）----
  ChooseImportFile: async () => demoImportPreview(',', 'utf-8', true),
  PreviewImport: async (_path: string, opt: { delimiter: string; hasHeader: boolean; encoding: string }) =>
    demoImportPreview(opt.delimiter, opt.encoding, opt.hasHeader),
  ImportTableData: async (req: { table: string; path: string; partition: string }) => {
    const total = 480
    for (let i = 1; i <= 10; i++) {
      await new Promise((r) => setTimeout(r, 160))
      emitMockEvent('import:progress', {
        table: req.table,
        stage: '写入数据',
        percent: Math.round((i / 10) * 96),
        message: `已写入 ${Math.round((total * i) / 10)} 行`,
      })
    }
    return {
      table: req.table,
      rows: total,
      skipped: 0,
      elapsedMs: 1650,
      partition: req.partition || '',
      message: `已写入 ${total} 行，耗时 1.7s`,
    }
  },
  CancelImport: () => undefined,
}

// 浏览器预览时模拟"用户选了一个 CSV 文件"
function demoImportPreview(delimiter: string, encoding: string, hasHeader: boolean) {
  const d = delimiter || ','
  const header = ['order_id', 'dt', 'dept_name', 'amount', 'create_time']
  const raw = [
    ['20261129001', '20261129', '华东大区', '1288.50', '2026-11-29 09:12:31'],
    ['20261129002', '20261129', '华南大区', '860.00', '2026-11-29 09:15:02'],
    ['20261129003', '20261129', '华北大区', '2310.75', '2026-11-29 09:20:44'],
    ['20261129004', '20261129', '西南大区', '455.20', '2026-11-29 09:31:18'],
  ]
  void d
  return {
    path: 'C:////Users////demo////Downloads////order_detail_20261129.csv',
    name: 'order_detail_20261129.csv',
    size: 182_400,
    delimiter,
    encoding,
    hasHeader,
    header: hasHeader ? header : [],
    rows: raw,
    scanLines: raw.length,
  }
}

// 浏览器预览里没有 Wails 的 runtime，用内存事件总线代替
const mockListeners: Record<string, ((...a: unknown[]) => void)[]> = {}
;(window as unknown as { runtime?: unknown }).runtime = {
  EventsOn(name: string, cb: (...a: unknown[]) => void) {
    ;(mockListeners[name] ||= []).push(cb)
  },
  EventsOff(name: string) {
    delete mockListeners[name]
  },
}

function emitMockEvent(name: string, payload: unknown) {
  for (const cb of mockListeners[name] || []) cb(payload)
}

// Wails 通过网络/序列化传值，每次调用都是新对象。
// 这里必须深拷贝，否则界面拿到的是同一个可变引用，Vue 响应式不会触发。
function clone<T>(v: T): T {
  return v === undefined || v === null || typeof v !== 'object' ? v : JSON.parse(JSON.stringify(v))
}

const bridged: Record<string, unknown> = {}
for (const [key, fn] of Object.entries(app)) {
  bridged[key] = typeof fn === 'function'
    ? async (...args: unknown[]) => clone(await (fn as (...a: unknown[]) => unknown)(...args))
    : fn
}

;(window as unknown as { go: unknown }).go = { main: { App: bridged } }
