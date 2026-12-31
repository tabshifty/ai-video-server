<script setup lang="ts">
import { confirmAction } from '../utils/confirmAction'
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { appearance, setAppearance } from '../components/adminAppearance'
import { Sunny, Clock, CopyDocument, Document, FolderDelete, FolderOpened, MagicStick, RefreshRight, VideoPlay, Warning } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import PlaybackErrors from '../components/PlaybackErrors.vue'
import ArchiveAssistantSettings from '../components/ArchiveAssistantSettings.vue'
import WorkspacePinDialog from '../components/base/WorkspacePinDialog.vue'
import { pinnedLinks } from '../components/base/workspacePins'
import Layout from '../components/Layout.vue'
import SectionCard from '../components/base/SectionCard.vue'
import EmptyState from '../components/base/EmptyState.vue'
import { formatOrphanScanBytes } from './toolboxOrphanFiles.helpers'
import { getSystemLogs, previewSystemCleanup, systemCleanup } from '../api/admin'
import { copyTextToClipboard } from '../utils/clipboard'

const route = useRoute()
const pinsDialog = ref<InstanceType<typeof WorkspacePinDialog>>()
const tabs = [
  { id: 'appearance', label: '外观', icon: Sunny },
  { id: 'assistant', label: '智能整理', icon: MagicStick },
  { id: 'playback', label: '播放错误日志', icon: VideoPlay },
  { id: 'logs', label: '系统日志', icon: Document },
  { id: 'cleanup', label: '暂存清理', icon: FolderDelete }
] as const
type Tab = typeof tabs[number]['id']
const active = ref<Tab>(typeof route.query.video_id === 'string' && route.query.video_id ? 'playback' : tabs.find(tab => tab.id === route.query.tab)?.id ?? 'appearance')
const visited = ref(new Set<Tab>([active.value]))
function selectTab(id: Tab) {
  visited.value.add(id)
  active.value = id
}
function navigateTabs(event: KeyboardEvent, index: number) {
  const last = tabs.length - 1
  const next = { ArrowDown: (index + 1) % tabs.length, ArrowUp: (index + last) % tabs.length, ArrowRight: (index + 1) % tabs.length, ArrowLeft: (index + last) % tabs.length, Home: 0, End: last }
  const key = event.key as keyof typeof next
  if (!Object.hasOwn(next, key)) return
  event.preventDefault()
  const id = tabs[next[key]].id
  selectTab(id)
  document.getElementById('settings-tab-' + id)?.focus()
}

const logs = ref<string[]>([])
const logsLoaded = ref(false)
const loading = ref(false)
const cleanupLoading = ref(false)
const logsError = ref('')
const cleanupError = ref('')

const hasLogs = computed(() => logs.value.length > 0)

