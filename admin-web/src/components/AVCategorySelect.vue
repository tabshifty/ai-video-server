<script setup>
import { categoryHint } from '../views/fc2Category'
import { CLOUD_INGEST_SITE_CATEGORIES } from '../views/ed2kIngest.helpers'

const mode = defineModel({ type: String, required: true })
defineProps({ names: { type: Array, required: true }, singleCategory: Boolean })
</script>

<template>
  <div>
    <el-radio-group v-model="mode" aria-label="AV 地区">
      <el-radio-button value="auto">自动</el-radio-button>
      <el-radio-button v-for="option in CLOUD_INGEST_SITE_CATEGORIES" :key="option.value" :value="option.value">
        {{ option.label }}
      </el-radio-button>
    </el-radio-group>
    <div v-if="mode === 'auto'" class="category-hint" aria-live="polite">{{ categoryHint(names, singleCategory) }}</div>
  </div>
</template>

<style scoped>
.category-hint {
  color: var(--el-text-color-secondary);
  font-size: 12px;
  line-height: 1.6;
  margin-top: 4px;
}
</style>
