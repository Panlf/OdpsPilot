<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import Icon from './Icon.vue'
import { activeConn, crumbGroup, pageNames, saveTheme, state, switchConnection } from '../lib/store'
import { errText, toast } from '../lib/util'

const root = ref<HTMLElement | null>(null)

const themes = [
  { key: 'matcha', label: '抹茶绿', side: '#eaf0e4', border: '#b8cdae' },
  { key: 'sky', label: '天空蓝', side: '#e5eff8', border: '#b5d0e8' },
  { key: 'sakura', label: '浅樱粉', side: '#f7e9ee', border: '#e0bccb' },
  { key: 'taro', label: '香芋紫', side: '#ece8f6', border: '#c4b6dc' },
  { key: 'light', label: '经典浅色', side: '#e9edf4', border: '#c4cede' },
  { key: 'dark', label: '经典深色', side: '#0f131b', border: '#323d52' },
]

const isDark = computed(() => state.settings.theme === 'dark')

function closeMenus() {
  state.connMenuOpen = false
  state.themeMenuOpen = false
}

function toggleConn() {
  const next = !state.connMenuOpen
  closeMenus()
  state.connMenuOpen = next
}

function toggleTheme() {
  const next = !state.themeMenuOpen
  closeMenus()
  state.themeMenuOpen = next
}

async function pickConn(id: string) {
  closeMenus()
  try {
    await switchConnection(id)
    const c = state.connections.find((x) => x.id === id)
    toast(`已切换数据仓：${c?.name ?? id}（${c?.project ?? ''}）`, 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function pickTheme(key: string) {
  closeMenus()
  await saveTheme(key)
  const t = themes.find((x) => x.key === key)
  toast(`已切换主题：${t?.label ?? key}`, 'ok')
}

function onDocClick(e: MouseEvent) {
  if (root.value && !root.value.contains(e.target as Node)) closeMenus()
}

onMounted(() => document.addEventListener('click', onDocClick))
onBeforeUnmount(() => document.removeEventListener('click', onDocClick))
</script>

<template>
  <div ref="root" class="topbar">
    <span class="crumb">{{ crumbGroup }} / <b>{{ pageNames[state.page] }}</b></span>
    <span class="spacer" />

    <div class="conn-wrap">
      <button class="conn-btn" :class="{ open: state.connMenuOpen }" @click="toggleConn">
        <span class="ic"><Icon name="db" :size="13" /></span>
        <span class="meta">
          <b>{{ activeConn?.name || '未选择连接' }}</b>
          <small>{{ activeConn?.desc || activeConn?.project || '请先在连接管理中添加' }}</small>
        </span>
        <Icon name="chev" :size="13" class="chev" />
      </button>
      <div v-if="state.connMenuOpen" class="pop conn-menu">
        <div class="lbl">切换数据仓</div>
        <button
          v-for="c in state.connections"
          :key="c.id"
          class="conn-opt"
          :class="{ on: c.id === state.activeConnId }"
          @click="pickConn(c.id)"
        >
          <span class="led" :class="{ on: c.status === 'connected', err: c.status === 'error' }" />
          <span class="info">
            <b>{{ c.name }} · {{ c.desc || c.project }}</b>
            <small>{{ c.project }} · {{ c.mock ? '本地模拟' : c.endpoint }}</small>
          </span>
          <span class="ck">{{ c.id === state.activeConnId ? '✓' : '' }}</span>
        </button>
        <div v-if="state.connections.length === 0" class="empty" style="padding: 14px">还没有连接</div>
      </div>
    </div>

    <div class="theme-wrap">
      <button class="btn sm" @click="toggleTheme">
        <Icon :name="isDark ? 'moon' : 'sun'" />
        <span>主题</span>
      </button>
      <div v-if="state.themeMenuOpen" class="pop theme-menu">
        <div class="lbl">选择主题</div>
        <button
          v-for="t in themes"
          :key="t.key"
          class="theme-opt"
          :class="{ on: state.settings.theme === t.key }"
          @click="pickTheme(t.key)"
        >
          <span class="sw" :style="{ background: t.side, borderColor: t.border }" />
          {{ t.label }}
          <span class="ck">{{ state.settings.theme === t.key ? '✓' : '' }}</span>
        </button>
      </div>
    </div>
  </div>
</template>
