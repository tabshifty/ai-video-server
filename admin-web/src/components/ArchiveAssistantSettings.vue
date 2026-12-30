<script setup lang="ts">
import { computed, onMounted, reactive, ref, shallowRef } from 'vue'
import { ElMessage } from 'element-plus'
import { ArrowRight, Check, Coin, Key, Link, Lock, Refresh } from '@element-plus/icons-vue'
import SectionCard from './base/SectionCard.vue'
import { confirmAction } from '../utils/confirmAction'
import { getArchiveSettings, listArchiveModels, saveArchiveSettings } from '../api/archiveAssistant'
import type { ArchivePrices, ArchiveSettings, ArchiveSettingsInput } from '../api/archiveAssistant'

const saved = shallowRef<ArchiveSettings>()
const form = reactive<ArchiveSettingsInput>({
  revision: 0, enabled: false, base_url: '', protocol: 'chat', api_key: '', model: '', prices: null
})
const priceLabels = [
  ['input', '输入'], ['output', '输出'], ['cache_read', '缓存读取'], ['cache_write', '缓存写入']
] as const
const ids = shallowRef<string[]>([])
const status = ref(''), error = ref(''), fetched = ref(false)
const sameAddress = computed(() => form.base_url.trim() === saved.value?.base_url)
const canReuse = computed(() => sameAddress.value && saved.value?.has_key)
const ready = computed(() => !!form.base_url.trim() && (!!form.api_key.trim() || canReuse.value))
const options = computed(() => ids.value.map(value => ({ label: value, value })))
const canSave = computed(() => ready.value && (!form.enabled || !!form.model && ids.value.includes(form.model)))
const endpoint = computed(() => form.protocol === 'chat' ? '/chat/completions' : '/responses')

const dirty = computed(() => {
  const current = saved.value
  if (!current) return false
  return form.enabled !== current.enabled || !sameAddress.value || !!form.api_key.trim()
    || form.protocol !== current.protocol || form.model !== current.model
    || priceLabels.some(([field]) => form.prices?.[field] !== current.prices?.[field])
})

function reset(config: ArchiveSettings) {
  saved.value = config
  Object.assign(form, { revision: config.revision, enabled: config.enabled, base_url: config.base_url,
    api_key: '', protocol: config.protocol, model: config.model, prices: config.prices && { ...config.prices } })
  ids.value = config.model ? [config.model] : []
  fetched.value = false
}
function resetModels() {
  ids.value = []
  fetched.value = false
  form.model = ''
  form.prices = null
  error.value = ''
}
function chooseModel(id: string) {
  const previous = saved.value
  form.prices = previous?.model === id && sameAddress.value && previous.prices ? { ...previous.prices } : null
}
function setEstimate(value: boolean) {
  form.prices = value ? { input: 0, output: 0, cache_read: 0, cache_write: 0 } : null
}
async function run(kind: string, action: () => Promise<void>) {
  if (status.value) return
  status.value = kind
  error.value = ''
  try { await action() }
  catch (e: any) { error.value = e.message || '操作失败，请稍后再试' }
  finally { status.value = '' }
}
function load() {
  return run('load', async () => reset(await getArchiveSettings()))
}
function discover() {
  if (!ready.value) return
  return run('models', async () => {
    const result = await listArchiveModels({ ...form, api_key: form.api_key.trim() })
    ids.value = result
    fetched.value = true
    if (!result.includes(form.model)) { form.model = ''; form.prices = null }
  })
}
function save() {
  if (!canSave.value) return
  if (form.prices && priceLabels.some(([field]) => !Number.isFinite((form.prices as ArchivePrices)[field]))) {
    error.value = '请补全四项单价，不收费的项目可填 0'
    return
  }
  return run('save', async () => {
    reset(await saveArchiveSettings({ ...form, api_key: form.api_key.trim() }))
    ElMessage.success(form.enabled ? '已启用压缩包智能整理，请在入库工作台手动预览' : '设置已保存，智能整理已关闭')
  })
}
async function clearKey() {
  try {
    await confirmAction('将删除已保存的 API 密钥、关闭第三方整理并丢弃尚未保存的设置。', '清除密钥', '清除并关闭')
  } catch { return }
  await run('clear', async () => {
    reset(await saveArchiveSettings({ ...form, enabled: false, api_key: '', clear_key: true }))
    ElMessage.success('已清除密钥并关闭智能整理')
  })
}
onMounted(load)
</script>

