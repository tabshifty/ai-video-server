<script setup lang="ts">
import { computed, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Timer } from '@element-plus/icons-vue'
import { editTvWatchInterval } from '../api/tvMetadata'
import { formatWatchInterval, watchInput, watchMinutes } from '../views/tvWatchInterval'

const props = defineProps<{
  seriesId: string
  title: string
  revision?: number
  minutes?: number
  small?: boolean
  disabled?: boolean
}>()
const emit = defineEmits<{ refresh: [] }>()
const open = ref(false)
const saving = ref(false)
const amount = ref<string | number>(30)
const unit = ref(1)
const total = computed(() => watchMinutes(amount.value, unit.value))
const presets = [30, 60, 360, 720, 1440, 4320, 10080]
let editingRevision = 0

function choose(minutes: number) {
  const value = watchInput(minutes)
  amount.value = value.amount
  unit.value = value.unit
}

function show() {
  if (!props.revision) return
  editingRevision = props.revision
  choose(props.minutes ?? 30)
  open.value = true
}

async function save() {
  const minutes = total.value
  if (saving.value || !minutes || minutes === props.minutes) return
  saving.value = true
  try {
    await editTvWatchInterval(props.seriesId, { revision: editingRevision, watch_interval_minutes: minutes })
    ElMessage.success('追更间隔已设为 ' + formatWatchInterval(minutes))
    open.value = false
    emit('refresh')
  } catch (err) {
    if ((err as { code?: number })?.code === 409) {
      open.value = false
      emit('refresh')
      ElMessage.warning('剧集资料已更新，请重新设置追更间隔')
    } else {
      ElMessage.error(err instanceof Error ? err.message : '保存失败，请重试')
    }
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-button :icon="Timer" :size="small ? 'small' : 'default'" :disabled="disabled || !revision"
    @click="show">追更间隔 · {{ formatWatchInterval(minutes) }}</el-button>
  <el-dialog v-model="open" title="设置追更间隔" width="min(440px, 94vw)" append-to-body destroy-on-close
    :close-on-click-modal="false" :show-close="!saving" :close-on-press-escape="!saving">
    <form class="interval" @submit.prevent="save">
      <strong>{{ title }}</strong>
      <div class="presets">
        <el-check-tag v-for="value in presets" :key="value" :checked="total === value"
          :disabled="saving" @change="choose(value)">{{ formatWatchInterval(value) }}</el-check-tag>
      </div>
      <div class="custom">
        <el-input v-model="amount" aria-label="追更间隔数值" inputmode="numeric" :disabled="saving" />
        <el-select v-model="unit" aria-label="追更间隔单位" :disabled="saving">
          <el-option label="分钟" :value="1" />
          <el-option label="小时" :value="60" />
          <el-option label="天" :value="1440" />
        </el-select>
      </div>
      <small :class="{ invalid: !total }" aria-live="polite">请输入整数，范围为 30 分钟至 7 天。</small>
      <p>本剧各季共用此间隔，各目录从上次扫描起计算。请在「批量配集」中单独开启目录追更，全剧完结后自动停止。</p>
    </form>
    <template #footer>
      <el-button :disabled="saving" @click="open = false">取消</el-button>
      <el-button type="primary" :loading="saving" :disabled="!total || total === minutes" @click="save">保存间隔</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.interval { display:grid; gap:12px; min-width:0; overflow-wrap:anywhere }
.presets { display:flex; flex-wrap:wrap; gap:8px }
.custom { display:grid; grid-template-columns:minmax(0,1fr) 96px; gap:8px }
small, p { color:var(--text-secondary); line-height:1.6; margin:0 }
small { margin-top:-6px }
.invalid { color:var(--el-color-danger) }
</style>
