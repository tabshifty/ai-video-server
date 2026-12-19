<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { getAdminActors } from '../api/admin'
import request from '../api/request'
import { pendingActorNames } from './avActors'

const props = defineProps({
  names: String,
  actors: { type: Array, required: true },
  send: { type: Function, required: true },
  refresh: { type: Function, required: true },
  disabled: Boolean,
  draftChanged: Boolean,
})
const emit = defineEmits(['updated', 'updating'])
const pending = computed(() => pendingActorNames(props.names, props.actors))
const fromID = ref('')
const destination = ref('')
const found = ref([])
const merging = ref(false)
const working = ref(false)
const from = computed(() => props.actors.find(actor => actor.id === fromID.value))
const target = computed(() => found.value.find(actor => actor.id === destination.value))
let searchNumber = 0
let disposed = false
onBeforeUnmount(() => { disposed = true })

async function lookup(q) {
  const seq = ++searchNumber
  try {
    const result = await getAdminActors({ q, page: 1, page_size: 30, active: 1 })
    if (seq === searchNumber) found.value = result.items || []
  } catch (e) {
    if (seq === searchNumber) ElMessage.error(e.message)
  }
}

function actorSource(source) {
  return { scrape_av: 'AV 刮削', admin_edit: '管理端编辑', manual: '手动添加' }[source] || source || '未知'
}

async function confirmChange(action, args) {
  if (working.value || props.disabled) return
  working.value = true
  emit('updating', true)
  let submitted = false
  try {
    const preview = await props.send(action, args)
    if (disposed) return
    const linking = action === 'actor'
    const create = linking && preview.source === '新建'
    const prompt = linking
      ? [
          create ? '演员库中没有同名记录，将新建「' + args.name + '」。' : '将「' + preview.name + '」关联到当前视频。',
          !create && '来源：' + actorSource(preview.source),
          preview.aliases?.length && '别名：' + preview.aliases.join('、'),
          '确认后立即生效，仅影响当前视频。',
        ].filter(Boolean).join('\n')
      : '将「' + from.value.name + '」合并到「' + target.value.name + '」。原演员将停用，别名和缺失的头像会补入保留的演员。\n受影响影片（' +
        (preview || []).length + '）\n' + (preview || []).join('、')
    await ElMessageBox.confirm(prompt, linking ? '核对演员身份' : '确认合并演员', {
      confirmButtonText: linking ? (create ? '新建并关联' : '确认关联') : '确认合并',
      cancelButtonText: '取消',
      customStyle: { whiteSpace: 'pre-line', overflowWrap: 'anywhere', maxHeight: '80vh', overflow: 'auto' },
    })
    if (disposed || props.disabled) return
    submitted = true
    const result = await props.send(action, { ...args, target: linking ? preview.id : args.target, confirm: true })
    if (disposed) return
    if (Array.isArray(result?.actors)) emit('updated', result.actors)
    else await props.refresh()
    if (linking) {
      if (result?.avatar_warning) ElMessage.warning('已关联「' + args.name + '」，' + result.avatar_warning)
      else ElMessage.success('已关联「' + args.name + '」')
    } else {
      fromID.value = destination.value = ''
      merging.value = false
      ElMessage.success('演员已合并')
    }
  } catch (e) {
    if (disposed || e === 'cancel' || e === 'close') return
    if (submitted) await props.refresh()
    ElMessage.error(e.message)
  } finally {
    working.value = false
    emit('updating', false)
  }
}

async function works(person) {
  try {
    const { actor, items } = await request.get('/actors/' + person.id, { params: { page_size: 100 } })
    await ElMessageBox.alert(
      '别名：' + (actor.aliases || []).join('、') + '\n出演影片\n' + (items || []).map(item => item.title).join('\n'),
      actor.name,
      { customStyle: { whiteSpace: 'pre-line', overflowWrap: 'anywhere', maxHeight: '75vh', overflow: 'auto' } },
    )
  } catch (e) {
    if (e instanceof Error) ElMessage.error(e.message)
  }
}
</script>

