<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { MagicStick } from '@element-plus/icons-vue'
import { getArchiveSettings, previewArchivePlan } from '../api/archiveAssistant'
import type { ArchivePlan, ArchiveSettings, ArchiveSnapshot } from '../api/archiveAssistant'
import { sameOrganizationSnapshot } from '../views/archiveWorkspace.helpers'

const props = defineProps<{
  batchId: string
  workspace: ArchiveSnapshot
  disabled: boolean
  applyPlan: (plan: ArchivePlan) => Promise<void>
}>()
const settings = shallowRef<ArchiveSettings>()
const plan = shallowRef<ArchivePlan>()
const shown = ref(false), loading = ref(false), applying = ref(false)
const error = ref(''), seconds = ref(0)
let controller: AbortController | undefined
let timer: ReturnType<typeof setInterval> | undefined
const label = computed(() => loading.value ? '整理中 · ' + seconds.value + ' 秒' : plan.value ? '查看整理建议' : '智能整理')
const total = computed(() => plan.value?.groups.reduce((n, row) => n + row.count, 0))
const createCount = computed(() => plan.value?.groups.filter(row => !row.reuse).length || 0)
const usage = computed(() => plan.value?.usage)

async function refresh() {
  try {
    const current = await getArchiveSettings()
    if (applying.value || current.revision < (settings.value?.revision || 0)) return
    if (settings.value && current.revision !== settings.value.revision) {
      stop()
      plan.value = undefined
      error.value = current.enabled ? '整理设置已更新，请核对当前模型。' : '压缩包智能整理已关闭。'
    }
    settings.value = current
  } catch {
    if (shown.value) error.value = '暂时无法读取整理设置，请稍后重试。'
  }
}
function stop() {
  controller?.abort()
  controller = undefined
  loading.value = false
  clearInterval(timer)
}
function cancel() {
  stop()
  error.value = '已取消等待，草稿未改动。渠道可能已计费。'
}
watch(() => [props.workspace.version, props.workspace.attempt, props.workspace.revision], (next, prev) => {
  if (applying.value || next.every((x, i) => x === prev[i])) return
  if (plan.value || loading.value) error.value = '草稿或任务进度已变化，请重新生成预览。'
  stop()
  plan.value = undefined
})
async function generate() {
  if (props.disabled || loading.value || !settings.value?.enabled) return
  const snapshot = props.workspace
  const request = new AbortController()
  controller = request
  error.value = ''
  loading.value = true
  seconds.value = 0
  const start = Date.now()
  timer = setInterval(() => { seconds.value = Math.floor((Date.now() - start) / 1000) }, 1000)
  try {
    const result = await previewArchivePlan(props.batchId, snapshot, settings.value.revision, request.signal)
    if (request.signal.aborted) return
    if (!sameOrganizationSnapshot({ version: result.version, ...result.cursor }, props.workspace)) {
      error.value = '草稿已变化，请重新生成预览。'
      return
    }
    plan.value = result
  } catch (e: any) {
    if (request.signal.aborted) return
    error.value = e.message || '未获得有效建议，草稿未改动。'
    if (error.value.includes('设置已更新') || error.value.includes('未启用')) await refresh()
  } finally {
    if (controller === request) stop()
  }
}
async function confirm() {
  if (applying.value || !plan.value || props.disabled) return
  applying.value = true
  try {
    await props.applyPlan(plan.value)
    plan.value = undefined
    error.value = ''
    shown.value = false
  } catch (e: any) {
    error.value = e.message || '应用失败，请刷新工作台后核对'
    plan.value = undefined
  } finally { applying.value = false }
}
onMounted(() => { void refresh(); window.addEventListener('focus', refresh) })
onUnmounted(() => { stop(); window.removeEventListener('focus', refresh) })
</script>

