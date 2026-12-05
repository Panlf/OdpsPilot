<script setup lang="ts">
/**
 * 表数据导入弹窗。
 * 流程：选文件 → 确认解析参数 → 核对列对应关系 → 指定分区/写入方式 → 上传并显示进度。
 */
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import DropSelect from '../components/DropSelect.vue'
import Icon from '../components/Icon.vue'
import Modal from '../components/Modal.vue'
import { api, onEvent } from '../lib/api'
import { askConfirm, errText, fmtBytes, toast } from '../lib/util'
import type { ImportPreview, ImportResult, TableDetail } from '../types'

const props = defineProps<{ connId: string; detail: TableDetail }>()
const emit = defineEmits<{ (e: 'close'): void; (e: 'done'): void }>()

const preview = ref<ImportPreview | null>(null)
const loading = ref(false)
const importing = ref(false)
const progress = ref(0)
const stage = ref('')
const message = ref('')
const error = ref('')
const result = ref<ImportResult | null>(null)
const showPreview = ref(false)

const form = reactive({
  delimiter: ',',
  encoding: 'utf-8',
  hasHeader: true,
  partition: '',
  createPartition: true,
  overwrite: false,
})

// 文件列 → 目标列名，空串表示该列不导入
const mapping = ref<string[]>([])

const targetColumns = computed(() => props.detail.columns.filter((c) => !c.isPart))
const partitioned = computed(() => props.detail.partitioned)

const fileColumns = computed(() => {
  const pv = preview.value
  if (!pv) return []
  if (pv.header.length) return pv.header
  // 无表头时用首行的列数给个占位名
  const n = pv.rows[0]?.length || 0
  return Array.from({ length: n }, (_, i) => `第 ${i + 1} 列`)
})

const mappingRows = computed(() =>
  fileColumns.value.map((name, i) => ({
    index: i,
    name,
    sample: preview.value?.rows[0]?.[i] ?? '',
    target: mapping.value[i] || '',
  })),
)

const mappedCount = computed(() => mapping.value.filter(Boolean).length)

const delimiterOptions = [
  { value: ',', label: '逗号 ,' },
  { value: '\t', label: '制表符 Tab' },
  { value: ';', label: '分号 ;' },
  { value: '|', label: '竖线 |' },
]
const encodingOptions = [
  { value: 'utf-8', label: 'UTF-8' },
  { value: 'gbk', label: 'GBK / GB18030' },
]
const targetOptions = computed(() => [
  { value: '', label: '（不导入）' },
  ...targetColumns.value.map((c) => ({ value: c.name, label: c.name, hint: c.type })),
])

function reset() {
  preview.value = null
  result.value = null
  error.value = ''
  progress.value = 0
  stage.value = ''
  message.value = ''
  mapping.value = []
  form.delimiter = ','
  form.encoding = 'utf-8'
  form.hasHeader = true
  form.partition = ''
  form.createPartition = true
  form.overwrite = false
}

/**
 * 自动建立列对应关系。
 * 只要表头能和目标列名对上，就整体按名字匹配，对不上的列留空——
 * 否则会出现"dept_name 按位置写进 amount"这种错位，比留空危险得多。
 * 表头完全对不上（或没有表头）时才退化为按位置对应。
 */
function rebuildMapping() {
  const pv = preview.value
  if (!pv) return
  const cols = targetColumns.value
  const byName = new Map(cols.map((c) => [c.name.toLowerCase(), c.name]))
  const used = new Set<string>()
  const n = pv.header.length || (pv.rows[0]?.length ?? 0)

  const nameMatched =
    pv.hasHeader && pv.header.some((h) => byName.has(String(h).trim().toLowerCase()))

  mapping.value = Array.from({ length: n }, (_, i) => {
    if (nameMatched) {
      const hit = byName.get(String(pv.header[i] || '').trim().toLowerCase())
      if (hit && !used.has(hit)) {
        used.add(hit)
        return hit
      }
      return ''
    }
    const byPos = cols[i]?.name
    if (byPos && !used.has(byPos)) {
      used.add(byPos)
      return byPos
    }
    return ''
  })
}

async function pickFile() {
  error.value = ''
  loading.value = true
  try {
    const pv = await api.chooseImportFile()
    if (!pv) return // 用户取消
    preview.value = pv
    form.delimiter = pv.delimiter || ','
    form.encoding = pv.encoding || 'utf-8'
    form.hasHeader = pv.hasHeader
    rebuildMapping()
  } catch (e) {
    error.value = errText(e)
  } finally {
    loading.value = false
  }
}

async function reparse() {
  const pv = preview.value
  if (!pv || importing.value) return
  loading.value = true
  error.value = ''
  try {
    const next = await api.previewImport(pv.path, {
      delimiter: form.delimiter,
      hasHeader: form.hasHeader,
      encoding: form.encoding,
    })
    preview.value = next
    rebuildMapping()
  } catch (e) {
    error.value = errText(e)
  } finally {
    loading.value = false
  }
}

