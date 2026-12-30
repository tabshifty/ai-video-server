<script setup>
import { computed, onMounted, onUpdated, ref, watch } from 'vue'

import { resolvePageJump, resolvePaginationLayout } from './adminTablePagination.helpers'

const props = defineProps({
  currentPage: {
    type: Number,
    default: 1
  },
  pageSize: {
    type: Number,
    default: 20
  },
  total: {
    type: Number,
    default: 0
  },
  layout: {
    type: String,
    default: 'total, prev, pager, next'
  },
  pageSizes: {
    type: Array,
    default: () => [10, 20, 50, 100]
  },
  showPageSizes: {
    type: Boolean,
    default: true
  },
  disabled: {
    type: Boolean,
    default: false
  }
})

const emit = defineEmits(['update:currentPage', 'update:pageSize', 'current-change', 'size-change'])

const paginationRef = ref(null)
const jumpPage = ref('1')
const navigationHints = [
  ['.btn-prev', '上一页'],
  ['.btn-next', '下一页']
]

const jumpState = computed(() =>
  resolvePageJump(jumpPage.value, {
    currentPage: props.currentPage,
    pageSize: props.pageSize,
    total: props.total
  })
)

const paginationLayout = computed(() => resolvePaginationLayout(props.layout, props.showPageSizes))
const jumpDisabled = computed(() => props.disabled || jumpState.value.disabled)

watch(
  () => props.currentPage,
  (value) => {
    const normalized = Number.isInteger(Number(value)) && Number(value) > 0 ? Number(value) : 1
    jumpPage.value = String(normalized)
  },
  { immediate: true }
)

function handleCurrentChange(page) {
  emit('update:currentPage', page)
  emit('current-change', page)
}

function handlePageSizeChange(size) {
  emit('update:pageSize', size)
  emit('size-change', size)
}

function resetJumpInput() {
  jumpPage.value = jumpState.value.displayValue
}

function submitJump() {
  const result = jumpState.value
  jumpPage.value = result.displayValue
  if (props.disabled || result.disabled || !result.shouldJump) {
    return
  }
  emit('update:currentPage', result.page)
  emit('current-change', result.page)
}

function syncPageSizeHint(root) {
  const selector = root.querySelector('.el-pagination__sizes .el-select__wrapper')
  if (!selector) return
  selector.setAttribute('aria-label', '每页条数')
  selector.setAttribute('title', '每页条数')
}

function syncPaginationNavigationHints() {
  const root = paginationRef.value?.$el
  if (!root?.querySelector) return

  navigationHints.forEach(([selector, label]) => {
    const button = root.querySelector(selector)
    if (!button) return
    button.setAttribute('aria-label', label)
    button.setAttribute('title', label)
  })
  syncPageSizeHint(root)
}

onMounted(syncPaginationNavigationHints)
onUpdated(syncPaginationNavigationHints)
</script>

<template>
  <div class="admin-table-pagination">
    <el-pagination
      ref="paginationRef"
      :current-page="currentPage"
      :pager-count="5"
      :page-size="pageSize"
      :page-sizes="pageSizes"
      :layout="paginationLayout"
      :total="total"
      :disabled="disabled"
      @current-change="handleCurrentChange"
      @size-change="handlePageSizeChange"
    />

    <div class="admin-table-pagination__jump">
      <span class="admin-table-pagination__label">页码</span>
      <el-input
        v-model="jumpPage"
        class="admin-table-pagination__input"
        aria-label="跳转页码"
        inputmode="numeric"
        :disabled="jumpDisabled"
        @focus="$event.target.select()"
        @keyup.enter="submitJump"
        @blur="resetJumpInput"
      />
      <span class="admin-table-pagination__pages">/ {{ Math.max(1, Math.ceil(total / pageSize)) }}</span>
      <el-button :disabled="jumpDisabled" @click="submitJump">跳转</el-button>
    </div>
  </div>
</template>

<style scoped>
.admin-table-pagination {
  display: flex;
  justify-content: safe flex-end;
  flex-wrap: wrap;
  align-items: center;
  container-type: inline-size;
  min-width: 0;
  overflow-x: auto;
  gap: var(--space-2);
  font-variant-numeric: tabular-nums;
  width: 100%;
}

.admin-table-pagination__jump {
  display: inline-flex;
  flex: none;
  white-space: nowrap;
  align-items: center;
  gap: 8px;
}

.admin-table-pagination__label {
  font-size: 13px;
  color: var(--el-text-color-secondary);
  white-space: nowrap;
}

.admin-table-pagination__input {
  width: 72px;
}

.admin-table-pagination__pages {
  display: none;
}

.admin-table-pagination :deep(.el-pagination) {
  flex: none;
}

.admin-table-pagination :deep(.el-select) {
  width: 108px;
}

/* 侧栏队列和分栏列表按自身宽度收起数字页签，仍能输入任意页码。 */
@container (max-width: 700px) {
  .admin-table-pagination :deep(.el-pager),
  .admin-table-pagination__label {
    display: none;
  }

  .admin-table-pagination__pages {
    display: inline;
    color: var(--text-muted);
  }
}

@container (max-width: 400px) {
  .admin-table-pagination :deep(.el-select) {
    width: 94px;
  }

  .admin-table-pagination :deep(.el-pagination > *) {
    margin-left: 0;
  }

  .admin-table-pagination__jump {
    gap: var(--space-1);
  }

  .admin-table-pagination__input {
    width: 52px;
  }

  .admin-table-pagination__jump :deep(.el-button) {
    padding-inline: var(--space-2);
  }
}

@container (max-width: 300px) {
  .admin-table-pagination :deep(.el-pagination) {
    width: 100%;
    flex-wrap: wrap;
    row-gap: var(--space-1);
  }

  .admin-table-pagination :deep(.el-pagination__total) {
    flex-basis: 100%;
    justify-content: flex-start;
  }

  .admin-table-pagination :deep(.btn-prev) {
    margin-left: auto;
  }
}

@media (max-width: 63.9375rem) {
  .admin-table-pagination {
    justify-content: flex-start;
    overflow-x: auto;
    overscroll-behavior-inline: contain;
  }

  .admin-table-pagination__jump :deep(.el-input__wrapper) {
    min-height: 44px;
  }

  .admin-table-pagination__jump :deep(.el-button) {
    min-height: 44px;
  }
}
</style>