<template>
  <el-button v-if="settings?.enabled" :icon="MagicStick" type="primary" plain :disabled="disabled"
    @click="shown = true">{{ label }}</el-button>
  <el-dialog v-model="shown" title="智能整理" width="min(760px, 94vw)" append-to-body
    :close-on-click-modal="false" :show-close="!applying" :close-on-press-escape="!applying">
    <div v-if="settings" class="plan-body">
      <div class="channel-line">
        <el-tag>{{ settings.protocol === 'responses' ? 'Responses' : 'Chat' }}</el-tag>
        <strong>{{ settings.model }}</strong><span>{{ settings.base_url }}</span>
      </div>
      <el-alert v-if="error" :title="error" type="warning" :closable="false" show-icon />
      <template v-if="plan">
        <div class="plan-summary">
          <b>原有 {{ plan.original }} 组 → 建议 {{ plan.groups.length }} 组</b>
          <span>共 {{ total }} 个文件 · 新建 {{ createCount }} 个合集</span>
        </div>
        <div v-if="plan.skipped" class="note">另有 {{ plan.skipped }} 个文件受保护或未分组，将保持原样。</div>
        <div class="plan-list">
          <article v-for="row in plan.groups" :key="row.name">
            <div>
              <strong>{{ row.name }}</strong>
              <el-tag v-if="row.review" type="warning" size="small">需核对</el-tag>
              <div class="note">来自 {{ row.from.join('、') }}</div>
            </div>
            <span>{{ row.count }} {{ row.kind === 'video' ? '个视频' : '张图片' }}</span>
            <div><el-tag size="small" :type="row.reuse ? 'info' : 'success'">{{ row.reuse ? '复用' : '新建' }}</el-tag>{{ row.collection }}</div>
          </article>
        </div>
        <div class="details">
          <div v-if="plan.retained_videos?.length">视频仍加入 {{ plan.retained_videos.join('、') }}</div>
          <div v-if="plan.retained_images?.length">图片仍加入 {{ plan.retained_images.join('、') }}</div>
          <div>视频和图片分开入组。整理范围内每组只保留本类型合集，不新增图文配对。已有配对不会解除。</div>
        </div>
        <div class="note usage">
          <span>{{ plan.cached ? '复用上次结果，未再次请求' : '本次请求' }} · {{ (plan.elapsed_ms / 1000).toFixed(2) }} 秒</span>
          <template v-if="usage">
            <span>输入 {{ usage.input }} · 输出 {{ usage.output }} token（含推理 {{ usage.reasoning }}）</span>
            <span v-if="usage.cache_read || usage.cache_write">缓存读 {{ usage.cache_read }} · 写 {{ usage.cache_write }}</span>
            <span v-if="usage.cost != null">估算 ¥{{ usage.cost.toFixed(8) }}</span>
          </template>
          <span v-else>渠道未提供完整用量</span>
        </div>
        <el-alert type="info" :closable="false" :title="createCount ? '确认后将新建合集并保存草稿，暂不入库。撤销整理时会保留已创建的合集。' : '确认后将复用已有合集并保存草稿，暂不入库。'" />
      </template>
      <template v-else-if="loading">
        <div role="status"><strong>正在生成分组和合集建议 · {{ seconds }} 秒</strong></div>
        <p>可以收起窗口继续查看文件。修改草稿会使本次建议失效，最长等待 6 分钟。</p>
      </template>
      <template v-else-if="settings.enabled">
        <p>将向上方渠道发送匿名编号、目录类别、文件数量、命名统计和同名合集匹配结果。不会发送真实名称、路径或媒体内容。</p>
        <p class="note">只整理仍使用默认配置的待入库分组。手动调整过的分组、排除项及已入库文件保持原样。生成预览可能产生费用。</p>
      </template>
    </div>
    <template #footer>
      <el-button v-if="loading" @click="cancel">取消请求</el-button>
      <el-button :disabled="applying" @click="shown = false">{{ loading ? '收起' : '关闭' }}</el-button>
      <el-button v-if="plan" type="primary" :loading="applying" :disabled="disabled" @click="confirm">
        {{ createCount ? '确认创建并保存草稿' : '确认保存草稿' }}
      </el-button>
      <el-button v-else-if="!loading && settings?.enabled" type="primary" :disabled="disabled" @click="generate">生成预览</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.plan-body{display:grid;gap:14px;line-height:1.6;overflow-wrap:anywhere;}
.channel-line,.plan-summary,.usage{display:flex;gap:6px 12px;align-items:center;flex-wrap:wrap;}
.channel-line span,.note{color:var(--text-muted);font-size:13px;}
.plan-body p{margin:0;}
.plan-summary{justify-content:space-between;font-variant-numeric:tabular-nums;}
.plan-summary b{font-size:16px;color:var(--text-primary);}
.plan-list{max-height:36vh;overflow:auto;border:1px solid var(--line-soft);border-radius:8px;}
.plan-list article{display:grid;grid-template-columns:minmax(0,1.6fr) 86px minmax(0,1fr);padding:12px;align-items:center;gap:8px;}
.plan-list article + article{border-top:1px solid var(--line-soft);}
.plan-list article .el-tag{margin-right:6px;}
.plan-list strong+.el-tag{margin-left:6px;}
.details{background:var(--bg-surface-muted);border-radius:8px;padding:10px 14px;}
@media(max-width:600px){.plan-list article{grid-template-columns:1fr auto;}.plan-list article div:last-child{grid-column:1/-1;}}
</style>
