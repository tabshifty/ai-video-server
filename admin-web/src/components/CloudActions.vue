<script setup>
import { ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import request from '../api/request'

const props = defineProps({ row: { type: Object, required: true } })
const emit = defineEmits(['changed'])
const input = ref()
const busy = ref(false)
async function send(action, data) {
  busy.value = true
  try {
    await request.post('/admin/cloud-drive/videos/' + props.row.id + '/' + action, data)
    ElMessage.success(action === 'cover' ? '封面已保存' : '已加入转本地队列，可刷新列表查看结果')
    emit('changed')
  } catch (e) { ElMessage.error(e.message) }
  finally { busy.value = false }
}
async function convert() {
  try {
    await ElMessageBox.confirm('将下载 115 在线播放版本并转为本地 MP4。画质取决于网盘转码结果，原文件仍保留在网盘。', '转为本地存储', { confirmButtonText: '确认下载', cancelButtonText: '取消' })
  } catch { return }
  await send('localize')
}
function upload(event) {
  const file = event.target.files[0]
  if (!file) return
  const data = new FormData()
  data.append('file', file)
  event.target.value = ''
  send('cover', data)
}
</script>
<template>
  <div class="cloud-actions" @click.stop>
    <el-tag size="small" type="success">115 云端</el-tag>
    <input ref="input" type="file" hidden accept="image/png,image/jpeg,image/webp" @change="upload" />
    <el-button link size="small" :disabled="busy" @click="input.click()">上传封面</el-button>
    <span v-if="row.localizing">转本地中</span>
    <el-button v-else link size="small" type="primary" :disabled="busy" @click="convert">{{ row.localize_failed ? '转换失败，重试' : '转本地' }}</el-button>
  </div>
</template>
<style scoped>
.cloud-actions { display:flex; gap:6px; flex-wrap:wrap; align-items:center }
.cloud-actions .el-button { margin:0 }
</style>
