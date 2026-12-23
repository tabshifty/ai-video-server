<script setup>
import { computed, ref, reactive } from 'vue'
import request from '../api/request'
import AVSiteSession from './AVSiteSession.vue'
import FC2SiteCheck from './FC2SiteCheck.vue'
const props = defineProps({ network: Object, sites: Array })
const site = ref('')
const checks = reactive({})
const samples = reactive({})
const testing = ref('')
const sampleSites = ['javstash', 'r18dev', 'javdb', 'jav321', 'javbus', 'javlibrary', 'mgstage', 'airav_cc', 'avsex', 'getchu', 'avwiki', 'xcity', 'theporndb']
async function testSamples(name) {
  testing.value = name
  delete samples[name]
  try {
    const rows = await request.post('/admin/av-scrape/samples/' + name, {}, { timeout: 115000 })
    if (!rows.length) throw new Error('未完成检测')
    const count = (key) => rows.filter((row) => row[key]).length
    samples[name] = {
      rows,
      hits: rows.filter((row) => row.status === '成功').length,
      overview: count('overview'),
      actors: count('actors'),
      average: Math.round(rows.reduce((sum, row) => sum + row.millis, 0) / rows.length),
    }
  } catch (error) {
    samples[name] = { error: error.message || '检测失败' }
  } finally {
    testing.value = ''
  }
}
const sessionSites = ['javdb', 'javbus']
const choices = computed(() => [...new Set([...sessionSites, ...props.sites])])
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
    <small>通用刮削中的 TMDB 默认跟随此代理，连接失败时不会自动直连。</small>
  </el-form-item>
  <el-form-item label="站点与会话">
    <el-select v-model="site" placeholder="选择要管理的站点" @change="select">
      <el-option v-for="name in choices" :key="name" :value="name" :label="sites.includes(name) ? name : name + '（未启用）'" />
    </el-select>
    <small>选择 JavDB 管理登录，选择 JavBus 管理年龄验证。</small>
  </el-form-item>
  <AVSiteSession v-if="sessionSites.includes(site)" :key="site" :site="site" />
  <template v-if="policy && sites.includes(site)">
    <el-form-item label="访问方式">
      <el-radio-group v-model="policy.mode">
        <el-radio value="inherit">继承 AV 刮削默认代理</el-radio>
        <el-radio value="proxy">独立代理</el-radio>
        <el-radio value="direct">始终直连</el-radio>
      </el-radio-group>
      <el-input v-if="policy.mode === 'proxy'" v-model.trim="policy.proxy" placeholder="填写此站点代理地址" />
    </el-form-item>
    <div class="site-limits">
      <el-form-item v-for="[key, label, max] in limits" :key="key" :label="label">
        <el-input-number v-model="policy[key]" :min="0" :max="max" :precision="key === 'rate' ? 1 : 0" :step="key === 'rate' ? 0.1 : 1" />
        <small>
          0 表示{{ key === 'retries' ? '不重试' : key === 'rate' || key === 'concurrent' ? '不限制' : '使用默认值' }}
          <span v-if="key === 'rate'">，填 0.5 表示每 2 秒最多请求一次</span>
        </small>
      </el-form-item>
    </div>
  </template>
  <el-form-item v-if="sampleSites.includes(site) && sites.includes(site)" label="日系番号实测">
    <el-button :loading="testing === site" :disabled="!!testing" @click="testSamples(site)">检测所选站点的 5 个样本</el-button>
    <small>使用已保存的配置。遇到验证或访问限制时停止，仅统计已测样本，不写入影片资料。</small>
  </el-form-item>
  <div v-for="(result, name) in samples" :key="name" class="sample-results">
    <strong>{{ name }}</strong>
    <span v-if="result.error">{{ result.error }}</span>
    <template v-else>
      <p>命中 {{ result.hits }}/{{ result.rows.length }} · 简介 {{ result.overview }}/{{ result.rows.length }} · 演员 {{ result.actors }}/{{ result.rows.length }} · 平均 {{ result.average }} 毫秒</p>
      <details>
        <summary>逐条结果</summary>
        <div v-for="row in result.rows" :key="row.code">
          {{ row.code }} · {{ row.status }} · {{ row.millis }} 毫秒
          <small v-if="row.status === '成功'">{{ row.overview ? '有简介' : '缺简介' }} · {{ row.actors ? '有演员' : '缺演员' }}</small>
        </div>
      </details>
    </template>
  </div>
  <FC2SiteCheck />
  <el-form-item label="首页连通性">
    <el-button :disabled="!sites.includes(site) || checks[site]?.pending" @click="check(site)">检测所选站点</el-button>
    <el-button :disabled="Object.values(checks).some((x) => x.pending)" @click="sites.forEach(check)"
      >检测全部站点</el-button
    >
    <div v-for="(result, name) in checks" :key="name" style="width: 100%">
      {{ name }} · {{ result.mode }} {{ result.message }}
      <small v-if="result.at">{{ result.elapsed }} 毫秒 · {{ new Date(result.at).toLocaleTimeString() }}</small>
    </div>
  </el-form-item>
</template>

<style scoped>
.sample-results {
  margin-bottom: 16px;
  font-size: 14px;
  line-height: 1.7;
}
.sample-results p { margin: 0; }
.sample-results summary { cursor: pointer; }

.site-limits {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 210px), 1fr));
  gap: var(--space-4);
}

.site-limits .el-input-number,
.site-limits small {
  width: 100%;
}
</style>
