<script setup>
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import request from '../api/request'

const emit = defineEmits(['review'])
const policy = ref(null)
const rows = ref([])
const busy = ref(false)
const message = ref('')
const kinds = { match: '电影识别', poster: '海报', backdrop: '横版背景', actors: '演员' }
const base = '/admin/movie-scrape'
async function run(action) {
  busy.value = true
  try {
    await action()
  } catch (error) {
    ElMessage.error(error.message || '操作失败，请重试')
  } finally {
    busy.value = false
  }
}
function refresh() {
  return run(async () => { rows.value = await request.get(base + '/reviews') })
}
function loadPolicy() {
  return run(async () => { policy.value = await request.get(base + '/network') })
}
function save(check) {
  message.value = ''
  return run(async () => {
    policy.value = await request.put(base + '/network', policy.value)
    message.value = '已保存'
    if (check) message.value = (await request.get(base + '/check')).message
  })
}
async function retry(row) {
  await run(async () => {
    await request.post(base + '/retry/' + row.id)
    ElMessage.success('已重新排队')
    rows.value = rows.value.filter(item => item.id !== row.id)
  })
}
async function queueMissing() {
  try {
    await ElMessageBox.confirm('将为所有已关联 115 播放源、没有 TMDB 编号且没有任务的电影排队。匹配明确时会更新片名和简介，播放不受影响。', '补刮缺失电影', { confirmButtonText: '开始补刮', cancelButtonText: '取消' })
  } catch { return }
  await run(async () => {
    const { count } = await request.post(base + '/missing')
    ElMessage.success('已新增 ' + count + ' 个电影识别任务')
  })
}
onMounted(async () => { await loadPolicy(); await refresh() })
defineExpose({ refresh })
</script>

<template>
  <el-collapse class="movie-tools">
    <el-collapse-item name="network" title="TMDB 网络与代理">
      <el-form v-if="policy" label-position="top" :disabled="busy">
        <el-form-item label="电影搜索、详情、图片与演员资料">
          <el-radio-group v-model="policy.mode" @change="message = ''">
            <el-radio value="inherit">跟随 AV 默认代理</el-radio>
            <el-radio value="proxy">独立代理</el-radio>
            <el-radio value="direct">始终直连</el-radio>
          </el-radio-group>
        </el-form-item>
        <p v-if="policy.mode === 'inherit'">AV 默认代理未启用时使用服务进程的网络设置。代理连接失败时不会切换为直连。</p>
        <el-form-item v-if="policy.mode === 'proxy'" label="服务器可访问的 HTTP 或 HTTPS 代理地址，不含账号密码">
          <el-input v-model.trim="policy.proxy" placeholder="http://127.0.0.1:15732" @input="message = ''" />
        </el-form-item>
        <el-button type="primary" @click="save(true)">保存并检测</el-button>
        <el-button @click="save(false)">保存</el-button>
        <span role="status">{{ message }}</span>
      </el-form>
      <el-button v-else :loading="busy" @click="loadPolicy">重新读取代理设置</el-button>
    </el-collapse-item>
    <el-collapse-item name="reviews" :title="'115 电影补刮与待处理任务（' + rows.length + '）'">
      <el-button :disabled="busy" @click="queueMissing">补刮缺失电影</el-button>
      <el-button :disabled="busy" @click="refresh">刷新</el-button>
      <p>显示前 100 个待确认或重试耗尽的任务。选择电影后可调整片名、年份或输入 tmdb-编号，再查询预览。</p>
      <el-table :data="rows" empty-text="暂无待处理任务" row-key="id">
        <el-table-column prop="title" label="电影" min-width="160" />
        <el-table-column label="任务" width="100"><template #default="{ row }">{{ kinds[row.kind] }}</template></el-table-column>
        <el-table-column prop="message" label="原因" min-width="190" />
        <el-table-column label="操作" width="156">
          <template #default="{ row }">
            <el-button v-if="row.kind === 'match'" :disabled="busy" link type="primary" @click="emit('review', row)">选择电影</el-button>
            <el-button link :disabled="busy" @click="retry(row)">重试</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-collapse-item>
  </el-collapse>
</template>

<style scoped>
.movie-tools { padding: 0 var(--space-4); background: var(--el-bg-color); }
.movie-tools [role="status"] { margin-left: var(--space-3); }
</style>
