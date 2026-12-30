<script setup>
import { actionOptions, confirmAction } from '../utils/confirmAction'
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Back } from '@element-plus/icons-vue'
import Layout from '../components/Layout.vue'
import SectionCard from '../components/base/SectionCard.vue'
import EmptyState from '../components/base/EmptyState.vue'
import { retranscodeVideo } from '../api/admin'
import {
  compactAdminDramaEpisodes,
  deleteAdminDrama,
  deleteAdminDramaEpisode,
  getAdminDrama,
  updateAdminDrama,
  updateAdminDramaEpisode,
  uploadAdminDramaCover
} from '../api/admin'
import { checkUpload, uploadAbort, uploadChunk, uploadComplete, uploadInit } from '../api/video'
import { sha256File } from '../utils/hash'
import { formatAdminDateTime } from '../utils/dateTime'
import {
  buildDramaUploadOrder,
  buildDramaUploadRows,
  countReplaceRows,
  dramaRowStateLabels,
  hasBlockingDramaRows,
  isVideoFilename,
  resolveRowStates,
  retitleRows
} from './dramaUpload.helpers'

const route = useRoute()
const router = useRouter()

const dramaId = computed(() => String(route.params.id || ''))
const loading = ref(false)
const loaded = ref(false)
const loadError = ref('')
const drama = ref(null)
const episodes = ref([])
const saving = ref(false)
const uploadingCover = ref(false)
const compacting = ref(false)
const deleting = ref(false)

const form = reactive({
  title: '',
  description: '',
  year: undefined,
  region: '',
  tags: [],
  status: 'ongoing'
})

const uploadDialog = ref(false)
const uploadRows = ref([])
const uploading = ref(false)
const starting = ref(false)
const cancelRequested = ref(false)
const uploadAbortController = ref(null)
const replaceJob = ref(null)
const currentFileName = ref('')
const fileInput = ref(null)
const folderInput = ref(null)
const coverInput = ref(null)
const replaceInput = ref(null)
const pendingReplaceEpisode = ref(null)

const statusLabels = { ongoing: '连载中', completed: '已完结' }
const episodeStatusLabels = {
  uploaded: '待转码',
  processing: '转码中',
  ready: '可播放',
  failed: '失败',
  scraping: '刮削中'
}
const episodeStatusTypes = {
  uploaded: 'info',
  processing: 'warning',
  ready: 'success',
  failed: 'danger',
  scraping: 'info'
}

const existingEpisodeNos = computed(() => episodes.value.map((item) => Number(item.episode_no) || 0))
const operationBusy = computed(() => uploading.value || starting.value || Boolean(replaceJob.value))
const replaceCount = computed(() => countReplaceRows(uploadRows.value))
const uploadBlocked = computed(() => uploading.value || hasBlockingDramaRows(uploadRows.value))

const savedForm = ref('')
const dirty = computed(() => !!savedForm.value && savedForm.value !== JSON.stringify(form))

async function confirmLeave() {
  if (!dirty.value) return true
  try {
    await confirmAction('短剧信息有未保存的修改，离开后将丢失。', '离开短剧详情', '放弃修改')
    return true
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') ElMessage.error('无法确认离开，请重试')
    return false
  }
}

function warnBeforeUnload(event) {
  if (!dirty.value) return
  event.preventDefault()
  event.returnValue = ''
}

onBeforeRouteLeave(confirmLeave)
onBeforeRouteUpdate(confirmLeave)
onMounted(() => window.addEventListener('beforeunload', warnBeforeUnload))
onBeforeUnmount(() => window.removeEventListener('beforeunload', warnBeforeUnload))

function syncForm(next) {
  form.title = next?.title || ''
  form.description = next?.description || ''
  form.year = next?.year ?? undefined
  form.region = next?.region || ''
  form.tags = Array.isArray(next?.tags) ? [...next.tags] : []
  form.status = next?.status || 'ongoing'
  savedForm.value = JSON.stringify(form)
}

