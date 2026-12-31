<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, shallowRef } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh, VideoPause, VideoPlay, Lock } from '@element-plus/icons-vue'
import Layout from '../components/Layout.vue'
import SectionCard from '../components/base/SectionCard.vue'
import request from '../api/request'
import { bounds, bytes, defaults, validGuard, type GuardState } from './cloudGuard'

const state = shallowRef<GuardState>()
const form = ref({ ...defaults })
const token = ref('')
const chat = ref('')
const clear = ref(false)
const busy = ref(false)
const warning = ref('')
const tab = ref('transfer')
const dirty = computed(() => !!state.value && (!!token.value || clear.value || chat.value !== (state.value.chat_id ?? '') ||
  Object.entries(form.value).some(([k,v]) => state.value!.config[k as keyof typeof defaults] !== v)))
const ratio = computed(() => {
  const s = state.value
  return s ? Math.min(100, (s.used_bytes + s.reserved_bytes) / (s.config.daily_gb * 1e9) * 100) : 0
})
const sections = {
  transfer: [
    ['daily_gb', '每日后台流量', 'GB', '按北京时间零点重置。仅统计受控媒体读取，包含失败前已读的数据。'],
    ['mbps', '后台总带宽', 'Mbps', '按并发名额均分。转本地按分片平均限速，原画播放不限速。'],
    ['concurrency', '同时传输上限', '个', '字幕、指纹、转本地、片头片尾分析和旧任务的受管续传共用。'],
    ['confirm_gb', '批量下载确认', 'GB', '达到此大小或存在未知大小的文件时，入队前再次确认。'],
    ['poll_seconds', '云下载页检查间隔', '秒', '仅在页面可见时检查登录状态。扫码期间每 10 秒检查，风险暂停时停止自动检查。'],
    ['session_seconds', '会话验证缓存', '秒', '仅复用同一页面和账号的有效验证。设为 0 关闭复用。']
  ],
  ltx: [
    ['ltx_daily', '每天新增与补录合计', '个番号', '优先新增。同一番号换源不重复记日名额，仍占用月额度。'],
    ['ltx_concurrency', '同时入盘上限', '个', '与 LTX 资源库的并发设置取较小值。超时转后台等待的任务除外。']
  ],
  risk: [
    ['failures', '异常次数上限', '次', '连续异常间隔不超过 5 分钟时累计，达到上限后暂停后台访问。'],
    ['cooldown_minutes', '冷却时间', '分钟', '普通异常到期后自动恢复。明确限流、登录失败或安全验证仍需要人工确认。']
  ]
} as const
const fields = computed(() => sections[tab.value as keyof typeof sections])
let timer: number
let version = 0
function fill(s: GuardState) {
  form.value = { ...s.config }
  chat.value = s.chat_id || ''
  token.value = ''
  clear.value = false
}
async function sync(payload?: Record<string, unknown>) {
  if (busy.value) return
  const id = ++version
  if (payload) busy.value = true
  try {
    const data = await (payload ? request.post('/admin/cloud-guard', payload) : request.get('/admin/cloud-guard')) as unknown as GuardState
    if (version !== id) return
    if (!state.value || payload?.action === 'save' || !dirty.value) fill(data)
    state.value = data
    warning.value = ''
    if (payload) ElMessage.success(payload.action === 'save' ? '保护设置已保存' : '保护状态已更新')
  } catch (e: any) {
    if (version === id) warning.value = e?.response?.data?.msg || e?.message || '读取保护状态失败'
  } finally { if (payload) busy.value = false }
}
async function save() {
  if (!validGuard(form.value)) return ElMessage.warning('请完整填写保护参数')
  if (form.value.telegram && (!chat.value || (!token.value && !state.value?.has_bot) || clear.value))
    return ElMessage.warning('请填写机器人令牌与通知会话编号')
  if ((!form.value.enabled && state.value?.config.enabled) || (!form.value.breaker && state.value?.config.breaker) || (form.value.allow_history && !state.value?.config.allow_history)) {
    try { await ElMessageBox.confirm('此次修改可能增加后台访问量。已触发的暂停仍然有效。', '确认调整保护范围') } catch { return }
  }
  await sync({ action: 'save', config: form.value, bot_token: token.value, chat_id: chat.value, clear_bot: clear.value })
}
async function unlock() {
  const ticket = state.value?.risk_id
  try { await ElMessageBox.confirm('请确认已在 115 官方客户端处理提示并核实账号状态。片头片尾保护若单独暂停，仍需在电视剧管理中恢复。', '解除本次风险暂停', { type: 'warning', confirmButtonText: '已核实，解除暂停' }) } catch { return }
  await sync({ action: 'resume', risk_id: ticket })
}
function warnBeforeClose(event: BeforeUnloadEvent) {
  if (!dirty.value) return
  event.preventDefault()
  event.returnValue = ''
}
onBeforeRouteLeave(async () => {
  if (!dirty.value) return true
  if (busy.value) {
    ElMessage.info('正在更新保护设置，请稍候')
    return false
  }
  try {
    await ElMessageBox.confirm('离开后将丢失本次修改。要放弃修改并离开吗？', '保护设置尚未保存', {
      confirmButtonText: '放弃并离开', cancelButtonText: '继续编辑', type: 'warning', autofocus: false
    })
    return true
  } catch { return false }
})
onMounted(() => { window.addEventListener('beforeunload', warnBeforeClose); sync(); timer = window.setInterval(() => { if (!document.hidden) sync() }, 15000) })
onBeforeUnmount(() => { version++; window.clearInterval(timer); window.removeEventListener('beforeunload', warnBeforeClose) })
</script>