async function start() {
  const pv = preview.value
  if (!pv || importing.value) return
  error.value = ''

  if (mappedCount.value === 0) {
    error.value = '至少要把一列对应到目标表字段'
    return
  }
  if (partitioned.value && !form.partition.trim()) {
    error.value = '分区表必须填写分区值，例如 dt=20261129'
    return
  }
  if (form.overwrite) {
    const ok = await askConfirm({
      title: '覆盖写入',
      text: partitioned.value
        ? `确认覆盖分区 ${form.partition.trim()} 的现有数据？`
        : `确认覆盖表 ${props.detail.name} 的现有数据？`,
      notes: [partitioned.value ? '写入前会先清空该分区的现有数据' : '写入前会先清空该表的现有数据', '该操作不可恢复'],
      okText: '覆盖导入',
    })
    if (!ok) return
  }

  importing.value = true
  progress.value = 0
  stage.value = '准备中'
  message.value = ''
  try {
    const res = await api.importTableData({
      connId: props.connId,
      table: props.detail.name,
      path: pv.path,
      options: { delimiter: form.delimiter, hasHeader: form.hasHeader, encoding: form.encoding },
      partition: form.partition.trim(),
      createPartition: form.createPartition,
      overwrite: form.overwrite,
      columns: mapping.value,
    })
    result.value = res
    progress.value = 100
    stage.value = '完成'
    toast(`导入完成：${res.rows} 行`, 'ok')
    emit('done')
  } catch (e) {
    error.value = errText(e)
  } finally {
    importing.value = false
  }
}

function cancelImport() {
  void api.cancelImport()
}

let offProgress: (() => void) | null = null

onMounted(() => {
  offProgress = onEvent('import:progress', (...args: unknown[]) => {
    const p = args[0] as { stage?: string; percent?: number; message?: string } | undefined
    if (!p) return
    if (typeof p.percent === 'number') progress.value = Math.max(progress.value, Math.min(100, p.percent))
    if (p.stage) stage.value = p.stage
    if (p.message) message.value = p.message
  })
})

onBeforeUnmount(() => {
  offProgress?.()
  // 关窗时若还在导入，主动中止，避免后台一直跑
  if (importing.value) void api.cancelImport()
})
</script>

