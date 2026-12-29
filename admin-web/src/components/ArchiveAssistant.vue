<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { MagicStick } from '@element-plus/icons-vue'
import { getArchiveSettings, previewArchiveCollections, previewArchivePlan } from '../api/archiveAssistant'
import type { ArchiveConfirmation, ArchivePlan, ArchiveSettings, ArchiveSnapshot } from '../api/archiveAssistant'
import ArchiveTitleSuggestions from './ArchiveTitleSuggestions.vue'
import { planTitleSelections, titleReview, titleChanges } from './archiveTitles'
import { sameOrganizationSnapshot } from '../views/archiveWorkspace.helpers'

const props = defineProps<{
  batchId: string
  workspace: ArchiveSnapshot & { draft: { layout_version: number; groups: { id: string; name: string }[] } }
  disabled: boolean
  currentGroup: string
  applyPlan: (confirmation: ArchiveConfirmation) => Promise<void>
}>()
const settings = shallowRef<ArchiveSettings>()
const plan = shallowRef<ArchivePlan>()
const snapshot = shallowRef<ArchiveSnapshot>()
const review = ref<ReturnType<typeof titleReview>>()
const filling = ref(false)
const collectionsOnly = computed(() => !!plan.value?.collections_only)
const hasPreview = computed(() => !!(review.value || plan.value))
const scope = ref(''), showTitles = ref(false)
const enabled = computed(() => settings.value?.enabled && props.workspace.draft.layout_version >= 2)
const answer = computed(() => titleChanges(review.value?.rows || []))
const modeled = computed(() => review.value?.rows.filter(row => row.modeled).length || 0)
const selections = computed(() => plan.value && review.value ? planTitleSelections(review.value.rows, plan.value.groups, answer.value) : [])
const canSave = computed(() => !props.disabled && !answer.value.error && (!!plan.value || answer.value.changes.length > 0))
const shown = ref(false), loading = ref(false), applying = ref(false)
const error = ref(''), seconds = ref(0)
let controller: AbortController | undefined
let timer: ReturnType<typeof setInterval> | undefined
const label = computed(() => loading.value ? '整理中 · ' + seconds.value + ' 秒' : hasPreview.value ? '查看整理建议' : '智能整理')
const total = computed(() => plan.value?.groups.reduce((n, row) => n + row.count, 0))
const targets = computed(() => {
  const unique = new Map<string, ArchivePlan['groups'][number]['targets'][number]>()
  for (const row of plan.value?.groups || []) {
    for (const target of row.targets || []) unique.set(target.kind + ':' + target.name.toLowerCase(), target)
  }
  return [...unique.values()]
})
const createCount = computed(() => targets.value.filter(t => !t.reuse).length)
const hasPair = computed(() => plan.value?.groups.some(row => row.images && row.videos))
const usage = computed(() => plan.value?.usage)

