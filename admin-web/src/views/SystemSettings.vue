<script setup>
import { confirmAction } from '../utils/confirmAction'
import { computed, ref } from 'vue'
import { CopyDocument, RefreshRight } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import PlaybackErrors from '../components/PlaybackErrors.vue'
import ArchiveAssistantSettings from '../components/ArchiveAssistantSettings.vue'
import Layout from '../components/Layout.vue'
import SectionCard from '../components/base/SectionCard.vue'
import EmptyState from '../components/base/EmptyState.vue'
import { formatOrphanScanBytes } from './toolboxOrphanFiles.helpers'
import { getSystemLogs, previewSystemCleanup, systemCleanup } from '../api/admin'
import { copyTextToClipboard } from '../utils/clipboard'

const logs = ref([])
const loading = ref(false)
const cleanupLoading = ref(false)
const logsError = ref('')
const cleanupError = ref('')

const hasLogs = computed(() => logs.value.length > 0)

function extractErrorMessage(error, fallback) {
  const responseMsg = error?.response?.data?.msg
  if (typeof responseMsg === 'string' && responseMsg.trim() !== '') {
    return responseMsg.trim()
  }
  const message = error?.message
  if (typeof message === 'string' && message.trim() !== '') {
    return message.trim()
  }
  return fallback
}

async function loadLogs() {
  loading.value = true
  logsError.value = ''
  try {
    const data = await getSystemLogs({ lines: 300 })
    logs.value = data.lines || []
  } catch (error) {
    logsError.value = extractErrorMessage(error, '加载系统日志失败')
    ElMessage.error(logsError.value)
  } finally {
    loading.value = false
  }
}

async function copyLogs() {
  const copied = await copyTextToClipboard(logs.value.join('\n'))
  if (copied) {
    ElMessage.success('日志已复制到剪贴板')
    return
  }
  ElMessage.error('复制日志失败，请手动选择日志文本')
}

async function runCleanup() {
  if (cleanupLoading.value) return
  cleanupLoading.value = true
  cleanupError.value = ''
  try {
    const preview = await previewSystemCleanup()
    if (preview.candidate_count === 0) {
      ElMessage.info('上传暂存目录中没有超过 24 小时的文件')
      return
    }
    if (!preview.revision || preview.older_than_hours !== 24 || !(preview.candidate_count > 0)) {
      throw new Error('清理预览不完整，请刷新后再试')
    }
    await confirmAction(
      `上传暂存目录及子目录中有 ${preview.candidate_count} 个超过 24 小时的文件，共 ${formatOrphanScanBytes(preview.total_bytes)}。清理可能影响未完成的上传，文件无法恢复。请先核对上传进度。`,
      '清理上传暂存文件', '确认清理'
    )
    const result = await systemCleanup({ older_than_hours: 24, revision: preview.revision })
    if (!Number.isInteger(result?.deleted)) throw new Error('清理结果未确认，请重新预览')
    if (result.skipped) ElMessage.warning(`已清理 ${result.deleted} 个文件，跳过 ${result.skipped} 个，请重新预览核对`)
    else ElMessage.success(`已清理 ${result.deleted} 个暂存文件`)
  } catch (error) {
    if (error === 'cancel' || error === 'close') return
    cleanupError.value = extractErrorMessage(error, '暂存文件清理失败，请重新预览')
  } finally {
    cleanupLoading.value = false
  }
}
</script>

<template>
  <Layout>
    <div class="page-shell settings-page" data-density="form">
      <p class="page-context-note">配置压缩包智能整理、查看播放错误和系统日志，或清理上传暂存文件。清理不会删除日志。</p>

      <ArchiveAssistantSettings />
      <PlaybackErrors />

      <SectionCard>
        <template #title>临时文件清理</template>
        <template #description>按最后修改时间筛选超过 24 小时的上传暂存文件，确认后才会清理。</template>
        <template #actions>
          <el-button type="danger" plain :loading="cleanupLoading" @click="runCleanup">预览清理范围</el-button>
        </template>
        <el-alert
          v-if="cleanupError"
          class="section-feedback"
          :title="cleanupError"
          type="error"
          show-icon
          closable
          @close="cleanupError = ''"
        />
        <p class="section-note">范围包括上传暂存目录的子目录。清理前请检查是否有未完成的上传。</p>
      </SectionCard>

      <SectionCard>
        <template #title>系统日志</template>
        <template #description>按时间顺序展示最近 300 行日志输出，等宽字体便于比对时间戳。</template>
        <template #actions>
          <el-button :loading="loading" :icon="RefreshRight" @click="loadLogs">刷新日志</el-button>
          <el-button :disabled="!hasLogs" :icon="CopyDocument" @click="copyLogs">复制日志</el-button>
        </template>
        <el-alert
          v-if="logsError"
          class="section-feedback"
          :title="logsError"
          type="error"
          show-icon
          closable
          @close="logsError = ''"
        />
        <EmptyState
          v-if="!hasLogs && !logsError"
          title="暂无日志"
          description="点击刷新日志按钮拉取最近日志"
        >
          <template #action>
            <el-button :loading="loading" @click="loadLogs">刷新</el-button>
          </template>
        </EmptyState>
        <el-scrollbar v-else-if="hasLogs" max-height="60vh" class="log-box">
          <pre class="log-text">{{ logs.join('\n') }}</pre>
        </el-scrollbar>
      </SectionCard>
    </div>
  </Layout>
</template>

<style scoped>
.settings-page {
  display: grid;
  min-width: 0;
  gap: var(--space-5);
  overflow-x: clip;
}

.settings-page :deep(.section-card) {
  border-radius: var(--radius-md);
  box-shadow: none;
}

.section-feedback {
  margin-bottom: var(--space-3);
}

.section-note {
  margin: 0;
  color: var(--text-secondary);
  font-size: var(--text-small);
  line-height: var(--leading-small);
}

.log-box {
  overflow: hidden;
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  background: var(--slate-950);
}

.log-text {
  margin: 0;
  padding: var(--space-3);
  white-space: pre-wrap;
  color: var(--slate-100);
  font-size: var(--text-caption);
  line-height: var(--leading-caption);
  font-family: var(--font-mono);
}
</style>