async function load() {
  if (!dramaId.value) return
  loading.value = true
  loadError.value = ''
  try {
    const data = await getAdminDrama(dramaId.value)
    drama.value = data
    episodes.value = data.episodes || []
    // 分集操作或手动刷新时保留正在编辑的基本资料。
    if (!dirty.value) syncForm(data)
    loaded.value = true
  } catch (err) {
    loadError.value = err?.message || '加载短剧详情失败'
  } finally {
    loading.value = false
  }
}

async function saveMeta() {
  if (saving.value) return
  if (!form.title.trim()) {
    ElMessage.warning('标题不能为空')
    return
  }
  saving.value = true
  try {
    const updated = await updateAdminDrama(dramaId.value, {
      title: form.title.trim(),
      description: form.description.trim(),
      year: form.year || null,
      region: form.region.trim(),
      tags: form.tags,
      status: form.status
    })
    drama.value = { ...drama.value, ...updated }
    syncForm(updated)
    ElMessage.success('已保存')
  } catch (err) {
    ElMessage.error(err?.message || '保存失败')
  } finally {
    saving.value = false
  }
}

function pickCover() {
  coverInput.value?.click()
}

async function onCoverChange(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  uploadingCover.value = true
  try {
    const formData = new FormData()
    formData.append('file', file)
    const updated = await uploadAdminDramaCover(dramaId.value, formData)
    drama.value = { ...drama.value, ...updated }
    ElMessage.success('封面已更新')
  } catch (err) {
    ElMessage.error(err?.message || '封面上传失败')
  } finally {
    uploadingCover.value = false
  }
}

function pickFiles() {
  if (uploading.value) return
  fileInput.value?.click()
}

function pickFolder() {
  if (uploading.value) return
  folderInput.value?.click()
}

function onFilesChange(event) {
  const files = Array.from(event.target.files || [])
  event.target.value = ''
  addUploadFiles(files)
}

function addUploadFiles(files) {
  if (!files.length) return
  const videos = files.filter((file) => isVideoFilename(file.name))
  const skipped = files.length - videos.length
  if (!videos.length) {
    ElMessage.warning('没有可上传的视频文件')
    return
  }
  if (skipped > 0) {
    ElMessage.info(`已跳过 ${skipped} 个非视频文件`)
  }
  uploadRows.value = buildDramaUploadRows(videos, existingEpisodeNos.value)
  currentFileName.value = ''
  uploadDialog.value = true
}

function removeUploadRow(index) {
  if (uploading.value || starting.value) return
  const next = uploadRows.value.filter((_, idx) => idx !== index)
  uploadRows.value = resolveRowStates(next, existingEpisodeNos.value)
}

function recomputeRows() {
  const previous = uploadRows.value.map((row) => ({ episodeNo: row.episodeNo, title: row.title }))
  const resolved = resolveRowStates(uploadRows.value, existingEpisodeNos.value)
  uploadRows.value = retitleRows(previous, resolved)
}

