<script setup>
import { computed, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { subtitleOrigin } from './subtitleStatus'
import request from '../api/request'
import { cloudSubtitle, deleteAdminVideoSubtitle, getAdminVideoSubtitles, updateAdminVideoSubtitle, uploadAdminVideoSubtitle } from '../api/admin'
import { subtitleUploadAccept } from '../views/videoList.helpers'

const props = defineProps({ videoId: {type: String, required: true}, manage: Boolean, scanNote: String })
const emit = defineEmits(['changed'])
const busy = ref(false)
const subtitles = ref([])
const note = ref('')
const tracks = ref(null)
const picking = ref(false)
const query = ref('')
const path = ref([{ id: '0', name: '网盘根目录' }])
const page = ref(1)
const total = ref(0)
const files = ref([])
const hint = ref('')
const folder = computed(() => path.value.at(-1))

async function refresh() {
  if (props.manage) {
    const data = await getAdminVideoSubtitles(props.videoId)
    subtitles.value = data.items || []
    note.value = data.scan_note
    emit('changed', props.videoId, data.subtitles)
  } else emit('changed')
}

async function run(action) {
  if (busy.value) return
  busy.value = true
  hint.value = ''
  try {
    await action()
  } catch (e) {
    ElMessage.error(e.message || '字幕操作失败')
  } finally {
    busy.value = false
  }
}

function operate(action, options = {}) {
  run(async () => {
    try {
      const data = await cloudSubtitle(props.videoId, action, options)
      if (action === 'probe') {
        tracks.value = data.tracks || []
        return
      }
      if (action === 'attach') picking.value = false
      hint.value = action === 'scan' ? `匹配到 ${data.matched} 条，已关联或手动移除的字幕会跳过` : '已关联字幕'
    } finally {
      await refresh()
    }
  })
}

function browse(next = 1, dirs = path.value, q = query.value) {
  run(async () => {
    const data = await request.get('/admin/cloud-drive/files', {
      params: { dir: dirs.at(-1).id, q: q.trim(), page: next, include_others: true }
    })
    path.value = dirs
    query.value = q
    page.value = next
    total.value = data.total
    files.value = data.items.filter(f => f.folder || subtitleUploadAccept.split(',').some(ext => f.name.toLowerCase().endsWith(ext)))
    picking.value = true
  })
}

function upload(file) {
  run(async () => {
    const data = new FormData()
    data.append('file', file.raw)
    data.append('label', file.name)
    await uploadAdminVideoSubtitle(props.videoId, data)
    await refresh()
  })
}

function setDefault(row) {
  run(async () => {
    const {language_code, label, sort_order} = row
    await updateAdminVideoSubtitle(props.videoId, row.id, { language_code, label, sort_order, is_default: !row.is_default })
    await refresh()
  })
}

async function remove(row) {
  if (!await ElMessageBox.confirm('只移除本集缓存，保留网盘原件。自动匹配将跳过此字幕，可在网盘手动重新关联。', '移除字幕').then(() => true, () => false)) return
  run(async () => {
    await deleteAdminVideoSubtitle(props.videoId, row.id)
    await refresh()
  })
}
if (props.manage) run(refresh)
</script>

<template>
  <section v-loading="busy" class="cloud-subs">
    <div class="tools">
      <el-button type="primary" plain size="small" @click="operate('scan')">{{ (note || scanNote)?.includes('失败') || (note || scanNote)?.includes('未完成') ? '重试匹配字幕' : '匹配同名字幕' }}</el-button>
      <el-button size="small" @click="browse()">从 115 选择字幕</el-button>
      <el-button size="small" @click="operate('probe')">查看内嵌轨道</el-button>
      <el-upload v-if="manage" :auto-upload="false" :accept="subtitleUploadAccept" :show-file-list="false" :on-change="upload">
        <el-button size="small">本地上传</el-button>
      </el-upload>
    </div>
    <small>匹配同目录及 Subs、Subtitles、字幕 子目录。文本字幕上限 8 MB，蓝光 SUP 上限 128 MB。</small>
    <small v-if="note || scanNote">{{ note || scanNote }}
      <el-button v-if="manage" link type="primary" @click="run(refresh)">刷新</el-button>
    </small>
    <div v-if="hint" role="status">{{ hint }}</div>
    <template v-if="tracks !== null">
      <small>仅探测原片前 12 MB。大于 128 MB 的原片或无法提取的轨道，请在 TV 切至原画选轨。</small>
      <div v-if="!tracks.length">文件头未识别到内嵌字幕</div>
      <div v-for="t in tracks" :key="t.index" class="track">
        <span>#{{ t.index }} · {{ t.tags?.title || t.tags?.language || '未标注' }} · {{ t.codec_name }}</span>
        <el-button v-if="t.output" link type="primary" @click="operate('extract', {index:t.index})">提取为 {{ t.output.toUpperCase() }}</el-button>
        <small v-else>原画选轨</small>
      </div>
    </template>
    <template v-if="manage">
      <div v-for="s in subtitles" :key="s.id" class="track">
        <el-tag size="small" type="info">{{ subtitleOrigin(s) }}</el-tag>
        <span>{{ s.label || s.language_code || '未标注' }} · {{ s.format.toUpperCase() }}</span>
        <el-tag v-if="s.is_default" size="small">默认</el-tag>
        <template v-if="s.source_type === 'uploaded'">
          <el-button link type="primary" @click="setDefault(s)">{{ s.is_default ? '取消默认' : '设为默认' }}</el-button>
          <el-button link type="danger" @click="remove(s)">移除</el-button>
        </template>
      </div>
      <small v-if="!subtitles.length && !busy">本集尚无缓存字幕，原画内嵌字幕可直接在 TV 选择。</small>
    </template>
    <el-dialog v-model="picking" append-to-body width="min(620px,94vw)" title="选择 115 字幕">
      <div v-loading="busy">
        <div class="tools">
          <el-button :disabled="path.length < 2" @click="browse(1,path.slice(0,-1),'')">上一级</el-button>
          <strong>{{ folder.name }}</strong>
          <el-input v-model="query" clearable placeholder="输入字幕文件名搜索" @keyup.enter="browse()" @clear="browse()">
            <template #append><el-button @click="browse()">搜索</el-button></template>
          </el-input>
        </div>
        <el-scrollbar max-height="45vh">
          <div v-for="f in files" :key="f.id" class="track">
            <span>{{ f.name }}</span>
            <el-button v-if="f.folder" link @click="browse(1,[...path,f],'')">进入目录</el-button>
            <el-button v-else link type="primary" @click="operate('attach',{token:f.token})">关联</el-button>
          </div>
          <el-empty v-if="!files.length" description="本页没有可选字幕或目录" :image-size="56" />
        </el-scrollbar>
        <el-pagination small layout="prev, pager, next" :page-size="50" :total="total" :current-page="page" @current-change="browse($event)" />
      </div>
    </el-dialog>
  </section>
</template>

<style scoped>
.cloud-subs { display:grid; gap:10px; width:100%; line-height:1.5 }
.tools,.track { display:flex; align-items:center; flex-wrap:wrap; gap:8px }
.tools :deep(.el-button + .el-button),.track .el-button { margin:0 }
.track { padding:10px 0; border-bottom:1px solid var(--el-border-color-lighter) }
.track span { flex:1; min-width:100px; overflow-wrap:anywhere }
small { color:var(--el-text-color-secondary) }
</style>
