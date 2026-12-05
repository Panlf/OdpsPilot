<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import Icon from './Icon.vue'
import Modal from './Modal.vue'
import { copyText, toast } from '../lib/util'
import type { Column } from '../types'

const props = withDefaults(
  defineProps<{
    columns: Column[]
    rows: string[][]
    total?: number
    truncated?: boolean
    emptyText?: string
    pageSize?: number
  }>(),
  { total: 0, truncated: false, emptyText: '暂无数据', pageSize: 100 },
)

const filter = ref('')
const sortIdx = ref(-1)
const sortDir = ref<1 | -1>(-1)
const page = ref(0)

watch(
  () => props.rows,
  () => {
    page.value = 0
  },
)

const numericRe = /^(bigint|int|double|decimal|float|smallint|tinyint)/i
function isNum(col: Column | undefined): boolean {
  return Boolean(col && numericRe.test(col.type || ''))
}

// 表头文案：有中文注释就显示「注释(字段名)」，没有就只显示字段名
function headerText(c: Column): string {
  return c.label ? `${c.label}(${c.name})` : c.name
}

const filtered = computed(() => {
  const q = filter.value.trim().toLowerCase()
  if (!q) return props.rows
  return props.rows.filter((r) => r.some((c) => (c || '').toLowerCase().includes(q)))
})

const sorted = computed(() => {
  const idx = sortIdx.value
  if (idx < 0) return filtered.value
  const col = props.columns[idx]
  const dir = sortDir.value
  const copy = [...filtered.value]
  copy.sort((a, b) => {
    const x = a[idx] ?? ''
    const y = b[idx] ?? ''
    if (isNum(col)) {
      const nx = Number(x)
      const ny = Number(y)
      if (!Number.isNaN(nx) && !Number.isNaN(ny)) return (nx - ny) * dir
    }
    return x.localeCompare(y, 'zh-CN') * dir
  })
  return copy
})

const pageCount = computed(() => Math.max(1, Math.ceil(sorted.value.length / props.pageSize)))
const paged = computed(() => sorted.value.slice(page.value * props.pageSize, (page.value + 1) * props.pageSize))
const totalShown = computed(() => props.total || props.rows.length)

function sortBy(i: number) {
  if (sortIdx.value === i) {
    sortDir.value = sortDir.value === 1 ? -1 : 1
  } else {
    sortIdx.value = i
    sortDir.value = 1
  }
  page.value = 0
}

function go(p: number) {
  page.value = Math.max(0, Math.min(pageCount.value - 1, p))
}

function cellClass(ci: number): string {
  return isNum(props.columns[ci]) ? 'num' : ''
}

// 双击单元格看全文：单元格里是 CSS 截断的，长文本（JSON、报文、路径）只能这么看
const cell = ref<{ col: Column; value: string; rowNo: number } | null>(null)

function openCell(ci: number, row: string[], ri: number) {
  const col = props.columns[ci]
  if (!col) return
  cell.value = {
    col,
    value: row[ci] ?? '',
    rowNo: page.value * props.pageSize + ri + 1,
  }
}

async function copyCell() {
  const v = cell.value?.value ?? ''
  const ok = await copyText(v)
  toast(ok ? `已复制 ${v.length} 个字符` : '复制失败，请检查剪贴板权限', ok ? 'ok' : 'err')
}

defineExpose({ filter, sortIdx, sortDir })
</script>

<template>
  <div class="rt">
    <div class="rt-tools">
      <input v-model="filter" class="input" placeholder="筛选结果…" />
      <span class="faint" style="font-size: 10.5px">点列头排序</span>
      <span class="spacer" />
      <span class="faint" style="font-size: 10.5px">{{ totalShown.toLocaleString() }} 行</span>
      <span v-if="truncated" class="pill" style="color: var(--warn)">结果已截断</span>
    </div>
    <div class="table-wrap">
      <table v-if="columns.length" class="grid res-grid">
        <thead>
          <tr>
            <th
              v-for="(c, i) in columns"
              :key="c.name + i"
              class="sortable"
              @click="sortBy(i)"
              :title="headerText(c)"
            >
              <span class="th-label">
                <template v-if="c.label"><b class="cn">{{ c.label }}</b><i class="fn">({{ c.name }})</i></template>
                <template v-else>{{ c.name }}</template>
              </span><span v-if="c.type" class="ty">{{ c.type }}</span>
              <span class="sort">{{ sortIdx === i ? (sortDir === 1 ? '▲' : '▼') : '' }}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(row, ri) in paged" :key="ri">
            <td
              v-for="(c, ci) in columns"
              :key="ci"
              :class="[cellClass(ci), { null: !row[ci] }]"
              title="双击查看全文"
              @dblclick="openCell(ci, row, ri)"
            >
              {{ row[ci] || '(null)' }}
            </td>
          </tr>
        </tbody>
      </table>
      <div v-else class="empty">
        <div class="big">⌗</div>
        <div>{{ emptyText }}</div>
      </div>
      <div v-if="columns.length && paged.length === 0" class="empty">
        <div class="big">⌕</div>
        <div>没有匹配 “{{ filter }}” 的行</div>
      </div>
    </div>
    <div v-if="pageCount > 1" class="pager">
      <button class="btn ghost sm" :disabled="page === 0" @click="go(0)">«</button>
      <button class="btn ghost sm" :disabled="page === 0" @click="go(page - 1)">上一页</button>
      <span class="faint">第 {{ page + 1 }} / {{ pageCount }} 页</span>
      <button class="btn ghost sm" :disabled="page >= pageCount - 1" @click="go(page + 1)">下一页</button>
      <button class="btn ghost sm" :disabled="page >= pageCount - 1" @click="go(pageCount - 1)">»</button>
    </div>

    <Modal v-if="cell" :title="`单元格详情 · ${headerText(cell.col)}`" wide @close="cell = null">
      <div class="cell-meta">
        <span>第 {{ cell.rowNo }} 行</span>
        <span class="mono">{{ cell.col.type || 'unknown' }}</span>
        <span>{{ cell.value.length }} 个字符</span>
        <span v-if="!cell.value" class="bad">NULL</span>
      </div>
      <pre class="cell-full">{{ cell.value || '(null)' }}</pre>
      <template #footer>
        <button class="btn sm" :disabled="!cell.value" @click="copyCell"><Icon name="copy" :size="13" />复制全文</button>
        <button class="btn ghost sm" @click="cell = null">关闭</button>
      </template>
    </Modal>
  </div>
</template>

<style scoped>
.rt {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
}
.rt-tools {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 10px;
  border-bottom: 1px solid var(--border);
  background: var(--panel);
}
.rt-tools .input {
  width: 180px;
  padding: 4px 9px;
  font-size: 11px;
}
.pager {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 5px 10px;
  border-top: 1px solid var(--border);
  background: var(--elev);
  font-size: 11px;
  justify-content: center;
}
</style>
