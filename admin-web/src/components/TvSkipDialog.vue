<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Refresh } from '@element-plus/icons-vue'
import TvSkipGuard from './TvSkipGuard.vue'
import { confirmAction } from '../utils/confirmAction'
import type { TvSkipChange, TvSkipEpisode, TvSkipSegment } from '../api/tvSkip'
import { draftSegments, formatTime, parseSegments, segmentLabels, useTvSkip } from './tvSkip'

const props = defineProps<{ seriesId: string, title: string, season: number }>()
const emit = defineEmits<{ close: [episodesChanged: boolean] }>()
let episodesChanged = false
const { data, editing, loading, saving, loadError, saveError, refresh, edit, apply } = useTvSkip(props.seriesId, props.season)
const statusText = { idle: '未分析', queued: '排队中', running: '分析中', ready: '已分析', failed: '失败' }
const traffic = '独立音轨通常更省流量。音画合并时，首尾各分析 5 分钟，实测约 230 MB/集，实际用量取决于片源。'
const draft = ref(draftSegments())
const stats = computed(() => {
  const items = data.value?.items || []
  return {
    ready: items.filter(row => row.status === 'ready').length,
    failed: items.filter(row => row.status === 'failed').length,
    bytes: items.reduce((n, row) => n + row.bytes, 0),
    elapsed: items.reduce((n, row) => n + row.elapsed_ms, 0)
  }
})

function usage(bytes: number, elapsed: number) {
  const size = bytes >= 1e9 ? (bytes / 1e9).toFixed(2) + ' GB' : (bytes / 1e6).toFixed(1) + ' MB'
  const time = elapsed >= 60000 ? Math.floor(elapsed / 60000) + ' 分 ' + Math.floor(elapsed % 60000 / 1000) : (elapsed / 1000).toFixed(1)
  return size + ' · ' + time + ' 秒'
}

async function submit(change: TvSkipChange, message?: string, label?: string, danger = false) {
  if (message && label) {
    try { await confirmAction(message, label, label, danger) } catch { return }
  }
  if (await apply(change)) {
    if (change.action === 'set' || change.action === 'reset') episodesChanged = true
    ElMessage.success({ message: '已保存', grouping: true, duration: 1500 })
  }
}

function enable() {
  const count = data.value?.items.length ?? 0
  void submit({ action: 'enable' },
    `第 ${props.season} 季当前有 ${count} 集可播放，将在后台处理待分析分集，后续新增和换源的分集也会自动分析。${traffic}`,
    '开启本季分析')
}

function retry() {
  void submit({ action: 'retry' }, `将重新分析本季失败的 ${stats.value.failed} 集。${traffic}`, '重试失败集')
}

function openEditor(item: TvSkipEpisode) {
  draft.value = draftSegments(item.skip_segments)
  edit(item)
}

function saveEpisode(action: 'set' | 'disable' | 'reset') {
  const item = editing.value
  if (!item) return
  const key = { episode_id: item.episode_id, revision: item.revision }
  if (action === 'reset') {
    return submit({ ...key, action }, '移除本集的手工设置，使用已有的识别结果。', '恢复识别结果', true)
  }
  let segments: TvSkipSegment[] = []
  if (action === 'set') {
    try { segments = parseSegments(draft.value, item.duration_ms) }
    catch (err) { return ElMessage.warning(err instanceof Error ? err.message : '请检查时间段') }
  }
  const change = { ...key, action: 'set' as const, skip_segments: segments }
  if (!segments.length) {
    return submit(change, '本集将完整播放，停用所有跳过提示和自动跳过。之后可恢复识别结果。', '本集不跳过', true)
  }
  const credits = segments.find(row => row.kind === 'credits' && row.automatic)
  if (credits) {
    const next = item.duration_ms - credits.end_ms <= 2000 ? '片尾终点距片末不超过 2 秒，连播时可直接播放下一集。' : ''
    return submit(change, next + '请确认跳过范围内没有彩蛋或新剧情。', '允许自动跳过片尾')
  }
  return submit(change)
}

onMounted(refresh)
</script>

