<script setup lang="ts">
import { onMounted, ref, shallowRef } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ltx, type Automation, type SyncSettings, type Target } from '../api/ltx'
import CloudFolderPicker from './CloudFolderPicker.vue'
import { accountHint, automationPayload, message, syncPayload } from '../views/ltx'

const props = defineProps<{ initial: 'network' | 'target' | 'automation' }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const visible = ref(true)
const tab = ref(props.initial)
const busy = ref('')
const error = ref('')
const tested = ref('')
const network = ref<SyncSettings>()
let savedProxyURL = ''
const target = shallowRef<Target>()
const checked = shallowRef<Target>()
const previous = shallowRef<Automation>()
const settings = ref<Automation>()

async function run(name: string, work: () => Promise<void>) {
  if (busy.value) return
  busy.value = name
  tested.value = error.value = ''
  try { await work() }
  catch (e) { error.value = message(e, '操作失败，请稍后重试') }
  finally { busy.value = '' }
}

function load() {
  run('load', async () => {
    if (tab.value === 'network') {
      network.value = await ltx.syncSettings()
      savedProxyURL = network.value.proxy_url
    }
    if (tab.value === 'target') {
      checked.value = undefined
      target.value = await ltx.target()
    }
    if (tab.value === 'automation') {
      previous.value = (await ltx.overview()).settings
      settings.value = { ...previous.value }
    }
  })
}

function saveNetwork(test: boolean) {
  run(test ? 'test' : 'save', async () => {
    const form = network.value!
    // 选择直连时仅保留原有代理地址，不提交已隐藏的草稿和凭据。
    const body = syncPayload(form.proxy_enabled ? form : {
      enabled: form.enabled, time: form.time, proxy_enabled: false, proxy_url: savedProxyURL
    })
    if (test) {
      const info = await ltx.testSync(body)
      tested.value = '连接成功 · 版本 ' + info.version.slice(0, 10) + ' · ' + info.elapsed_ms + ' 毫秒'
      return
    }
    network.value = await ltx.saveSync(body)
    savedProxyURL = network.value.proxy_url
    emit('saved')
    ElMessage.success('同步设置已保存')
  })
}

function checkTarget(selected?: Target) {
  run('check', async () => {
    checked.value = undefined
    const result = await ltx.checkTarget()
    if (selected && (result.id !== selected.id || result.account !== selected.account || result.missing)) {
      throw new Error('所选目录与当前账号的专用目录不一致，请重新核对')
    }
    checked.value = result
  })
}

function saveTarget() {
  const choice = checked.value
  if (!choice?.account || !(choice.id || choice.missing)) return
  run('save', async () => {
    const verb = choice.missing ? '创建并保存' : '保存'
    try {
      await ElMessageBox.confirm('为 115 账号（' + accountHint(choice.account) + '）' + verb + '「云盘链接/daily-ltx」。已有任务继续使用原来的目录。',
        '确认入盘目录', { confirmButtonText: verb, cancelButtonText: '取消' })
    } catch { return }
    checked.value = undefined
    target.value = await ltx.saveTarget(choice)
    ElMessage.success('专用目录已保存')
    emit('saved')
  })
}

function saveAutomation() {
  run('save', async () => {
    const body = automationPayload(settings.value!)
    if ((body.auto_new && !previous.value?.auto_new) || (body.auto_history && !previous.value?.auto_history)) {
      try {
        await ElMessageBox.confirm('启动后会自动提交 115 云下载，消耗配额并占用网盘空间。请确认专用目录及预留空间已核实。', '开启自动入库',
          { confirmButtonText: '确认开启', cancelButtonText: '取消' })
      } catch { return }
    }
    await ltx.saveAutomation(body)
    previous.value = { ...body }
    emit('saved')
    ElMessage.success('自动入库设置已保存')
  })
}

onMounted(load)
</script>

