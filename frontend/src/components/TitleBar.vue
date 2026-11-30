<script setup lang="ts">
import { api } from '../lib/api'
import BrandMark from './BrandMark.vue'
import { state } from '../lib/store'

function minimise() {
  try { api.minimise() } catch { /* 浏览器预览时忽略 */ }
}
function maximise() {
  try { api.toggleMaximise() } catch { /* ignore */ }
}
function close() {
  try { api.closeApp() } catch { /* ignore */ }
}
</script>

<template>
  <div class="titlebar">
    <BrandMark :size="20" class="dot" />
    <div class="name">OdpsPilot</div>
    <div class="sub">MaxCompute 查询与管理工作台</div>
    <div class="winbtns">
      <button title="最小化" @click="minimise">—</button>
      <button title="最大化" @click="maximise">□</button>
      <button class="close" title="关闭" @click="close">×</button>
    </div>
  </div>
</template>