<template>
  <div id="archive-assistant" class="assistant-layout">
    <SectionCard class="archive-settings">
      <template #title>压缩包智能整理</template>
      <template #description>在入库时一次生成分组、合集和标题建议。</template>
      <template #actions>
        <label class="enable-model">启用模型
          <el-switch v-model="form.enabled" :disabled="!saved || !!status" aria-label="启用压缩包智能整理" />
        </label>
      </template>
      <el-form v-if="saved" class="model-form" label-position="top" :disabled="!!status" @submit.prevent="save">
        <div class="connection">
          <el-form-item label="请求地址">
            <el-input v-model="form.base_url" :prefix-icon="Link" autocomplete="off" maxlength="1024"
              placeholder="https://api.example.com/v1" clearable @input="resetModels" />
            <span class="note">使用公网 HTTPS 地址，只填域名会自动补上 <code>/v1</code>。</span>
          </el-form-item>
          <el-form-item label="请求协议">
            <el-radio-group v-model="form.protocol" class="protocol" aria-label="请求协议">
              <el-radio-button value="chat">Chat</el-radio-button>
              <el-radio-button value="responses">Responses</el-radio-button>
            </el-radio-group>
            <span class="note"><code>POST {{ endpoint }}</code></span>
          </el-form-item>
        </div>

        <el-form-item label="API 密钥">
          <el-input v-model="form.api_key" :prefix-icon="Key" type="password" show-password autocomplete="new-password"
            maxlength="4096" :placeholder="canReuse ? '已保存，留空沿用原密钥' : '请输入渠道提供的 API Key'" @input="resetModels" />
          <div class="note key-note">
            <span :class="{ warning: saved.has_key && !sameAddress }">
              {{ saved.has_key && !sameAddress ? '地址已更改，请重新输入密钥。' : '密钥加密保存在服务端，保存后不回显。' }}
            </span>
            <el-button v-if="saved.has_key" type="danger" link :loading="status === 'clear'" @click="clearKey">清除密钥</el-button>
          </div>
        </el-form-item>

        <el-form-item label="模型">
          <div class="model-select">
            <el-select-v2 v-model="form.model" aria-label="选择模型" :options="options" filterable :disabled="!ids.length"
              :placeholder="ids.length ? '搜索或选择模型' : '请先获取模型'" @change="chooseModel" />
            <el-button :icon="Refresh" :loading="status === 'models'" :disabled="!ready" @click="discover">获取模型</el-button>
          </div>
          <span class="note" aria-live="polite">{{ fetched ? '已获取 ' + ids.length + ' 个模型，请选择支持当前协议的模型。' :
            ready ? '从渠道获取可用模型，查询时不发送文件清单。' : '填写请求地址和密钥后，即可获取模型列表。' }}</span>
        </el-form-item>

        <section class="pricing">
          <div class="price-toggle">
            <el-icon aria-hidden="true"><Coin /></el-icon>
            <div>
              <h3>费用估算</h3>
              <p>{{ form.model ? '按渠道单价估算每次预览的费用，单位为元 / 百万 token。' : '选择模型后可填写单价，估算每次预览的费用。' }}</p>
            </div>
            <el-switch :model-value="!!form.prices" :disabled="!form.model" aria-label="估算当前模型费用" @change="setEstimate" />
          </div>
          <div v-if="form.prices" class="price-fields">
            <el-form-item v-for="[field, label] in priceLabels" :key="field" :label="label">
              <el-input-number v-model="form.prices[field]" :aria-label="label + '单价'" :min="0" :max="100000000"
                :precision="6" :controls="false" />
            </el-form-item>
          </div>
        </section>
      </el-form>

      <el-skeleton v-else-if="!error" :rows="5" aria-label="正在加载模型配置" />
      <el-alert v-if="error" class="form-error" type="error" show-icon :closable="false" :title="error" />
      <div v-if="saved || error" class="settings-actions">
        <span v-if="dirty" class="changes" role="status">有未保存的更改</span>
        <el-button :disabled="!!status" :loading="status === 'load'" @click="load">{{ saved ? '重置表单' : '重新加载' }}</el-button>
        <el-button v-if="saved" type="primary" :icon="Check" :disabled="!canSave || !!status" :loading="status === 'save'" @click="save">保存设置</el-button>
      </div>
    </SectionCard>

    <aside class="status-panel" aria-label="当前生效的整理设置">
      <div class="illustration" aria-hidden="true">
        <svg width="222" height="140" viewBox="0 0 222 140" fill="none">
          <g stroke-linecap="round" stroke-linejoin="round">
            <ellipse cx="111" cy="120" rx="72" ry="6" fill="var(--line-soft)" />
            <path d="M51 106 42 47Q41 40 48 40H79L90 49H160Q167 49 168 56L174 106Z"
              fill="var(--primary-soft-strong)" stroke="var(--primary)" stroke-width="2" />
            <g transform="rotate(-12 91 63)" stroke="var(--ink)" stroke-width="1.8">
              <rect x="59" y="25" width="61" height="71" rx="7" fill="var(--bg-surface)" />
              <rect x="69" y="35" width="41" height="30" rx="3" fill="var(--bg-surface-strong)" />
              <circle cx="98" cy="44" r="3" fill="var(--ink)" stroke="none" />
              <path d="m69 57 10-10 10 11 5-5 12 12H72Q69 65 69 62Z" fill="var(--bg-surface)" />
            </g>
            <g transform="rotate(12 131 53)" stroke="var(--ink)" stroke-width="1.8">
              <rect x="106" y="17" width="54" height="70" rx="7" fill="var(--bg-surface)" />
              <circle cx="133" cy="40" r="13" fill="var(--primary-soft)" />
              <path d="m130 34 9 6-9 6Z" stroke="none" fill="var(--primary)" />
              <path d="M118 61H148M118 68H137" />
            </g>
            <path d="M50 107 58 70Q59 64 66 64H175Q182 64 180 72L170 109Q168 117 160 117H61Q48 117 50 107Z"
              fill="var(--primary)" stroke="var(--primary-text)" stroke-width="1.7" />
            <path d="M68 72H135" stroke="var(--primary-soft-strong)" stroke-width="2" />
            <path d="M114 78Q116 90 128 92Q116 94 114 106Q112 94 100 92Q112 90 114 78Z" fill="var(--on-primary)" />
            <path d="M187 25Q188 34 197 35Q188 36 187 45Q186 36 177 35Q186 34 187 25Z" stroke="var(--ink)" stroke-width="1.8" />
            <path d="M28 70V80M23 75H33M41 15V23M37 19H45" stroke="var(--primary)" stroke-width="2" />
          </g>
        </svg>
      </div>
      <div class="mode" aria-live="polite">
        <template v-if="saved">
          <span class="mode-label">当前生效</span>
          <h3>{{ saved.enabled ? '第三方模型' : '本地规则' }}</h3>
          <p v-if="saved.enabled" class="model-name">{{ saved.model }} · {{ saved.protocol === 'chat' ? 'Chat' : 'Responses' }}</p>
          <p>{{ saved.enabled ? '按主题分组，保留总合集并匹配主题合集。已整理的草稿可在本地补齐合集。' : '按文件名和同组命名规律推荐标题，保留原有分组和合集。' }}</p>
        </template>
        <p v-else>{{ error ? '暂时无法读取当前配置。' : '正在读取当前配置…' }}</p>
        <RouterLink to="/toolbox/archive-import">前往压缩包入库 <el-icon aria-hidden="true"><ArrowRight /></el-icon></RouterLink>
      </div>
      <div class="privacy">
        <h3><el-icon aria-hidden="true"><Lock /></el-icon>数据与隐私</h3>
        <p>生成预览会发送清洗后的真实入库标题、相关合集名、目录名和文件名。常见网址、广告和联系方式会被过滤，仍可能含个人信息。媒体和磁盘路径留在本地。</p>
      </div>
    </aside>
  </div>
