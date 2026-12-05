<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import Icon from '../components/Icon.vue'
import { api } from '../lib/api'
import { activeConn, state } from '../lib/store'
import { askConfirm, errText, fmtBytes, fmtTime, toast } from '../lib/util'
import type { FunctionInfo, ResourceInfo } from '../types'

const tab = ref<'res' | 'func'>('res')
const resources = ref<ResourceInfo[]>([])
const functions = ref<FunctionInfo[]>([])
const loading = ref(false)
const error = ref('')

const canBrowseFunctions = computed(() => Boolean(activeConn.value && !activeConn.value.mock))

async function load() {
  const conn = activeConn.value
  if (!conn) {
    error.value = '还没有选择连接'
    return
  }
  loading.value = true
  error.value = ''
  try {
    resources.value = await api.listResources(conn.id)
    functions.value = await api.listFunctions(conn.id)
  } catch (e) {
    error.value = errText(e)
  } finally {
    loading.value = false
  }
}

async function removeResource(r: ResourceInfo) {
  const conn = activeConn.value
  if (!conn) return
  const ok = await askConfirm({
    title: '删除资源',
    text: `确认删除资源「${r.name}」？`,
    notes: ['依赖该资源的 UDF 将无法正常调用', '该操作不可撤销'],
    okText: '删除资源',
  })
  if (!ok) return
  try {
    await api.deleteResource(conn.id, r.name)
    await load()
    toast(`已删除 ${r.name}`, 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  }
}

function typeColor(type: string): string {
  if (type === 'JAR') return 'var(--purple)'
  if (type === 'PY') return 'var(--cyan)'
  return 'var(--dim)'
}

onMounted(load)

// 顶部切换数据仓：资源和 UDF 都挂在仓上，切仓后必须清掉旧的再拉新的，
// 否则会把上一个仓的资源名、UDF 列表留在页面上
watch(
  () => state.activeConnId,
  async () => {
    resources.value = []
    functions.value = []
    error.value = ''
    await load()
  },
)
</script>

<template>
  <section class="view">
    <div class="view-head">
      <div>
        <h1>资源 / UDF</h1>
        <p>管理项目 Resource（jar / py / file）与已注册函数</p>
      </div>
      <span class="spacer" />
      <button class="btn sm" @click="load"><Icon name="refresh" :size="14" />刷新</button>
    </div>

    <div class="lib">
      <div class="card-bar">
        <div class="tab" :class="{ on: tab === 'res' }" @click="tab = 'res'">资源（{{ resources.length }}）</div>
        <div class="tab" :class="{ on: tab === 'func' }" @click="tab = 'func'">函数 UDF（{{ functions.length }}）</div>
      </div>
      <div class="empty-hint">项目 {{ activeConn?.project || '未连接' }} · jar / py / file 资源</div>

      <div v-if="loading" class="loading"><span class="spin" />读取中…</div>
      <div v-else-if="error" class="err-box">{{ error }}</div>

      <div v-else-if="tab === 'res'" class="table-wrap">
        <div v-if="resources.length === 0" class="empty">该项目没有自定义资源</div>
        <table v-else class="grid">
          <thead><tr><th>资源名</th><th style="width: 100px">类型</th><th style="width: 110px">大小</th><th style="width: 150px">创建时间</th><th style="width: 90px">操作</th></tr></thead>
          <tbody>
            <tr v-for="r in resources" :key="r.name">
              <td class="mono">{{ r.name }}<div v-if="r.comment" class="faint" style="font-size: 10.5px">{{ r.comment }}</div></td>
              <td><span class="pill" :style="{ color: typeColor(r.type) }">{{ r.type }}</span></td>
              <td class="num">{{ fmtBytes(r.size) }}</td>
              <td class="dim mono">{{ fmtTime(r.created) }}</td>
              <td>
                <button class="btn ghost sm danger" title="删除" @click="removeResource(r)"><Icon name="trash" :size="13" /></button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div v-else class="table-wrap">
        <div v-if="functions.length === 0" class="empty">
          {{ canBrowseFunctions ? '暂未获取到函数列表（SDK 未提供列表接口）' : '本地模拟连接没有 UDF 元数据' }}
        </div>
        <table v-else class="grid">
          <thead><tr><th>函数名</th><th>类路径</th><th>依赖资源</th><th style="width: 150px">创建时间</th></tr></thead>
          <tbody>
            <tr v-for="f in functions" :key="f.name">
              <td class="mono">{{ f.name }}</td>
              <td class="dim mono">{{ f.class }}</td>
              <td class="dim">{{ f.resources.join(', ') || '—' }}</td>
              <td class="dim mono">{{ fmtTime(f.created) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </section>
</template>
