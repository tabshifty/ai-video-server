<script setup>
import { onBeforeUnmount, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { captureCloudFrame } from './cloudFrame'
import { attachCloudPlayer } from './cloudPlayback'

const props = defineProps({ path: { type: String, required: true }, videoId: String })
const emit = defineEmits(['close', 'cover'])
const capturing = ref(false)
const ready = ref(false)
async function capture() {
  if (!props.videoId || capturing.value || error.value || !ready.value) return
  const id = props.videoId
  capturing.value = true
  try {
    const result = await captureCloudFrame(id, element.value)
    emit('cover', { id, thumbnail_path: result.thumbnail_path, coverRevision: Date.now() })
    ElMessage.success('已将当前画面设为封面')
  } catch (e) {
    ElMessage.error(e.message || '更新封面失败')
  } finally {
    capturing.value = false
  }
}

function onKey(event) {
  if (event.key.toLowerCase() !== 'c' || event.ctrlKey || event.metaKey || event.altKey || event.isComposing || event.repeat) return
  if (event.target.closest('input, textarea, select, [contenteditable=true]')) return
  capture()
}

const element = ref()
const error = ref('')
const controller = new AbortController()
function stop() {
  window.removeEventListener('keydown', onKey)
  controller.abort()
}
function beforeClose(done) {
  if (capturing.value) return
  stop()
  done()
}
onBeforeUnmount(stop)
async function start() {
  if (props.videoId) window.addEventListener('keydown', onKey)
  const fail = message => { error.value = message }
  try {
    await attachCloudPlayer(element.value, props.path, controller.signal, fail)
  } catch (e) { fail(e.message) }
}
</script>
<template>
  <el-dialog :model-value="true" title="115 云端预览" width="min(900px, 94vw)" append-to-body @opened="start" :before-close="beforeClose" @close="emit('close')">
    <el-alert v-if="error" type="warning" :closable="false" :title="error" />
    <video ref="element" @loadeddata="ready = true" controls autoplay playsinline style="width:100%;max-height:70vh;background:black" />
    <template v-if="videoId" #footer>
      <span>无封面时可用当前画面，刮削海报优先。</span>
      <el-button type="primary" :disabled="!ready || !!error" :loading="capturing" @click="capture">设为封面 (C)</el-button>
    </template>
  </el-dialog>
</template>
