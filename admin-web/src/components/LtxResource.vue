<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh } from '@element-plus/icons-vue'
import { ltx, type Action, type Field, type Resource } from '../api/ltx'
import { attemptLabel, bytes, canChooseSource, canStart, canTranslate, coverURL, message, metadataBusy, progressLabel, protocolLabel, statusFor, titleFor } from '../views/ltx'
import { formatVideoDuration } from '../views/videoList.helpers'
import { formatAdminDateTime } from '../utils/dateTime'
import StatusIndicator from './base/StatusIndicator.vue'
import CloudPlayer from './CloudPlayer.vue'
import AVProfile from './AVProfile.vue'
import AdminTablePagination from './AdminTablePagination.vue'

const props = defineProps<{ id: number; autoTranslate?: boolean; waitMinutes?: number }>()
const emit = defineEmits<{ close: []; changed: []; play: [id: string] }>()
const visible = ref(true)
const row = shallowRef<Resource>()
const workflow = computed(() => row.value?.workflow)
const state = computed(() => workflow.value?.state)
const waitingForTranslation = computed(() => canTranslate(workflow.value) && !workflow.value?.translation_state && props.autoTranslate)
const canDecide = computed(() => ['review', 'failed', 'blocked', 'available', 'waiting_links'].includes(state.value || ''))
const canChooseFile = computed(() => state.value === 'review' && !!workflow.value?.task_id
  && (!workflow.value.task_status || workflow.value.task_status === 'completed') && !workflow.value.can_change_source)
const enteredCode = ref('')
const busy = ref('')
const error = ref('')
const preview = ref('')
const profileOpen = ref(false)
const previewing = ref('')
const filePage = ref(1)
const files = computed(() => workflow.value?.candidates || [])
const displayedFiles = computed(() => files.value.slice((filePage.value - 1) * 10, filePage.value * 10))
const fieldNames: Record<Field, string> = { title: '标题', overview: '简介' }
const origins = { new: '自动新增', history: '历史补录', manual: '手动入库' }
let timer: number

async function read() {
  const result = await ltx.resource(props.id)
  row.value = result
  enteredCode.value = result.workflow?.effective_code || result.code
  filePage.value = 1
}

async function refresh() {
  if (busy.value) return
  busy.value = 'load'
  error.value = ''
  try { await read() }
  catch (e) { error.value = message(e, '资源详情读取失败，请刷新重试') }
  finally { busy.value = '' }
}

async function act(action: Action, question?: string) {
  const resource = row.value
  if (busy.value || !resource) return
  busy.value = action.action
  error.value = ''
  try {
    if (question) {
      try {
        await ElMessageBox.confirm(question, '核对 ' + resource.code, {
          confirmButtonText: '确认', cancelButtonText: '取消', type: 'warning'
        })
      } catch { return }
    }
    await ltx.action(resource, action)
    emit('changed')
    ElMessage.success('操作已提交，请查看最新状态')
    await read()
  } catch (e) {
    error.value = message(e, '操作未完成，请刷新后核对当前状态')
    ElMessage.error(error.value)
  } finally { busy.value = '' }
}

async function previewFile(id: string) {
  if (busy.value || !row.value) return
  busy.value = 'preview'
  previewing.value = id
  error.value = ''
  try { preview.value = await ltx.preview(row.value, id) }
  catch (e) {
    error.value = message(e, '预览暂不可用，请检查 115 登录和播放版本')
    ElMessage.error(error.value)
  } finally {
    busy.value = previewing.value = ''
  }
}

onMounted(() => {
  refresh()
  timer = window.setInterval(() => {
    if (document.hidden || preview.value || profileOpen.value || busy.value || error.value) return
    if (!state.value || ['queued', 'downloading'].includes(state.value) || metadataBusy(workflow.value) || waitingForTranslation.value) refresh()
  }, 5000)
})
onBeforeUnmount(() => window.clearInterval(timer))
</script>

