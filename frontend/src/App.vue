<script setup lang="ts">
import { onMounted } from 'vue'
import SvgSymbols from './components/SvgSymbols.vue'
import TitleBar from './components/TitleBar.vue'
import SideNav from './components/SideNav.vue'
import TopBar from './components/TopBar.vue'
import StatusBar from './components/StatusBar.vue'
import Toasts from './components/Toasts.vue'
import ConfirmDialog from './components/ConfirmDialog.vue'
import QueryView from './views/QueryView.vue'
import SqlLibView from './views/SqlLibView.vue'
import HistoryView from './views/HistoryView.vue'
import RunningView from './views/RunningView.vue'
import ConnView from './views/ConnView.vue'
import TablesView from './views/TablesView.vue'
import LogsView from './views/LogsView.vue'
import ResView from './views/ResView.vue'
import SettingsView from './views/SettingsView.vue'
import { bootstrap, state, switchPage } from './lib/store'
import type { PageKey } from './types'

onMounted(async () => {
  // 支持 ?page=sqllib 直接进指定页面，便于开发预览与问题复现。
  const want = new URLSearchParams(location.search).get('page')
  await bootstrap()
  if (want) {
    switchPage(want as PageKey)
  }
})
</script>

<template>
  <SvgSymbols />
  <TitleBar />

  <div v-if="state.bootError" class="boot-error">
    <div class="box">
      <h2>启动失败</h2>
      <div class="dim">应用无法读取本地配置或初始化数据源。</div>
      <pre>{{ state.bootError }}</pre>
      <div class="dim" style="margin-top: 12px; font-size: 11.5px">
        配置文件位于 %APPDATA%\OdpsPilot\config.json，可备份后删除重试；<br />
        启动日志见 %LOCALAPPDATA%\OdpsPilot\logs\app.log。
      </div>
    </div>
  </div>

  <div v-else class="shell">
    <SideNav />
    <div class="main">
      <TopBar />
      <div v-if="!state.ready" class="loading" style="flex: 1"><span class="spin" />正在加载工作台…</div>
      <template v-else>
        <QueryView v-show="state.page === 'query'" />
        <SqlLibView v-if="state.page === 'sqllib'" />
        <HistoryView v-if="state.page === 'history'" />
        <RunningView v-if="state.page === 'running'" />
        <ConnView v-if="state.page === 'conn'" />
        <TablesView v-if="state.page === 'tables'" />
        <LogsView v-if="state.page === 'logs'" />
        <ResView v-if="state.page === 'res'" />
        <SettingsView v-if="state.page === 'settings'" />
      </template>
      <StatusBar />
    </div>
  </div>

  <Toasts />
  <ConfirmDialog />
</template>
