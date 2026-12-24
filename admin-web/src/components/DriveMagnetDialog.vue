<script setup>
import { computed, ref, watch } from 'vue'
import request from '../api/request'
import CloudFolderPicker from './CloudFolderPicker.vue'

const emit = defineEmits(['select'])
const visible = ref(false)
const link = ref('')
const target = ref(null)
const reused = ref(false)
const task = ref(null)
const saving = ref(false)
const error = ref('')
const labels = {
  pending: '等待提交', submitting: '正在提交到 115', queued: '115 下载中',
  completed: '已保存到 115', blocked: '下载受阻，请在任务列表中处理', failed: '下载失败，请在任务列表中查看原因'
}
const active = computed(() => task.value && !['completed', 'blocked', 'failed'].includes(task.value.status))

function open() {
  link.value = ''
  target.value = null
  reused.value = false
  task.value = null
  error.value = ''
  visible.value = true
}
defineExpose({ open })

async function submit() {
  if (!link.value.trim() || saving.value) return
  saving.value = true
  error.value = ''
  try {
    task.value = await request.post('/admin/cloud-drive/magnets', {
      link: link.value.trim(),
      target: target.value || undefined
    })
    reused.value = task.value.reused
    link.value = ''
  } catch (e) {
    error.value = e.message
  } finally {
    saving.value = false
  }
}

// 只轮询本地任务，关闭弹窗不取消 115 下载。
watch([visible, active], ([shown, running], _, onCleanup) => {
  if (!shown || !running) return
  const controller = new AbortController()
  const id = task.value.id
  let timer
  async function refresh() {
    try {
      const next = await request.get('/admin/cloud-drive/magnets/' + id, { signal: controller.signal })
      if (controller.signal.aborted) return
      error.value = ''
      task.value = next
    } catch {
      if (!controller.signal.aborted) error.value = '暂时无法读取进度，稍后自动重试。'
    }
    if (!controller.signal.aborted && active.value) timer = setTimeout(refresh, error.value ? 15000 : 4000)
  }
  timer = setTimeout(refresh, 2000)
  onCleanup(() => {
    controller.abort()
    clearTimeout(timer)
  })
})
</script>

<template>
  <el-dialog v-model="visible" title="磁力链下载到 115" width="min(520px, 94vw)" append-to-body destroy-on-close
    :close-on-click-modal="false" :show-close="!saving" :close-on-press-escape="!saving">
    <div class="magnet-body">
      <template v-if="!task">
        <el-input v-model="link" type="textarea" :rows="4" maxlength="8192" :disabled="saving"
          aria-label="磁力链" placeholder="粘贴一条 magnet:?xt=urn:btih:… 磁力链" />
        <div class="magnet-folder" :inert="saving">
          <span>保存目录：{{ target?.path || '115 默认目录' }}</span>
          <CloudFolderPicker @select="target = $event" />
          <el-button v-if="target" link @click="target = null">恢复默认目录</el-button>
        </div>
        <p>可在「选择文件夹」中新建目录。下载可能消耗云下载配额，完成后可选择视频关联播放，其他文件保留在网盘。</p>
      </template>
      <template v-else>
        <strong>{{ task.declared_name || '磁力链任务 #' + task.id }}</strong>
        <p>{{ reused ? '已沿用原任务，保存目录' : '保存目录' }}：{{ task.target_path || '115 默认目录' }}</p>
        <span role="status">{{ labels[task.status] || '正在处理' }}</span>
        <el-progress v-if="active" :percentage="Math.min(100, Math.max(0, Math.round(task.progress_percent || 0)))" />
        <p v-if="active">可先关闭此窗口，稍后在「115 云下载」中继续选片。</p>
        <p v-else-if="task.result === 'linked'">已关联播放，无需重复入库。</p>
        <p v-else-if="task.result === 'other'">未识别到可直接关联的视频。可到网盘确认文件类型。</p>
        <p v-else-if="task.result === 'unknown'">115 未返回可定位的结果，请从网盘手动选择视频。</p>
      </template>
      <el-alert v-if="error" type="warning" :closable="false" :title="error" />
    </div>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">关闭</el-button>
      <el-button v-if="!task" type="primary" :loading="saving" :disabled="!link.trim()" @click="submit">下载到 115</el-button>
      <el-button v-else-if="task.result && task.result !== 'linked'" type="primary" @click="visible = false; emit('select', task)">
        {{ task.result === 'video' ? '关联播放' : task.result === 'folder' ? '选择视频' : '浏览网盘' }}
      </el-button>
      <el-button v-else type="primary" @click="visible = false; $router.push('/cloud-downloads')">查看云下载任务</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.magnet-body {
  display: grid;
  gap: var(--space-3);
  overflow-wrap: anywhere;
}
.magnet-folder {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}
.magnet-folder > span {
  flex: 1 1 12rem;
  min-width: 0;
}
.magnet-body p {
  margin: 0;
  color: var(--text-secondary);
  line-height: 1.6;
}
</style>
