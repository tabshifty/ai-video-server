<script setup>
import { onBeforeUnmount, ref } from 'vue'
import { attachCloudPlayer } from './cloudPlayback'

const props = defineProps({ path: { type: String, required: true } })
const emit = defineEmits(['close'])
const element = ref()
const error = ref('')
const controller = new AbortController()
function stop() { controller.abort() }
onBeforeUnmount(stop)
async function start() {
  const fail = message => { error.value = message }
  try {
    await attachCloudPlayer(element.value, props.path, controller.signal, fail)
  } catch (e) { fail(e.message) }
}
</script>
<template>
  <el-dialog :model-value="true" title="115 云端预览" width="min(900px, 94vw)" append-to-body @opened="start" @close="stop(); emit('close')">
    <el-alert v-if="error" type="warning" :closable="false" :title="error" />
    <video ref="element" controls autoplay playsinline style="width:100%;max-height:70vh;background:black" />
  </el-dialog>
</template>
