<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { getAVSubtitleJobs, enqueueAVSubtitles, cancelAVSubtitle } from '../api/admin'
import { activeJob, jobLabel, managedSubtitle, selectedAVs, submissionSummary } from './avSubtitleJobs'

const props = defineProps({
  video: Object,
  subtitles: { type: Array, default: () => [] },
  loading: Boolean
})
const emit = defineEmits(['completed'])
const visible = ref(false)
const busy = ref(false)
const enabled = ref(null)
const jobs = ref([])
const notice = ref('')
const error = ref('')
const latest = computed(() => jobs.value[0])
const aiTrack = computed(() => managedSubtitle(props.subtitles))
const activeCount = computed(() => jobs.value.filter(activeJob).length)
const unavailable = computed(() => {
  if (props.video?.cloud_only) return '仅支持有本地原片的 AV'
  if (props.video && props.video.status !== 'ready') return '等待本地视频就绪'
  if (enabled.value === false) return 'M4 未配置字幕服务'
  if (props.subtitles.length && !aiTrack.value) return '已有字幕，保留现有轨道'
  return ''
})
let timer, revision = 0, disposed = false
function stop() {
  revision++
  clearTimeout(timer)
}
async function refresh() {
  stop()
  const request = revision
  try {
    const data = await getAVSubtitleJobs(props.video?.id)
    if (request !== revision) return
    const previous = jobs.value
    jobs.value = data.items
    enabled.value = data.enabled
    error.value = ''
    if (previous.some(old => activeJob(old) && data.items.some(x => x.id === old.id && x.state === 'completed'))) {
      emit('completed')
    }
  } catch (e) {
    if (request === revision) error.value = e.message || '读取字幕队列失败'
  } finally {
    if (request === revision && !disposed && (visible.value || props.video)) {
      timer = setTimeout(refresh, activeCount.value ? 4000 : 15000)
    }
  }
}
watch(visible, open => open ? refresh() : stop())
onMounted(() => { if (props.video) refresh() })
onBeforeUnmount(() => { disposed = true; stop() })

async function submit(rows) {
  if (busy.value) return
  const videos = selectedAVs(rows)
  if (!videos.length) return
  if (videos.length > 100) return ElMessage.warning('每次最多选择 100 部 AV')
  const replace = props.video && aiTrack.value?.id
  const message = replace
    ? '完成后只替换本片的 AI 字幕。失败或取消时保留原字幕。'
    : '将所选的 ' + videos.length + ' 部 AV 加入 M6 队列。已有字幕、纯云端和未就绪的视频会跳过。' +
      (videos.length === rows.length ? '' : '其余 ' + (rows.length - videos.length) + ' 部非 AV 视频不处理。')
  busy.value = true
  try {
    await ElMessageBox.confirm(message, replace ? '重新生成中文字幕' : '生成中文字幕', {
      confirmButtonText: replace ? '重新生成' : '加入队列', cancelButtonText: '取消'
    })
    if (disposed) return
    const result = await enqueueAVSubtitles(videos.map(v => v.id), replace)
    notice.value = submissionSummary(result.items)
    if (result.items.some(x => x.job_id)) ElMessage.success(notice.value)
    else ElMessage.warning(notice.value)
    if (disposed) return
    if (!props.video) visible.value = true
    else await refresh()
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(e.message || '提交失败，请刷新队列')
  } finally { busy.value = false }
}
async function cancel(job) {
  if (busy.value) return
  busy.value = true
  try {
    await ElMessageBox.confirm('取消本次字幕任务？原有字幕会保留。', '取消字幕任务', {
      confirmButtonText: '取消任务', cancelButtonText: '继续处理', type: 'warning'
    })
    await cancelAVSubtitle(job.id)
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(e.message || '取消失败')
  } finally {
    busy.value = false
    if (!disposed) await refresh()
  }
}
defineExpose({ submit })
</script>

<template>
  <div v-if="video" class="av-caption">
    <div class="av-caption-line">
      <strong>AI 中文字幕</strong><span>M6 · A 方案</span>
      <el-button v-if="!activeJob(latest)" size="small" type="primary" :loading="busy"
        :disabled="!enabled || !!unavailable || loading" @click="submit([video])">
        {{ aiTrack ? '重新生成中文字幕' : '生成中文字幕' }}
      </el-button>
      <el-button v-else size="small" :disabled="busy || latest.state === 'cancelling'" @click="cancel(latest)">取消任务</el-button>
    </div>
    <div v-if="latest" role="status" :class="{ failed: latest.state === 'failed' }">
      {{ jobLabel(latest) }} {{ latest.message }}
    </div>
    <div v-if="error" class="failed">{{ error }}</div>
    <div v-else-if="!activeJob(latest)">{{ unavailable || '自动识别日语并翻译，完成后关联到本片。' }}</div>
  </div>
  <template v-else>
    <el-button plain @click="notice = ''; visible = true">AV 字幕队列</el-button>
    <el-dialog v-model="visible" append-to-body title="AV 字幕队列" width="min(720px, 94vw)" destroy-on-close>
      <div class="av-queue">
        <div class="av-caption-line">
          <strong>M6 · A 方案</strong><span>{{ activeCount }} 部待完成</span>
          <el-button size="small" @click="refresh">刷新</el-button>
        </div>
        <p>按提交顺序处理，关闭页面后仍会继续。下方保留最近 30 条已结束任务。</p>
        <el-alert v-if="notice" :title="notice" :closable="false" type="info" />
        <p v-if="error || unavailable" class="failed">{{ error || unavailable }}</p>
        <el-empty v-if="!jobs.length && !error" description="暂无字幕任务" :image-size="64" />
        <div v-for="job in jobs" :key="job.id" class="av-job">
          <div class="av-job-main">
            <strong>{{ job.title || job.video_id }}</strong>
            <div>{{ new Date(job.updated_at).toLocaleString() }}　{{ job.message }}</div>
          </div>
          <el-tag :type="job.state === 'failed' ? 'danger' : job.state === 'completed' ? 'success' : 'info'">{{ jobLabel(job) }}</el-tag>
          <el-button v-if="activeJob(job)" size="small" :disabled="busy || job.state === 'cancelling'" @click="cancel(job)">取消任务</el-button>
        </div>
      </div>
    </el-dialog>
  </template>
</template>

<style scoped>
.av-caption, .av-queue { font-size: 13px; line-height: 1.65; color: var(--el-text-color-secondary); }
.av-caption { padding: 12px; border: 1px solid var(--el-border-color-light); background: var(--el-fill-color-lighter); border-radius: 8px; }
.av-caption-line, .av-job { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.av-caption-line { margin-bottom: 5px; }
.av-caption-line .el-button { margin-left: auto; }
.av-queue { max-height: 62vh; overflow: auto; }
.av-caption strong, .av-queue strong { color: var(--el-text-color-primary); }
.av-job { border-top: 1px solid var(--el-border-color-lighter); padding: 12px 0; }
.av-job-main { flex: 1 1 180px; min-width: 0; overflow-wrap: anywhere; }
.failed { color: var(--el-color-danger); }
</style>