async function startUpload() {
  if (uploading.value || starting.value) return
  starting.value = true
  try {
    if (hasBlockingDramaRows(uploadRows.value)) {
      ElMessage.warning('请先修正标红的集号')
      return
    }
    const ordered = buildDramaUploadOrder(uploadRows.value.filter((row) => row.result !== 'success'))
    if (ordered.length === 0) {
      ElMessage.success('所有文件都已上传')
      uploadDialog.value = false
      return
    }
    const replace = countReplaceRows(ordered)
    if (replace > 0) {
      try {
        await ElMessageBox.confirm(
          `将替换 ${replace} 集已有内容，旧视频和文件会被删除且无法恢复，是否继续？`,
          '确认替换',
          actionOptions('继续上传')
        )
      } catch {
        return
      }
    }

    uploading.value = true
    cancelRequested.value = false
    uploadAbortController.value = new AbortController()
    let success = 0
    let failed = 0
    for (const row of ordered) {
      if (cancelRequested.value) break
      row.result = 'uploading'
      row.progress = 0
      row.message = ''
      currentFileName.value = row.filename
      try {
        await uploadSingleRow(row)
        row.result = 'success'
        success += 1
      } catch (err) {
        if (cancelRequested.value) {
          row.result = 'cancelled'
          row.message = '已取消'
        } else {
          row.result = 'failed'
          row.message = err?.message || '上传失败'
          failed += 1
        }
      }
    }
    if (cancelRequested.value) {
      ElMessage.info(`已取消，成功 ${success} 集`)
    } else if (failed > 0) {
      ElMessage.warning(`完成：成功 ${success} 集，失败 ${failed} 集`)
    } else {
      ElMessage.success(`已上传 ${success} 集`)
      uploadDialog.value = false
    }
    await load()
  } finally {
    starting.value = false
    uploading.value = false
    uploadAbortController.value = null
    currentFileName.value = ''
  }
}

function cancelUpload() {
  if (!uploading.value) {
    uploadDialog.value = false
    return
  }
  cancelRequested.value = true
  uploadAbortController.value?.abort()
}

async function uploadSingleRow(row) {
  const hash = await sha256File(row.file, (progress) => {
    row.progress = Math.round(progress * 0.3)
  })
  if (cancelRequested.value) throw new Error('已取消')

  const check = await checkUpload({ hash, file_size: row.file.size })
  if (check.exists) {
    throw new Error(describeExistingFile(check))
  }

  const chunkSize = 4 * 1024 * 1024
  const totalChunks = Math.ceil(row.file.size / chunkSize)
  const initResp = await uploadInit({
    filename: row.filename,
    file_size: row.file.size,
    chunk_size: chunkSize,
    total_chunks: totalChunks,
    hash,
    type: 'drama',
    title: String(row.title || '').trim() || `第${row.episodeNo}集`,
    drama_id: dramaId.value,
    episode_no: row.episodeNo
  })
  const sessionId = initResp.upload_session_id
  let finished = false
  try {
    for (let index = 0; index < totalChunks; index += 1) {
      if (cancelRequested.value) throw new Error('已取消')
      const start = index * chunkSize
      const chunk = row.file.slice(start, Math.min(start + chunkSize, row.file.size))
      await uploadChunk(sessionId, index, chunk, uploadAbortController.value?.signal)
      row.progress = 30 + Math.round(((index + 1) / totalChunks) * 70)
    }
    const completed = await uploadComplete(sessionId)
    finished = true
    return completed
  } finally {
    if (!finished) {
      try {
        await uploadAbort(sessionId)
      } catch {
        // 会话清理失败不覆盖主流程错误
      }
    }
  }
}

function describeExistingFile(check) {
  if (check?.video_type === 'drama' && check?.drama_title) {
    return `该文件已是《${check.drama_title}》第${check.episode_no}集`
  }
  const typeLabel = { short: '短视频', movie: '电影', av: 'AV', drama: '短剧集' }[check?.video_type]
  if (typeLabel) return `该文件已存在于视频库（${typeLabel}），短剧集不可重复使用`
  return '该文件已存在于视频库，短剧集不可重复使用'
}

async function renameEpisode(row) {
  try {
    const { value } = await ElMessageBox.prompt('修改单集标题', `第${row.episode_no}集`, {
      inputValue: row.title,
      inputValidator: (text) => (String(text || '').trim() ? true : '标题不能为空'),
      confirmButtonText: '保存',
      cancelButtonText: '取消'
    })
    await updateAdminDramaEpisode(dramaId.value, row.video_id, { title: String(value).trim() })
    ElMessage.success('标题已更新')
    await load()
  } catch (err) {
    if (err !== 'cancel' && err !== 'close') ElMessage.error(err?.message || '保存失败')
  }
}

