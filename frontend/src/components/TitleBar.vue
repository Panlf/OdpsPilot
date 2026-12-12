<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { api } from '../lib/api'
import BrandMark from './BrandMark.vue'

// 最大化与还原是两个不同的图标，标题栏要跟着窗口真实状态切换；
// 用 resize 兜底，用户通过 Win+↑ / 双击窗口边缘最大化时图标也能同步。
const maximised = ref(false)
let syncTimer = 0

async function syncMaximised() {
  try {
    maximised.value = await api.isMaximised()
  } catch { /* 浏览器预览时忽略 */ }
}

function minimise() {
  try { api.minimise() } catch { /* 浏览器预览时忽略 */ }
}
function maximise() {
  try { api.toggleMaximise() } catch { /* ignore */ }
  // 切换是异步的，等窗口状态落定后再读，避免读到切换前的值
  window.setTimeout(syncMaximised, 60)
}
function close() {
  try { api.closeApp() } catch { /* ignore */ }
}
function onResize() {
  window.clearTimeout(syncTimer)
  syncTimer = window.setTimeout(syncMaximised, 120)
}

onMounted(() => {
  void syncMaximised()
  window.addEventListener('resize', onResize)
})
onBeforeUnmount(() => {
  window.removeEventListener('resize', onResize)
  window.clearTimeout(syncTimer)
})
</script>

<template>
  <div class="titlebar">
    <BrandMark :size="20" class="dot" />
    <div class="name">OdpsPilot</div>
    <div class="sub">MaxCompute 查询与管理工作台</div>
    <div class="winbtns">
      <button title="最小化" @click="minimise">—</button>
      <button :title="maximised ? '还原' : '最大化'" @click="maximise">
        <!-- 还原：两个叠放的方框；最大化：单个方框 -->
        <svg v-if="maximised" class="winmax" viewBox="0 0 10 10" aria-hidden="true">
          <path d="M2.5 2.5V.5h7v7h-2" />
          <rect x=".5" y="2.5" width="6.5" height="6.5" />
        </svg>
        <svg v-else class="winmax" viewBox="0 0 10 10" aria-hidden="true">
          <rect x=".5" y=".5" width="9" height="9" />
        </svg>
      </button>
      <button class="close" title="关闭" @click="close">×</button>
    </div>
  </div>
</template>