<template>
  <el-drawer v-model="visible" size="min(780px, 100%)" title="资源详情" append-to-body
    :close-on-click-modal="false" :show-close="!busy || busy === 'load'" :close-on-press-escape="!busy || busy === 'load'" @closed="emit('close')">
    <template #header>
      <div class="line">
        <strong>{{ row?.code || '资源详情' }}</strong>
        <StatusIndicator v-if="row" v-bind="statusFor(row)" />
        <span v-if="row && !row.active" class="warning">来源已移除</span>
        <el-button :icon="Refresh" :disabled="!!busy" :loading="busy === 'load'" text @click="refresh">刷新</el-button>
      </div>
    </template>
    <el-alert v-if="error" type="error" :title="error" :closable="false" show-icon />
    <el-skeleton v-if="!row && busy" :rows="8" animated />
    <div v-if="row" class="detail">
      <section class="intro">
        <el-image v-if="coverURL(row.cover)" :src="coverURL(row.cover)" fit="contain" referrerpolicy="no-referrer" :alt="row.code">
          <template #error><span>封面不可用</span></template>
        </el-image>
        <div v-else class="blank">暂无封面</div>
        <div>
          <h3>{{ titleFor(row) }}</h3>
          <p v-if="row.title && row.title_zh">原题　{{ row.title }}</p>
          <p>演员　{{ row.actors || '未知' }}</p>
          <p>片商　{{ row.maker || '未知' }}　导演　{{ row.director || '未知' }}</p>
          <p>发行　{{ row.date || '未知' }}　评分　{{ row.score ?? '暂无' }}　票数　{{ row.votes ?? '暂无' }}</p>
          <div class="line">
            <a v-if="coverURL(row.url)" :href="coverURL(row.url)" target="_blank" rel="noopener noreferrer">查看上游出处</a>
            <span v-else>无上游地址</span>
            <a v-if="coverURL(row.shot)" :href="coverURL(row.shot)" target="_blank" rel="noopener noreferrer">查看截图</a>
          </div>
        </div>
      </section>

      <section>
        <div class="line">
          <h3>播放关联</h3>
          <span v-if="workflow?.origin">{{ origins[workflow.origin] }}</span>
          <b v-if="workflow?.task_id">115 任务 #{{ workflow.task_id }}</b>
          <span v-if="workflow?.progress != null">云下载 {{ progressLabel(workflow.progress) }}</span>
        </div>
        <p>原始番号 {{ row.code }}　检索番号 {{ workflow?.effective_code || row.code }}　归一化 {{ workflow?.normalized || '待核对' }}</p>
        <p v-if="!workflow">已录入清单，等待片库查重。请稍后刷新。</p>
        <p v-if="workflow?.reason" :class="{ warning: ['review', 'failed', 'blocked'].includes(workflow.state) }">{{ workflow.reason }}</p>
        <p v-if="workflow?.background_wait">已达到入盘等待上限<span v-if="waitMinutes">（{{ waitMinutes }} 分钟）</span>，已释放并发名额。后台会继续查询原任务，下载完成后自动核对正片。</p>
        <p v-if="state === 'blocked'">解除限制后会继续核对原任务。请先检查 115 登录状态、专用目录、配额与剩余空间。</p>
        <p v-else-if="state === 'linked'">已建立播放关联。若 115 播放版本尚未就绪，请稍后试播。</p>
        <div class="line">
          <el-button v-if="workflow?.video_id" type="primary" @click="emit('play', workflow.video_id)">查看影片并试播</el-button>
          <el-button v-if="state === 'linked' && workflow?.video_id" @click="profileOpen = true">发行资料与冲突核对</el-button>
          <el-button v-if="canStart(row)" type="primary" :disabled="!!busy" @click="act({ action: 'ingest' })">一键入 115 并关联</el-button>
          <el-button v-if="row.active && (['failed', 'blocked'].includes(state || '') || (state === 'review' && workflow?.task_status === 'pending' && !workflow.can_change_source))" :disabled="!!busy"
            @click="act({ action: 'retry' })">重新核对并重试</el-button>
          <el-button v-if="state === 'ignored'" :disabled="!!busy" @click="act({ action: 'restore' })">恢复并查重</el-button>
          <el-button v-if="canDecide" :disabled="!!busy"
            @click="act({ action: 'ignore' }, '忽略后不再自动处理此资源，已下载文件会保留。')">忽略资源</el-button>
        </div>
      </section>

      <section v-if="canDecide || workflow?.matches?.length">
        <h3>同号核对</h3>
        <div v-if="canDecide" class="line">
          <el-input v-model="enteredCode" aria-label="检索番号" placeholder="输入检索番号" maxlength="64" :disabled="!!busy" />
          <el-button :disabled="!!busy || !enteredCode.trim()"
            @click="act({ action: 'correct', code: enteredCode.trim() }, '使用「' + enteredCode.trim() + '」重新查重，保留原始番号。')">
            修正并查重
          </el-button>
        </div>
        <article v-for="(match, index) in workflow?.matches" :key="match.id || index">
          <b>{{ match.original_code || match.code || '番号未知' }}　{{ match.title || '无片名' }}</b>
          <p>{{ match.release_date || '发行日期未知' }} · {{ match.studio || '片商未知' }} · {{ match.reason }}</p>
          <div v-if="match.id" class="line">
            <el-button @click="emit('play', match.id)">查看影片并试播</el-button>
            <el-button v-if="canDecide" :disabled="!!busy" @click="act({ action: 'match', video_id: match.id },
              '确认与「' + (match.title || match.code) + '」为同一发行？将使用已有影片，保留现有播放源。')">确认已有此片</el-button>
          </div>
          <span v-else>该发行尚无可用影片</span>
        </article>
      </section>

      <section v-if="canChooseFile || files.length">
        <div class="line">
          <h3>正片候选 · {{ files.length }}</h3>
          <el-button v-if="canChooseFile" :disabled="!!busy" @click="act({ action: 'rescan' })">重新扫描下载结果</el-button>
        </div>
        <p>仅关联一个实际视频。其他文件保留在云盘。</p>
        <article v-for="file in displayedFiles" :key="file.id">
          <b>{{ file.path }}</b>
          <p>{{ bytes(file.size) }}（{{ file.size }} 字节） · {{ file.duration > 0 ? formatVideoDuration(file.duration) : '时长未知' }} · {{ file.code || '未识别番号' }}</p>
          <p v-if="file.reason" :class="{ warning: file.suspect }">{{ file.reason }}</p>
          <div class="line">
            <el-button :disabled="!!busy" :loading="previewing === file.id" @click="previewFile(file.id)">预览</el-button>
            <el-button v-if="canChooseFile" :disabled="!!busy" @click="act({ action: 'bind', candidate_id: file.id },
              '确认将「' + file.path + '」关联为唯一正片？')">关联此正片</el-button>
          </div>
        </article>
        <AdminTablePagination v-if="files.length > 10" v-model:current-page="filePage" :total="files.length"
          :page-size="10" :show-page-sizes="false" />
      </section>

      <section v-if="state === 'linked' && workflow">
        <div class="line">
          <h3>发行资料刮削</h3>
          <span>{{ workflow.scrape_state || '待刮削' }}</span>
          <el-button :disabled="!!busy || metadataBusy(workflow)" @click="act({ action: 'scrape' })">补刮发行资料</el-button>
        </div>
        <p>优先查询 JAVStash，缺少标题、简介、演员或海报时依次查询已启用的 JavDB、Jav321。横版海报会保留原图并生成竖版。</p>
        <p v-if="workflow.scrape_note">{{ workflow.scrape_note }}</p>
        <div class="line">
          <b>中文翻译</b>
          <span>{{ workflow.translation_state || (waitingForTranslation ? '待翻译' : autoTranslate === false ? '已关闭自动翻译' : '暂无翻译结果') }}</span>
          <el-button :disabled="!!busy || !canTranslate(workflow)" @click="act({ action: 'translate' })">补译缺失字段</el-button>
        </div>
        <p v-if="workflow.translation_note">{{ workflow.translation_note }}</p>
        <article v-for="(label, key) in fieldNames" :key="key">
          <div class="line">
            <b>{{ label }}</b>
            <span>{{ workflow.fields?.[key]?.state || '待处理' }}</span>
            <el-button link type="primary" :disabled="!!busy || !canTranslate(workflow) || !workflow.fields?.[key]?.source"
              @click="act({ action: 'translate', field: key })">只补译{{ label }}</el-button>
          </div>
          <p>原文　{{ workflow.fields?.[key]?.source || '暂无' }}</p>
          <p>译文　{{ workflow.fields?.[key]?.translated || '暂无' }}</p>
        </article>
      </section>

      <section>
        <h3>下载来源 · {{ row.links?.length || 0 }}</h3>
        <p v-if="state === 'waiting_links'">等待期间不占用入库名额或 115 下载额度。同步到链接后会重新查重，并按自动入库设置处理，无需手动重试。</p>
        <p v-else>保存到 115 云盘链接/daily-ltx。优先使用同号单视频 ED2K，同等条件下优先较大文件，再考虑磁力链。</p>
        <article v-for="(link, index) in row.links" :key="link.id">
          <div class="line">
            <b>{{ link.position || index + 1 }}. {{ protocolLabel(link.protocol) }}</b>
            <span>来源 #{{ link.id }}</span>
            <span>{{ bytes(link.size_bytes) }}</span>
            <span :class="{ warning: link.error }">{{ link.error || '有效' }}</span>
            <el-button v-if="canChooseSource(row, link)" type="primary" link :disabled="!!busy"
              @click="act({ action: 'ingest', link_id: link.id }, '使用第 ' + (link.position || index + 1) + ' 个来源提交 115 云下载并关联播放？')">
              使用此来源入库
            </el-button>
          </div>
          <p>{{ link.file_name || '未提供文件名' }}</p>
        </article>
        <template v-if="workflow?.attempts?.length">
          <b>尝试记录</b>
          <p v-for="(attempt, index) in workflow.attempts" :key="index">
            来源 #{{ attempt.link_id }} · {{ attemptLabel(attempt.state) }} {{ attempt.reason }}
          </p>
        </template>
      </section>

      <section>
        <h3>清单信息</h3>
        <p>{{ row.historical ? '历史清单' : '每日新增' }} · 收录日期 {{ row.added_at || '未知' }} · 首次同步 {{ formatAdminDateTime(row.first_seen_at) }}</p>
        <p>来源版本　{{ row.version || '未知' }}</p>
      </section>
    </div>
  </el-drawer>
  <el-drawer v-if="state === 'linked' && workflow?.video_id" v-model="profileOpen" size="min(860px, 100%)" append-to-body destroy-on-close
    :close-on-click-modal="false" title="发行资料与冲突核对" @closed="refresh">
    <AVProfile :id="workflow.video_id" review-only @recapture="act({ action: 'scrape' }, '将重新刮削发行资料，保留手动和锁定字段。确认继续？')" />
  </el-drawer>
  <CloudPlayer v-if="preview" :path="preview" @close="preview = ''" />