</template>

<style scoped>
.assistant-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) clamp(284px, 27%, 336px);
  align-items: start;
  gap: var(--space-5);
}
.enable-model, .model-select, .price-toggle, .key-note, .settings-actions, .privacy h3 {
  display: flex;
  align-items: center;
  gap: 10px;
}
.enable-model { color: var(--text-secondary); font-size: var(--text-small); cursor: pointer; }
.model-form {
  display: grid;
  gap: 20px;
  border-top: 1px solid var(--line-soft);
  padding-top: 22px;
  grid-template-columns: minmax(0, 1fr);
}
.connection, .price-fields {
  display: grid;
  gap: 20px;
  grid-template-columns: minmax(0, 1fr) minmax(210px, 34%);
}
.archive-settings :deep(.el-form-item) { min-width: 0; margin-bottom: 0; }
.archive-settings :deep(.el-form-item__label) { color: var(--text-primary); font-weight: 550; }
.archive-settings :deep(.el-input__prefix) { color: var(--text-muted); font-size: 17px; }
.model-select, .price-fields .el-input-number { width: 100%; min-width: 0; }
.model-select .el-select-v2 { min-width: 0; flex: 1; }
.model-select .el-button:disabled { opacity: .55; }
.protocol {
  display: grid;
  grid-template-columns: 1fr 1.3fr;
  padding: 4px;
  border-radius: 10px;
  background: var(--bg-surface-strong);
  width: 100%;
}
.protocol :deep(.el-radio-button__inner) {
  display: grid;
  min-height: calc(var(--control-height) - 8px);
  place-items: center;
  width: 100%;
  padding: 4px 10px;
  background: none;
  color: var(--text-muted);
  border: 1px solid transparent;
  border-radius: 7px;
  box-shadow: none;
}
.protocol :deep(.el-radio-button.is-active .el-radio-button__inner) {
  background: var(--bg-surface);
  color: var(--ink);
  border-color: var(--line-soft);
  font-weight: 600;
  box-shadow: none;
}
.protocol :deep(.el-radio-button__inner:hover) { color: var(--ink); }
.note { width: 100%; color: var(--text-muted); font-size: var(--text-caption); line-height: 1.6; margin-top: 6px; overflow-wrap: anywhere; }
code, .model-name { font-family: var(--font-mono); }
.key-note { justify-content: space-between; }
.key-note .el-button.is-link { flex: none; min-height: 0; height: auto; padding: 0; font-size: var(--text-small); }
.warning, .changes { color: var(--warning-600); }
.pricing { border-radius: 10px; background: var(--bg-surface-muted); padding: 16px; }
.price-toggle > .el-icon { font-size: 21px; color: var(--text-secondary); }
.price-toggle .el-switch { margin-left: auto; }
h3, p { margin: 0; }
h3 { font-size: var(--text-body); font-weight: 600; color: var(--text-primary); }
.price-toggle p { margin-top: 3px; font-size: var(--text-caption); color: var(--text-muted); line-height: 1.5; }
.price-fields { margin-top: 16px; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; }
.price-fields :deep(.el-form-item__label) { font-size: var(--text-small); font-weight: 500; }
.price-fields :deep(.el-input__inner) { text-align: start; font-variant-numeric: tabular-nums; }
.form-error { margin-top: 14px; }
.settings-actions { justify-content: flex-end; flex-wrap: wrap; margin-top: 24px; }
.changes { margin-right: auto; font-size: var(--text-small); }
.status-panel {
  min-width: 0;
  overflow: hidden;
  color: var(--text-secondary);
  background: var(--bg-surface);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  font-size: var(--text-small);
  line-height: 1.7;
  overflow-wrap: anywhere;
}
.illustration {
  display: grid;
  place-items: center;
  padding: 8px 0;
  background: radial-gradient(circle, var(--line-soft) 1px, transparent 1px) 0 0 / 16px 16px,
    linear-gradient(160deg, var(--primary-soft), var(--bg-surface) 86%);
}
.mode, .privacy { margin: 0 24px; padding: 20px 0; }
.mode-label { display: inline-flex; align-items: center; gap: 7px; color: var(--text-muted); font-size: var(--text-caption); }
.mode-label::before { content: ''; width: 7px; height: 7px; background: var(--success-600); border-radius: 50%; }
.mode h3 { font-size: 19px; margin-top: 4px; }
.status-panel p { margin-top: 7px; }
.mode .model-name { font-size: var(--text-caption); }
.mode a {
  display: inline-flex;
  gap: 6px;
  align-items: center;
  margin-top: 14px;
  color: var(--primary-text);
  font-weight: 550;
  text-decoration: none;
}
.mode a:hover { text-decoration: underline; }
.privacy { border-top: 1px solid var(--line-soft); }
.privacy h3 { gap: 6px; }
.privacy .el-icon { font-size: 17px; }
.privacy p { color: var(--text-muted); }