<template>
  <Layout>
    <template #header-actions>
      <el-button :icon="Refresh" :disabled="busy" @click="sync()">刷新</el-button>
    </template>
    <div class="page-shell guard" data-density="compact">
      <el-alert v-if="warning" :title="warning" type="error" show-icon :closable="false" />
      <template v-if="state">
        <el-alert v-if="state.risk" type="error" show-icon :closable="false" :title="state.risk">
          <template #default>
            {{ state.risk_at && new Date(state.risk_at).toLocaleString() }}　{{ state.delivery }}
            <el-button type="danger" link :disabled="busy" @click="unlock">核实并解除暂停</el-button>
          </template>
        </el-alert>
        <div class="guard-workspace">
          <div class="work-stack">
            <section class="summary">
              <div class="status">
                <span class="shield"><el-icon><Lock /></el-icon></span>
                <div><h2>{{ state.reason || (state.config.enabled ? ratio >= 100 ? '今日后台流量已用完或预留' : '播放优先，后台受保护' : '已关闭流量限制') }}</h2>
                  <small>正常播放独立取流，不占后台预算。{{ state.wait_seconds ? `剩余冷却 ` + Math.ceil(state.wait_seconds / 60) + ' 分钟' : '' }}</small></div>
                <el-button :icon="state.paused ? VideoPlay : VideoPause" :disabled="busy" @click="sync({action: 'pause', paused: !state.paused})">
                  {{ state.paused ? '取消手动暂停' : '暂停后台任务' }}
                </el-button>
              </div>
              <div class="stats">
                <div><span>今日后台流量</span><strong>{{ bytes(state.used_bytes) }} <small>/ {{ state.config.daily_gb }} GB</small></strong>
                  <el-progress :show-text="false" :percentage="ratio" :status="ratio >= 95 ? 'warning' : undefined" />
                  <small>已预留 {{ bytes(state.reserved_bytes) }} · 含在进度条内</small>
                </div>
                <div><span>播放状态</span><strong>{{ state.playing ? '正在播放' : '空闲' }}</strong><small>依据电视心跳及云播放请求</small></div>
                <div><span>后台传输</span><strong>{{ state.active.length }} <small>/ {{ state.config.concurrency }} 个名额</small></strong><small>{{ state.active.join('、') || '当前无占用' }}</small></div>
                <div><span>近期异常</span><strong>{{ state.failures }} <small>次</small></strong><small>{{ state.config.breaker ? '异常保护已开启' : '异常保护已关闭' }}</small></div>
              </div>
            </section>
          </div>
          <div class="work-stack">
            <SectionCard dense>
              <el-tabs v-model="tab">
                <el-tab-pane label="流量与播放" name="transfer" />
                <el-tab-pane label="自动入库" name="ltx" />
                <el-tab-pane label="异常与通知" name="risk" />
              </el-tabs>
              <div class="settings" v-loading="busy">
                <template v-if="tab === 'transfer'">
                  <p>新建的本地下载由 115 浏览器管理，不占后台流量和并发名额。可在浏览器下载列表查看进度、暂停或继续下载。</p>
                  <div class="row"><div>启用后台访问限制<small>限制后台流量、带宽、并发和 LTX 名额。关闭后仍保留异常保护、手动暂停和取样保护。</small></div><el-switch v-model="form.enabled" aria-label="启用后台访问限制" /></div>
                  <div class="row"><div>播放时暂停后台任务<small>后台取流在分段或分片间让行。播放不影响 115 浏览器下载。</small></div><el-switch v-model="form.pause_playing" :disabled="!form.enabled" aria-label="播放时暂停后台任务" /></div>
                </template>
                <template v-if="tab === 'ltx'">
                  <p>以下限制与 <router-link to="/ltx">LTX 资源库</router-link> 的自动入库设置同时生效，保留现有月额度和预留规则。</p>
                  <div class="row"><div>允许历史补录<small>仍需在资源库中开启历史补录。关闭后不取消已提交的任务。</small></div><el-switch v-model="form.allow_history" :disabled="!form.enabled" aria-label="允许历史补录" /></div>
                </template>
                <div v-if="tab === 'risk'" class="row"><div>异常自动暂停<small>保护触发时只暂停后台。关闭开关或保存设置不会解除已有暂停。</small></div><el-switch v-model="form.breaker" aria-label="异常自动暂停" /></div>
                <div v-for="[key, label, unit, hint] in fields" :key="key" class="row">
                  <div>{{ label }}<small>{{ hint }}</small></div>
                  <div class="number"><el-input-number v-model="form[key]" :aria-label="label" controls-position="right" :precision="0" :min="bounds[key][0]" :max="bounds[key][1]" /> {{ unit }}</div>
                </div>
                <template v-if="tab === 'risk'">
                  <div class="row"><div>后台风险提醒<small>在管理后台其他页面显示异常暂停横幅。</small></div><el-switch v-model="form.notify" aria-label="后台风险提醒" /></div>
                  <div class="row"><div>Telegram 通知<small>每次需要人工核实的风险事件最多通知一次，不包含文件名、账号或播放内容。</small></div><el-switch v-model="form.telegram" aria-label="Telegram 通知" /></div>
                  <template v-if="form.telegram">
                    <label class="row">通知会话编号<el-input v-model.trim="chat" maxlength="21" placeholder="数字会话编号" /></label>
                    <label class="row">机器人令牌<el-input v-model.trim="token" autocomplete="new-password" type="password" :placeholder="state.has_bot ? '已加密保存，留空沿用' : '请输入机器人令牌'" /></label>
                  </template>
                  <el-checkbox v-else-if="state.has_bot" v-model="clear">保存时移除已存令牌</el-checkbox>
                </template>
              </div>
              <div class="actions" :class="{ dirty }">
                <el-button text :disabled="busy" @click="form = { ...defaults }">恢复推荐值</el-button>
                <span v-if="dirty" role="status">有未保存的修改</span>
                <el-button :disabled="busy || !dirty" @click="fill(state)">撤销</el-button>
                <el-button type="primary" :loading="busy" :disabled="!dirty" @click="save">保存设置</el-button>
              </div>
            </SectionCard>
          </div>
        </div>
        <small>用量按媒体正文统计，无法确定时保守预扣。TV 直连、交互预览、网盘内部云下载及接口开销不计入。片头片尾单独限额在 <router-link to="/tv-series">电视剧管理</router-link> 设置。</small>
      </template>
      <el-skeleton v-else-if="!warning" animated :rows="8" />
    </div>
  </Layout>
