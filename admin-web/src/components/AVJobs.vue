<script setup>
import { computed, ref } from 'vue'
import { jobCounts, retryMode } from './avScrapeReview'
import request from '../api/request'
import { ElMessage, ElMessageBox } from 'element-plus'

const props = defineProps({
  ids: { type: Array, default: () => [] },
  sites: { type: Array, default: () => [] },
})
const visible = ref(false),
  jobs = ref([]),
  busy = ref(false),
  site = ref('')
const batches = computed(() => {
  const result = new Map()
  for (const row of jobs.value) {
    if (!result.has(row.batch)) result.set(row.batch, [])
    result.get(row.batch).push(row)
  }
  return [...result.values()]
})
async function load() {
  visible.value = true
  try {
    jobs.value = (await request.get('/admin/av-scrape/jobs')) || []
  } catch {
    ElMessage.error('任务读取失败')
  }
}
async function submit(mode, ids = props.ids, source = '') {
  busy.value = true
  try {
    const body = { mode, ids, site: source }
    const list = await request.post('/admin/av-scrape/jobs', body)
    const count = list.filter((x) => x.message === '待抓取').length
    await ElMessageBox.confirm(
      (mode === 'fc2_missing' ? '仅补充 FC2 缺失字段，保留已有资料。非 FC2 影片将跳过。\n' : '') +
        list.map((x) => (x.code || x.id) + ' · ' + x.message + ' ' + (x.sites || []).join('、')).join('\n'),
      '已选 ' + list.length + ' 项，待抓取 ' + count + ' 项',
      {
        customStyle: { whiteSpace: 'pre-line', maxHeight: '75vh', overflow: 'auto' },
        confirmButtonText: '提交任务',
      },
    )
    const result = await request.post('/admin/av-scrape/jobs', { ...body, commit: true })
    if (result.some((x) => x.message === '入队失败')) ElMessage.warning('有任务未能入队，请重试')
    await load()
  } catch (e) {
    if (e instanceof Error) ElMessage.error(e.message)
  } finally {
    busy.value = false
  }
}
defineExpose({ load })
</script>
<template>
  <el-button @click="load">AV 刮削任务</el-button>
  <el-drawer v-model="visible" title="AV 刮削任务" size="min(820px, 100vw)" append-to-body>
    <el-space wrap>
      <template v-if="ids.length">
        <el-button type="primary" :loading="busy" @click="submit('missing')">补抓缺失及过期来源</el-button>
        <el-button :loading="busy" @click="submit('fc2_missing')">补抓 FC2 缺失字段</el-button>
        <el-button :loading="busy" @click="submit('retry')">重试失败来源</el-button>
        <el-select v-if="sites.length" v-model="site" clearable placeholder="全部站点" style="width: 150px"
          ><el-option v-for="name in sites" :key="name" :value="name"
        /></el-select>
        <el-button :loading="busy" @click="submit('preview', ids, site)">仅抓取供预览</el-button>
        <el-button :loading="busy" @click="submit('refresh', ids, site)">强制刷新</el-button>
      </template>
      <el-button @click="load">刷新进度</el-button>
    </el-space>
    <p>
      预览模式只保存来源，回到 AV 资料刷新、预览聚合并保存后生效。成功资料保留 30 天后可重新抓取。下方显示最近
      30 批。
    </p>
    <el-empty v-if="!jobs.length" description="暂无任务" />
    <section v-for="batch in batches" :key="batch[0].batch">
      <el-divider content-position="left"
        >批次 {{ batch[0].batch.slice(0, 8) }} · 已结束
        {{ batch.filter((j) => !['等待', '执行中'].includes(j.state)).length }}/{{ batch.length }}</el-divider
      >
      <el-space wrap>
        <small v-for="(count, state) in jobCounts(batch)" :key="state">{{ state }} {{ count }}</small>
      </el-space>
      <div v-for="job in batch" :key="job.id" style="margin: 12px 0">
        <el-tag :type="job.state === '失败' ? 'danger' : job.state === '成功' ? 'success' : job.state === '部分成功' ? 'warning' : 'info'">{{
          job.state
        }}</el-tag>
        <el-tag v-if="job.mode === 'fc2_missing'" size="small" type="info">FC2 补抓</el-tag>
        {{ job.title }}　{{ job.message }}
        <small v-if="/人工确认|发行信息冲突/.test(job.message)">请在共享发行资料的来源历史中核对候选。</small>
        <small v-if="/需要登录|需要年龄验证|需要人机验证|会话不可用/.test(job.message)">
          请在 <router-link to="/av-scrape">AV 刮削配置</router-link> 的“站点与会话”中核对访问状态。JavDB 和 JavBus 可更新会话后重试。
        </small>
        <small v-else-if="/地区限制|访问受限/.test(job.message)">请核对站点服务范围、访问权限及请求频率。</small>
        <el-button
          v-if="['失败', '部分成功', '没有匹配'].includes(job.state)"
          link
          type="primary"
          :disabled="busy"
          @click="submit(retryMode(job.mode), [job.video], job.site)"
          >{{ job.mode === 'fc2_missing' ? '重试 FC2 补抓' : '重试未成功来源' }}</el-button
        >
      </div>
    </section>
  </el-drawer>
</template>
