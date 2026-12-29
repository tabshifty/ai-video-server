<script setup lang="ts">
import { computed, onMounted, reactive, ref, shallowRef } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh } from '@element-plus/icons-vue'
import SectionCard from './base/SectionCard.vue'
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
    await ElMessageBox.confirm('将删除已保存的 API 密钥、关闭智能整理并丢弃尚未保存的设置。', '清除密钥', {
      type: 'warning', confirmButtonText: '清除并关闭', cancelButtonText: '取消'
    })
  } catch { return }
  await run('clear', async () => {
    reset(await saveArchiveSettings({ ...form, enabled: false, api_key: '', clear_key: true }))
    ElMessage.success('已清除密钥并关闭智能整理')
  })
}
onMounted(load)
</script>

<template>
  <SectionCard id="archive-assistant" class="archive-settings">
    <template #title>压缩包智能整理</template>
    <template #description>主动生成预览时，一次请求获取分组、合集和标题建议。只发送匿名目录与命名统计，标题、文件名、路径和媒体均留在本地。关闭后仍可按本地规则整理标题。</template>
    <template #actions>
      <el-switch v-model="form.enabled" :disabled="!saved || !!status" active-text="启用整理" aria-label="启用压缩包智能整理" />
    </template>
    <el-form v-if="saved" label-position="top" :disabled="!!status" @submit.prevent="save">
      <div class="channel-fields">
        <el-form-item label="请求地址">
          <el-input v-model="form.base_url" autocomplete="off" maxlength="1024" placeholder="https://api.example.com/v1" clearable @input="resetModels" />
          <span class="note">只填公网 HTTPS 域名时会补上 /v1，也可填写完整接口地址。</span>
        </el-form-item>
        <el-form-item label="请求协议">
          <el-radio-group v-model="form.protocol" aria-label="请求协议">
            <el-radio-button value="chat">Chat</el-radio-button>
            <el-radio-button value="responses">Responses</el-radio-button>
          </el-radio-group>
          <span class="note">生成建议时请求 {{ endpoint }}</span>
        </el-form-item>
        <el-form-item label="API 密钥">
          <el-input v-model="form.api_key" type="password" show-password autocomplete="new-password" maxlength="4096"
            :placeholder="canReuse ? '已加密保存，留空沿用原密钥' : '请输入此地址对应的 API Key'" @input="resetModels" />
          <span class="note">{{ saved.has_key && !sameAddress ? '地址已修改，请重新输入密钥。' : '密钥由服务端加密保存，页面不会读取原值。' }}</span>
        </el-form-item>
        <el-form-item label="模型">
          <div class="model-select">
            <el-select-v2 v-model="form.model" class="model-options" aria-label="选择模型" :options="options" filterable :disabled="!ids.length"
              :placeholder="ids.length ? '请选择模型' : '请先获取模型'" @change="chooseModel" />
            <el-button :icon="Refresh" :loading="status === 'models'" :disabled="!ready" @click="discover">获取模型</el-button>
          </div>
          <span class="note">{{ fetched ? '已获取 ' + ids.length + ' 个模型，请按渠道支持的协议选择。' : '通过 /models 查询可用模型，不发送清单。' }}</span>
        </el-form-item>
      </div>
      <el-checkbox :model-value="!!form.prices" :disabled="!form.model" @change="setEstimate">
        估算当前模型费用（元 / 百万 token）
      </el-checkbox>
      <div v-if="form.prices" class="price-fields">
        <el-form-item v-for="[field, label] in priceLabels" :key="field" :label="label">
          <el-input-number v-model="form.prices[field]" :aria-label="label + '单价'" :min="0" :max="100000000" :precision="6" :controls="false" />
        </el-form-item>
      </div>
    </el-form>
    <el-alert v-if="error" type="error" show-icon :closable="false" :title="error" />
    <div class="settings-actions">
      <span v-if="saved" class="note">{{ saved.enabled ? '当前已启用 · ' + saved.model : '当前未启用' }}</span>
      <el-button v-if="saved?.has_key" type="danger" text :disabled="!!status" @click="clearKey">清除密钥</el-button>
      <el-button :disabled="!!status" @click="load">{{ saved ? '重置表单' : '重新加载' }}</el-button>
      <el-button type="primary" :disabled="!canSave || !!status" :loading="status === 'save'" @click="save">保存整理设置</el-button>
    </div>
  </SectionCard>
</template>

<style scoped>
.channel-fields,.price-fields{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));column-gap:24px;}
.price-fields{grid-template-columns:repeat(4,minmax(0,1fr));margin-top:12px;}
.model-select,.settings-actions{display:flex;align-items:center;gap:10px;width:100%;min-width:0;}
.model-options{flex:1;min-width:0;}
.note{display:block;width:100%;font-size:12px;color:var(--text-muted);line-height:1.55;margin-top:6px;overflow-wrap:anywhere;}
.settings-actions{flex-wrap:wrap;justify-content:flex-end;padding-top:14px;border-top:1px solid var(--line-soft);margin-top:14px;}
.settings-actions .note{width:auto;margin:0 auto 0 0;}
.settings-actions .el-button{margin:0;}
.price-fields .el-input-number{width:100%;}
@media(max-width:760px){.channel-fields{grid-template-columns:1fr;}.price-fields{grid-template-columns:repeat(2,minmax(0,1fr));}.settings-actions .note{width:100%;}}
</style>
