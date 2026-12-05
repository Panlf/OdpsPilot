<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import Icon from '../components/Icon.vue'
import { api } from '../lib/api'
import { activeConn, state, switchPage } from '../lib/store'
import { askConfirm, errText, fmtSeconds, fmtTime, statusClass, statusText, summarize, toast } from '../lib/util'
import type { InstanceInfo } from '../types'

const instances = ref<InstanceInfo[]>([])
const loading = ref(false)
const error = ref('')
const autoRefresh = ref(true)
let timer = 0

const interval = computed(() => Math.max(5, state.settings.autoRefreshSec || 10))

async function load(quiet = false) {
  const conn = activeConn.value
  if (!conn) {
    instances.value = []
    error.value = '还没有选择连接'
    return
  }
  if (!quiet) loading.value = true
  try {
    instances.value = await api.listRunning(conn.id)
    state.runningCount = instances.value.length
    error.value = ''
  } catch (e) {
    error.value = errText(e)
    if (!quiet) toast(error.value, 'err')
  } finally {
    loading.value = false
  }
}

async function terminate(ins: InstanceInfo) {
  const ok = await askConfirm({
    title: '终止作业',
    text: `确认终止作业「${ins.id}」？`,
    notes: ['作业实例将立即停止运行', '未完成阶段产生的临时数据会被清理', '该操作不可撤销'],
    okText: '终止作业',
  })
  if (!ok) return
  try {
    await api.terminateInstance(ins.connId || activeConn.value?.id || '', ins.id)
    toast('已提交终止请求', 'warn')
    await load(true)
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function showLog(ins: InstanceInfo) {
  state.pendingLog = { connId: ins.connId || activeConn.value?.id || '', instanceId: ins.id }
  await switchPage('logs')
}

function restartTimer() {
  window.clearInterval(timer)
  if (autoRefresh.value) {
    timer = window.setInterval(() => void load(true), interval.value * 1000)
  }
}

onMounted(async () => {
  await load()
  restartTimer()
})

// 顶部切换数据仓：先清掉上一个仓的作业列表，再拉当前仓的
watch(
  () => state.activeConnId,
  async () => {
    instances.value = []
    state.runningCount = 0
    error.value = ''
    await load()
  },
)

onBeforeUnmount(() => {
  window.clearInterval(timer)
  state.runningCount = 0
})
</script>

<template>
  <section class="view">
    <div class="view-head">
      <div>
        <h1>运行中作业</h1>
        <p>当前项目正在执行的 Instance，可查看进度或终止</p>
      </div>
      <span class="spacer" />
      <label class="checkbox">
        <input v-model="autoRefresh" type="checkbox" @change="restartTimer" />
        每 {{ interval }} 秒自动刷新
      </label>
      <button class="btn sm" @click="load()"><Icon name="refresh" :size="14" />刷新</button>
    </div>

    <div class="lib">
      <div class="empty-hint">
        {{ activeConn?.project || '未连接' }} · {{ instances.length }} 个作业运行中
      </div>
      <div v-if="loading" class="loading"><span class="spin" />读取中…</div>
      <div v-else-if="error" class="err-box">{{ error }}</div>
      <div v-else-if="instances.length === 0" class="empty" style="flex: 1">
        <div class="big">✓</div>
        <div>当前没有运行中的作业</div>
        <div class="faint" style="font-size: 11px">提交长任务后可以在这里跟踪进度</div>
      </div>
      <div v-else class="table-wrap">
        <table class="grid">
          <thead>
            <tr>
              <th style="width: 176px">Instance ID</th>
              <th>SQL 摘要</th>
              <th style="width: 84px">提交人</th>
              <th style="width: 96px">开始时间</th>
              <th style="width: 88px">已运行</th>
              <th style="width: 160px">进度</th>
              <th style="width: 128px">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="ins in instances" :key="ins.id">
              <td class="mono">{{ ins.id }}</td>
              <td>
                <div class="mono" style="max-width: 480px; overflow: hidden; text-overflow: ellipsis">{{ summarize(ins.sql || '（未记录 SQL）', 80) }}</div>
                <div class="faint" style="font-size: 10.5px">{{ ins.stage || statusText(ins.status) }}</div>
              </td>
              <td>{{ ins.owner || '—' }}</td>
              <td class="dim mono">{{ fmtTime(ins.startedAt) }}</td>
              <td class="num">{{ fmtSeconds(ins.runningSec) }}</td>
              <td>
                <div class="row" style="gap: 7px">
                  <div class="prog" style="width: 80px"><i :style="{ width: Math.min(100, ins.progress) + '%' }" /></div>
                  <span class="faint">{{ Math.min(100, ins.progress) }}%</span>
                </div>
              </td>
              <td>
                <div class="row" style="gap: 8px">
                  <button class="btn sm" @click="showLog(ins)">日志</button>
                  <button class="btn sm danger" @click="terminate(ins)">终止</button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </section>
</template>