async function retranscodeEpisode(row) {
  try {
    await retranscodeVideo(row.video_id)
    ElMessage.success('已提交重新转码')
    await load()
  } catch (err) {
    ElMessage.error(err?.message || '提交失败')
  }
}

async function removeEpisode(row) {
  try {
    await ElMessageBox.confirm(`确定删除第${row.episode_no}集？视频与文件会一并删除，不可恢复。`, '删除单集', actionOptions())
  } catch {
    return
  }
  try {
    await deleteAdminDramaEpisode(dramaId.value, row.video_id)
    ElMessage.success('已删除')
    await load()
  } catch (err) {
    ElMessage.error(err?.message || '删除失败')
  }
}

function pickReplaceFile(row) {
  if (operationBusy.value) return
  pendingReplaceEpisode.value = row
  replaceInput.value?.click()
}

async function onReplaceChange(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  const row = pendingReplaceEpisode.value
  pendingReplaceEpisode.value = null
  if (!file || !row) return
  if (operationBusy.value) {
    ElMessage.warning('已有上传任务进行中，请稍后再试')
    return
  }
  if (!isVideoFilename(file.name)) {
    ElMessage.warning('请选择视频文件')
    return
  }
  try {
    await ElMessageBox.confirm(
      `用「${file.name}」替换第${row.episode_no}集？旧视频和文件会被删除，无法恢复。`,
      '替换单集',
      actionOptions('确认替换')
    )
  } catch {
    return
  }
  const uploadRow = {
    file,
    filename: file.name,
    episodeNo: Number(row.episode_no),
    title: row.title || `第${row.episode_no}集`,
    result: 'uploading',
    progress: 0,
    message: ''
  }
  replaceJob.value = uploadRow
  uploading.value = true
  cancelRequested.value = false
  uploadAbortController.value = new AbortController()
  currentFileName.value = file.name
  try {
    await uploadSingleRow(uploadRow)
    ElMessage.success('已替换')
  } catch (err) {
    ElMessage.error(cancelRequested.value ? '已取消' : (err?.message || '替换失败'))
  } finally {
    replaceJob.value = null
    uploading.value = false
    uploadAbortController.value = null
    currentFileName.value = ''
    await load()
  }
}

async function compactEpisodes() {
  try {
    await ElMessageBox.confirm('按当前集号顺序重排为 1..N？集号会变化，观看顺序保持不变。', '重排集号', {
      type: 'warning',
      confirmButtonText: '重排',
      cancelButtonText: '取消'
    })
  } catch {
    return
  }
  compacting.value = true
  try {
    await compactAdminDramaEpisodes(dramaId.value)
    ElMessage.success('已重排')
    await load()
  } catch (err) {
    ElMessage.error(err?.message || '重排失败')
  } finally {
    compacting.value = false
  }
}

async function removeDrama() {
  if (!drama.value) return
  try {
    const { value } = await ElMessageBox.prompt(
      `删除后短剧、全部 ${episodes.value.length} 集和文件都会消失，不可恢复。请输入短剧标题「${drama.value?.title}」确认。`,
      '删除短剧',
      {
        ...actionOptions(),
        inputValidator: (text) => (String(text || '').trim() === drama.value?.title ? true : '标题不匹配')
      }
    )
    if (String(value).trim() !== drama.value?.title) return
  } catch {
    return
  }
  deleting.value = true
  try {
    await deleteAdminDrama(dramaId.value)
    savedForm.value = ''
    ElMessage.success('短剧已删除')
    router.push('/dramas')
  } catch (err) {
    ElMessage.error(err?.message || '删除失败')
  } finally {
    deleting.value = false
  }
}

function formatDuration(seconds) {
  const total = Number(seconds) || 0
  if (total <= 0) return '--'
  const minutes = Math.floor(total / 60)
  const rest = total % 60
  return minutes > 0 ? `${minutes}分${String(rest).padStart(2, '0')}秒` : `${rest}秒`
}

