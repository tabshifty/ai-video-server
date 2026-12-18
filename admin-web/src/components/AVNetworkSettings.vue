<script setup>
import { computed, ref, reactive } from 'vue'
import request from '../api/request'
const props = defineProps({ network: Object, sites: Array })
const site = ref('')
const checks = reactive({})
const policy = computed(() => props.network.sites[site.value])
function select(name) {
  props.network.sites[name] ??= {
    mode: 'inherit',
    proxy: '',
    connect: 0,
    timeout: 0,
    rate: 0,
    retries: 0,
    concurrent: 0,
  }
}
async function check(name) {
  checks[name] = { message: '检测中…', pending: true }
  try {
    checks[name] = await request.get('/admin/av-scrape/check', { params: { site: name }, timeout: 180000 })
  } catch {
    checks[name] = { message: '检测失败' }
  }
}
const limits = [
  ['connect', '连接超时（秒）', 60],
  ['timeout', '请求超时（秒）', 180],
  ['rate', '每秒请求数', 50],
  ['concurrent', '并发上限', 20],
  ['retries', '重试次数', 5],
]
</script>

<template>
  <el-form-item label="AV 专用代理">
    <el-switch v-model="network.enabled" active-text="启用" />
    <el-input v-model.trim="network.proxy" placeholder="http://127.0.0.1:15732" />
    <small>仅用于 AV 刮削。请先保存配置再检测，代理失败不会自动直连。</small>
  </el-form-item>
  <el-form-item label="站点网络策略">
    <el-select v-model="site" placeholder="选择要单独设置的站点" @change="select">
      <el-option v-for="name in sites" :key="name" :value="name" />
    </el-select>
  </el-form-item>
  <template v-if="policy">
    <el-form-item label="访问方式">
      <el-radio-group v-model="policy.mode">
        <el-radio value="inherit">继承 AV 设置</el-radio>
        <el-radio value="proxy">独立代理</el-radio>
        <el-radio value="direct">始终直连</el-radio>
      </el-radio-group>
      <el-input v-if="policy.mode === 'proxy'" v-model.trim="policy.proxy" placeholder="填写此站点代理地址" />
    </el-form-item>
    <el-form-item v-for="[key, label, max] in limits" :key="key" :label="label">
      <el-input-number v-model="policy[key]" :min="0" :max="max" :precision="0" />
      <small
        >　0 表示{{
          key === 'retries' ? '不重试' : key === 'rate' || key === 'concurrent' ? '不限制' : '使用默认值'
        }}</small
      >
    </el-form-item>
  </template>
  <el-form-item label="连通性">
    <el-button :disabled="!site || checks[site]?.pending" @click="check(site)">检测所选站点</el-button>
    <el-button :disabled="Object.values(checks).some((x) => x.pending)" @click="sites.forEach(check)"
      >检测全部站点</el-button
    >
    <div v-for="(result, name) in checks" :key="name" style="width: 100%">
      {{ name }} · {{ result.mode }} {{ result.message }}
      <small v-if="result.at">{{ result.elapsed }} 毫秒 · {{ new Date(result.at).toLocaleTimeString() }}</small>
    </div>
  </el-form-item>
</template>
