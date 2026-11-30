<script setup lang="ts">
/**
 * 自定义下拉选择器。
 * 替代原生 <select>：原生下拉在无边框窗口里样式割裂，且文字与箭头被拉开固定间距。
 * 面板用 position: fixed 定位，避免被弹窗的 overflow:auto 裁切。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import Icon from './Icon.vue'

interface DropOption {
  value: string
  label: string
  hint?: string
}

const props = withDefaults(
  defineProps<{
    modelValue: string
    options: DropOption[]
    placeholder?: string
    block?: boolean
    label?: string
    disabled?: boolean
    minWidth?: number
  }>(),
  { placeholder: '请选择', block: false, label: '', disabled: false, minWidth: 0 },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: string): void
  (e: 'change', v: string): void
}>()

const open = ref(false)
const active = ref(0)
const trig = ref<HTMLElement | null>(null)
const menu = ref<HTMLElement | null>(null)
const pos = ref({ left: 0, top: 0, width: 0, up: false })

const current = computed(() => props.options.find((o) => o.value === props.modelValue))

const style = computed(() => ({
  left: pos.value.left + 'px',
  top: pos.value.top + 'px',
  minWidth: Math.max(pos.value.width, props.minWidth, 120) + 'px',
}))

function place() {
  const el = trig.value
  if (!el) return
  const r = el.getBoundingClientRect()
  const rows = Math.min(props.options.length, 9)
  const need = rows * 33 + (props.label ? 24 : 0) + 16
  const up = r.bottom + need > window.innerHeight - 10 && r.top > need
  pos.value = { left: r.left, top: up ? r.top - 6 : r.bottom + 6, width: r.width, up }
}

async function toggle() {
  if (props.disabled) return
  if (open.value) {
    open.value = false
    return
  }
  place()
  const idx = props.options.findIndex((o) => o.value === props.modelValue)
  active.value = idx >= 0 ? idx : 0
  open.value = true
  await nextTick()
  scrollActiveIntoView()
}

function close() {
  open.value = false
}

function pick(o: DropOption) {
  emit('update:modelValue', o.value)
  if (o.value !== props.modelValue) emit('change', o.value)
  close()
}

function scrollActiveIntoView() {
  const box = menu.value
  if (!box) return
  const item = box.querySelector<HTMLElement>(`[data-idx="${active.value}"]`)
  item?.scrollIntoView({ block: 'nearest' })
}

function onKey(e: KeyboardEvent) {
  if (props.disabled) return
  if (!open.value) {
    if (e.key === 'Enter' || e.key === ' ' || e.key === 'ArrowDown') {
      e.preventDefault()
      void toggle()
    }
    return
  }
  if (e.key === 'Escape') {
    e.preventDefault()
    close()
    return
  }
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    const step = e.key === 'ArrowDown' ? 1 : -1
    const n = props.options.length
    if (!n) return
    active.value = (active.value + step + n) % n
    scrollActiveIntoView()
    return
  }
  if (e.key === 'Enter') {
    e.preventDefault()
    const o = props.options[active.value]
    if (o) pick(o)
  }
}

function onDocDown(e: MouseEvent) {
  if (!open.value) return
  const t = e.target as Node
  if (trig.value?.contains(t) || menu.value?.contains(t)) return
  close()
}

// 滚动或窗口尺寸变化时，fixed 面板会与触发器错位，直接收起更稳
function onViewportChange() {
  if (open.value) close()
}

onMounted(() => {
  document.addEventListener('mousedown', onDocDown)
  window.addEventListener('resize', onViewportChange)
  window.addEventListener('scroll', onViewportChange, true)
})

onBeforeUnmount(() => {
  document.removeEventListener('mousedown', onDocDown)
  window.removeEventListener('resize', onViewportChange)
  window.removeEventListener('scroll', onViewportChange, true)
})

// 外部改值时重置高亮
watch(
  () => props.modelValue,
  () => {
    const idx = props.options.findIndex((o) => o.value === props.modelValue)
    if (idx >= 0) active.value = idx
  },
)
</script>

<template>
  <div class="ds" :class="{ block }">
    <button
      ref="trig"
      type="button"
      class="ds-trigger"
      :class="{ open, block, empty: !current }"
      :disabled="disabled"
      :aria-expanded="open"
      @click="toggle"
      @keydown="onKey"
    >
      <span class="ds-text">{{ current?.label || placeholder }}</span>
      <Icon name="chev" :size="13" class="ds-chev" />
    </button>

    <Teleport to="body">
      <div
        v-if="open"
        ref="menu"
        class="ds-menu"
        :style="style"
        :class="{ up: pos.up }"
      >
        <div v-if="label" class="ds-label">{{ label }}</div>
        <button
          v-for="(o, i) in options"
          :key="o.value"
          type="button"
          class="ds-opt"
          :class="{ on: o.value === modelValue, active: i === active }"
          :data-idx="i"
          @click="pick(o)"
          @mouseenter="active = i"
        >
          <span class="ds-opt-main">
            <span class="ds-opt-label">{{ o.label }}</span>
            <small v-if="o.hint">{{ o.hint }}</small>
          </span>
          <span v-if="o.value === modelValue" class="ds-ck">✓</span>
        </button>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.ds {
  position: relative;
  display: inline-flex;
  min-width: 0;
}
.ds.block {
  display: flex;
  width: 100%;
}

.ds-trigger {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 27px;
  padding: 0 9px;
  border: 1px solid var(--border);
  border-radius: var(--rs);
  background: var(--panel);
  color: var(--text);
  font-size: 12px;
  transition: var(--t);
  max-width: 100%;
}
.ds-trigger:hover:not(:disabled) {
  border-color: var(--border2);
  background: var(--hover);
}
.ds-trigger.open,
.ds-trigger:focus-visible {
  border-color: var(--accent);
  outline: none;
  box-shadow: 0 0 0 3px var(--accent-bg);
}
.ds-trigger:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
.ds-trigger.empty .ds-text {
  color: var(--faint);
}
.ds-trigger.block {
  width: 100%;
  justify-content: flex-start;
}

.ds-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ds-chev {
  color: var(--faint);
  flex: none;
  transition: transform var(--t);
}
.ds-trigger.open .ds-chev {
  transform: rotate(180deg);
}
/* 块级下拉才把箭头推到最右，普通下拉紧跟文字 */
.ds-trigger.block .ds-chev {
  margin-left: auto;
}
</style>

