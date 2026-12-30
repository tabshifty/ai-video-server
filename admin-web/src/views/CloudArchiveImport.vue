<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import CloudDownloadImportDialog from '../components/CloudDownloadImportDialog.vue'
import { getCloudDownloadImportTask, previewCloudDownloadImport } from '../api/admin'
import { cloudArchiveImportPath, cloudArchiveImportState, importDestination, isStaleActiveImport } from './cloudDownloadImport.helpers'
import { extractApiErrorMessage } from './toolbox.helpers'

const props = defineProps<{
  taskId: string
  initialPreview?: Record<string, unknown> | null
  reimportBatchId?: string
}>()
const emit = defineEmits(['closed', 'submitted'])
const route = useRoute(), router = useRouter()
const taskID = props.taskId
const visible = ref(true)
const task = ref<any>(null), preview = ref<any>(null)
const loading = ref(true), refreshing = ref(false), waiting = ref(false), submitting = ref(false), dirty = ref(false)
const errorText = ref(''), state = ref('')
const showForm = computed(() => !loading.value && !waiting.value && preview.value &&
  !['unsupported', 'missing-batch', 'local-deleted'].includes(state.value))
const retryAvailable = computed(() => waiting.value && isStaleActiveImport(task.value))
let timer: ReturnType<typeof setTimeout> | undefined
let disposed = false, navigatingToBatch = false, recheckAfterSubmit = false

async function refresh() {
  if (disposed || refreshing.value || submitting.value) return
  clearTimeout(timer); refreshing.value = true; errorText.value = ''
  try {
    if (!cloudArchiveImportPath(taskID)) throw new Error('云下载任务标识无效')
    const result = await getCloudDownloadImportTask(taskID)
    if (disposed) return
    task.value = result; state.value = cloudArchiveImportState(result, props.reimportBatchId)
    if (state.value === 'workspace') {
      navigatingToBatch = true
      try {
        const destination = importDestination(result)
        if (route.name === 'CloudArchiveImport') await router.replace(destination)
        else await router.push(destination)
      } finally { navigatingToBatch = false }
      return
    }
    if (state.value === 'waiting' && !waiting.value && !loading.value) emit('submitted')
    waiting.value = state.value === 'waiting'
    if (waiting.value) dirty.value = false
    if (state.value === 'unsupported') throw new Error('该任务已按视频导入，请返回云下载列表查看')
    if (state.value === 'missing-batch') throw new Error('导入已结束，但未找到关联批次，请到压缩包批次列表查看')
    if (state.value === 'local-deleted') return
    if (!waiting.value && !preview.value) {
      const file = props.initialPreview || await previewCloudDownloadImport(taskID)
      if (disposed) return
      if (file.kind !== 'archive') throw new Error('该文件不是可导入的压缩包')
      preview.value = file
    }
  } catch (error) {
    if (!disposed) {
      errorText.value = (error as { code?: number })?.code === 410
        ? '本地压缩包已移除，请返回云下载，在“更多操作”中选择“重新下载到本地”，下载完成后再重新导入压缩包。'
        : extractApiErrorMessage(error, '读取压缩包导入状态失败')
    }
  } finally {
    refreshing.value = false; loading.value = false
    if (!disposed && waiting.value) timer = setTimeout(() => { void refresh() }, 2000)
  }
}
function handleSubmitted(info: any) {
  dirty.value = false
  waiting.value = true
  if (info && task.value) task.value.import = info
  emit('submitted')
}
function handleSubmitting(value: boolean) {
  submitting.value = value
  if (!value && (waiting.value || recheckAfterSubmit)) { recheckAfterSubmit = false; void refresh() }
}
function handleSubmitError() { recheckAfterSubmit = true }
function handleClose(visible: boolean) {
  if (!visible && !waiting.value) void requestClose()
}
async function prepareRetry() {
  if (refreshing.value || submitting.value) return
  clearTimeout(timer); refreshing.value = true
  try {
    const file = await previewCloudDownloadImport(taskID)
    if (disposed) return
    if (file.kind !== 'archive') throw new Error('该文件不是可导入的压缩包')
    preview.value = file; waiting.value = false; errorText.value = ''
  } catch (error) { errorText.value = extractApiErrorMessage(error, '无法重新填写导入配置') }
  finally {
    refreshing.value = false
    if (!disposed && waiting.value) timer = setTimeout(() => { void refresh() }, 2000)
  }
}
function beforeUnload(event: BeforeUnloadEvent) {
  if (dirty.value || submitting.value) { event.preventDefault(); event.returnValue = '' }
}
async function canLeave() {
  if (navigatingToBatch) return true
  if (submitting.value) { ElMessage.info('正在提交导入，请稍后离开'); return false }
  if (!dirty.value) return true
  try {
    await ElMessageBox.confirm('导入配置尚未提交，离开将丢失本地编辑。', '离开导入配置', { type: 'warning', confirmButtonText: '离开', cancelButtonText: '继续编辑' })
    return true
  } catch { return false }
}
onBeforeRouteLeave(canLeave)
async function requestClose() {
  if (!await canLeave()) return
  disposed = true
  clearTimeout(timer)
  dirty.value = false
  visible.value = false
}
onMounted(() => { void refresh(); window.addEventListener('beforeunload', beforeUnload) })
onUnmounted(() => { disposed = true; clearTimeout(timer); window.removeEventListener('beforeunload', beforeUnload) })
</script>