function extractErrorMessage(error: any, fallback: string) {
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
  if (loading.value) return
  loading.value = true
  logsError.value = ''
  try {
    const data = await getSystemLogs({ lines: 300 })
    logs.value = data.lines || []
    logsLoaded.value = true
  } catch (error) {
    logsError.value = extractErrorMessage(error, '加载系统日志失败')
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
      <div class="preferences-layout">
        <nav class="settings-tabs" role="tablist" aria-label="系统设置分区">
          <button v-for="(tab, index) in tabs" :id="'settings-tab-' + tab.id" :key="tab.id" type="button" role="tab"
            :aria-selected="active === tab.id" :aria-controls="'settings-' + tab.id" :tabindex="active === tab.id ? 0 : -1"
            @keydown="navigateTabs($event, index)" @click="selectTab(tab.id)">
            <el-icon aria-hidden="true"><component :is="tab.icon" /></el-icon>
            {{ tab.label }}
          </button>
        </nav>
        <div class="work-stack">
          <div class="work-bar">
            <h2>{{ tabs.find(item => item.id === active)?.label }}</h2>
            <small>{{ active === 'appearance' ? '仅当前浏览器' : active === 'assistant' ? '服务端配置' : '服务端数据' }}</small>
          </div>
          <div v-show="active === 'appearance'" id="settings-appearance" role="tabpanel" aria-labelledby="settings-tab-appearance">
            <SectionCard>
              <template #title>界面与显示</template>
              <template #description>偏好保存在当前浏览器中。</template>
              <div class="preference-row">
                <span>主题</span>
                <el-segmented aria-label="主题" :model-value="appearance.light ? '浅色' : '深色'"
                  :options="['深色', '浅色']" @change="setAppearance({ light: $event === '浅色' })" />
              </div>
              <div class="preference-row">
                <span>紧凑布局<small>缩小列表行距，增加每行海报数量</small></span>
                <el-switch aria-label="紧凑布局" :model-value="appearance.compact" @change="setAppearance({ compact: Boolean($event) })" />
              </div>
              <div class="preference-row">
                <span>侧栏常用入口<small>{{ pinnedLinks.map(item => item.label).join('、') || '暂无常用入口' }}</small></span>
                <el-button @click="pinsDialog?.open()">自定义</el-button>
              </div>
              <WorkspacePinDialog ref="pinsDialog" />
            </SectionCard>
          </div>
          <div v-show="active === 'assistant'" id="settings-assistant" role="tabpanel" aria-labelledby="settings-tab-assistant">
            <ArchiveAssistantSettings v-if="visited.has('assistant')" />
          </div>
          <div v-show="active === 'playback'" id="settings-playback" role="tabpanel" aria-labelledby="settings-tab-playback">
            <PlaybackErrors v-if="visited.has('playback')" />
          </div>
          <div v-show="active === 'logs'" id="settings-logs" role="tabpanel" aria-labelledby="settings-tab-logs">
            <SectionCard>
              <template #title>系统日志</template>
              <template #description>按时间顺序显示最近 300 行。{{ hasLogs ? '当前已读取 ' + logs.length + ' 行。' : '' }}</template>
              <template #actions>
                <el-button :disabled="!hasLogs || loading" :icon="CopyDocument" @click="copyLogs">复制日志</el-button>
                <el-button type="primary" :loading="loading" :icon="RefreshRight" @click="loadLogs">刷新日志</el-button>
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
                class="log-empty"
                :icon="Document"
                :title="loading ? '正在读取日志…' : logsLoaded ? '暂无日志' : '尚未读取日志'"
                :description="loading ? '' : '点击「刷新日志」查看服务器最近的运行记录。'"
              />
              <el-scrollbar v-else-if="hasLogs" max-height="60vh" class="log-box">
                <pre class="log-text" tabindex="0" aria-label="日志内容">{{ logs.join('\n') }}</pre>
              </el-scrollbar>
            </SectionCard>
          </div>

          <div v-show="active === 'cleanup'" id="settings-cleanup" role="tabpanel" aria-labelledby="settings-tab-cleanup">
            <SectionCard>
              <template #title>临时文件清理</template>
              <template #description>释放上传暂存空间。预览只统计文件数量和大小，确认后才会删除。</template>
              <dl class="cleanup-scope">
                <div>
                  <dt><el-icon aria-hidden="true"><FolderOpened /></el-icon>清理范围</dt>
                  <dd>上传暂存目录及其子目录</dd>
                </div>
                <div>
                  <dt><el-icon aria-hidden="true"><Clock /></el-icon>时间条件</dt>
                  <dd>最后修改时间超过 24 小时</dd>
                </div>
                <div>
                  <dt><el-icon aria-hidden="true"><Document /></el-icon>系统日志</dt>
                  <dd>保留全部日志</dd>
                </div>
              </dl>
              <el-alert
                v-if="cleanupError"
                class="section-feedback"
                :title="cleanupError"
                type="error"
                show-icon
                closable
                @close="cleanupError = ''"
              />
              <div class="cleanup-actions">
                <p><el-icon aria-hidden="true"><Warning /></el-icon>文件删除后无法恢复，请先检查未完成的上传。</p>
                <el-button :loading="cleanupLoading" @click="runCleanup">预览清理范围</el-button>
              </div>
            </SectionCard>
          </div>
        </div>
      </div>
    </div>
  </Layout>
</template>

<style scoped>
.settings-page {
  max-width: 1240px;
  margin-inline: auto;
  grid-template-columns: minmax(0, 1fr);
}
.preference-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding-block: var(--space-3);
}
.preference-row + .preference-row { border-top: 1px solid var(--line-soft); }
.preference-row small { display: block; color: var(--text-muted); margin-top: var(--space-1); }
.settings-tabs {
  display: flex;
  flex-wrap: wrap;
  gap: clamp(20px, 3vw, 40px);
  border-bottom: 1px solid var(--line-strong);
}
.settings-tabs button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  min-height: 44px;
  padding: 0 3px 10px;
  margin-bottom: -1px;
  border: 0;
  border-bottom: 2px solid transparent;
  background: transparent;
  color: var(--text-muted);
  font: 500 var(--text-body)/1.5 var(--font-sans);
  cursor: pointer;
  transition: color 160ms, border-color 160ms;
}
.settings-tabs .el-icon { font-size: 18px; }
.settings-tabs button:hover { color: var(--text-primary); }
.settings-tabs button[aria-selected="true"] {
  border-color: var(--accent);
  color: var(--ink);
  font-weight: 650;
}
.settings-tabs button:focus-visible {
  outline: 2px solid var(--line-focus);
  outline-offset: 2px;
  border-radius: var(--radius-xs);
}
.settings-page :deep(.section-card) {
  border-radius: var(--radius-md);
  box-shadow: none;
  padding: clamp(20px, 2.1vw, 30px);
  gap: 24px;
}
.settings-page :deep(.section-card__title) { font-size: 18px; line-height: 1.5; white-space: normal; }
.settings-page :deep(.section-card__description) { margin-top: 5px; }
.settings-page :deep(.section-card__header) { align-items: center; gap: 16px; }
.settings-page :deep(.section-card__actions) { flex: none; overflow: visible; }
.settings-page :deep(.el-button + .el-button) { margin-left: 0; }
.section-feedback { margin-bottom: var(--space-3); }
.log-empty {
  background: var(--bg-surface-muted);
  border-radius: var(--radius-sm);
  min-height: 260px;
  align-content: center;
}
#settings-logs :deep(.el-button:disabled) { opacity: .55; }
.log-box {
  overflow: hidden;
  border-radius: var(--radius-sm);
  background: var(--slate-950);
}
.log-text {
  margin: 0;
  padding: 18px 20px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  color: var(--slate-100);
  font-size: var(--text-small);
  line-height: 1.9;
  font-family: var(--font-mono);
}
.cleanup-scope {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  padding: 22px 0;
  margin: 0 0 22px;
  background: var(--bg-surface-muted);
  border-radius: var(--radius-sm);
}
.cleanup-scope div { padding: 0 22px; }
.cleanup-scope div + div { border-left: 1px solid var(--line-strong); }
.cleanup-scope dt, .cleanup-actions p { display: flex; align-items: center; gap: 8px; color: var(--text-muted); font-size: var(--text-small); }
.cleanup-scope dd { color: var(--text-primary); margin: 8px 0 0; font-weight: 550; }
.cleanup-scope .el-icon, .cleanup-actions .el-icon { font-size: 17px; flex: none; }
.cleanup-actions { display: flex; align-items: center; gap: 16px; justify-content: space-between; }
.cleanup-actions p { margin: 0; color: var(--warning-600); }
@media (max-width: 63.9375rem) {
  .settings-page { --control-height: 44px; }
}
@media (max-width: 760px) {
  .settings-page :deep(.section-card) { padding: 18px 16px; gap: 20px; }
  .settings-tabs { justify-content: space-between; gap: 4px; }
  .settings-tabs button { padding: 4px 3px 10px; gap: 6px; }
  .cleanup-scope { grid-template-columns: 1fr; padding: 0 16px; }
  .cleanup-scope div { padding: 16px 0; }
  .cleanup-scope div + div { border-top: 1px solid var(--line-strong); border-left: 0; }
  .cleanup-actions { flex-direction: column; align-items: stretch; }
}
@media (max-width: 560px) {
  .settings-tabs button { flex: 1; flex-direction: column; font-size: var(--text-small); gap: 4px; }
  .settings-page :deep(.section-card__header) { flex-wrap: wrap; gap: 12px; }
  .settings-page :deep(.section-card__actions) { margin-left: 0; flex-wrap: wrap; }
}
@media (prefers-reduced-motion: reduce) {
  .settings-tabs button { transition: none; }
}

.preferences-layout { display:grid; gap:24px; grid-template-columns:minmax(0,1fr); align-items:start; }
.preferences-layout [role=tabpanel] { min-width:0; }
@media(min-width:64rem) {
  .preferences-layout { grid-template-columns:180px minmax(0,1fr); }
  .preferences-layout .settings-tabs { flex-direction:column; border:0; gap:4px; }
  .preferences-layout .settings-tabs button { justify-content:flex-start; width:100%; border:0; margin:0; gap:12px; padding:10px 14px; border-radius:var(--radius-sm); }
  .preferences-layout .settings-tabs button[aria-selected=true] { color:var(--primary-text); background:var(--selection-bg); }
}
</style>
