<script setup lang="ts">
import { computed, onMounted, type Component } from 'vue'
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

// 页面注册表：配合 <component :is> 做带过渡的切换。
// 只缓存查询页：它的结果面板 / 编辑器 tab 活在组件内部，销毁重建会丢状态；
// 其余页面切走即销毁，保持原来「切回来重新拉数据」的行为。
const views: Record<PageKey, Component> = {
  query: QueryView,
  sqllib: SqlLibView,
  history: HistoryView,
  running: RunningView,
  conn: ConnView,
  tables: TablesView,
  logs: LogsView,
  res: ResView,
  settings: SettingsView,
}
const currentView = computed<Component>(() => views[state.page])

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
      <div v-else class="view-stage">
        <!-- 不设 mode="out-in"：out-in 会先移除旧页、新页从透明起步，中间出现
             空一帧的白屏，观感就是“闪一下硬切”。默认模式让两页交叠淡入淡出，
             离开的页面由 CSS 绝对定位脱离文档流，不挤压新页，view-stage 高度固定。 -->
        <Transition name="page">
          <KeepAlive :include="['QueryView']">
            <component :is="currentView" :key="state.page" />
          </KeepAlive>
        </Transition>
      </div>
      <StatusBar />
    </div>
  </div>

  <Toasts />
  <ConfirmDialog />
</template>