function formatSize(bytes) {
  const size = Number(bytes) || 0
  if (size <= 0) return '--'
  if (size >= 1024 * 1024 * 1024) return `${(size / 1024 / 1024 / 1024).toFixed(2)} GB`
  if (size >= 1024 * 1024) return `${(size / 1024 / 1024).toFixed(1)} MB`
  return `${(size / 1024).toFixed(0)} KB`
}

watch(dramaId, load)
onMounted(load)

const editInfo = ref(false)
</script>

<template>
  <Layout>
    <template #header-actions>
      <el-button :icon="Back" @click="router.push('/dramas')">返回短剧列表</el-button>
      <el-button :loading="loading" @click="load">刷新</el-button>
      <el-button type="danger" plain :loading="deleting" :disabled="!drama || loading || operationBusy" @click="removeDrama">删除短剧</el-button>
    </template>

    <div class="page-shell drama-detail-page" v-loading="loading && !loaded">
      <el-alert v-if="loadError" type="error" :closable="false" :title="loadError">
        <template #default>
          <el-button link type="primary" @click="load">重试</el-button>
        </template>
      </el-alert>

      <template v-if="drama">
        <div class="episode-workspace work-stack">
          <header class="work-bar">
            <div class="series-identity">
              <img v-if="drama.cover_url" :src="drama.cover_url" alt="" />
              <div>
                <h2>{{ drama.title }}</h2>
                <small>{{ drama.status === 'completed' ? '已完结' : '连载中' }} · 已有 {{ episodes.length }} 集</small>
                <el-tag v-if="dirty" type="warning">资料未保存</el-tag>
              </div>
            </div>
            <el-button :aria-expanded="editInfo" @click="editInfo = !editInfo">{{ editInfo ? '收起资料' : '编辑短剧资料' }}</el-button>
          </header>
          <div v-show="editInfo">
            <SectionCard>
              <template #title>短剧信息 <el-tag v-if="dirty" type="warning" role="status">未保存</el-tag></template>
              <div class="drama-info">
                <div class="drama-cover-panel">
                  <div class="drama-cover-box">
                    <img v-if="drama.cover_url" :src="drama.cover_url" :alt="`${drama.title} 封面`" />
                    <div v-else class="drama-cover-empty">暂无封面</div>
                  </div>
                  <el-button size="small" :loading="uploadingCover" @click="pickCover">上传封面</el-button>
                  <p class="drama-hint">建议竖版 3:4，支持 jpg/png/webp，最大 15 MB</p>
                </div>

                <el-form class="drama-form" :disabled="saving" label-width="64px">
                  <el-form-item label="标题" required>
                    <el-input v-model="form.title" maxlength="200" show-word-limit />
                  </el-form-item>
                  <el-form-item label="简介">
                    <el-input v-model="form.description" type="textarea" :rows="3" maxlength="2000" show-word-limit />
                  </el-form-item>
                  <div class="drama-form-row">
                    <el-form-item label="年份">
                      <el-input-number v-model="form.year" :min="1900" :max="2100" controls-position="right" />
                    </el-form-item>
                    <el-form-item label="地区">
                      <el-input v-model="form.region" maxlength="60" placeholder="例如 中国大陆" />
                    </el-form-item>
                    <el-form-item label="状态">
                      <el-select v-model="form.status" style="width: 120px">
                        <el-option label="连载中" value="ongoing" />
                        <el-option label="已完结" value="completed" />
                      </el-select>
                    </el-form-item>
                  </div>
                  <el-form-item label="标签">
                    <el-select
                      v-model="form.tags"
                      multiple
                      filterable
                      allow-create
                      default-first-option
                      :reserve-keyword="false"
                      placeholder="输入后回车创建标签"
                      style="width: 100%"
                    />
                  </el-form-item>
                  <el-form-item>
                    <el-button type="primary" :loading="saving" @click="saveMeta">保存信息</el-button>
                  </el-form-item>
                </el-form>
              </div>
            </SectionCard>
          </div>
        </div>

        <SectionCard>
          <template #title>短剧集（{{ episodes.length }} 集）</template>
          <template #actions>
            <div class="episode-actions">
              <el-button :disabled="operationBusy" @click="pickFiles">选择文件</el-button>
              <el-button :disabled="operationBusy" @click="pickFolder">选择文件夹</el-button>
              <el-button :loading="compacting" :disabled="episodes.length === 0 || operationBusy" @click="compactEpisodes">重排为 1..N</el-button>
            </div>
          </template>

          <EmptyState
            v-if="episodes.length === 0"
            title="还没有短剧集"
            description="选择多个视频或整个文件夹，系统会按文件名解析集号。"
          >
            <template #action>
              <el-button type="primary" @click="pickFiles">批量上传</el-button>
            </template>
          </EmptyState>
          <template v-else>
            <p v-if="replaceJob" class="drama-hint" role="status">
              正在替换第{{ replaceJob.episodeNo }}集：{{ replaceJob.progress }}%
            </p>
            <el-table :data="episodes" row-key="video_id" class="episode-table">
            <el-table-column label="集号" prop="episode_no" width="72" />
            <el-table-column label="缩略图" width="96">
              <template #default="{ row }">
                <img v-if="row.thumbnail_url" :src="row.thumbnail_url" class="episode-thumb" :alt="`第${row.episode_no}集缩略图`" />
                <div v-else class="episode-thumb episode-thumb-empty">--</div>
              </template>
            </el-table-column>
            <el-table-column label="标题" prop="title" min-width="160" show-overflow-tooltip />
            <el-table-column label="状态" width="100">
              <template #default="{ row }">
                <el-tag :type="episodeStatusTypes[row.status] || 'info'" size="small" effect="plain">
                  {{ episodeStatusLabels[row.status] || row.status }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="时长" width="96">
              <template #default="{ row }">{{ formatDuration(row.duration_seconds) }}</template>
            </el-table-column>
            <el-table-column label="大小" width="96">
              <template #default="{ row }">{{ formatSize(row.transcoded_file_size) }}</template>
            </el-table-column>
            <el-table-column label="添加时间" width="170">
              <template #default="{ row }">{{ formatAdminDateTime(row.created_at) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="260" fixed="right">
              <template #default="{ row }">
                <el-button link type="primary" :disabled="operationBusy" @click="renameEpisode(row)">改标题</el-button>
                <el-button link type="primary" :disabled="operationBusy" @click="pickReplaceFile(row)">替换</el-button>
                <el-button link type="primary" :disabled="operationBusy" @click="retranscodeEpisode(row)">重转码</el-button>
                <el-button link type="danger" :disabled="operationBusy" @click="removeEpisode(row)">删除</el-button>
              </template>
            </el-table-column>
            </el-table>
          </template>
        </SectionCard>
      </template>
    </div>

    <input ref="fileInput" type="file" accept="video/*" multiple hidden @change="onFilesChange" />
    <input ref="folderInput" type="file" accept="video/*" multiple webkitdirectory hidden @change="onFilesChange" />
    <input ref="coverInput" type="file" accept="image/jpeg,image/png,image/webp" hidden @change="onCoverChange" />
    <input ref="replaceInput" type="file" accept="video/*" hidden @change="onReplaceChange" />

    <el-dialog
      v-model="uploadDialog"
      title="批量上传短剧集"
      width="min(760px, calc(100vw - 32px))"
      :close-on-click-modal="false"
      :close-on-press-escape="!uploading"
      :show-close="!uploading"
    >
      <p class="drama-hint">
        共 {{ uploadRows.length }} 个文件；集号来自文件名，可在下方逐行修改。标红的行需要先修正。
      </p>
      <el-table :data="uploadRows" max-height="420" row-key="id">
        <el-table-column label="文件" prop="filename" min-width="200" show-overflow-tooltip />
        <el-table-column label="集号" width="120">
          <template #default="{ row }">
            <el-input-number
              v-model="row.episodeNo"
              :min="0"
              :max="9999"
              :step="1"
              step-strictly
              size="small"
              controls-position="right"
              :disabled="uploading"
              :aria-label="`${row.filename} 集号`"
              @change="recomputeRows"
            />
          </template>
        </el-table-column>
        <el-table-column label="标题" width="180">
          <template #default="{ row }">
            <el-input v-model="row.title" size="small" maxlength="200" :disabled="uploading" />
          </template>
        </el-table-column>
        <el-table-column label="状态" width="110">
          <template #default="{ row }">
            <el-tag
              size="small"
              effect="plain"
              :type="row.state === 'new' ? 'success' : row.state === 'replace' ? 'warning' : 'danger'"
            >
              {{ dramaRowStateLabels[row.state] || row.state }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="结果" width="150">
          <template #default="{ row }">
            <span v-if="row.result === 'uploading'" class="drama-hint">{{ row.progress }}%</span>
            <el-tag v-else-if="row.result === 'success'" type="success" size="small">成功</el-tag>
            <el-tag v-else-if="row.result === 'failed'" type="danger" size="small">失败</el-tag>
            <span v-else-if="row.result === 'cancelled'" class="drama-hint">已取消</span>
            <span v-else class="drama-hint">等待</span>
            <div v-if="row.message" class="drama-hint">{{ row.message }}</div>
          </template>
        </el-table-column>
        <el-table-column v-if="!uploading" label="" width="60">
          <template #default="{ $index }">
            <el-button link type="danger" @click="removeUploadRow($index)">移除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <p v-if="replaceCount > 0" class="drama-hint drama-warning">
        其中 {{ replaceCount }} 集将替换已有内容，提交前会再次确认。
      </p>
      <p v-if="currentFileName" class="drama-hint" role="status">正在上传：{{ currentFileName }}</p>
      <template #footer>
        <el-button @click="cancelUpload">{{ uploading ? '取消上传' : '关闭' }}</el-button>
        <el-button type="primary" :loading="uploading" :disabled="uploadBlocked" @click="startUpload">
          开始上传
        </el-button>
      </template>
    </el-dialog>
  </Layout>
</template>

<style scoped>
.drama-detail-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.drama-info {
  display: flex;
  gap: 28px;
  align-items: flex-start;
}

.drama-cover-panel {
  display: flex;
  flex: 0 0 160px;
  flex-direction: column;
  align-items: center;
  gap: 8px;
}

.drama-cover-box {
  width: 160px;
  height: 213px;
  overflow: hidden;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 8px;
  background: var(--el-fill-color-light);
}

.drama-cover-box img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.drama-cover-empty {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 100%;
  color: var(--el-text-color-secondary);
  font-size: 13px;
}

.drama-form {
  flex: 1;
  min-width: 0;
}

.drama-form-row {
  display: flex;
  gap: 16px;
  flex-wrap: wrap;
}

.episode-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.episode-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.episode-thumb {
  width: 64px;
  height: 42px;
  border-radius: 4px;
  object-fit: cover;
}

.episode-thumb-empty {
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--el-text-color-secondary);
  background: var(--el-fill-color-light);
}

.drama-hint {
  margin: 4px 0 0;
  color: var(--el-text-color-secondary);
  font-size: 12px;
}

.drama-warning {
  color: var(--el-color-warning);
}

@media (max-width: 768px) {
  .drama-info {
    flex-direction: column;
  }

  .episode-header {
    align-items: flex-start;
    flex-direction: column;
  }
}

.series-identity { display:flex; align-items:center; gap:14px; min-width:0; overflow-wrap:anywhere; }
.series-identity img { width:60px; height:80px; object-fit:cover; border-radius:6px; }
.series-identity h2 { margin-bottom:6px; }
.episode-workspace .el-tag { margin-left:6px; }
</style>