<template>
  <el-drawer v-model="visible" title="LTX 设置" size="min(520px, 100%)" append-to-body
    :show-close="!busy" :close-on-click-modal="false" :close-on-press-escape="!busy" @closed="emit('close')">
    <el-tabs v-model="tab" :before-leave="() => !busy" @tab-change="load">
      <el-tab-pane name="network" label="同步与代理" />
      <el-tab-pane name="target" label="115 专用目录" />
      <el-tab-pane name="automation" label="自动入库" />
    </el-tabs>

    <el-alert v-if="error" type="error" :title="error" :closable="false" show-icon />
    <el-skeleton v-if="busy === 'load'" :rows="6" animated />
    <el-form v-else-if="tab === 'network' && network" :disabled="!!busy" label-position="top" @input="tested = ''">
      <div class="switch-row">
        <span>每日同步清单<small>使用北京时间，手动同步不受开关影响。</small></span>
        <el-switch v-model="network.enabled" aria-label="每日同步清单" />
      </div>
      <el-form-item label="同步时间">
        <el-time-picker v-model="network.time" format="HH:mm" value-format="HH:mm" :clearable="false" />
      </el-form-item>
      <el-form-item label="GitHub 连接方式">
        <el-radio-group v-model="network.proxy_enabled" @change="tested = ''">
          <el-radio-button :value="false">直连</el-radio-button>
          <el-radio-button :value="true">指定代理</el-radio-button>
        </el-radio-group>
        <small>仅用于获取 LTX 清单。指定代理连接失败时会停止本次同步。</small>
      </el-form-item>
      <template v-if="network.proxy_enabled">
        <el-form-item label="代理地址">
          <el-input v-model="network.proxy_url" placeholder="http://主机地址:端口" autocomplete="off" />
        </el-form-item>
        <template v-if="network.has_proxy_auth">
          <small>已保存代理凭据。更换地址时请重新填写凭据或清除原凭据。</small>
          <el-checkbox v-model="network.clear_proxy_auth" @change="tested = ''">保存时清除原凭据</el-checkbox>
        </template>
        <div v-if="!network.clear_proxy_auth" class="pair">
          <el-form-item label="代理账号"><el-input v-model="network.proxy_user" autocomplete="off" placeholder="选填" /></el-form-item>
          <el-form-item label="代理密码"><el-input v-model="network.proxy_password" type="password" autocomplete="new-password" placeholder="选填" /></el-form-item>
        </div>
      </template>
      <el-alert v-if="tested" :title="tested" type="success" :closable="false" show-icon />
      <div class="actions">
        <el-button :loading="busy === 'test'" @click="saveNetwork(true)">测试连接</el-button>
        <el-button type="primary" :loading="busy === 'save'" @click="saveNetwork(false)">保存同步设置</el-button>
      </div>
    </el-form>

    <section v-else-if="tab === 'target' && target" class="target">
      <h3>云盘链接/daily-ltx</h3>
      <small>手动和自动任务共用此目录。核对将使用部署机当前登录的 115 账号，不会提交云下载。</small>
      <div class="summary">
        <b>已保存的目录</b>
        <template v-if="target.id">
          <span>{{ target.path }}</span><small>115 账号{{ accountHint(target.account) }}</small>
        </template>
        <span v-else>尚未配置</span>
      </div>
      <div class="actions">
        <CloudFolderPicker :required-path="['云盘链接', 'daily-ltx']" :disabled="!!busy" @select="checkTarget" />
        <el-button :disabled="!!busy" :loading="busy === 'check'" @click="checkTarget()">核对当前账号与目录</el-button>
      </div>
      <template v-if="checked">
        <div class="summary">
          <b>当前账号{{ accountHint(checked.account) }}</b>
          <span>{{ checked.path || '云盘链接/daily-ltx' }}</span>
          <small>{{ checked.message || (checked.missing ? '未找到完整目录，需确认后创建。' : checked.matched ? '目录与已保存设置一致。' : '请确认新目录。') }}</small>
        </div>
        <el-button v-if="!checked.matched && (checked.id || checked.missing)" type="primary" :loading="busy === 'save'" @click="saveTarget">
          {{ checked.missing ? '创建并保存目录' : '确认使用此目录' }}
        </el-button>
      </template>
    </section>

    <el-form v-else-if="tab === 'automation' && settings" :disabled="!!busy" label-position="top">
      <div class="switch-row">
        <span>每日新增<small>优先处理积压和本次新增，超过今日名额的次日继续。</small></span>
        <el-switch v-model="settings.auto_new" aria-label="每日新增自动入库" />
      </div>
      <div class="switch-row">
        <span>历史补录<small>与新增共用每日名额。两项都开启时，等待当日清单同步和查重后使用剩余名额。</small></span>
        <el-switch v-model="settings.auto_history" aria-label="历史自动补录" />
      </div>
      <div class="switch-row">
        <span>自动翻译<small>翻译刮削得到的标题和简介，保留手动与锁定字段。</small></span>
        <el-switch v-model="settings.auto_translate" aria-label="自动翻译" />
      </div>
      <h3>115 云下载额度</h3>
      <div class="pair">
        <el-form-item label="LTX 月总额占比（%）">
          <el-input-number v-model="settings.quota_percent" :min="1" :max="100" :precision="0" />
        </el-form-item>
        <el-form-item label="为其他用途预留（%）">
          <el-input-number v-model="settings.reserve_percent" :min="0" :max="99" :precision="0" />
        </el-form-item>
      </div>
      <small class="quota-help">两个比例都按 115 月总额计算，合计不能超过 100%。取 LTX 剩余预算和扣除预留后的账户余额中较小的一项，按本月剩余天数（含今天）分摊。达到预留线即暂停自动提交。</small>
      <div class="pair">
        <el-form-item label="每日共享上限（个番号）">
          <el-input-number v-model="settings.daily_limit" :min="0" :max="1000000" :precision="0" />
          <small>0 为自动分摊。正数可进一步限制每天启动的数量。</small>
        </el-form-item>
        <el-form-item label="备用月总额（次）">
          <el-input-number v-model="settings.monthly_total" :min="0" :max="1000000" :precision="0" />
          <small>仅当 115 只返回余额时使用。0 表示等待自动读取。</small>
        </el-form-item>
      </div>
      <small>同一番号换源不重复占每日名额，每次自动提交都会计入月预算。手动入库仍会消耗 115 额度。</small>
      <p class="quota-help">实际执行还受<router-link to="/cloud-guard">115 账号保护中心</router-link>限制。历史补录需要两处同时允许。</p>
      <h3>提交与等待</h3>
      <div class="pair">
        <el-form-item label="最大并发数">
          <el-input-number v-model="settings.concurrency" :min="1" :max="8" :precision="0" />
        </el-form-item>
        <el-form-item label="最短提交间隔（秒）">
          <el-input-number v-model="settings.interval_seconds" :min="1" :max="3600" :precision="0" />
        </el-form-item>
      </div>
      <el-form-item label="入盘等待上限（分钟）">
        <el-input-number v-model="settings.wait_minutes" :min="1" :max="1440" :precision="0" />
        <small>可设 1 至 1440 分钟。从提交到 115 起计时，超时未完成的任务转入后台等待，让出并发名额。保存后也适用于已提交的任务。</small>
      </el-form-item>
      <el-form-item label="云盘预留空间（GB）">
        <el-input-number v-model="settings.reserve_gb" :min="0" :max="1000000" :precision="0" />
        <small>设为 0 关闭空间保护。暂停新增或历史补录不会取消已提交的任务。</small>
      </el-form-item>
      <div class="actions"><el-button type="primary" :loading="busy === 'save'" @click="saveAutomation">保存自动入库设置</el-button></div>
    </el-form>
    <el-button v-else @click="load">重新加载</el-button>
  </el-drawer>
</template>

<style scoped>
small { display:block; width:100%; color:var(--text-muted); font-size:var(--text-small); line-height:1.6; margin-top:4px; }
.switch-row { display:flex; align-items:center; justify-content:space-between; gap:16px; padding:12px 0; border-bottom:1px solid var(--line-soft); margin-bottom:16px; }
.pair { display:grid; grid-template-columns:repeat(auto-fit, minmax(min(170px,100%), 1fr)); column-gap:12px; }
.actions { margin-top:20px; display:flex; flex-wrap:wrap; justify-content:flex-end; gap:8px; }
.actions .el-button { margin:0; }
.target { overflow-wrap:anywhere; }
.summary { margin:20px 0; padding:16px; background:var(--bg-surface-muted); border-radius:var(--radius-sm); display:grid; gap:6px; }
.quota-help, .el-alert { margin-bottom:14px; }
</style>
