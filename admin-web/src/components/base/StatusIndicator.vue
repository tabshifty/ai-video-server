<script>
const STATUS_TONES = new Set(['neutral', 'success', 'warning', 'danger', 'info'])

function isNonEmptyStatusLabel(label) {
  return typeof label === 'string' && label.trim().length > 0
}

function isStatusTone(tone) {
  return STATUS_TONES.has(tone)
}
</script>

<script setup>
defineProps({
  label: { type: String, required: true, validator: isNonEmptyStatusLabel },
  tone: { type: String, default: 'neutral', validator: isStatusTone },
  icon: { type: [Object, Function], default: null }
})
</script>

<template>
  <span
    class="status-indicator"
    :class="`status-indicator--${STATUS_TONES.has(tone) ? tone : 'neutral'}`"
    :aria-label="label"
    :title="label"
  >
    <el-icon v-if="icon" aria-hidden="true"><component :is="icon" /></el-icon>
    <span v-else class="status-indicator__dot" aria-hidden="true" />
    <span class="status-indicator__label">{{ label }}</span>
  </span>
</template>

<style scoped>
.status-indicator {
  display: inline-flex;
  max-width: 100%;
  min-width: 0;
  /* 作为 grid 子项时不要被拉伸成整行胶囊 */
  justify-self: start;
  align-items: center;
  gap: var(--space-1);
  padding: 1px var(--space-2);
  border: 1px solid color-mix(in srgb, currentColor 22%, transparent);
  border-radius: var(--radius-full);
  color: var(--text-secondary);
  background: color-mix(in srgb, currentColor 7%, var(--bg-surface));
  font-size: var(--text-caption);
  line-height: var(--leading-caption);
  font-weight: 500;
}

.status-indicator__dot {
  width: 6px;
  height: 6px;
  flex: 0 0 auto;
  border: 0;
  border-radius: 50%;
  background: currentColor;
}

.status-indicator__label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.status-indicator--success {
  color: var(--success-600);
}

.status-indicator--warning {
  color: var(--warning-600);
}

.status-indicator--danger {
  color: var(--danger-600);
}

.status-indicator--info {
  color: var(--info-600);
}
</style>