function open() {
  if (!hasPreview.value && !loading.value) scope.value = props.currentGroup
  shown.value = true
}
function reset() {
  plan.value = undefined
  review.value = undefined
  snapshot.value = undefined
  showTitles.value = false
  error.value = ''
}
function previewLocal(group: string) {
  if (props.disabled) return
  snapshot.value = props.workspace
  scope.value = group
  review.value = titleReview(props.workspace, group)
  showTitles.value = true
  error.value = ''
}
async function refresh() {
  try {
    const current = await getArchiveSettings()
    if (applying.value || current.revision < (settings.value?.revision || 0)) return
    if (!collectionsOnly.value && !filling.value && (plan.value || loading.value) && settings.value && current.revision !== settings.value.revision) {
      stop()
      reset()
      error.value = current.enabled ? '整理设置已更新，请核对当前模型。' : '压缩包智能整理已关闭。'
    }
    settings.value = current
  } catch {
    if (!settings.value) error.value = '暂时无法读取整理设置，仍可使用本地规则。'
  }
}
function stop() {
  controller?.abort()
  controller = undefined
  loading.value = false
  filling.value = false
  clearInterval(timer)
}
function cancel() {
  error.value = filling.value ? '已取消补齐预览，草稿未改动。' : '已取消等待，草稿未改动。渠道可能已计费。'
  stop()
}
watch(() => [props.workspace.version, props.workspace.attempt, props.workspace.revision], (next, prev) => {
  if (applying.value || next.every((x, i) => x === prev[i])) return
  if (hasPreview.value || loading.value) {
    stop()
    reset()
    error.value = '草稿或任务进度已变化，请重新生成预览。'
  }
  scope.value = ''
})
async function generate(local: boolean) {
  if (props.disabled || loading.value || (!local && (!enabled.value || !settings.value))) return
  filling.value = local
  const source = props.workspace
  const request = new AbortController()
  controller = request
  error.value = ''
  loading.value = true
  seconds.value = 0
  const start = Date.now()
  timer = setInterval(() => { seconds.value = Math.floor((Date.now() - start) / 1000) }, 1000)
  try {
    const result = local
      ? await previewArchiveCollections(props.batchId, source, request.signal)
      : await previewArchivePlan(props.batchId, source, settings.value!.revision, request.signal)
    if (request.signal.aborted) return
    if (!sameOrganizationSnapshot({ version: result.version, ...result.cursor }, props.workspace)) {
      error.value = '草稿已变化，请重新生成预览。'
      return
    }
    if (!!result.collections_only !== local || result.groups.some(group =>
      !group.targets?.every(t => typeof t.shared === 'boolean') || (!local && !group.sources?.every(s => s.files)))) {
      error.value = '服务端仍使用旧版整理规则，请更新后再试。'
      return
    }
    if (!local) review.value = titleReview(source, '', result.groups)
    snapshot.value = { version: result.version, ...result.cursor }
    plan.value = result
  } catch (e: any) {
    if (request.signal.aborted) return
    const message = e.message || '未获得有效建议，草稿未改动。'
    if (!local && e.code !== 409 && !props.disabled && sameOrganizationSnapshot(source, props.workspace)) {
      previewLocal('')
      error.value = message.replace(/。$/, '') + '。已改用本地规则，仅预览原分组的标题。'
    } else {
      error.value = message
    }
    if (message.includes('设置已更新') || message.includes('未启用')) await refresh()
  } finally {
    if (controller === request) stop()
  }
}
async function confirm() {
  if (applying.value || !hasPreview.value || !snapshot.value || !canSave.value) return
  applying.value = true
  try {
    const saved = snapshot.value
    await props.applyPlan(plan.value
      ? { snapshot: saved, planID: plan.value.id, titles: selections.value, collectionsOnly: collectionsOnly.value }
      : { snapshot: saved, changes: answer.value.changes })
    reset()
    shown.value = false
  } catch (e: any) {
    if (e.code === 409 || /已过期|设置已更新/.test(e.message)) reset()
    error.value = e.message || '应用失败，请刷新工作台后核对'
  } finally { applying.value = false }
}
onMounted(() => { void refresh(); window.addEventListener('focus', refresh) })
onUnmounted(() => { stop(); window.removeEventListener('focus', refresh) })
</script>

