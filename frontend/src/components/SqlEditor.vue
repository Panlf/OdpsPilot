<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import Icon from './Icon.vue'
import { highlightSql } from '../lib/highlight'
import { splitStatements, type SqlStatement } from '../lib/sqlsplit'

const props = defineProps<{ modelValue: string; readonly?: boolean; placeholder?: string; busy?: boolean }>()
const emit = defineEmits<{
  (e: 'update:modelValue', v: string): void
  (e: 'run', text?: string): void
  (e: 'run-statement', text: string, no: number): void
}>()

const ta = ref<HTMLTextAreaElement | null>(null)
const layer = ref<HTMLPreElement | null>(null)
const bodyEl = ref<HTMLElement | null>(null)
const gutterInner = ref<HTMLElement | null>(null)
const railInner = ref<HTMLElement | null>(null)
const bandInner = ref<HTMLElement | null>(null)

// 行高与内边距从实际样式里量，左侧按钮和整行高亮才能和文本行严丝合缝
const lineH = ref(24.5)
const padTop = ref(12)

const lineCount = computed(() => props.modelValue.split('\n').length)
const html = computed(() => highlightSql(props.modelValue) + '\n')

// 按分号切语句：多条时左侧出现逐条执行按钮
const statements = computed(() => splitStatements(props.modelValue))
const multi = computed(() => statements.value.length > 1)
const railStmts = computed(() => (multi.value ? statements.value : []))
const hoverNo = ref(0)
const hoverStmt = computed(() => statements.value.find((s) => s.no === hoverNo.value) || null)

function stmtTop(s: SqlStatement): number {
  return padTop.value + s.startLine * lineH.value
}
const BTN_H = 20
function btnTop(s: SqlStatement): number {
  return stmtTop(s) + Math.max(0, (lineH.value - BTN_H) / 2)
}
const bandStyle = computed(() => {
  const s = hoverStmt.value
  if (!s) return {}
  return {
    top: `${stmtTop(s) - 1}px`,
    height: `${(s.endLine - s.startLine + 1) * lineH.value}px`,
  }
})

function syncScroll() {
  if (!ta.value) return
  const top = ta.value.scrollTop
  if (layer.value) {
    layer.value.scrollTop = top
    layer.value.scrollLeft = ta.value.scrollLeft
  }
  if (gutterInner.value) gutterInner.value.style.transform = `translateY(${-top}px)`
  if (railInner.value) railInner.value.style.transform = `translateY(${-top}px)`
  if (bandInner.value) bandInner.value.style.transform = `translateY(${-top}px)`
}

function measure() {
  if (!ta.value) return
  const cs = getComputedStyle(ta.value)
  const lh = parseFloat(cs.lineHeight)
  const pt = parseFloat(cs.paddingTop)
  if (!Number.isNaN(lh) && lh > 0) lineH.value = lh
  if (!Number.isNaN(pt)) padTop.value = pt
}

// 窗口最大化/还原、拖动分隔条后，输入层与高亮层的滚动位置会被浏览器各自钳制，
// 不一定都能由 textarea 的 scroll 事件带出来（尤其滚动条显隐切换的临界尺寸）。
// 容器尺寸一变就重新对齐一次，避免两层文字错开一位。
let sizeRaf = 0
let bodyRo: ResizeObserver | null = null
function syncScrollOnResize() {
  cancelAnimationFrame(sizeRaf)
  sizeRaf = requestAnimationFrame(syncScroll)
}

onMounted(() => {
  measure()
  nextTick(syncScroll)
  if (typeof ResizeObserver !== 'undefined' && bodyEl.value) {
    bodyRo = new ResizeObserver(syncScrollOnResize)
    bodyRo.observe(bodyEl.value)
  }
  window.addEventListener('resize', syncScrollOnResize)
})

onBeforeUnmount(() => {
  bodyRo?.disconnect()
  bodyRo = null
  cancelAnimationFrame(sizeRaf)
  window.removeEventListener('resize', syncScrollOnResize)
})

function onChange(e: Event) {
  emit('update:modelValue', (e.target as HTMLTextAreaElement).value)
}

function runStatement(s: SqlStatement) {
  if (props.busy) return
  emit('run-statement', s.text, s.no)
}

function replaceRange(start: number, end: number, text: string, caret?: number) {
  const value = props.modelValue
  const next = value.slice(0, start) + text + value.slice(end)
  emit('update:modelValue', next)
  nextTick(() => {
    const el = ta.value
    if (!el) return
    const pos = caret ?? start + text.length
    el.setSelectionRange(pos, pos)
    syncScroll()
  })
}

