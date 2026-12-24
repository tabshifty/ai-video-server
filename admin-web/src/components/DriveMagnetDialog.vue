<script setup>
import { computed, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { getAdminActors, getAdminVideoTags } from '../api/admin'
import request from '../api/request'
import CloudFolderPicker from './CloudFolderPicker.vue'
import { magnetModes, parseMagnets } from './magnetBatch'

const emit = defineEmits(['batch'])
const visible = ref(false)
const text = ref('')
const target = ref(null)
const remember = ref(false)
const receipt = ref(null)
const saving = ref(false)
const error = ref('')
const folderKey = 'admin.magnet.folder'
const plan = computed(() => parseMagnets(text.value))
const form = reactive({})
const actors = ref([])
const tags = ref([])
const hints = {
  only: '只保存到 115，稍后可在批次里手动关联。',
  smart: '逐条判断。只有一个有效视频时自动关联，多个视频时等待你选片。',
  all: '逐个关联全部有效视频，每个视频独立入库。'
}

function open() {
  text.value = ''
  target.value = null
  try {
    const saved = JSON.parse(localStorage.getItem(folderKey))
    if (saved?.id && saved.account && saved.path) target.value = saved
  } catch { /* 未保存偏好时使用默认目录 */ }
  remember.value = !!target.value
  receipt.value = null
  Object.assign(form, { mode: 'smart', type: 'movie', site: 'japanese', scrape: true, actors: [], tags: [] })
  error.value = ''
  visible.value = true
}
defineExpose({ open })

async function lookup(kind, q) {
  if (kind === 'actors') {
    const data = await getAdminActors({ q, active: 1, page: 1, page_size: 20 }).catch(() => null)
    actors.value = (data?.items || []).map(a => a.name).filter(Boolean)
  } else {
    const data = await getAdminVideoTags({ q, limit: 20 }).catch(() => null)
    tags.value = (data?.items || []).map(t => t.tag).filter(Boolean)
  }
}

async function submit() {
  if (saving.value || plan.value.overflow || !plan.value.links.length) return
  saving.value = true
  error.value = ''
  try {
    const data = await request.post('/admin/cloud-drive/magnet-batches', {
      links: plan.value.links.map(link => ({ link })),
      target: target.value || undefined,
      magnet_mode: form.mode,
      video_type: form.type,
      site_category: form.type === 'av' ? form.site : '',
      tags: form.tags,
      actor_names: form.actors,
      av_scrape: form.type === 'av' && form.scrape,
      skip_movie_scrape: form.type === 'movie' && !form.scrape
    }, { timeout: 90000 })
    receipt.value = data
    if (data.batch) {
      try {
        if (remember.value && target.value) localStorage.setItem(folderKey, JSON.stringify(target.value))
        else localStorage.removeItem(folderKey)
      } catch { ElMessage.warning('已提交，浏览器未能保存目录偏好') }
    }
  } catch (e) {
    error.value = e.message
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-dialog v-model="visible" title="磁力链下载到 115" width="min(620px, 94vw)" top="5vh" append-to-body destroy-on-close
    :close-on-click-modal="false" :show-close="!saving" :close-on-press-escape="!saving">
    <div v-if="!receipt" class="magnet-body" :inert="saving">
      <el-input v-model="text" type="textarea" :rows="4" aria-label="磁力链"
        placeholder="粘贴磁力链或含链接的文本，自动提取并去重，每批最多 50 条" />
      <div role="status" class="counts">
        <strong>可提交 {{ plan.links.length }} 条</strong>
        <span>重复 {{ plan.duplicates }} 条 · 无效 {{ plan.invalid }} 条</span>
      </div>
      <el-alert v-if="plan.overflow" type="warning" :closable="false" title="超过 50 条，请拆分为多个批次。" />
      <el-alert v-else-if="text.trim() && !plan.links.length" type="warning" :closable="false" title="未识别到含有效 BTIH 的磁力链。" />
      <div class="magnet-folder">
        <span>保存目录：{{ target?.path || '115 默认目录' }}</span>
        <CloudFolderPicker @select="target = $event" />
        <el-button v-if="target" link @click="target = null">恢复默认目录</el-button>
      </div>
      <el-checkbox v-if="target" v-model="remember">在此浏览器记住保存目录</el-checkbox>
      <p><template v-if="!target">可在「选择文件夹」中新建目录。</template>仅下载到 115，可能消耗云下载配额。</p>
      <el-radio-group v-model="form.mode" aria-label="入库方式">
        <el-radio-button v-for="(name, value) in magnetModes" :key="value" :value="value">{{ name }}</el-radio-button>
      </el-radio-group>
      <p>{{ hints[form.mode] }}疑似附片默认不选，已关联和重复内容跳过。</p>
      <el-form label-width="78px">
        <el-form-item :label="form.mode === 'only' ? '手动预设' : '视频类型'">
          <el-radio-group v-model="form.type">
            <el-radio-button value="movie">电影</el-radio-button>
            <el-radio-button value="av">AV</el-radio-button>
          </el-radio-group>
          <el-checkbox v-model="form.scrape" class="scrape">入库后自动刮削</el-checkbox>
        </el-form-item>
        <el-form-item v-if="form.type === 'av'" label="AV 地区">
          <el-radio-group v-model="form.site">
            <el-radio-button value="japanese">日本</el-radio-button>
            <el-radio-button value="western">欧美</el-radio-button>
            <el-radio-button value="fc2">FC2</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-for="kind in ['actors', 'tags']" :key="kind" :label="kind === 'actors' ? '关联演员' : '标签'">
          <el-select v-model="form[kind]" multiple allow-create filterable remote default-first-option
            :remote-method="q => lookup(kind, q)" placeholder="可选，搜索或输入后回车">
            <el-option v-for="item in (kind === 'actors' ? actors : tags)" :key="item" :value="item" />
          </el-select>
        </el-form-item>
      </el-form>
      <el-alert v-if="error" type="warning" :closable="false" :title="error" />
    </div>
    <div v-else class="magnet-body">
      <strong>已新增 {{ receipt.summary.submitted }} 条下载 · 跳过 {{ receipt.summary.duplicate }} 条重复任务</strong>
      <p v-if="receipt.summary.invalid || receipt.summary.failed">无效 {{ receipt.summary.invalid }} 条 · 提交失败 {{ receipt.summary.failed }} 条</p>
      <p v-if="receipt.batch">提交目录：{{ target?.path || '115 默认目录' }} · {{ magnetModes[form.mode] }}</p>
      <p v-if="receipt.summary.duplicate">已有任务保留原目录及入库方式。</p>
      <p v-if="receipt.batch">关闭后，仍可在「115 云下载」里查看批次、选择视频或重试。</p>
      <div class="issues">
        <template v-for="(item, i) in receipt.items" :key="i">
          <div v-if="item.message">第 {{ i+1 }} 条{{ item.task_id ? '（任务 #' + item.task_id + '）' : '' }} · {{ item.message }}</div>
        </template>
      </div>
    </div>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">关闭</el-button>
      <el-button v-if="!receipt" type="primary" :loading="saving" :disabled="!plan.links.length || plan.overflow" @click="submit">
        提交 {{ plan.links.length }} 条下载
      </el-button>
      <template v-else>
        <el-button v-if="receipt.summary.failed || receipt.summary.invalid" @click="receipt = null">返回修改</el-button>
        <el-button v-if="receipt.batch" type="primary" @click="visible = false; emit('batch', receipt.batch.id)">查看批次与选片</el-button>
        <el-button v-else type="primary" @click="visible = false; $router.push('/cloud-downloads')">查看云下载任务</el-button>
      </template>
    </template>
  </el-dialog>
</template>

<style scoped>
.magnet-body { display: grid; gap: var(--space-3); overflow-wrap: anywhere; }
.counts, .magnet-folder { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
.counts { justify-content: space-between; }
.magnet-folder > span { flex: 1 1 12rem; min-width: 0; }
.scrape { margin-left: var(--space-3); }
.magnet-body p, .counts span { margin: 0; color: var(--text-secondary); line-height: 1.6; }
.issues { max-height: 28vh; overflow: auto; line-height: 1.9; }
.magnet-body .el-form-item:last-child { margin-bottom: 0; }
</style>
