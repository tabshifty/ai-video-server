<script setup>
import { computed } from 'vue'
import { subtitleBadges, subtitleDescription } from './subtitleStatus'

const props = defineProps({ summary: Object, cloud: Boolean })
const description = computed(() => subtitleDescription(props.summary, props.cloud))
</script>

<template>
  <button type="button" class="subtitle-badges" :title="description" :aria-label="'管理字幕，' + description">
    <el-tag v-for="badge in subtitleBadges(summary)" :key="badge.text" :type="badge.tone" size="small" :disable-transitions="true">
      {{ badge.text }}
    </el-tag>
  </button>
</template>

<style scoped>
.subtitle-badges {
  display:flex; flex-wrap:wrap; gap:4px; align-items:center;
  padding:2px 0; width:fit-content; max-width:100%; border:0;
  background:transparent; cursor:pointer; border-radius:var(--radius-sm);
}
.subtitle-badges:focus-visible { outline:2px solid var(--line-focus); outline-offset:2px }
.subtitle-badges:hover .el-tag { border-color:currentColor }
</style>
