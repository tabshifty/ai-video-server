<script setup lang="ts">
import { ref, watch } from 'vue'
import request from '../api/request'

const props = defineProps<{ url?: string, portrait?: boolean }>()
const src = ref('')
watch(() => props.url, async (url, _, onCleanup) => {
  src.value = ''
  if (!url?.startsWith('/api/v1/')) return
  const controller = new AbortController()
  let objectURL: string | undefined
  onCleanup(() => {
    controller.abort()
    if (objectURL) URL.revokeObjectURL(objectURL)
  })
  try {
    const image = await request.get<unknown, Blob>(url.slice('/api/v1'.length), { responseType: 'blob', signal: controller.signal })
    if (!controller.signal.aborted && image.type.startsWith('image/')) {
      objectURL = URL.createObjectURL(image)
      src.value = objectURL
    }
  } catch {
    // 图片不可用时保留占位，仍可管理成员。
  }
}, { immediate: true })
</script>

<template>
  <img v-if="src" class="cover" :class="{ portrait }" :src="src" alt="" @error="src = ''" />
  <span v-else class="cover" :class="{ portrait }">暂无封面</span>
</template>

<style scoped>
.cover { display: grid; place-items: center; width: 86px; height: 54px; object-fit: cover; border-radius: 5px; color: var(--el-text-color-secondary); background: var(--el-fill-color-light); font-size: 12px; }
.portrait { width: 56px; height: 80px; }
</style>
