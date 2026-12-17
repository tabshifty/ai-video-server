<script setup>
import { computed } from 'vue'
import { compressionRows } from '../views/compressionResult'

const props = defineProps({ result: Object })
const rows = computed(() => compressionRows(props.result))
</script>

<template>
  <dl v-if="rows.length" class="compression-result">
    <template v-for="[label, value] in rows" :key="label">
      <dt>{{ label }}</dt>
      <dd class="tabular-num">{{ value }}</dd>
    </template>
  </dl>
</template>

<style scoped>
.compression-result {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  gap: 6px 14px;
  margin: 0;
  line-height: 1.55;
  font-size: 13px;
}
.compression-result dt { color: var(--el-text-color-secondary); }
.compression-result dd { margin: 0; overflow-wrap: anywhere; }
</style>