<template>
  <el-dialog :model-value="true" append-to-body width="min(860px, 94vw)" top="6vh" class="tv-skip-dialog"
    :title="title + ' · 第 ' + season + ' 季 · 跳过设置'" :close-on-click-modal="false"
    :close-on-press-escape="!editing && !saving" :show-close="!editing && !saving" @close="emit('close', episodesChanged)">
    <div class="panel">
      <el-alert v-if="saveError" :title="saveError" type="error" :closable="false" />
      <div v-if="loadError" class="toolbar" role="alert">
        <span class="error">{{ loadError }}</span>
        <el-button @click="refresh">重新读取</el-button>
      </div>
      <template v-else-if="editing">
        <div class="toolbar">
          <b>第 {{ editing.number }} 集</b>
          <span>{{ editing.duration_ms ? '片长 ' + formatTime(editing.duration_ms) : '片长未知，暂时只能停用跳过或恢复识别结果' }}</span>
          <el-tag v-if="editing.manual" type="info">手工设置</el-tag>
        </div>
        <template v-if="editing.duration_ms">
          <p>输入分秒，例如 01:30.5。留空的类别不跳过，片段不能重叠。未勾选时仅提示，允许自动后仍遵循电视端播放设置。</p>
          <div v-for="row in draft" :key="row.kind" class="edit-row">
            <b>{{ segmentLabels[row.kind] }}</b>
            <div class="times">
              <el-input v-model="row.start" :aria-label="segmentLabels[row.kind] + '起点'" placeholder="起点 分:秒" :disabled="saving" />
              <span>至</span>
              <el-input v-model="row.end" :aria-label="segmentLabels[row.kind] + '终点'" placeholder="终点 分:秒" :disabled="saving" />
            </div>
            <div class="toolbar">
              <el-checkbox v-model="row.automatic" :aria-label="segmentLabels[row.kind] + '允许自动跳过'" :disabled="saving || !row.start || !row.end">允许自动</el-checkbox>
              <el-button v-if="row.kind === 'credits'" link type="primary" :disabled="saving" @click="row.end = formatTime(editing.duration_ms)">至片末</el-button>
              <el-button link :aria-label="'清除' + segmentLabels[row.kind]" :disabled="saving || (!row.start && !row.end)" @click="row.start = row.end = ''; row.automatic = false">清除</el-button>
            </div>
          </div>
          <p class="note">片尾终点距片末不超过 2 秒时，连播可直接进入下一集。确认没有彩蛋或新剧情后再允许自动跳过片尾。</p>
        </template>
        <div class="toolbar">
          <el-button v-if="editing.manual" link type="primary" :disabled="saving" @click="saveEpisode('reset')">恢复识别结果</el-button>
          <el-button link type="danger" :disabled="saving || (editing.manual && !editing.skip_segments?.length)" @click="saveEpisode('disable')">本集不跳过</el-button>
          <div class="toolbar push">
            <el-button :disabled="saving" @click="edit()">取消</el-button>
            <el-button v-if="editing.duration_ms" type="primary" :loading="saving" @click="saveEpisode('set')">保存时间</el-button>
          </div>
        </div>
      </template>
      <template v-else-if="data">
        <TvSkipGuard />
        <div class="toolbar">
          <el-tag :type="data.enabled ? 'success' : 'info'">{{ data.enabled ? '分析已开启' : '分析未开启' }}</el-tag>
          <b>已分析 {{ stats.ready }} / {{ data.items.length }} 集</b>
          <span v-if="stats.failed" class="error">失败 {{ stats.failed }} 集</span>
          <el-button class="push" :icon="Refresh" aria-label="刷新识别进度" :loading="loading" :disabled="saving" @click="refresh" />
          <el-button v-if="stats.failed && data.enabled" :disabled="saving || loading" @click="retry">重试失败集</el-button>
          <el-button v-if="data.enabled" :disabled="saving || loading" @click="submit({ action: 'pause' })">暂停本季分析</el-button>
          <el-button v-else type="primary" :disabled="saving || loading" @click="enable">开启本季分析</el-button>
        </div>
        <p class="note">
          {{ data.enabled ? '新集和换源分集会自动分析。暂停后当前集会继续完成，不再启动下一集，已有结果保留。' : '开启后自动分析待处理、新增和换源分集。' }}
          <span v-if="!data.enabled && stats.failed">开启后可重试失败集。</span>
          {{ traffic }}
        </p>
        <p v-if="data.items.length" :title="stats.bytes + ' 字节 · ' + stats.elapsed + ' 毫秒'">
          仅列出可播放分集 · 合计 {{ usage(stats.bytes, stats.elapsed) }}<br />
          按当前绑定累计已结束任务的分片流量和采样耗时，含失败重试。
        </p>
        <el-empty v-else :image-size="60" description="本季暂无可播放分集" />
        <div v-if="data.items.length" class="episodes" aria-label="分集识别进度">
          <div v-for="row in data.items" :key="row.episode_id" class="episode">
            <div>
              <b>第 {{ row.number }} 集</b>
              <span :class="{ error: row.status === 'failed' }"> · {{ statusText[row.status] }}</span>
              <div v-if="row.bytes || row.elapsed_ms" class="usage" :title="row.bytes + ' 字节 · ' + row.elapsed_ms + ' 毫秒'">{{ usage(row.bytes, row.elapsed_ms) }}</div>
            </div>
            <div class="segments">
              <div v-if="row.error" class="error">{{ row.error }}</div>
              <div v-if="row.manual">{{ row.skip_segments?.length ? '手工设置' : '本集不跳过' }}</div>
              <div v-else-if="row.status === 'ready' && !row.skip_segments?.length">未识别到可跳过片段</div>
              <div v-for="segment in row.skip_segments" :key="segment.kind" class="segment">
                <b>{{ segmentLabels[segment.kind] }}</b>
                <span>{{ formatTime(segment.start_ms) }} – {{ formatTime(segment.end_ms) }}</span>
                <span :class="{ automatic: segment.automatic }">{{ segment.automatic ? '允许自动' : '仅提示' }}</span>
              </div>
            </div>
            <el-button link type="primary" :disabled="saving || loading" :aria-label="'编辑第 ' + row.number + ' 集跳过设置'" @click="openEditor(row)">编辑</el-button>
          </div>
        </div>
      </template>
      <div v-else role="status">正在读取识别进度…</div>
    </div>
  </el-dialog>