<template>
  <Modal :title="`导入数据 → ${detail.name}`" wide @close="emit('close')">
    <div v-if="error" class="err-box">{{ error }}</div>

    <!-- 导入中与完成后只显示进度，避免关键信息被设置项挤出视野 -->
    <div v-if="importing || result" class="imp-progress-card">
      <div class="row">
        <b>{{ stage || '导入中' }}</b>
        <span class="spacer" />
        <span class="mono faint">{{ progress }}%</span>
      </div>
      <div class="prog" style="width: 100%"><i :style="{ width: progress + '%' }" /></div>
      <div v-if="message" class="faint" style="font-size: 11.5px">{{ message }}</div>
      <div v-if="result" class="imp-done">
        <Icon name="check" :size="14" />
        {{ result.message }}
      </div>
    </div>

    <template v-if="!importing && !result">
    <!-- 选择文件 -->
    <div class="imp-file">
      <button class="btn sm" :disabled="importing || loading" @click="pickFile">
        <Icon name="file" :size="13" />{{ preview ? '重新选择' : '选择文件' }}
      </button>
      <div v-if="preview" class="imp-file-meta">
        <b>{{ preview.name }}</b>
        <span class="faint">{{ fmtBytes(preview.size) }}</span>
      </div>
      <div v-else class="faint" style="font-size: 11.5px">
        支持 CSV / TSV / TXT，自动识别分隔符与编码（UTF-8、GBK）
      </div>
    </div>

    <template v-if="preview">
      <!-- 解析参数 -->
      <div class="field-grid">
        <div class="field">
          <label>分隔符</label>
          <DropSelect v-model="form.delimiter" :options="delimiterOptions" block :disabled="importing" @change="reparse" />
        </div>
        <div class="field">
          <label>编码</label>
          <DropSelect v-model="form.encoding" :options="encodingOptions" block :disabled="importing" @change="reparse" />
        </div>
      </div>
      <label class="checkbox">
        <input v-model="form.hasHeader" type="checkbox" :disabled="importing" @change="reparse" />
        首行是列名（表头）
      </label>

      <!-- 列对应 -->
      <div class="imp-sec">
        <div class="imp-sec-head">
          <b>列对应</b>
          <span class="faint">已映射 {{ mappedCount }} / {{ targetColumns.length }} 个字段</span>
        </div>
        <div class="imp-map">
          <div v-for="row in mappingRows" :key="row.index" class="imp-map-row">
            <span class="imp-src mono">{{ row.name }}</span>
            <span class="imp-sample faint">{{ row.sample || '—' }}</span>
            <span class="imp-arrow">→</span>
            <DropSelect
              v-model="mapping[row.index]"
              :options="targetOptions"
              placeholder="（不导入）"
              :disabled="importing"
              block
            />
          </div>
        </div>
        <div v-if="mappingRows.length === 0" class="empty" style="padding: 16px">文件里没有读到数据</div>
      </div>

      <!-- 分区 -->
      <div v-if="partitioned" class="field">
        <label>目标分区</label>
        <input
          v-model="form.partition"
          class="input mono"
          placeholder="如 dt=20261129，多级分区用逗号分隔：pt=a,dt=b"
          :disabled="importing"
        />
        <label class="checkbox" style="margin-top: 2px">
          <input v-model="form.createPartition" type="checkbox" :disabled="importing" />
          分区不存在时自动创建
        </label>
      </div>

      <!-- 写入方式 -->
      <div class="field">
        <label>写入方式</label>
        <label class="checkbox">
          <input v-model="form.overwrite" type="checkbox" :disabled="importing" />
          覆盖写入（清空{{ partitioned ? '该分区' : '整表' }}现有数据，默认追加）
        </label>
      </div>

      <!-- 数据预览（默认收起，避免挤占映射区） -->
      <div v-if="preview.rows.length" class="imp-preview">
        <button class="imp-sec-head imp-toggle" @click="showPreview = !showPreview">
          <b>数据样例</b>
          <span class="faint">前 {{ preview.rows.length }} 行</span>
          <span class="spacer" />
          <Icon name="chev" :size="12" :style="{ transform: showPreview ? 'rotate(180deg)' : 'none' }" />
        </button>
        <div v-show="showPreview" class="imp-preview-body">
          <table class="grid">
            <thead>
              <tr>
                <th v-for="(h, i) in fileColumns" :key="i">{{ h }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(r, ri) in preview.rows" :key="ri">
                <td v-for="(c, ci) in r" :key="ci" class="mono">{{ c }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </template>
    </template>

    <template #footer>
      <button v-if="importing" class="btn sm danger" @click="cancelImport">取消导入</button>
      <span class="spacer" />
      <button class="btn sm" :disabled="importing" @click="emit('close')">
        {{ result ? '关闭' : '取消' }}
      </button>
      <button
        v-if="!result"
        class="btn primary sm"
        :disabled="!preview || loading || importing || mappedCount === 0"
        @click="start"
      >
        <Icon name="up" :size="13" />{{ importing ? '导入中…' : '开始导入' }}
      </button>
    </template>
  </Modal>
</template>

<style scoped>
/* modal-body 是 flex 列容器，默认会把子块压扁；这里禁止收缩，内容多了交给外层滚动 */
.imp-file,
.imp-sec,
.imp-preview,
.imp-progress-card,
.imp-done,
.field,
.field-grid,
.checkbox {
  flex: none;
}

.imp-file {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  padding: 10px 12px;
  border: 1px dashed var(--border2);
  border-radius: var(--rs);
  background: var(--elev);
}
.imp-file-meta {
  display: flex;
  align-items: baseline;
  gap: 8px;
  font-size: 12px;
}
.imp-file-meta b {
  font-family: var(--mono);
}

.imp-sec {
  border: 1px solid var(--border);
  border-radius: var(--rs);
  overflow: hidden;
}
.imp-sec-head {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  background: var(--elev);
  border-bottom: 1px solid var(--border);
  font-size: 11.5px;
}
.imp-toggle {
  width: 100%;
  text-align: left;
  cursor: pointer;
  transition: var(--t);
}
.imp-toggle:hover {
  background: var(--hover);
}

.imp-map {
  max-height: 208px;
  overflow: auto;
  padding: 6px;
}
.imp-map-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 3px 6px;
  border-radius: 7px;
}
.imp-map-row:hover {
  background: var(--hover);
}
.imp-src {
  width: 132px;
  flex: none;
  font-size: 11.5px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.imp-sample {
  flex: 1;
  min-width: 0;
  font-size: 11px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.imp-arrow {
  color: var(--faint);
  flex: none;
  font-size: 12px;
  line-height: 1;
}
.imp-map-row :deep(.ds) {
  flex: 1;
  min-width: 160px;
}

.imp-preview {
  border: 1px solid var(--border);
  border-radius: var(--rs);
  overflow: hidden;
}
.imp-preview-body {
  max-height: 104px;
  overflow: auto;
}
.imp-preview-body table.grid {
  font-size: 11px;
}
.imp-preview-body table.grid thead th {
  padding: 5px 10px;
}
.imp-preview-body table.grid tbody td {
  padding: 4px 10px;
  max-width: 180px;
}

.imp-progress-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px;
  border: 1px solid var(--border);
  border-radius: var(--rs);
  background: var(--elev);
  font-size: 12px;
}
.imp-done {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 9px 11px;
  border-radius: var(--rs);
  border: 1px solid rgba(74, 167, 132, 0.4);
  background: rgba(74, 167, 132, 0.08);
  color: var(--ok);
  font-size: 11.5px;
}
</style>
