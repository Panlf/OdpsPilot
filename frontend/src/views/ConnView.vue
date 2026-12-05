<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import Icon from '../components/Icon.vue'
import Modal from '../components/Modal.vue'
import { api } from '../lib/api'
import { activeConn, refreshConnections, state, switchConnection } from '../lib/store'
import { askConfirm, errText, fmtTime, toast } from '../lib/util'
import type { Connection, ConnectionInput } from '../types'

const modalOpen = ref(false)
const testingId = ref('')
const saving = ref(false)
const form = reactive<ConnectionInput>(emptyForm())

function emptyForm(): ConnectionInput {
  return { id: '', name: '', project: '', endpoint: '', tunnelHost: '', accessId: '', accessKey: '', desc: '', mock: false }
}

function openNew() {
  Object.assign(form, emptyForm())
  modalOpen.value = true
}

function openEdit(c: Connection) {
  Object.assign(form, {
    id: c.id,
    name: c.name,
    project: c.project,
    endpoint: c.endpoint,
    tunnelHost: c.tunnelHost || '',
    accessId: c.accessId,
    accessKey: '',
    desc: c.desc,
    mock: c.mock,
  })
  modalOpen.value = true
}

async function submit() {
  if (!form.name.trim()) {
    toast('连接名称不能为空', 'warn')
    return
  }
  saving.value = true
  try {
    const saved = await api.saveConnection({ ...form })
    await refreshConnections()
    modalOpen.value = false
    toast(`连接已保存：${saved.name}`, 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  } finally {
    saving.value = false
  }
}

async function test(c: Connection) {
  testingId.value = c.id
  try {
    const next = await api.testConnection(c.id)
    await refreshConnections()
    toast(next.status === 'connected' ? `${next.name} 连接正常` : `${next.name} 连接失败`, next.status === 'connected' ? 'ok' : 'err', 3600)
  } catch (e) {
    await refreshConnections().catch(() => undefined)
    toast(errText(e), 'err', 5000)
  } finally {
    testingId.value = ''
  }
}

async function remove(c: Connection) {
  const ok = await askConfirm({
    title: '删除连接',
    text: `确认删除「${c.name}」？`,
    notes: ['本机保存的连接配置与 AccessKey 密文将被移除', 'MaxCompute 服务端与该数据仓库不受影响', '删除后需重新填写连接参数才能恢复使用'],
    okText: '删除连接',
  })
  if (!ok) return
  try {
    await api.deleteConnection(c.id)
    await refreshConnections()
    toast('连接已删除', 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function activate(c: Connection) {
  try {
    await switchConnection(c.id)
    toast(`已切换到 ${c.name}`, 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function disconnect(c: Connection) {
  const ok = await askConfirm({
    title: '断开连接',
    text: `确认断开「${c.name}」？`,
    notes: [
      '释放本机缓存的客户端与会话资源',
      'MaxCompute 服务端与数据不受影响，需要时可在连接管理中重新连接',
    ],
    okText: '断开连接',
    danger: false,
  })
  if (!ok) return
  try {
    await api.disconnectConnection(c.id)
    await refreshConnections()
    toast(`${c.name} 已断开`, 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function exportCfg(withSecrets: boolean) {
  if (withSecrets) {
    const ok = await askConfirm({
      title: '导出含密钥的配置',
      text: '导出文件会包含明文的 AccessKey，拿到该文件的人可以直接用这些凭证访问 MaxCompute。',
      notes: [
        '仅在换电脑迁移时使用',
        '不要通过聊天工具、邮件或代码仓库传递',
        '导入完成后请立即删除该文件',
      ],
      okText: '仍然导出',
    })
    if (!ok) return
  }
  try {
    const path = await api.exportConnections(withSecrets)
    if (path) {
      toast(withSecrets ? `已导出到 ${path}（含明文密钥，用完请删除）` : `已导出到 ${path}（不含密钥）`, 'ok', withSecrets ? 6000 : 3600)
    }
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function importCfg() {
  try {
    const res = await api.importConnections()
    if (res.imported > 0) {
      await refreshConnections()
      if (res.failed.length > 0) {
        toast(`已导入 ${res.imported} 个，${res.failed.length} 个失败：${res.failed.slice(0, 3).join('；')}`, 'err', 6000)
      } else {
        toast(`已导入 ${res.imported} 个连接，请补充 AccessKey 后测试`, 'ok', 4000)
      }
    } else if (res.failed.length > 0) {
      toast(`导入失败：${res.failed.slice(0, 3).join('；')}`, 'err', 6000)
    }
  } catch (e) {
    toast(errText(e), 'err')
  }
}

function tagOf(c: Connection): { text: string; cls: string } {
  const isActive = c.id === state.activeConnId
  // 断开的是当前连接时，两个信息都要留住：当前选中 + 已断开
  if (c.status === 'disconnected') return { text: isActive ? '当前 · 已断开' : '已断开', cls: 'active' }
  if (isActive) return { text: '使用中', cls: 'active' }
  if (c.status === 'connected') return { text: '已连接', cls: 'live' }
  if (c.status === 'error') return { text: '连接失败', cls: 'err' }
  return { text: '未测试', cls: '' }
}

onMounted(async () => {
  try {
    await refreshConnections()
  } catch (e) {
    toast(errText(e), 'err')
  }
})
</script>

<template>
  <section class="view">
    <div class="view-head">
      <div>
        <h1>连接管理</h1>
        <p>本地保存连接配置，AccessKey 加密落盘，支持一键测试连通性</p>
      </div>
      <span class="spacer" />
      <button class="btn sm" @click="exportCfg(false)"><Icon name="down" :size="14" />导出配置</button>
      <button class="btn ghost sm" title="含明文 AccessKey，仅用于本机迁移" @click="exportCfg(true)">
        <Icon name="key" :size="13" />含密钥
      </button>
      <button class="btn sm" @click="importCfg"><Icon name="up" :size="14" />导入配置</button>
      <button class="btn primary sm" @click="openNew"><Icon name="plus" :size="14" />新建连接</button>
    </div>

    <div v-if="state.connections.length === 0" class="empty" style="flex: 1">
      <div class="big">⚲</div>
      <div>还没有任何连接</div>
      <button class="btn primary sm" @click="openNew">新建连接</button>
    </div>

    <div v-else class="card-grid">
      <div v-for="c in state.connections" :key="c.id" class="card">
        <div class="card-top">
          <div class="ic"><Icon :name="c.mock ? 'db' : 'link'" /></div>
          <b :title="c.name">{{ c.name }}<span v-if="c.desc" class="faint" style="font-weight: 400"> · {{ c.desc }}</span></b>
          <span class="tag" :class="tagOf(c).cls">{{ tagOf(c).text }}</span>
        </div>
        <div class="kv"><span>Endpoint</span><span>{{ c.mock ? '本地模拟' : c.endpoint }}</span></div>
        <div class="kv"><span>Project</span><span>{{ c.project }}</span></div>
        <div class="kv"><span>AccessId</span><span>{{ c.accessIdMask || '—' }}</span></div>
        <div class="kv"><span>最后测试</span><span>{{ c.lastTestedAt ? fmtTime(c.lastTestedAt) : '从未' }}</span></div>
        <div v-if="c.lastError" class="kv"><span>错误</span><span style="color: var(--bad)" :title="c.lastError">{{ c.lastError }}</span></div>
        <div class="card-acts">
          <button class="btn sm" :disabled="testingId === c.id" @click="test(c)">
            {{ testingId === c.id ? '测试中…' : '测试连接' }}
          </button>
          <button v-if="c.status === 'connected'" class="btn sm" @click="disconnect(c)">断开</button>
          <button v-else-if="c.status === 'disconnected'" class="btn sm" @click="test(c)">重新连接</button>
          <button v-if="c.id !== state.activeConnId" class="btn sm" @click="activate(c)">设为当前</button>
          <button class="btn sm" @click="openEdit(c)"><Icon name="edit" :size="13" />编辑</button>
          <button class="btn sm danger" @click="remove(c)"><Icon name="trash" :size="13" /></button>
        </div>
      </div>
    </div>

    <Modal v-if="modalOpen" :title="form.id ? '编辑连接' : '新建连接'" @close="modalOpen = false">
      <div class="field-grid">
        <div class="field">
          <label>连接名称</label>
          <input v-model="form.name" class="input" placeholder="prod-dw" />
        </div>
        <div class="field">
          <label>备注</label>
          <input v-model="form.desc" class="input" placeholder="生产数仓" />
        </div>
      </div>
      <div class="field-grid">
        <div class="field">
          <label>Project</label>
          <input v-model="form.project" class="input" placeholder="prod_dw" :disabled="form.mock" />
        </div>
        <div class="field">
          <label>Endpoint</label>
          <input v-model="form.endpoint" class="input" placeholder="http://service.cn-hangzhou.maxcompute.aliyun.com/api" :disabled="form.mock" />
        </div>
      </div>
      <div class="field-grid">
        <div class="field">
          <label>AccessId</label>
          <input v-model="form.accessId" class="input" placeholder="LTAI..." :disabled="form.mock" />
        </div>
        <div class="field">
          <label>AccessKey</label>
          <input v-model="form.accessKey" class="input" type="password" :placeholder="form.id ? '留空表示不修改' : '填写 AccessKey'" :disabled="form.mock" />
        </div>
      </div>
      <div class="field">
        <label>Tunnel Endpoint（可选）</label>
        <input v-model="form.tunnelHost" class="input" placeholder="http://dt.cn-hangzhou.maxcompute.aliyun.com" :disabled="form.mock" />
        <span class="hint">下载结果集走 Tunnel，跨地域时填写可避免默认解析失败</span>
      </div>
      <template #footer>
        <button class="btn sm" @click="modalOpen = false">取消</button>
        <button class="btn primary sm" :disabled="saving" @click="submit">{{ saving ? '保存中…' : '保存' }}</button>
      </template>
    </Modal>
  </section>
</template>