</template>

<style scoped>
.panel { display:grid; gap:12px; line-height:1.65; overflow-wrap:anywhere; font-variant-numeric:tabular-nums }
.panel p,.usage { color:var(--text-secondary); font-size:var(--text-small); margin:0 }
.panel b { color:var(--text-primary) }
.toolbar,.times,.segment { display:flex; align-items:center; gap:8px }
.toolbar,.segment { flex-wrap:wrap }
.toolbar .el-button + .el-button,.toolbar .el-checkbox { margin:0 }
.toolbar .push,.toolbar .el-button.push { margin-left:auto }
.note { padding:10px 12px; background:var(--surface-soft); border-radius:var(--radius-md) }
.episodes { max-height:48vh; overflow:auto }
.episode,.edit-row { display:grid; gap:12px; align-items:center; border-top:1px solid var(--line-soft); padding:12px 4px }
.episode { grid-template-columns:170px 1fr auto }
.segment b { min-width:4em }
.segment span:first-of-type { min-width:150px }
.error { color:var(--el-color-danger) }
.automatic { color:var(--primary-text) }
.edit-row { grid-template-columns:70px minmax(0,1fr) 198px }
.edit-row .el-button:last-child { margin-left:auto }
:global(.tv-skip-dialog .el-dialog__title) { display:block; padding-right:16px; overflow-wrap:anywhere; text-wrap:balance }
@media (max-width:720px) {
  :global(.tv-skip-dialog) { padding:4px }
  :global(.tv-skip-dialog .el-dialog__body),:global(.tv-skip-dialog .el-dialog__header) { padding:12px }
  .episode { grid-template-columns:1fr auto; gap:4px }
  .segments { grid-row:2; grid-column:1 / -1 }
  .segment { font-size:var(--text-small); gap:6px }
  .segment span:first-of-type { min-width:0 }
  .edit-row { grid-template-columns:1fr auto; gap:6px; padding:6px 0 }
  .times { grid-row:2; grid-column:1 / -1 }
}
</style>