</template>

<style scoped>
.detail { color:var(--text-secondary); font-size:var(--text-small); overflow-wrap:anywhere; line-height:1.6; }
section { padding:18px 0; border-bottom:1px solid var(--line-soft); display:grid; gap:10px; }
article { display:grid; gap:6px; padding:12px; background:var(--bg-surface-muted); border-radius:var(--radius-sm); }
.intro { display:grid; grid-template-columns:minmax(120px, 32%) 1fr; gap:16px; padding-top:0; }
.el-image, .blank { background:var(--bg-surface-muted); display:grid; place-items:center; min-height:110px; max-height:200px; border-radius:var(--radius-sm); }
h3, b, strong { font-weight:600; color:var(--text-primary); }
strong { font-family:var(--font-mono); overflow-wrap:anywhere; }
h3 { font-size:var(--text-body); margin:0; }
p { white-space:pre-wrap; margin:0; }
.intro p, .intro .line { margin-top:6px; }
.line { display:flex; align-items:center; gap:8px 12px; flex-wrap:wrap; }
.el-button + .el-button { margin:0; }
.line .el-input { width:min(100%,240px); }
.warning { color:var(--warning-600); }
a { color:var(--el-color-primary); }
@media (max-width:520px) {
  .intro { grid-template-columns:minmax(0, 1fr); }
}
</style>
