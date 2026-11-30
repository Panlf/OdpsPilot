<script setup lang="ts">
import { computed } from 'vue'
import Icon from './Icon.vue'
import { activeConn, state, switchPage } from '../lib/store'
import type { PageKey } from '../types'

interface NavItem {
  key: PageKey
  label: string
  icon: string
}

const workspace: NavItem[] = [
  { key: 'query', label: 'SQL 查询', icon: 'sql' },
  { key: 'sqllib', label: 'SQL 库', icon: 'folder' },
  { key: 'history', label: '执行历史', icon: 'history' },
  { key: 'running', label: '运行中作业', icon: 'run' },
]

const ops: NavItem[] = [
  { key: 'conn', label: '连接管理', icon: 'link' },
  { key: 'tables', label: '表浏览', icon: 'table' },
  { key: 'logs', label: '作业日志', icon: 'log' },
  { key: 'res', label: '资源 / UDF', icon: 'box' },
]

const sys: NavItem[] = [{ key: 'settings', label: '设置', icon: 'gear' }]

const fileCount = computed(() => state.files.length)
const connCount = computed(() => state.connections.length)
const running = computed(() => state.runningCount)
const ledClass = computed(() => {
  const c = activeConn.value
  if (!c) return ''
  return c.status === 'connected' ? 'on' : c.status === 'error' ? 'err' : ''
})
</script>

<template>
  <aside class="sidebar">
    <div class="side-label">工作区</div>
    <nav class="nav">
      <button
        v-for="item in workspace"
        :key="item.key"
        class="nav-item"
        :class="{ on: state.page === item.key }"
        @click="switchPage(item.key)"
      >
        <Icon :name="item.icon" />
        {{ item.label }}
        <span v-if="item.key === 'sqllib'" class="badge">{{ fileCount }}</span>
        <span v-if="item.key === 'running' && running > 0" class="badge hot">{{ running }}</span>
      </button>
    </nav>

    <div class="side-label" style="margin-top: 12px">数据与运维</div>
    <nav class="nav">
      <button
        v-for="item in ops"
        :key="item.key"
        class="nav-item"
        :class="{ on: state.page === item.key }"
        @click="switchPage(item.key)"
      >
        <Icon :name="item.icon" />
        {{ item.label }}
        <span v-if="item.key === 'conn'" class="badge">{{ connCount }}</span>
      </button>
    </nav>

    <div class="side-label" style="margin-top: 12px">系统</div>
    <nav class="nav">
      <button
        v-for="item in sys"
        :key="item.key"
        class="nav-item"
        :class="{ on: state.page === item.key }"
        @click="switchPage(item.key)"
      >
        <Icon :name="item.icon" />
        {{ item.label }}
      </button>
    </nav>

    <div class="side-bottom">
      <div class="side-label">当前连接</div>
      <div class="conn-mini">
        <span class="led" :class="ledClass" />
        <span class="txt">
          <b>{{ activeConn?.name || '未连接' }}</b>
          <template v-if="activeConn"> · {{ activeConn.desc || activeConn.project }}</template>
        </span>
      </div>
    </div>
  </aside>
</template>
