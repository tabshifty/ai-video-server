<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'

const props = defineProps<{ items: any[]; rowHeight: number; minColumnWidth?: number }>()
const viewport = ref<HTMLElement>()
const height = ref(0)
const width = ref(0)
const top = ref(0)
const columns = computed(() => props.minColumnWidth ? Math.max(1, Math.floor(width.value / props.minColumnWidth)) : 1)
const totalHeight = computed(() => Math.ceil(props.items.length / columns.value) * props.rowHeight)
const offset = computed(() => Math.max(0, Math.min(top.value, totalHeight.value - height.value)))
const first = computed(() => Math.max(0, Math.floor(offset.value / props.rowHeight) - 4))
const visible = computed(() => {
  const end = Math.ceil((offset.value + height.value) / props.rowHeight) + 4
  return props.items.slice(first.value * columns.value, end * columns.value)
})

const observer = new ResizeObserver(([entry]) => {
  height.value = entry.contentRect.height
  width.value = entry.contentRect.width
})
onMounted(() => observer.observe(viewport.value!))
onUnmounted(() => observer.disconnect())
</script>

<template>
  <div ref="viewport" class="archive-viewport" @scroll.passive="top = ($event.target as HTMLElement).scrollTop">
    <div :style="{ height: totalHeight + 'px' }">
      <div class="archive-window" :style="{
        transform: 'translateY(' + first * rowHeight + 'px)',
        gridAutoRows: rowHeight + 'px',
        gridTemplateColumns: 'repeat(' + columns + ', minmax(0, 1fr))'
      }">
        <slot :items="visible" />
      </div>
    </div>
  </div>
</template>

<style scoped>
.archive-viewport {
  flex: 1;
  min-height: 0;
  overflow: auto;
  overflow-anchor: none;
}
.archive-window {
  display: grid;
}
</style>