<template>
  <el-button :icon="MagicStick" type="primary" plain :disabled="disabled"
    @click="open">{{ label }}</el-button>
  <el-dialog v-model="shown" title="智能整理" width="min(960px, 96vw)" align-center append-to-body
    :close-on-click-modal="false" :show-close="!applying" :close-on-press-escape="!applying">
    <div class="plan-body">
      <div v-if="enabled && settings && !hasPreview && !filling" class="channel-line">
        <el-tag>{{ settings.protocol === 'responses' ? 'Responses' : 'Chat' }}</el-tag>
        <strong>{{ settings.model }}</strong><span>{{ settings.base_url }}</span>
      </div>
      <el-alert v-if="error" :title="error" type="warning" :closable="false" show-icon />
      <template v-if="hasPreview">
        <div v-if="review" class="plan-summary">
          <el-radio-group v-if="plan" v-model="showTitles" size="small" aria-label="查看整理建议">
            <el-radio-button :value="false">分组与合集 · {{ plan.groups.length }}</el-radio-button>
            <el-radio-button :value="true">标题建议 · {{ review.rows.length }}</el-radio-button>
          </el-radio-group>
          <b v-else>本地规则 · {{ scope ? '单组' : '全部' }}标题建议</b>
          <span v-if="review.parent" class="note">入库标题 · {{ review.parent }}</span>
        </div>
        <div v-if="review" class="note">
          <template v-if="plan">模型建议 {{ modeled }} 项 · 本地规则 {{ review.rows.length - modeled }} 项 · </template>
          标题变更 {{ answer.changes.length }} 项，所有页一起保存。
        </div>
        <ArchiveTitleSuggestions v-if="review" v-show="showTitles" :rows="review.rows" :manual="review.manual"
          :skipped="review.skipped" :applying="applying" />
        <template v-if="plan && !showTitles">
          <div class="plan-summary">
            <b v-if="collectionsOnly">补齐 {{ plan.groups.length }} 个分组的合集</b>
            <b v-else>原有 {{ plan.original }} 组 → 建议 {{ plan.groups.length }} 组</b>
            <span>共 {{ total }} 个文件 · 复用 {{ targets.length - createCount }} 个合集 · 新建 {{ createCount }} 个</span>
          </div>
          <p v-if="collectionsOnly" class="note">本地匹配已保存的组名。只追加缺少的合集，文件归属、分组顺序和所有标题保持原样。</p>
          <div v-if="plan.skipped" class="note">另有 {{ plan.skipped }} 个文件无需调整或不符合处理条件，将保持原样。</div>
          <div class="plan-list">
            <article v-for="(row, index) in plan.groups" :key="row.name">
              <div>
                <strong>{{ row.name }}</strong>
                <el-tag v-if="row.review" type="warning" size="small">需核对</el-tag>
                <div v-if="!collectionsOnly" class="note">组内标题 · {{ selections[index]?.uniform || row.title }}</div>
                <div v-if="!collectionsOnly" class="note">来自 {{ row.from.join('、') }}</div>
              </div>
              <div>
                <div v-if="row.videos">{{ row.videos }} 个视频</div>
                <div v-if="row.images">{{ row.images }} 张图片</div>
              </div>
              <div>
                <div v-for="target in row.targets" :key="target.kind + target.name" class="destination">
                  <el-tag size="small" :type="target.reuse ? 'info' : 'success'">{{ target.assigned ? '保留' : target.reuse ? '复用' : '新建' }}</el-tag>
                  <span class="note">{{ target.shared ? (target.kind === 'video' ? '视频总合集' : '总图集') : (target.kind === 'video' ? '主题视频合集' : '主题图集') }}</span>
                  <span>{{ target.name }}</span>
                </div>
                <div v-if="row.reason" class="note">{{ row.reason }}</div>
              </div>
            </article>
          </div>
          <div class="details">
            <div>总合集汇总整批内容，每个明确主题另有自己的合集。同名合集优先复用。</div>
            <div v-if="hasPair">正式入库时，总合集只关联总图集，主题合集只关联本组的主题图集。关联会影响已有成员，原有关联保留。</div>
          </div>
          <div v-if="!collectionsOnly" class="note usage">
            <span>{{ plan.cached ? '复用上次结果，未再次请求' : '本次请求' }} · {{ (plan.elapsed_ms / 1000).toFixed(2) }} 秒</span>
            <template v-if="usage">
              <span>输入 {{ usage.input }} · 输出 {{ usage.output }} token（含推理 {{ usage.reasoning }}）</span>
              <span v-if="usage.cache_read || usage.cache_write">缓存读 {{ usage.cache_read }} · 写 {{ usage.cache_write }}</span>
              <span v-if="usage.cost != null">估算 ¥{{ usage.cost.toFixed(8) }}</span>
            </template>
            <span v-else>渠道未提供完整用量</span>
          </div>
        </template>
        <div v-if="answer.error" class="error" role="alert">{{ answer.error }}</div>
        <div v-if="plan" class="note">{{ collectionsOnly ? '确认后只保存合集归属，不自动入库。' : '确认后一起保存分组、合集和标题，不自动入库。' }}{{ createCount ? '撤销整理时会保留已创建的合集。' : '' }}</div>
        <div v-else class="note">只保存标题草稿，不改变文件名、分组或合集，不自动入库。</div>
      </template>
      <template v-else-if="loading">
        <div v-if="filling" role="status">正在本地匹配已有合集，不请求模型。</div>
        <div v-else role="status"><strong>正在生成分组、合集和标题建议 · {{ seconds }} 秒</strong></div>
        <p v-if="!filling">可以收起窗口继续查看文件。修改草稿会使本次建议失效，最长等待 6 分钟。</p>
      </template>
      <template v-else>
        <template v-if="enabled">
          <p>生成预览会把清洗后的真实入库标题、相关合集名、目录名和文件名发送给上方渠道，一次请求生成分组、合集和标题建议。会过滤常见网址、广告和联系方式，名称中仍可能有个人信息。不会发送媒体或磁盘路径。</p>
          <p class="note">仅整理使用默认配置的待入库分组。手动标题和已处理的文件会保留。生成预览可能产生费用。</p>
        </template>
        <p v-else>第三方整理未启用，仍可在本地补齐合集或整理标题。</p>
        <div v-if="workspace.draft.layout_version >= 2" class="local fill">
          <div><strong>已有分组</strong><div class="note">按当前主题补齐合集，保留总合集和所有标题，不请求模型。</div></div>
          <el-button type="primary" plain :disabled="disabled || !workspace.draft.groups.length" @click="generate(true)">补齐主题合集</el-button>
        </div>
        <div class="local">
          <span>仅整理标题</span>
          <el-select v-model="scope" filterable :empty-values="[null, undefined]" aria-label="本地标题范围">
            <el-option label="全部分组" value="" />
            <el-option v-for="g in workspace.draft.groups" :key="g.id" :value="g.id" :label="g.name" />
          </el-select>
          <el-button :disabled="disabled" @click="previewLocal(scope)">使用本地规则</el-button>
          <span class="note">不请求模型</span>
        </div>
      </template>
    </div>
    <template #footer>
      <el-button v-if="loading" @click="cancel">取消请求</el-button>
      <el-button v-if="hasPreview" :disabled="applying" @click="reset">返回</el-button>
      <el-button :disabled="applying" @click="shown = false">{{ loading || hasPreview ? '收起' : '关闭' }}</el-button>
      <el-button v-if="hasPreview" type="primary" :loading="applying" :disabled="!canSave" @click="confirm">
        {{ collectionsOnly ? '确认补齐并保存草稿' : !plan ? '保存标题草稿' : createCount ? '确认创建并保存草稿' : '确认保存草稿' }}
      </el-button>
      <el-button v-else-if="!loading && enabled" type="primary" :disabled="disabled" @click="generate(false)">生成预览</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.error{color:var(--el-color-danger);}
