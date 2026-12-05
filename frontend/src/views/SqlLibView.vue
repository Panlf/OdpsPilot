<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import DropSelect from '../components/DropSelect.vue'
import Icon from '../components/Icon.vue'
import Modal from '../components/Modal.vue'
import { api } from '../lib/api'
import { openInEditor, refreshSQLFiles, state, switchPage } from '../lib/store'
import { askConfirm, errText, fmtTime, toast } from '../lib/util'
import type { SQLFile } from '../types'

const keyword = ref('')
const folder = ref('')
const editorOpen = ref(false)
const folderOpen = ref(false)
const folderName = ref('')
const form = ref<SQLFile>(emptyFile())

const folderOptions = computed(() => {
  const names = [...state.folders]
  if (!names.includes('未分类')) names.push('未分类')
  return names.map((f) => ({ value: f, label: f }))
})
const saving = ref(false)

function emptyFile(): SQLFile {
  return { id: '', name: '', folder: '', desc: '', content: '', updatedAt: '', createdAt: '' }
}

const folderCounts = computed(() => {
  const map = new Map<string, number>()
  for (const f of state.files) {
    map.set(f.folder || '未分类', (map.get(f.folder || '未分类') || 0) + 1)
  }
  return map
})

const filtered = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  return state.files.filter((f) => {
    if (folder.value && (f.folder || '未分类') !== folder.value) return false
    if (!kw) return true
    return f.name.toLowerCase().includes(kw) || (f.desc || '').toLowerCase().includes(kw)
  })
})

function load(f: SQLFile) {
  openInEditor(f.content, f.name, f.id)
  toast(`已载入 SQL 文件：${f.name}`, 'ok')
}

function createFile() {
  form.value = { ...emptyFile(), folder: folder.value || state.folders[0] || '未分类' }
  editorOpen.value = true
}

function editFile(f: SQLFile) {
  form.value = { ...f }
  editorOpen.value = true
}