@media (max-width: 1199px) {
  .assistant-layout { grid-template-columns: minmax(0, 1fr); }
  .status-panel { display: grid; align-items: center; grid-template-columns: 20% 1fr 1fr; }
  .illustration { align-self: stretch; }
  .illustration svg { max-width: 100%; }
  .privacy { border-top: 0; padding-left: 24px; margin-left: 0; border-left: 1px solid var(--line-soft); }
}
@media (max-width: 760px) {
  .assistant-layout { gap: 12px; }
  .connection, .model-form { grid-template-columns: minmax(0, 1fr); gap: 18px; }
  .price-fields { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .status-panel { display: block; position: relative; }
  .mode, .privacy { margin: 0 16px; padding: 16px 0; }
  .privacy { border-left: 0; border-top: 1px solid var(--line-soft); }
  .illustration { width: 104px; position: absolute; right: 14px; top: 6px; background: none; padding: 0; }
  .illustration svg { height: 66px; }
  .pricing { padding: 12px; }
  .price-toggle > .el-icon { display: none; }
  .key-note .el-button.is-link { min-height: 32px; }
}
@media (max-width: 560px) {
  .archive-settings :deep(.section-card__actions), .enable-model { width: 100%; }
  .model-form { padding-top: 16px; }
  .enable-model { justify-content: space-between; font-weight: 500; font-size: var(--text-body); }
  .model-select .el-button { padding-inline: 10px; }
  .changes { width: 100%; }
  .settings-actions .el-button { flex: 1; }
}
</style>