<template>
  <el-dialog
    :model-value="visible"
    title="压缩包入媒体库"
    width="min(94vw, 760px)"
    align-center
    append-to-body
    data-density="form"
    :before-close="requestClose"
    @closed="emit('closed')"
  >
    <div class="cloud-archive-import">
      <header class="work-bar import-source">
        <h2>导入主分组</h2>
        <small>115 云下载 · 任务 {{ taskId }}</small>
      </header>
      <el-alert v-if="errorText" :title="errorText" type="error" :closable="false" show-icon />
      <el-alert v-if="state === 'local-deleted'" title="请在“更多操作”中选择“重新下载到本地”，下载完成后再导入压缩包。" type="info" :closable="false" show-icon />
      <el-alert v-else-if="state === 'reimport' && !errorText" title="重新导入会创建新的解压批次，保留原有批次和媒体。若原压缩包仍在，请到原工作台重新解压。" type="info" :closable="false" show-icon />
      <el-alert v-else-if="task?.import?.status === 'failed' && !waiting" :title="task.import.error_message || '上次导入失败，可调整配置后重新提交'" type="warning" :closable="false" show-icon />
      <section v-if="loading || waiting" class="cloud-archive-status" aria-live="polite">
        <strong>{{ waiting ? '正在创建压缩包批次' : '正在读取压缩包' }}</strong>
        <p v-if="waiting && task?.declared_name">{{ task.declared_name }}</p>
        <p v-if="waiting">批次就绪后自动进入工作台。关闭弹窗不会中断任务，稍后可在列表中继续导入。</p>
      </section>
      <CloudDownloadImportDialog
        v-if="showForm"
        inline :model-value="true" :task="task" :preview="preview"
        @dirty="dirty = $event" @submitting="handleSubmitting" @submitted="handleSubmitted"
        @submit-error="handleSubmitError" @update:model-value="handleClose"
      />
      <div v-else class="cloud-archive-actions">
        <el-button @click="requestClose">关闭</el-button>
        <el-button v-if="state === 'missing-batch'" @click="router.push('/toolbox/archive-import')">查看压缩包批次列表</el-button>
        <el-button v-if="waiting || errorText" :loading="refreshing" @click="refresh">刷新状态</el-button>
        <el-button v-if="retryAvailable" type="primary" :disabled="refreshing" @click="prepareRetry">重新填写并提交</el-button>
      </div>
    </div>
  </el-dialog>
</template>

<style scoped>
.cloud-archive-import {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
  max-height: calc(100dvh - 10rem);
  overflow-y: auto;
}
.cloud-archive-actions {
  display: flex;
  justify-content: flex-end;
  flex-wrap: wrap;
}
.cloud-archive-status {
  padding: var(--space-4);
  text-align: center;
}
.cloud-archive-status p {
  color: var(--text-muted);
  line-height: 1.6;
  margin-bottom: 0;
  overflow-wrap: anywhere;
}

.import-source { padding-bottom:12px; border-bottom:1px solid var(--line-soft); overflow-wrap:anywhere; }
</style>
