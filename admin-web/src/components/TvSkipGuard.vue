<script setup lang="ts">
import { onMounted, onScopeDispose, ref, shallowRef } from 'vue'
import { ElMessage } from 'element-plus'
import { Setting } from '@element-plus/icons-vue'
import { getSkipGuard, resumeSkipGuard, saveSkipGuard, type SkipGuard } from '../api/tvSkip'
import { confirmAction } from '../utils/confirmAction'
import { defaultProtection, guardStatus, limits, validProtection } from './tvSkipGuard'

const guard = shallowRef<SkipGuard>()
const draft = ref({ ...defaultProtection })
const open = ref(false)
const busy = ref(false)
const error = ref('')
let revision = 0
let timer: ReturnType<typeof setInterval>
const gb = (n: number) => (n / 1e9).toFixed(2)

async function refresh() {
  if (busy.value || document.hidden) return
  const current = ++revision
  try {
    const next = await getSkipGuard()
    if (current !== revision) return
    guard.value = next
    error.value = ''
  } catch {
    if (current === revision) error.value = '无法读取分析保护状态'
  }
}

function edit() {
  if (!guard.value || error.value) return refresh()
  draft.value = { ...guard.value.config }
  open.value = true
  void refresh()
}

async function submit(resume = false) {
  if (busy.value || !guard.value) return
  const riskId = guard.value.risk_id
  const current = ++revision
  busy.value = true
  try {
    if (resume) {
      try {
        await confirmAction('请先在 115 确认账号状态和访问权限正常。解除后，所有已启用的季将按剩余额度继续取样。', '解除全局暂停', '确认恢复')
      } catch { return }
    }
    if (revision !== current) return
    const next = await (resume ? resumeSkipGuard(riskId) : saveSkipGuard({ ...draft.value }))
    if (revision !== current) return
    guard.value = next
    error.value = ''
    if (!resume) open.value = false
    ElMessage.success(resume ? '已解除全局暂停' : '已保存全局分析保护设置')
  } catch (e) {
    if (revision !== current) return
    ElMessage.error(e instanceof Error ? e.message : '操作失败，请重新读取')
  } finally {
    busy.value = false
  }
}

onMounted(() => {
  void refresh()
  timer = setInterval(refresh, 15000)
})
onScopeDispose(() => {
  revision++
  clearInterval(timer)
})
</script>

