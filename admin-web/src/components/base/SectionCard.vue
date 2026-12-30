<script setup>
import { ref } from 'vue'
import { ArrowDown, ArrowRight } from '@element-plus/icons-vue'

const props = defineProps({
  collapsible: {
    type: Boolean,
    default: false
  },
  defaultExpanded: {
    type: Boolean,
    default: true
  },
  dense: {
    type: Boolean,
    default: false
  }
})

const expanded = ref(props.defaultExpanded)
</script>

<template>
  <section class="section-card" :class="{ 'is-dense': dense }">
    <header
      v-if="collapsible || $slots.title || $slots.description || $slots.actions"
      class="section-card__header"
    >
      <button
        v-if="collapsible"
        class="section-card__toggle"
        type="button"
        :aria-label="expanded ? '收起区块' : '展开区块'"
        :title="expanded ? '收起区块' : '展开区块'"
        :aria-expanded="expanded"
        @click="expanded = !expanded"
      >
        <el-icon aria-hidden="true">
          <component :is="expanded ? ArrowDown : ArrowRight" />
        </el-icon>
      </button>
      <div class="section-card__copy">
        <h2 v-if="$slots.title" class="section-card__title">
          <slot name="title" />
        </h2>
        <p v-if="$slots.description" class="section-card__description">
          <slot name="description" />
        </p>
      </div>
      <div v-if="$slots.actions" class="section-card__actions">
        <slot name="actions" />
      </div>
    </header>
    <div v-show="expanded" class="section-card__body">
      <slot />
    </div>
  </section>
</template>

<style scoped>
.section-card {
  position: relative;
  min-width: 0;
  grid-template-columns: minmax(0, 1fr);
  display: grid;
  gap: var(--space-4);
  padding: var(--space-5) var(--space-6);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  background: var(--bg-surface);
}

.section-card.is-dense {
  gap: var(--space-3);
  padding: var(--space-4) var(--space-5);
  box-shadow: none;
}

.section-card.is-dense .section-card__title {
  font-size: var(--text-small);
  line-height: var(--leading-small);
  font-weight: 600;
  color: var(--text-secondary);
}

.section-card__header {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: var(--space-2);
}

.section-card__copy {
  min-width: 0;
  margin-right: auto;
  overflow-wrap: anywhere;
}

.section-card__toggle + .section-card__copy {
  max-width: calc(100% - max(44px, var(--control-height)) - var(--space-2));
}

.section-card__title,
.section-card__description {
  margin: 0;
}

.section-card__title {
  color: var(--text-primary);
  font-size: var(--text-h2);
  line-height: var(--leading-h2);
  font-weight: 600;
}

.section-card__description {
  margin-top: var(--space-1);
  color: var(--text-muted);
  font-size: var(--text-small);
  line-height: var(--leading-small);
}

.section-card__actions {
  display: inline-flex;
  min-width: 0;
  max-width: 100%;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.section-card__actions :deep(.el-button + .el-button) {
  margin-left: 0;
}

.section-card__toggle {
  display: inline-grid;
  width: var(--control-height);
  height: var(--control-height);
  min-width: var(--control-height);
  min-height: var(--control-height);
  place-items: center;
  padding: 0;
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-full);
  color: var(--text-secondary);
  background: var(--bg-surface);
  cursor: pointer;
}

.section-card__body {
  min-width: 0;
}

@media (max-width: 63.9375rem) {
  .section-card__toggle {
    width: 44px;
    height: 44px;
    min-width: 44px;
    min-height: 44px;
  }
}
</style>