<style>
/* 浮层被 Teleport 到 body，不能用 scoped */
.ds-menu {
  position: fixed;
  z-index: 300;
  background: var(--panel);
  border: 1px solid var(--border2);
  border-radius: 10px;
  box-shadow: var(--shadow);
  padding: 5px;
  max-height: 340px;
  overflow: auto;
  animation: ds-pop 0.14s ease;
}
@keyframes ds-pop {
  from {
    opacity: 0;
    transform: translateY(-4px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}
.ds-menu .ds-label {
  font-size: 10px;
  color: var(--faint);
  letter-spacing: 1px;
  padding: 5px 9px 4px;
  text-transform: uppercase;
}
.ds-menu .ds-opt {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 7px 9px;
  border-radius: 7px;
  text-align: left;
  color: var(--dim);
  font-size: 12px;
  transition: var(--t);
}
.ds-menu .ds-opt.active {
  background: var(--hover);
  color: var(--text);
}
.ds-menu .ds-opt.on {
  color: var(--accent);
  background: var(--accent-bg);
  font-weight: 600;
}
.ds-menu .ds-opt-main {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: baseline;
  gap: 7px;
}
.ds-menu .ds-opt-label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ds-menu .ds-opt-main small {
  color: var(--faint);
  font-size: 10px;
  flex: none;
}
.ds-menu .ds-ck {
  color: var(--accent);
  font-size: 11px;
  flex: none;
}
</style>
