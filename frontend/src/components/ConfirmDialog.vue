<script setup lang="ts">
// 统一的应用内确认框，替代 window.confirm：样式与主题一致，
// 也不会在无边框窗口里弹出系统原生对话框。
import Modal from './Modal.vue'
import { confirmState, resolveConfirm } from '../lib/util'
</script>

<template>
  <Modal v-if="confirmState.open" :title="confirmState.title" @close="resolveConfirm(false)">
    <div class="confirm-text">{{ confirmState.text }}</div>
    <ul v-if="confirmState.notes.length" class="confirm-notes">
      <li v-for="(note, i) in confirmState.notes" :key="i">{{ note }}</li>
    </ul>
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

.confirm-notes {
  margin: 10px 0 0;
  padding: 10px 12px 10px 28px;
  list-style: disc;
  background: var(--elev);
  border: 1px solid var(--border);
  border-radius: var(--rs);
  font-size: 12px;
  line-height: 1.85;
  color: var(--dim);
}

.confirm-notes li + li {
  margin-top: 2px;
}
</style>
