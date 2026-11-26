<script setup>
import { computed, onUnmounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import {
  createAdminDrama,
  createDramaImport,
  getAdminDramas,
  getDramaImportBatch,
  getDramaImportByTask,
  previewDramaImport
} from '../api/admin'

const props = defineProps({
  visible: { type: Boolean, default: false },
  task: { type: Object, default: null }
})
const emit = defineEmits(['update:visible', 'imported'])

const loading = ref(false)
const submitting = ref(false)
const batch = ref(null)
const preview = ref(null)
const dramaOptions = ref([])
const form = reactive({ mode: 'existing', dramaId: '', newTitle: '', password: '', replaceExisting: false, episodeNo: null })
let pollTimer = null

const terminalStatuses = ['completed', 'partial', 'failed']
const running = computed(() => Boolean(batch.value) && !terminalStatuses.includes(batch.value.status))
const statusText = computed(() => ({
  queued: '排队中',
  extracting: '解压中',
  importing: '导入中',
  completed: '已完成',
  partial: '部分完成',
  failed: '失败'
}[batch.value?.status] || ''))
const resultRows = computed(() => (batch.value?.files || []).filter((file) => file.status !== 'imported'))

function stopPolling() {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

async function loadDramas() {
  try {
    const data = await getAdminDramas({ page: 1, page_size: 100 })
    dramaOptions.value = data.items || []
  } catch {
    dramaOptions.value = []
  }
}

async function pollBatch(batchId) {
  try {
    batch.value = await getDramaImportBatch(batchId)
  } catch (error) {
    stopPolling()
    ElMessage.error(error?.message || '读取导入进度失败')
    return
  }
  if (terminalStatuses.includes(batch.value.status)) {
    stopPolling()
    if (batch.value.status === 'completed') ElMessage.success('短剧导入完成')
    else if (batch.value.status === 'partial') ElMessage.warning('导入完成，部分文件被跳过或失败')
    else ElMessage.error(batch.value.error || '短剧导入失败')
    emit('imported', batch.value)
  }
}

function startPolling(batchId) {
  stopPolling()
  pollTimer = setInterval(() => pollBatch(batchId), 2000)
}

async function bootstrap() {
  if (!props.task) return
  loading.value = true
  batch.value = null
  stopPolling()
  try {
    await loadDramas()
    preview.value = await previewDramaImport(props.task.id).catch(() => null)
    if (preview.value?.episode_no) form.episodeNo = preview.value.episode_no
    const data = await getDramaImportByTask(props.task.id)
    if (data?.batch) {
      batch.value = data.batch
      if (!terminalStatuses.includes(data.batch.status)) startPolling(data.batch.id)
    }
  } catch (error) {
    ElMessage.error(error?.message || '读取短剧导入状态失败')
  } finally {
    loading.value = false
  }
}

async function submit() {
  if (submitting.value) return
  let dramaId = form.dramaId
  if (form.mode === 'new') {
    const title = form.newTitle.trim()
    if (!title) {
      ElMessage.warning('请填写新短剧标题')
      return
    }
    submitting.value = true
    try {
      const drama = await createAdminDrama({ title, status: 'ongoing' })
      dramaId = drama.id
      dramaOptions.value = [{ id: drama.id, title: drama.title }, ...dramaOptions.value]
      form.dramaId = drama.id
    } catch (error) {
      ElMessage.error(error?.message || '新建短剧失败')
      return
    } finally {
      submitting.value = false
    }
  }
  if (!dramaId) {
    ElMessage.warning('请选择目标短剧')
    return
  }
  const singleFile = preview.value?.source_kind === 'file'
  const episodeNo = Number(form.episodeNo) || 0
  if (singleFile && (episodeNo <= 0 || episodeNo > 9999)) {
    ElMessage.warning('请填写 1 到 9999 的集号')
    return
  }
  submitting.value = true
  try {
    const data = await createDramaImport(props.task.id, {
      drama_id: dramaId,
      password: form.password,
      replace_existing: form.replaceExisting,
      episode_no: singleFile ? episodeNo : 0
    })
    batch.value = data.batch
    if (data.existing) ElMessage.info('该任务已有导入批次，继续显示进度')
    if (!terminalStatuses.includes(data.batch.status)) startPolling(data.batch.id)
    else emit('imported', data.batch)
  } catch (error) {
    ElMessage.error(error?.message || '启动短剧导入失败')
  } finally {
    submitting.value = false
  }
}

function retry() {
  if (batch.value?.drama_id) {
    form.mode = 'existing'
    form.dramaId = batch.value.drama_id
  }
  batch.value = null
}

function close() {
  emit('update:visible', false)
}

watch(() => props.visible, (visible) => {
  if (visible) {
    form.mode = 'existing'
    form.dramaId = ''
    form.newTitle = ''
    form.password = ''
    form.replaceExisting = false
    form.episodeNo = null
    preview.value = null
    bootstrap()
  } else {
    stopPolling()
  }
})

onUnmounted(stopPolling)
</script>

<template>
  <el-dialog
    :model-value="visible"
    title="从 115 导入短剧"
    width="min(720px, calc(100vw - 32px))"
    :close-on-click-modal="false"
    @update:model-value="close"
  >
    <div v-loading="loading" class="drama-import-body">
      <el-alert
        v-if="preview?.source_kind === 'file'"
        type="info"
        :closable="false"
        :title="`单文件视频：${preview.file_name}，请填写它属于第几集。`"
      />
      <el-alert
        v-else
        type="info"
        :closable="false"
        :title="preview?.source_kind === 'directory' ? `目录包含 ${preview.file_count} 个视频，集号按文件名解析。` : '压缩包会先解压再按文件名解析集号；无法解析的文件会被跳过并列出。'"
      />

      <template v-if="!batch">
        <el-form label-width="96px">
          <el-form-item label="目标短剧">
            <el-radio-group v-model="form.mode">
              <el-radio value="existing">已有短剧</el-radio>
              <el-radio value="new">新建短剧</el-radio>
            </el-radio-group>
          </el-form-item>
          <el-form-item v-if="form.mode === 'existing'" label="选择短剧">
            <el-select v-model="form.dramaId" filterable placeholder="选择目标短剧" style="width: 100%">
              <el-option v-for="item in dramaOptions" :key="item.id" :label="item.title" :value="item.id" />
            </el-select>
          </el-form-item>
          <el-form-item v-else label="短剧标题">
            <el-input v-model="form.newTitle" maxlength="200" show-word-limit placeholder="新建短剧标题" />
          </el-form-item>
          <el-form-item v-if="preview?.source_kind === 'file'" label="集号">
            <el-input-number v-model="form.episodeNo" :min="1" :max="9999" controls-position="right" />
          </el-form-item>
          <el-form-item label="解压密码">
            <el-input v-model="form.password" type="password" show-password placeholder="压缩包无密码可留空" />
          </el-form-item>
          <el-form-item label="替换已有集">
            <el-checkbox v-model="form.replaceExisting">同集号已存在时替换旧视频</el-checkbox>
          </el-form-item>
        </el-form>
      </template>

      <template v-else>
        <div class="drama-import-summary" role="status">
          <el-tag :type="batch.status === 'completed' ? 'success' : batch.status === 'failed' ? 'danger' : 'warning'" effect="plain">
            {{ statusText }}
          </el-tag>
          <span>目标短剧：{{ batch.drama_title }}</span>
          <span>文件 {{ batch.total_files }}，成功 {{ batch.imported_files }}，跳过 {{ batch.skipped_files }}，失败 {{ batch.failed_files }}</span>
        </div>
        <el-alert v-if="batch.error" type="error" :closable="false" :title="batch.error" />
        <el-table v-if="resultRows.length" :data="resultRows" max-height="320" size="small">
          <el-table-column label="文件" prop="relative_path" min-width="200" show-overflow-tooltip />
          <el-table-column label="集号" prop="episode_no" width="72" />
          <el-table-column label="结果" width="90">
            <template #default="{ row }">
              <el-tag :type="row.status === 'skipped' ? 'warning' : 'danger'" size="small" effect="plain">
                {{ row.status === 'skipped' ? '跳过' : '失败' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="原因" prop="reason" min-width="200" show-overflow-tooltip />
        </el-table>
        <p v-if="running" class="drama-import-hint">导入在服务端继续执行，可以关闭此窗口。</p>
      </template>
    </div>

    <template #footer>
      <el-button @click="close">关闭</el-button>
      <el-button v-if="batch && batch.status !== 'completed'" :loading="submitting" @click="retry">重新导入</el-button>
      <el-button
        v-if="!batch"
        type="primary"
        :loading="submitting"
        @click="submit"
      >
        开始导入
      </el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.drama-import-body {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.drama-import-summary {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  color: var(--el-text-color-regular);
  font-size: 13px;
}

.drama-import-hint {
  margin: 0;
  color: var(--el-text-color-secondary);
  font-size: 12px;
}
</style>
