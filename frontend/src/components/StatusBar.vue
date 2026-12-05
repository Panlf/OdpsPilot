<script setup lang="ts">
import { computed } from 'vue'
import { activeConn, pageNames, state } from '../lib/store'

const connText = computed(() => {
  const c = activeConn.value
  if (!c) return '未连接'
  const label =
    c.status === 'connected' ? '已连接' : c.status === 'error' ? '连接异常' : c.status === 'disconnected' ? '已断开' : '未测试'
  return `${c.project} ${label}`
})
const ledClass = computed(() => {
  const c = activeConn.value
  if (!c) return ''
  return c.status === 'connected' ? 'on' : c.status === 'error' ? 'err' : ''
})
</script>

<template>
  <div class="statusbar">
    <span><span class="led" :class="ledClass" />{{ connText }}</span>
    <span>{{ pageNames[state.page] }}</span>
    <span class="right">
      <span>Go + Wails v2</span>
      <span>v{{ state.app.version || '0.0.0' }}</span>
    </span>
  </div>
</template>
