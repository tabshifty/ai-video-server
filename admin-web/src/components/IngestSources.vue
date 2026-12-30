<script setup lang="ts">
import { ref } from 'vue'
import { ArrowRight, Cloudy, Link, UploadFilled } from '@element-plus/icons-vue'
import CloudPicker from './CloudPicker.vue'
import DriveMagnetDialog from './DriveMagnetDialog.vue'
import MagnetBatchDialog from './MagnetBatchDialog.vue'

defineProps<{ uploading: boolean }>()
defineEmits<{ local: [] }>()
const cloud = ref<InstanceType<typeof CloudPicker>>()
const magnet = ref<InstanceType<typeof DriveMagnetDialog>>()
const batch = ref<InstanceType<typeof MagnetBatchDialog>>()
// 切换网盘弹窗不跳转页面，保留已填写的本地上传表单。
const recentBatch = ref<string>()
</script>

<template>
  <section class="sources" aria-label="选择入库方式">
    <button type="button" @click="cloud?.open()">
      <el-icon><Cloudy /></el-icon>
      <span>从 115 网盘选择<small>浏览目录，选择影片入库</small></span>
      <el-icon><ArrowRight /></el-icon>
    </button>
    <button type="button" :disabled="uploading" @click="$emit('local')">
      <el-icon><UploadFilled /></el-icon>
      <span>本地上传<small>选择本地文件，填写影片资料</small></span>
      <el-icon><ArrowRight /></el-icon>
    </button>
    <button type="button" @click="magnet?.open()">
      <el-icon><Link /></el-icon>
      <span>磁力下载<small>创建 115 云下载任务</small></span>
      <el-icon><ArrowRight /></el-icon>
    </button>
  </section>
  <RouterLink v-if="recentBatch" :to="{ path: '/cloud-downloads', query: { ingest_batch_id: recentBatch } }">
    查看刚提交的 115 入库批次
  </RouterLink>
  <CloudPicker ref="cloud" @short-submitted="recentBatch = $event" />
  <DriveMagnetDialog ref="magnet" @batch="batch?.open($event)" />
  <MagnetBatchDialog ref="batch" />
</template>

<style scoped>
.sources { display: grid; grid-template-columns: repeat(3, minmax(0,1fr)); gap: 16px; }
button {
  display: flex;
  align-items: center;
  text-align: left;
  font: inherit;
  font-weight: 600;
  color: var(--text-primary);
  background: var(--bg-surface);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  cursor: pointer;
  padding: clamp(14px, 1.7vw, 28px);
  gap: 14px;
}
button:enabled:hover { border-color: var(--line-focus); }
button:disabled { opacity: .6; cursor: default; }
button > .el-icon:first-child {
  flex: none;
  font-size: 20px;
  width: 40px;
  height: 40px;
  border-radius: var(--radius-md);
  color: var(--info-600);
  background: var(--info-surface);
}
button:nth-child(2) > .el-icon:first-child { color: var(--primary-text); background: var(--selection-bg); }
button:nth-child(3) > .el-icon:first-child { color: var(--success-600); background: var(--success-surface); }
button > .el-icon:last-child { margin-left: auto; color: var(--text-muted); }
small { display: block; margin-top: 5px; font-size: 13px; color: var(--text-muted); font-weight: 400; }
@media (max-width: 780px) {
  .sources { gap: 8px; }
  button { flex-direction: column; padding: 12px 4px; gap: 5px; text-align: center; font-size: 13px; }
  small, button > .el-icon:last-child { display: none; }
}
</style>