<template>
  <section class="protection" aria-label="片头片尾分析保护">
    <strong>片头片尾分析</strong>
    <span v-if="error" class="warning" role="alert">{{ error }}</span>
    <template v-else-if="guard">
      <el-tag :type="guard.risk ? 'danger' : guard.reason ? 'warning' : 'success'">{{ guardStatus(guard) }}</el-tag>
      <span>今日 {{ guard.attempts }} / {{ guard.config.daily_episodes }} 集次 · {{ gb(guard.used_bytes) }} / {{ guard.config.daily_gb }} GB</span>
      <span v-if="guard.risk" class="warning" role="alert">{{ guard.risk }}</span>
    </template>
    <el-button :icon="Setting" link type="primary" :disabled="busy || (!guard && !error)" @click="edit">
      {{ error ? '重新读取' : '分析保护设置' }}
    </el-button>
    <el-dialog v-model="open" class="skip-guard-dialog" title="片头片尾分析保护" width="min(580px, 94vw)" top="6vh" append-to-body
      :close-on-click-modal="false" :close-on-press-escape="!busy" :show-close="!busy" destroy-on-close>
      <div v-if="guard" class="guard-body">
        <el-alert v-if="error" :closable="false" type="warning" :title="error" />
        <div v-if="guard.risk" class="risk" role="alert">
          <div><b>所有季已暂停</b><div>{{ guard.risk }}</div></div>
          <el-button type="danger" plain size="small" :disabled="busy || !!error" @click="submit(true)">核实后恢复分析</el-button>
        </div>
        <div class="today">
          <b>全剧库共用 · {{ guardStatus(guard) }}</b>
          <div>今日 {{ guard.attempts }} / {{ guard.config.daily_episodes }} 集次，已结算 <span class="amount">{{ gb(guard.used_bytes) }} / {{ guard.config.daily_gb }} GB</span><span v-if="guard.reserved_bytes">，当前预留 {{ gb(guard.reserved_bytes) }} GB</span></div>
        </div>
        <div class="limits">
          <div v-for="item in limits" :key="item.key">
            <strong>{{ item.label }}（{{ item.unit }}）</strong>
            <el-input-number v-model="draft[item.key]" :min="1" :max="item.max" :precision="0" :step="1"
              controls-position="right" :aria-label="item.label" :disabled="busy" />
          </div>
        </div>
        <p>北京时间零点重置。每次开始取样计 1 集次，包含重试。单次最多预留 512 MiB，按实际分片流量结算。间隔从上一集结束时算起。</p>
        <div class="choice">
          <el-switch v-model="draft.pause_playing" aria-label="电视播放时暂停分析" :disabled="busy" />
          <div><strong>电视播放时暂停分析</strong><p>需 TV 0.1.184 或更高版本。中断的分集将重新排队，已读流量照常计入。播放心跳停止 60 秒后可继续调度。</p></div>
        </div>
        <div class="choice">
          <el-switch v-model="draft.prefer_local" aria-label="优先使用本地文件" :disabled="busy" />
          <div><strong>优先使用本地文件</strong><p>复用同一 115 文件已完成的本地下载。文件不可用时，在预算内从网盘取样。</p></div>
        </div>
        <p>单集清单或分片被拒绝时，仅该集分析失败，下载和其他集继续。可在「跳过设置」查看失败原因。遇到 115 限流、登录失效、账号异常或安全验证时会暂停取样，需人工确认后恢复。保存设置不会解除暂停。带宽、流量和来源设置从下次取样生效。</p>
      </div>
      <template #footer>
        <div class="guard-footer">
          <el-button link :disabled="busy" @click="draft = { ...defaultProtection }">恢复默认值</el-button>
          <el-button :disabled="busy" @click="open = false">取消</el-button>
          <el-button type="primary" :loading="busy" :disabled="!!error || !validProtection(draft)" @click="submit()">保存设置</el-button>
        </div>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped>
.protection, .guard-footer { display:flex; gap:8px 12px; align-items:center; flex-wrap:wrap }
.protection, .today, .risk { padding:10px 14px; border-radius:var(--radius-md); background:var(--surface-soft); font-variant-numeric:tabular-nums }
.protection, .guard-body p { font-size:var(--text-small); color:var(--text-secondary); line-height:1.6; margin:0 }
.protection strong, .guard-body strong, .today b { color:var(--text-primary) }
.protection .el-button { margin-left:auto }
.guard-body { display:grid; gap:14px; line-height:1.6; max-height:max(220px, calc(88dvh - 204px)); overflow:auto }
.risk { display:flex; gap:6px; flex-wrap:wrap; justify-content:space-between; align-items:center; line-height:1.6; background:var(--el-color-danger-light-9) }
.risk, .warning { color:var(--el-color-danger) }
.limits { display:grid; grid-template-columns:repeat(2, minmax(0, 1fr)); gap:12px }
.limits .el-input-number { width:100%; margin-top:5px }
.amount { white-space:nowrap }
.limits > div { display:flex; flex-direction:column; justify-content:space-between }
.choice { display:flex; gap:12px; align-items:flex-start }
.guard-footer .el-button { margin:0 }
.guard-footer .el-button:first-child { margin-right:auto }
@media(max-width:430px) {
  .limits strong { font-size:12px }
  .guard-footer { gap:6px }
  .guard-footer .el-button { padding-inline:8px }
  :global(.skip-guard-dialog) { padding:4px }
  :global(.skip-guard-dialog .el-dialog__body), :global(.skip-guard-dialog .el-dialog__header), :global(.skip-guard-dialog .el-dialog__footer) { padding:12px }
  .guard-body { max-height:max(220px, calc(88dvh - 142px)) }
  .guard-footer .el-button:first-child { padding-inline:0 }
}
</style>