async function submitFile() {
  if (!form.value.name.trim()) {
    toast('文件名不能为空', 'warn')
    return
  }
  saving.value = true
  try {
    const saved = await api.saveSQLFile(form.value)
    await refreshSQLFiles()
    editorOpen.value = false
    toast(`已保存：${saved.name}`, 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  } finally {
    saving.value = false
  }
}

async function removeFile(f: SQLFile) {
  const ok = await askConfirm({
    title: '删除脚本',
    text: `确认删除脚本「${f.name}」？`,
    notes: ['脚本将从 SQL 库中移除', '该操作不可撤销'],
    okText: '删除脚本',
  })
  if (!ok) return
  try {
    await api.deleteSQLFile(f.id)
    await refreshSQLFiles()
    toast(`已删除 ${f.name}`, 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function submitFolder() {
  if (!folderName.value.trim()) return
  try {
    await api.createFolder(folderName.value.trim())
    await refreshSQLFiles()
    folderName.value = ''
    folderOpen.value = false
    toast('目录已创建', 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function importFile() {
  try {
    const saved = await api.importSQLFile(folder.value)
    if (saved?.id) {
      await refreshSQLFiles()
      toast(`已导入：${saved.name}`, 'ok')
    }
  } catch (e) {
    toast(errText(e), 'err')
  }
}

async function removeFolder() {
  if (!folder.value) return
  const ok = await askConfirm({
    title: '删除目录',
    text: `确认删除目录「${folder.value}」？`,
    notes: ['目录内的脚本会移到「未分类」', '该操作不可撤销'],
    okText: '删除目录',
  })
  if (!ok) return
  try {
    await api.deleteFolder(folder.value)
    folder.value = ''
    await refreshSQLFiles()
    toast('目录已删除', 'ok')
  } catch (e) {
    toast(errText(e), 'err')
  }
}

onMounted(async () => {
  try {
    await refreshSQLFiles()
  } catch (e) {
    toast(errText(e), 'err')
  }
})
</script>

<template>
  <section class="view">
    <div class="view-head">
      <div>
        <h1>SQL 库</h1>
        <p>本地保存 SQL 脚本，在查询页一键载入</p>
      </div>
      <span class="spacer" />
      <button class="btn sm" @click="folderOpen = true"><Icon name="folder" :size="14" />新建文件夹</button>
      <button class="btn sm" @click="importFile"><Icon name="up" :size="14" />导入 .sql</button>
      <button class="btn primary sm" @click="createFile"><Icon name="plus" :size="14" />新建 SQL</button>
    </div>

    <div class="split">
      <div class="list-pane" style="width: 232px">
        <div class="head">
          <input v-model="keyword" class="input" placeholder="搜索 SQL 文件…" />
        </div>
        <div class="list-scroll">
          <div class="list-row" :class="{ on: folder === '' }" @click="folder = ''">
            <Icon name="folder" :size="14" class="t-ic" />全部 SQL
            <small>{{ state.files.length }}</small>
          </div>
          <div
            v-for="f in state.folders"
            :key="f"
            class="list-row"
            style="padding-left: 22px"
            :class="{ on: folder === f }"
            @click="folder = f"
          >
            <Icon name="folder" :size="14" style="color: var(--warn)" />{{ f }}
            <small>{{ folderCounts.get(f) || 0 }}</small>
          </div>
          <div
            v-if="(folderCounts.get('未分类') || 0) > 0"
            class="list-row"
            style="padding-left: 22px"
            :class="{ on: folder === '未分类' }"
            @click="folder = '未分类'"
          >
            <Icon name="folder" :size="14" style="color: var(--faint)" />未分类
            <small>{{ folderCounts.get('未分类') }}</small>
          </div>
        </div>
        <div v-if="folder" class="head" style="border-top: 1px solid var(--border); border-bottom: 0">
          <button class="btn ghost sm danger" @click="removeFolder"><Icon name="trash" :size="13" />删除当前目录</button>
        </div>
      </div>

      <div class="detail-pane">
        <div class="empty-hint">
          SQL 文件保存在本地配置目录 · 点「载入」回到查询页{{ folder ? ` · 当前目录：${folder}` : '' }}
        </div>
        <div v-if="filtered.length === 0" class="empty" style="flex: 1">
          <div class="big">▤</div>
          <div>没有匹配的 SQL 文件</div>
          <button class="btn sm" @click="createFile">新建一个</button>
        </div>
        <div v-else class="table-wrap">
          <table class="grid">
            <thead>
              <tr><th>文件名</th><th>说明</th><th>所在目录</th><th>修改时间</th><th style="width: 150px">操作</th></tr>
            </thead>
            <tbody>
              <tr v-for="f in filtered" :key="f.id">
                <td><Icon name="file" :size="13" style="display: inline-block; vertical-align: -2px; color: var(--fn)" /> {{ f.name }}</td>
                <td class="dim">{{ f.desc || '—' }}</td>
                <td>{{ f.folder || '未分类' }}</td>
                <td class="dim mono">{{ fmtTime(f.updatedAt) }}</td>
                <td>
                  <button class="btn primary sm" @click="load(f)">载入</button>
                  <button class="btn ghost sm" title="编辑" @click="editFile(f)"><Icon name="edit" :size="13" /></button>
                  <button class="btn ghost sm danger" title="删除" @click="removeFile(f)"><Icon name="trash" :size="13" /></button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <Modal v-if="editorOpen" :title="form.id ? '编辑 SQL 文件' : '新建 SQL 文件'" wide @close="editorOpen = false">
      <div class="field-grid">
        <div class="field">
          <label>文件名</label>
          <input v-model="form.name" class="input" placeholder="日报查询.sql" />
        </div>
        <div class="field">
          <label>目录</label>
          <DropSelect v-model="form.folder" :options="folderOptions" block placeholder="未分类" />
        </div>
      </div>
      <div class="field">
        <label>说明</label>
        <input v-model="form.desc" class="input" placeholder="这个脚本做什么" />
      </div>
      <div class="field">
        <label>内容</label>
        <textarea v-model="form.content" class="input mono" style="height: 240px; resize: vertical; line-height: 1.7" spellcheck="false" />
      </div>
      <template #footer>
        <button class="btn sm" @click="editorOpen = false">取消</button>
        <button class="btn primary sm" :disabled="saving" @click="submitFile">{{ saving ? '保存中…' : '保存' }}</button>
      </template>
    </Modal>

    <Modal v-if="folderOpen" title="新建目录" @close="folderOpen = false">
      <div class="field">
        <label>目录名</label>
        <input v-model="folderName" class="input" placeholder="例如：数据质量" @keyup.enter="submitFolder" />
      </div>
      <template #footer>
        <button class="btn sm" @click="folderOpen = false">取消</button>
        <button class="btn primary sm" @click="submitFolder">创建</button>
      </template>
    </Modal>
  </section>
</template>
