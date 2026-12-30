<script>
const METRIC_TONES = new Set(['neutral', 'success', 'warning', 'danger', 'info'])

function isNonEmptyString(value) {
  return typeof value === 'string' && value.trim().length > 0
}

function validateMetricItems(items) {
  if (!Array.isArray(items)) return false

  const identities = new Set()

  return items.every((item) => {
    if (!item || typeof item !== 'object' || Array.isArray(item)) return false
    if (!isNonEmptyString(item.label)) return false
    if (typeof item.value !== 'string' && typeof item.value !== 'number') return false
    if (item.key !== undefined && !isNonEmptyString(item.key)) return false
    if (item.scope !== undefined && typeof item.scope !== 'string') return false
    if (item.tone !== undefined && !METRIC_TONES.has(item.tone)) return false

    const identity = item.key || item.label
    if (identities.has(identity)) return false

    identities.add(identity)
    return true
  })
}
</script>

<script setup>
defineProps({
  items: { type: Array, required: true, validator: validateMetricItems },
  ariaLabel: { type: String, default: '指标摘要' },
  pending: { type: Boolean, default: false }
})
</script>

<template>
  <section class="metric-strip" :class="{ 'metric-strip--five': items.length === 5 }" :aria-label="ariaLabel">
    <component
      :is="item.to ? 'RouterLink' : 'div'"
      v-for="item in items"
      :to="item.to"
      :key="item.key || item.label"
      class="metric-strip__item"
      :class="`metric-strip__item--${METRIC_TONES.has(item.tone) ? item.tone : 'neutral'}`"
    >
      <div class="metric-strip__label">
        <span :title="item.label">{{ item.label }}<span v-if="item.to" aria-hidden="true"> ↗</span></span>
        <slot name="icon" :item="item" />
        <em v-if="item.scope" :title="item.scope">{{ item.scope }}</em>
      </div>
      <strong class="metric-strip__value tabular-num" :title="pending ? '暂无统计' : String(item.value)">{{ pending ? '—' : item.value }}</strong>
    </component>
  </section>
</template>

<style scoped>
.metric-strip {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  background: var(--bg-surface);
}

.metric-strip__item {
  container-type: inline-size;
  min-width: 0;
  padding: var(--space-4);
  border-right: 1px solid var(--line-soft);
}

a.metric-strip__item { text-decoration: none; }
a.metric-strip__item:hover, a.metric-strip__item:focus-visible { background: var(--bg-surface-muted); }
a.metric-strip__item:focus-visible { outline: 2px solid var(--line-focus); outline-offset: -2px; }

.metric-strip__item:last-child {
  border-right: 0;
}

.metric-strip__item:nth-child(4n) {
  border-right: 0;
}

.metric-strip__label {
  display: flex;
  min-width: 0;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  color: var(--text-secondary);
  font-size: var(--text-small);
  line-height: var(--leading-caption);
}

.metric-strip__label span,
.metric-strip__label em,
.metric-strip__value {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.metric-strip__label em {
  color: var(--text-secondary);
  font-style: normal;
}

.metric-strip__value {
  display: block;
  margin-top: var(--space-1);
  color: var(--text-primary);
  font-size: clamp(18px, 16cqi, var(--text-kpi));
  line-height: var(--leading-kpi);
  font-weight: 600;
}

.metric-strip__item--success .metric-strip__value {
  color: var(--success-600);
}

.metric-strip__item--warning .metric-strip__value {
  color: var(--warning-600);
}

.metric-strip__item--danger .metric-strip__value {
  color: var(--danger-600);
}

.metric-strip__item--info .metric-strip__value {
  color: var(--info-600);
}

@media (min-width: 64rem) {
  .metric-strip:not(.metric-strip--five) {
    container: metric-row / inline-size;
  }

  @container metric-row (max-width: 700px) {
    .metric-strip__item {
      grid-column: span 2;
    }

    .metric-strip__item:nth-child(2n) {
      border-right: 0;
    }
  }

  .metric-strip--five {
    grid-template-columns: repeat(5, minmax(0, 1fr));
  }

  .metric-strip--five .metric-strip__item {
    padding: var(--space-3);
  }

  .metric-strip--five .metric-strip__item:not(:last-child) {
    border-right: 1px solid var(--line-soft);
  }

  .metric-strip--five .metric-strip__value {
    font-size: clamp(16px, 21cqi, var(--text-h1));
    line-height: var(--leading-h1);
  }
}

@media (max-width: 63.9375rem) {
  .metric-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .metric-strip__item:nth-child(2n) {
    border-right: 0;
  }
}

@media (max-width: 36rem) {
  .metric-strip {
    grid-template-columns: 1fr;
  }

  .metric-strip__item {
    border-right: 0;
  }
}
@media (min-width: 22.5rem) and (max-width: 36rem) {
  .metric-strip:not(.metric-strip--five) {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .metric-strip:not(.metric-strip--five) .metric-strip__item {
    padding: var(--space-3);
  }
  .metric-strip:not(.metric-strip--five) .metric-strip__item:nth-child(odd):not(:last-child) {
    border-right: 1px solid var(--line-soft);
  }
  .metric-strip__label {
    flex-wrap: wrap;
    gap: var(--space-1);
  }
}
</style>
