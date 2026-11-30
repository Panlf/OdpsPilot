<script setup lang="ts">
// 统一的应用内确认框，替代 window.confirm：样式与主题一致，
// 也不会在无边框窗口里弹出系统原生对话框。
import Modal from './Modal.vue'
import { confirmState, resolveConfirm } from '../lib/util'
</script>

<template>
  <Modal v-if="confirmState.open" :title="confirmState.title" @close="resolveConfirm(false)">
    <div class="confirm-text">{{ confirmState.text }}</div>
    <template #footer>
      <button class="btn sm" @click="resolveConfirm(false)">{{ confirmState.cancelText }}</button>
      <button
        class="btn sm"
        :class="confirmState.danger ? 'stop' : 'primary'"
        @click="resolveConfirm(true)"
      >
        {{ confirmState.okText }}
      </button>
    </template>
  </Modal>
</template>

<style scoped>
.confirm-text {
  font-size: 12.5px;
  line-height: 1.75;
  color: var(--text);
  white-space: pre-wrap;
}
</style>
