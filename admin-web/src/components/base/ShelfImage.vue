<script setup lang="ts">
import { watch, ref, type Component } from 'vue'
import { getAdminImageViewBlob } from '../../api/admin'
import { IMAGE_COLLECTION_PREVIEW_PARAMS } from '../../views/imageCollectionManage.helpers'

const props = defineProps<{ imageId?: string; url?: string; icon: Component }>()
const src = ref('')
watch(() => [props.imageId, props.url], async ([id, url], _, cleanup) => {
  src.value = ''
  if (!id) {
    if (url && /^(https?:\/\/|\/(?!\/))/i.test(url)) src.value = url
    return
  }
  let stale = false
  let objectUrl: string | undefined
  cleanup(() => {
    stale = true
    if (objectUrl) URL.revokeObjectURL(objectUrl)
  })
  try {
    const data = await getAdminImageViewBlob(id, IMAGE_COLLECTION_PREVIEW_PARAMS)
    if (!stale) src.value = objectUrl = URL.createObjectURL(data)
  } catch {
    // 无可用封面时仍可管理合集。
  }
}, { immediate: true })
</script>

<template>
  <img v-if="src" class="cover" :src="src" alt="" loading="lazy" referrerpolicy="no-referrer" @error="src = ''" />
  <el-icon v-else :size="30" color="var(--text-muted)"><component :is="icon" /></el-icon>
</template>
