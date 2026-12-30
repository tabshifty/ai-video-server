<script setup>
defineProps({
  dense: {
    type: Boolean,
    default: false
  }
})
</script>

<template>
  <section class="admin-toolbar" :class="{ 'admin-toolbar--dense': dense }">
    <div v-if="$slots.filters" class="admin-toolbar__filters">
      <slot name="filters" />
    </div>
    <div v-if="$slots.actions" class="admin-toolbar__actions">
      <slot name="actions" />
    </div>
  </section>
</template>

<style scoped>
.admin-toolbar {
  display: flex;
  min-width: 0;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-3) 0;
  flex-wrap: wrap;
}

.admin-toolbar--dense {
  padding: var(--space-2) 0;
}

.admin-toolbar__filters,
.admin-toolbar__actions {
  display: inline-flex;
  min-width: 0;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.admin-toolbar__filters {
  flex: 1 1 auto;
}

.admin-toolbar__actions {
  margin-left: auto;
}

.admin-toolbar :deep(.el-button + .el-button) {
  margin-left: 0;
}

/* 平板展开导航和详情栏后，筛选与操作按剩余宽度换行。 */
@media (min-width: 80rem) {
  .admin-toolbar,
  .admin-toolbar__filters,
  .admin-toolbar__actions {
    flex-wrap: nowrap;
  }

  .admin-toolbar__filters,
  .admin-toolbar__actions {
    overflow-x: auto;
    scrollbar-width: thin;
    padding-block: var(--space-1);
  }

  .admin-toolbar__actions,
  .admin-toolbar :deep(.el-switch),
  .admin-toolbar :deep(.el-button) {
    flex-shrink: 0;
    white-space: nowrap;
  }

  .admin-toolbar__actions {
    max-width: 100%;
  }

  .admin-toolbar__filters :deep(.el-input),
  .admin-toolbar__filters :deep(.el-select) {
    min-width: 0;
  }

  .admin-toolbar {
    padding-block: 0;
  }
}
</style>