function onKeydown(e: KeyboardEvent) {
  const el = ta.value
  if (!el) return

  if (e.key === 'F5' || ((e.ctrlKey || e.metaKey) && e.key === 'Enter')) {
    e.preventDefault()
    // 选中片段时只提交选中部分
    const sel = el.value.slice(el.selectionStart, el.selectionEnd)
    emit('run', sel.trim() ? sel : undefined)
    return
  }

  if (e.key === 'Tab') {
    e.preventDefault()
    const { selectionStart: s, selectionEnd: en, value } = el
    if (s !== en) {
      // 多行整体缩进 / 反缩进
      const lineStart = value.lastIndexOf('\n', s - 1) + 1
      const block = value.slice(lineStart, en)
      const next = e.shiftKey
        ? block.replace(/^ {1,2}/gm, '')
        : block.replace(/^/gm, '  ')
      replaceRange(lineStart, en, next)
      return
    }
    if (e.shiftKey) {
      const lineStart = value.lastIndexOf('\n', s - 1) + 1
      if (value.slice(lineStart, lineStart + 2) === '  ') {
        replaceRange(lineStart, lineStart + 2, '', Math.max(lineStart, s - 2))
      }
      return
    }
    replaceRange(s, en, '  ')
    return
  }

  if (e.key === 'Enter' && !e.shiftKey) {
    const { selectionStart: s, value } = el
    const lineStart = value.lastIndexOf('\n', s - 1) + 1
    const indent = (value.slice(lineStart, s).match(/^[ \t]*/) || [''])[0]
    e.preventDefault()
    replaceRange(s, el.selectionEnd, '\n' + indent)
  }
}

watch(
  () => props.modelValue,
  () => nextTick(syncScroll),
)

defineExpose({
  focus: () => ta.value?.focus(),
  syncScroll,
})
</script>

<template>
  <div class="editor">
    <!-- 逐条执行按钮固定在最左侧一列，多条语句时才出现按钮，但这一列始终占位，
         避免输入第二个分号时代码突然横向跳动 -->
    <div class="stmt-rail">
      <div ref="railInner" class="stmt-shift">
        <button
          v-for="s in railStmts"
          :key="s.start"
          class="stmt-btn"
          :class="{ on: hoverNo === s.no }"
          :disabled="busy"
          :style="{ top: btnTop(s) + 'px' }"
          :title="`执行第 ${s.no} 条（第 ${s.startLine + 1}${s.endLine > s.startLine ? '–' + (s.endLine + 1) : ''} 行）\n${s.preview}`"
          @mouseenter="hoverNo = s.no"
          @mouseleave="hoverNo = 0"
          @click="runStatement(s)"
        >
          <Icon name="play" :size="11" />
        </button>
      </div>
    </div>
    <div class="gutter">
      <div ref="gutterInner" class="gutter-inner">
        <div v-for="n in lineCount" :key="n">{{ n }}</div>
      </div>
    </div>
    <div class="stmt-layer" aria-hidden="true">
      <div ref="bandInner" class="stmt-shift">
        <div v-if="hoverStmt" class="stmt-band" :style="bandStyle"></div>
      </div>
    </div>
    <div ref="bodyEl" class="editor-body">
      <pre ref="layer" class="code-layer" aria-hidden="true"><code v-html="html"></code></pre>
      <div v-if="!modelValue && placeholder" class="editor-ph">{{ placeholder }}</div>
      <textarea
        ref="ta"
        class="sql-input"
        :value="modelValue"
        :readonly="readonly"
        spellcheck="false"
        autocapitalize="off"
        autocomplete="off"
        @input="onChange"
        @scroll="syncScroll"
        @keydown="onKeydown"
      />
    </div>
  </div>
</template>

<style scoped>
.gutter-inner {
  will-change: transform;
}
.gutter-inner > div {
  height: calc(var(--ed-lh) * 1em);
}
.stmt-shift {
  will-change: transform;
}
.editor-ph {
  position: absolute;
  top: 12px;
  left: 14px;
  right: 14px;
  pointer-events: none;
  color: var(--faint);
  font-family: var(--mono);
  font-size: var(--ed-fs);
  line-height: var(--ed-lh);
  white-space: pre-wrap;
}
</style>