</template>

<style scoped>
.guard { max-width: 1160px; margin-inline: auto; width: 100%; display: grid; gap: 16px; color: var(--text-primary); font-size: 14px; }
.guard > * { min-width: 0; }
.summary { background: var(--bg-surface); border: 1px solid var(--line-soft); border-radius: var(--radius-lg); padding: 20px 24px; }
.status, .row, .actions, .number { display: flex; align-items: center; gap: 14px; }
.status > div { flex: 1; }
.shield { color: var(--el-color-primary); background: var(--el-color-primary-light-9); border-radius: var(--radius-md); padding: 11px; font-size: 22px; line-height: 1; }
h2 { font-size: 17px; margin: 0; }
small, .stats span, p { color: var(--text-muted); font-size: 13px; line-height: 1.6; }
small { display: block; margin-top: 4px; }
.stats { display: grid; grid-template-columns: 1.35fr repeat(3,1fr); gap: 24px; border-top: 1px solid var(--line-soft); padding-top: 18px; margin-top: 18px; }
.stats strong { display: block; font-weight: 600; font-size: 21px; margin: 5px 0; font-variant-numeric: tabular-nums; }
strong small { display: inline; font-weight: normal; }
.row { justify-content: space-between; padding: 14px 0; border-bottom: 1px solid var(--line-soft); }
.row > div:first-child { font-weight: 500; }
.row small { font-weight: normal; }
.row > .el-input { max-width: 350px; }
.number { min-width: 198px; font-size: 13px; color: var(--text-secondary); gap: 8px; }
.el-input-number { width: 136px; }
.actions { margin-top: 18px; flex-wrap: wrap; gap: 8px; }
.actions.dirty { position: sticky; bottom: 0; z-index: 5; padding-bottom: max(10px, env(safe-area-inset-bottom)); }
.actions span { font-size: 13px; color: var(--text-primary); }
.actions .el-button { margin: 0; }
.actions .el-button:first-child { margin-right: auto; }
a { color: var(--el-color-primary); }
@media(max-width: 820px) {
  .stats { grid-template-columns: repeat(2,1fr); gap: 12px; }
  .summary { padding: 16px; }
}
@media(max-width: 580px) {
  .guard :deep(.el-tabs__item) { padding: 0 7px; font-size: 13px; }
  .guard :deep(.el-tabs__item:first-child) { padding-left: 0; }
  .guard :deep(.el-tabs__item:last-child) { padding-right: 0; }
  .summary { padding: 12px; }
  .row:not(:has(.el-switch)), .status { flex-wrap: wrap; gap: 10px; }
  .status > div { flex-basis: 70%; }
  .stats strong { font-size: 17px; }
  .stats { gap: 16px 8px; }
  .actions span { order: -1; flex-basis: 100%; }
  .actions :deep(.el-button) { padding: 8px; }
}

.guard-workspace { display:grid; grid-template-columns:minmax(0,1fr); gap:18px; align-items:start; }
.guard-workspace .actions { background:var(--bg-surface); border-top:1px solid var(--line-soft); margin-top:16px; padding-top:12px; }
.guard-workspace .row > .el-switch { flex:none; }
.guard-workspace .row > div:first-child, .guard-workspace .stats > div { min-width:0; overflow-wrap:anywhere; }
@media(min-width:75rem) {
  .guard-workspace { grid-template-columns:minmax(290px,31%) minmax(0,1fr); }
  .guard-workspace .stats { grid-template-columns:minmax(0,1fr); gap:14px; }
  .guard-workspace .status { align-items:flex-start; flex-wrap:wrap; }
  .guard-workspace .status .el-button { width:100%; }
  .guard-workspace .stats strong { margin:1px 0; }
}
</style>
