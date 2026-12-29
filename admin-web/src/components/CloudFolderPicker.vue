<script setup lang="ts">
import { computed, ref } from 'vue'
import request from '../api/request'
import CloudFolderButton from './CloudFolderButton.vue'
import CloudPathNav from './CloudPathNav.vue'

type FolderRow = { id: string, name: string }
const props = defineProps<{ requiredPath?: string[]; disabled?: boolean; dialogTitle?: string }>()
const emit = defineEmits<{ select: [target: { id: string, path: string, account: string }] }>()
const visible = ref(false)
const busy = ref(false)
const account = ref('')
const crumbs = ref<FolderRow[]>([])
const rows = ref<FolderRow[]>([])
const page = ref(1)
const total = ref(0)
const name = ref('')
const error = ref('')
const endpoint = '/admin/cloud-drive/folders'
const validPath = computed(() => !props.requiredPath || (
  props.requiredPath.length + 1 === crumbs.value.length &&
  props.requiredPath.every((part, i) => crumbs.value[i + 1].name === part)
))

async function browse(path: FolderRow[], next = 1) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const data = await request.get<unknown, { account: string, items: FolderRow[], total: number }>(endpoint, { params: { dir: path.at(-1)?.id, page: next, account: account.value } })
    account.value = data.account
    crumbs.value = path
    rows.value = data.items
    page.value = next
    total.value = data.total
    name.value = ''
  } catch (e) {
    error.value = e instanceof Error ? e.message : '读取目录失败'
  } finally {
    busy.value = false
  }
}

function open() {
  visible.value = true
  account.value = ''
  crumbs.value = []
  rows.value = []
  total.value = 0
  name.value = ''
  browse([{ id: '0', name: '我的云盘' }])
}

async function create() {
  if (props.requiredPath || !name.value.trim() || busy.value) return
  busy.value = true
  error.value = ''
  try {
    const folder = await request.post<unknown, FolderRow>(endpoint, { parent: crumbs.value.at(-1)?.id, account: account.value, name: name.value.trim() })
    crumbs.value.push(folder)
    rows.value = []
    total.value = 0
    page.value = 1
    name.value = ''
  } catch (e) {
    error.value = e instanceof Error ? e.message : '创建文件夹失败'
  } finally {
    busy.value = false
  }
}

function select() {
  const folder = crumbs.value.at(-1)
  if (!folder || busy.value || !validPath.value) return
  emit('select', { account: account.value, id: folder.id, path: crumbs.value.map(f => f.name).join(' / ') })
  visible.value = false
}
</script>

<template>
  <el-button :disabled="disabled" @click="open">{{ requiredPath ? '浏览并选择目录' : '选择文件夹' }}</el-button>
  <el-dialog v-model="visible" append-to-body :title="dialogTitle || '选择 115 保存目录'" width="min(94vw, 640px)"
    class="cloud-folder-picker" align-center style="--el-dialog-padding-primary: 0px"
    :show-close="!busy" :close-on-click-modal="false" :close-on-press-escape="!busy">
    <el-alert v-if="error" type="error" :title="error" :closable="false" />
    <el-button v-if="error && !account" :disabled="busy" @click="open">重新加载</el-button>
    <p v-if="requiredPath">请选择「{{ requiredPath.join('/') }}」。如目录缺失，请返回设置核对后创建。</p>
    <CloudPathNav :crumbs="crumbs" :disabled="busy" @navigate="i => browse(crumbs.slice(0, i + 1))" />
    <div v-loading="busy" class="folders">
      <CloudFolderButton v-for="row in rows" :key="row.id" :name="row.name" :disabled="busy" @click="browse([...crumbs, row])" />
      <p v-if="account && !busy && !rows.length">当前页没有子文件夹</p>
    </div>
    <el-pagination v-if="total > 50" size="small" :pager-count="5" :disabled="busy" :current-page="page" :page-size="50" :total="total"
      layout="prev, pager, next" @current-change="browse(crumbs, $event)" />
    <el-input v-if="account && !requiredPath" v-model="name" :disabled="busy" placeholder="输入子文件夹名称" maxlength="255" @keyup.enter="create">
      <template #append><el-button :disabled="busy || !name.trim()" @click="create">新建并进入</el-button></template>
    </el-input>
    <small v-if="!requiredPath">新建的文件夹会立即保存在 115 云盘，取消选择后仍会保留。</small>
    <template #footer>
      <el-button :disabled="busy" @click="visible = false">取消</el-button>
      <el-button type="primary" :disabled="busy || !account || !validPath || !!name.trim()" @click="select">选择当前目录</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
:global(.cloud-folder-picker.el-dialog) { display: flex; flex-direction: column; max-height: 90dvh; }
:global(.cloud-folder-picker .el-dialog__body) { overflow-y: auto; padding-top: 4px; }
.folders {
  margin-bottom: 16px;
  min-height: 110px;
  max-height: 36dvh;
  overflow: auto;
  border-block: 1px solid var(--line-soft);
}
.folders button + button { border-top: 1px solid var(--line-soft); }
.folders p { text-align: center; margin: 36px 0; color: var(--text-muted); }
.el-pagination { justify-content: center; margin-bottom: 12px; }
small { display: block; margin-top: 8px; color: var(--text-muted); line-height: 1.6; }
@media (max-width: 560px) {
  :global(.cloud-folder-picker .el-dialog__body),
  :global(.cloud-folder-picker .el-dialog__footer) { padding-inline: 12px; }
}
</style>