<template>
  <section class="actors">
    <h3>待核对 <span>{{ pending.length }}</span></h3>
    <p v-if="draftChanged">演员名单有未保存的修改，请先在“字段与来源”中保存资料。</p>
    <p v-else-if="pending.length">先核对身份，再确认关联。确认后立即生效，无需另存基本信息。</p>
    <p v-else>{{ names ? '发行资料中的演员均已关联。' : '发行资料暂无演员，可在基本信息中手动添加。' }}</p>
    <div v-for="name in pending" :key="name" class="actor-row">
      <strong>{{ name }}</strong>
      <el-button type="primary" plain :disabled="disabled || working || draftChanged"
        @click="confirmChange('actor', { name })">核对身份</el-button>
    </div>

    <h3 aria-live="polite">已关联 <span>{{ actors.length }}</span></h3>
    <p v-if="!actors.length">当前视频还没有关联演员。</p>
    <div v-for="actor in actors" :key="actor.id" class="actor-row">
      <el-avatar :size="36" :src="actor.avatar_url ? '/api/v1/actors/' + actor.id + '/avatar' : ''">
        {{ actor.name.slice(0, 1) }}
      </el-avatar>
      <div class="identity">
        <strong>{{ actor.name }}</strong>
        <p v-if="actor.aliases?.length">别名 {{ actor.aliases.join('、') }}</p>
      </div>
      <el-button link @click="works(actor)">查看出演影片</el-button>
    </div>
    <p v-if="actors.length">如需增删演员，请在“基本信息”中修改并保存。</p>

    <details v-if="actors.length" :open="merging" @toggle="merging = $event.target.open">
      <summary>合并重复演员</summary>
      <p>仅在两条记录属于同一人时使用。合并会影响原演员关联的所有 AV 影片。</p>
      <div class="merge-form">
        <el-select v-model="fromID" aria-label="待合并演员" placeholder="选择要停用的演员">
          <el-option v-for="actor in actors" :key="actor.id" :label="actor.name" :value="actor.id" />
        </el-select>
        <el-select v-model="destination" filterable remote clearable :remote-method="lookup"
          aria-label="保留的演员" placeholder="搜索要保留的演员">
          <el-option v-for="actor in found" :key="actor.id" :value="actor.id" :disabled="actor.id === fromID"
            :label="[actor.name, ...(actor.aliases || [])].join(' · ')">
            <el-avatar v-if="actor.avatar_url" :size="24" :src="'/api/v1/actors/' + actor.id + '/avatar'" />
            {{ actor.name }} · {{ actorSource(actor.source) }} {{ (actor.aliases || []).join('、') }}
          </el-option>
        </el-select>
      </div>
      <el-button :disabled="working || disabled || !from || !target || fromID === destination"
        @click="confirmChange('merge', { from: fromID, target: destination })">预览合并</el-button>
    </details>
  </section>
</template>

<style scoped>
.actors { color: var(--text-primary); }
h3 { margin: 0; font-size: 16px; }
h3:not(:first-child), details {
  margin-top: var(--space-5);
  padding-top: var(--space-5);
  border-top: 1px solid var(--line-soft);
}
h3 span, p {
  font-size: var(--text-small);
  font-weight: 400;
  color: var(--text-secondary);
}
p { margin: var(--space-2) 0; line-height: 1.6; }
.actor-row {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding-block: var(--space-2);
}
.actor-row + .actor-row { border-top: 1px solid var(--line-soft); }
.actor-row .el-avatar {
  flex: none;
  background: var(--bg-surface-muted);
  color: var(--text-secondary);
}
.actor-row .el-button { flex: none; margin-left: auto; }
.identity, strong { min-width: 0; }
.identity p { margin: var(--space-1) 0 0; }
summary { cursor: pointer; font-weight: 600; line-height: 2; }
.merge-form {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 190px), 1fr));
  gap: var(--space-2);
  margin-bottom: var(--space-3);
}
</style>