.local{display:flex;align-items:center;gap:10px;flex-wrap:wrap;padding:12px;border-radius:8px;background:var(--bg-surface-muted);}
.fill{justify-content:space-between;}
.destination{display:grid;grid-template-columns:auto 82px minmax(0,1fr);align-items:start;gap:4px;}
.destination+.destination{margin-top:4px;}
.local .el-select{width:180px;max-width:100%;}
.plan-body{display:grid;grid-template-columns:minmax(0,1fr);grid-auto-rows:max-content;gap:10px;max-height:72dvh;overflow:auto;line-height:1.6;overflow-wrap:anywhere;}
.channel-line,.plan-summary,.usage{display:flex;gap:6px 12px;align-items:center;flex-wrap:wrap;}
.channel-line span,.note{color:var(--text-muted);font-size:13px;}
.plan-body p{margin:0;}
.plan-summary{justify-content:space-between;font-variant-numeric:tabular-nums;}
.plan-summary b{font-size:16px;color:var(--text-primary);}
.plan-list{max-height:46dvh;overflow:auto;border:1px solid var(--line-soft);border-radius:8px;}
.plan-list article{display:grid;grid-template-columns:minmax(0,1fr) 88px minmax(0,1.3fr);padding:12px;align-items:center;gap:8px;}
.plan-list article + article{border-top:1px solid var(--line-soft);}
.plan-list article .el-tag{margin-right:6px;}
.plan-list strong+.el-tag{margin-left:6px;}
.details{background:var(--bg-surface-muted);border-radius:8px;padding:10px 14px;}
@media(max-width:600px){.plan-list{max-height:none;overflow:visible;}.plan-list article{grid-template-columns:1fr auto;}.plan-list article>div:last-child{grid-column:1/-1;}}
</style>
