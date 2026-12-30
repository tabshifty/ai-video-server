<script setup>
import { computed, ref, onUnmounted, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh, FolderOpened, Plus } from '@element-plus/icons-vue'
import CloudPicker from '../components/CloudPicker.vue'
import CloudFolderPicker from '../components/CloudFolderPicker.vue'
import CloudPathText from '../components/CloudPathText.vue'
import CloudPlayer from '../components/CloudPlayer.vue'
import TvBatchReplace from '../components/TvBatchReplace.vue'
import TvWatchInterval from '../components/TvWatchInterval.vue'
import TvImportPanel from './TvImportPanel.vue'
import { formatWatchInterval, watchState } from './tvWatchInterval'
import { changeSeason, clash, proposeNumbers, summarize } from './tvBatch'
import { listAdminTvSeries, createAdminTvSeries, getAdminTvSeries } from '../api/admin'
import { searchTvMetadata, scrapeTvMetadata } from '../api/tvMetadata'
import request from '../api/request'

const emit = defineEmits(['changed'])
const api = '/admin/tv/batches'
const visible = ref(false), busy = ref(false), error = ref(''), picker = ref(), preview = ref('')
const batches = ref([]), shows = ref([]), data = ref(), origin = ref({})
const active = ref(''), season = ref(0), filter = ref('all'), multi = ref(false), page = ref(1)
const replacing = ref(false), replacePanel = ref()
const replacedEpisodes = ref(new Set())
const target = ref(), search = ref(''), year = ref(0), tmdb = ref(''), matches = ref([])
const rule = ref({season:0,offset:0}), edit = ref(), changes = ref([]), adjust = ref(false)
const mode = ref('offset'), newSeason = ref(1), value = ref(0), remember = ref(false)
const url = computed(() => api+'/'+data.value?.id)
const groups = computed(() => data.value?.groups || [])
const groupLabels = computed(() => groups.value.map(g => {
  const parts = g.directory ? g.name.split(' / ') : [g.name]
  return { ...g, label: parts.at(-1), parent: parts.at(-2) }
}))
const groupMap = computed(() => Object.fromEntries(groups.value.map(g=>[g.id,g])))
const group = computed(() => groupMap.value[active.value])
const tracking = computed(() => group.value && watchState(group.value))
const groupTitle = computed(() => shows.value.find(s=>s.id===group.value?.series_id)?.title || group.value?.name)
function watchLabel(g) {
  if (!g.directory) return ''
  const state = watchState(g)
  if (state === 'ended') return ' · 全剧已完结'
  if (state !== 'active' && state !== 'inherited') return ''
  return ' · 追更中 · 每 ' + formatWatchInterval(g.watch_interval_minutes)
}
function refreshInterval() {
  refresh()
  emit('changed')
}
const groupRows = computed(() => (data.value?.rows || []).filter(r => !active.value || r.group_id === active.value))
const seasons = computed(() => [...new Set(groupRows.value.map(r=>r.season).filter(Boolean))].sort((a,b)=>a-b))
const summary = computed(() => summarize(groupRows.value,groupMap.value))
const ready = r => r.selected && !r.ignored && !r.published && !r.conflict
const readyRows = computed(() => data.value?.rows.filter(ready) || [])
const rows = computed(() => groupRows.value.filter(r => (!season.value || season.value===r.season) && (
  filter.value==='all' || filter.value==='abnormal' && (r.ignored || r.failure || r.conflict) ||
  filter.value==='ignored' && r.ignored || filter.value==='unknown' && !r.number && !r.ignored ||
  filter.value==='conflict' && (r.occupied || r.conflict==='同集多个候选') && !r.published && !r.ignored ||
  filter.value==='failed' && r.failure || filter.value==='pending' && !r.published && !r.ignored
)))
const chunk = computed(() => rows.value.slice((page.value-1)*40,page.value*40))
const states = computed(() => {
  const totals = {}
  for (const row of data.value?.rows || []) {
    const stat = totals[row.group_id] ||= {total:0, pending:0, seasons:new Set(), replacements:new Set()}
    if (!row.ignored) {
      stat.total++
      if (row.season) stat.seasons.add(row.season)
      if (row.replace_target) stat.replacements.add(row.replace_target.episode_id)
      if (!row.published) stat.pending++
    }
  }
  return totals
})
const picked = computed(() => rows.value.filter(r=>r.selected && !r.published && !r.ignored))
const pendingGroup = computed(() => groupRows.value.filter(r=>!r.published && !r.ignored))
const marked = computed(() => pendingGroup.value.filter(r=>r.selected).length)
const sources = {drive:'网盘',share:'分享',magnet:'磁力'}
let version = 0, timer, adjustmentVersion
watch([season, filter],()=>page.value=1)
watch(active,()=>{page.value=1;season.value=0;filter.value='all';syncGroup()})
function syncGroup() {
  const g=group.value
  target.value=g?.series_id || ''
  rule.value={season:g?.season||0,offset:g?.offset||0}
  newSeason.value=g?.season || seasons.value[0] || 1
  search.value=g?.suggestion || ''
  year.value=g?.year || ''
  matches.value=[]
  tmdb.value=''
}
function reset(){
  clearTimeout(timer)
  version++
  preview.value=''
  busy.value=false
}
onUnmounted(reset)
function message(e){return e?.response?.data?.msg || e?.message || '操作未完成，请刷新后重试'}
async function run(fn){
  if (busy.value) return
  const stamp=++version
  busy.value=true
  error.value=''
  clearTimeout(timer)
  try {await fn()}
  catch(e){if (stamp===version && e!=='cancel' && e!=='close') error.value=message(e)}
  finally{if(stamp===version){busy.value=false;poll()}}
}
function poll(){
  clearTimeout(timer)
  if (!visible.value || !groups.value.some(g=>g.busy)) return
  timer=setTimeout(()=>{ if (!busy.value && !adjust.value && !edit.value) refresh(); else poll() },2500)
}
async function read(id=data.value?.id, select=false){
  const v=version
  if(!id)return
  const result=await request.get(api+'/'+id)
  if(!visible.value || v!==version)return
  data.value=result
  if(select || (active.value&&!group.value)) {
    active.value=result.groups.find(g=>!g.root)?.id || result.groups[0]?.id || ''
    syncGroup()
  }
  page.value=Math.min(page.value,Math.max(1,Math.ceil(rows.value.length/40)))
}
async function lists(){
  const [a,b]=await Promise.all([request.get(api),listAdminTvSeries()])
  batches.value=a.items||[]
  shows.value=b.items||[]
}
function refresh(){return run(()=>read())}
async function start(withSeries=true){
  const {id}=await request.post(api,withSeries?origin.value:{})
  await lists()
  await read(id,true)
}
function open(id,s){
  origin.value=id?{series_id:id,season:s||0}:{}
  visible.value=true
  data.value=null
  active.value=''
  multi.value=false
  replacing.value=false
  replacedEpisodes.value.clear()
  run(async()=>{
    await lists()
    const recent=batches.value.find(b=>id?b.series_id===id:!b.series_id)
    if(recent)await read(recent.id,true)
    else await start()
  })
}
defineExpose({open})
function append(body){return run(async()=>{
  const {group_id} = await request.post(url.value+'/append',body)
  await read()
  if(replacing.value && groupMap.value[group_id])active.value=group_id
  else if(groups.value.length===1)active.value=groups.value[0].id
})}
function folder(f){append({account:f.account,directory:f.id,name:f.path,root:multi.value})}
function files(items){append({tokens:items.map(f=>f.token)})}
async function persist(changed=[],decisions=[],revision=data.value.revision){
  await request.put(url.value,{rows:changed,groups:decisions,revision})
  await read()
}
function patch(r,fields){return run(()=>persist([{...r,...fields}]))}
function selectRows(items,selected){
  const changed=items.filter(r=>!r.published&&!r.ignored&&selected!==r.selected)
  if(changed.length)run(()=>persist(changed.map(r=>({...r,selected}))))
}
function choose(row){
  run(()=>persist(data.value.rows.filter(r=>!r.published&&!r.ignored&&clash(r,row,groupMap.value)).map(r=>({...r,selected:r.id===row.id}))))
}
function saveEdit(){
  run(async()=>{
    const r=edit.value
    if(!r.number||!r.season)throw new Error('请输入有效的季号和集号')
    await persist([{...r,selected:true,ignored:false}],[],r.revision)
    edit.value=null
  })
}
function control(g,action){
  run(async()=>{
    await request.post(url.value+'/scan',{id:g.id,revision:data.value.revision,action})
    await read()
  })
}
function publish(items){
  run(async()=>{
    const revision=data.value.revision
    const ids=items.map(r=>r.id)
    await ElMessageBox.confirm('将关联 '+ids.length+' 个文件，跳过冲突和未勾选项。原片留在 115 网盘。','确认发布分集',{confirmButtonText:'确认关联',cancelButtonText:'返回核对'})
    const {added}=await request.post(url.value+'/publish',{revision,ids},{timeout:0})
    await read()
    emit('changed')
    if(added===ids.length)ElMessage.success('已关联 '+added+' 集')
    else ElMessage.warning('已关联 '+added+' 集，其余文件请检查冲突和失败原因')
  })
}
function replaceSelected(){
  const {label, items} = replacePanel.value
  if(!items.length)return
  const revision=data.value.revision
  run(async()=>{
    await ElMessageBox.confirm(
      label+'，将更换选中的 '+items.length+' 集。保留观看进度、剧集资料和 115 原文件。核验失败的分集保留当前来源。',
      '确认批量换源',{type:'warning',confirmButtonText:'确认换源',cancelButtonText:'返回核对'}
    )
    const {replaced}=await request.post(url.value+'/replace',{revision,items},{timeout:0})
    emit('changed')
    if(replaced===items.length)ElMessage.success('已换源 '+replaced+' 集')
    else ElMessage.warning('已换源 '+replaced+' 集，另有 '+(items.length-replaced)+' 集未更换，请核对后重试')
    await read()
    const published = new Set(data.value.rows.filter(r=>r.published).map(r=>r.id))
    for (const item of items) {
      if (published.has(item.id)) replacedEpisodes.value.add(item.episode_id)
    }
  })
}
function assign(series_id){
  if(!series_id)throw new Error('请先选择已有剧，或按当前剧名建剧')
  const g={...group.value,series_id,...rule.value}
  const changed=groupRows.value.filter(r=>!r.published&&!r.ignored&&!r.manual&&!r.number&&g.season).map(r=>changeSeason(r,g.season)).filter(r=>r.number)
  return persist(changed,[g])
}
function find(){
  run(async()=>{
    matches.value=(await searchTvMetadata(tmdb.value?{tmdb_id:tmdb.value}:{title:search.value,year:year.value||0})).items || []
    if(!matches.value.length) ElMessage.info('未找到候选，可调整关键词或手工建剧')
  })
}
function create(candidate){
  run(async()=>{
    const id=Array.from(crypto.getRandomValues(new Uint8Array(16)), n=>n.toString(16).padStart(2,'0')).join('')
    const title=candidate?.title || search.value.trim()
    if(!title)throw new Error('请填写剧名')
    const show=candidate?.series_id ? {id:candidate.series_id} : await createAdminTvSeries({id,title,year:candidate?.year || year.value || 0})
    if(candidate&&!candidate.series_id){
      const detail=await getAdminTvSeries(show.id)
      try{
        const result=await scrapeTvMetadata(show.id,{tmdb_id:candidate.tmdb_id,revision:detail.revision})
        if(result.warnings?.length)ElMessage.warning(result.warnings.join('，'))
      }catch(e){ElMessage.warning('已保留手工资料，'+message(e))}
    }
    await lists()
    emit('changed')
    target.value=show.id
    await assign(show.id)
    syncGroup()
  })
}
function split(){
  run(async()=>{
    const {value:name}=await ElMessageBox.prompt('移出当前筛选范围内的 '+picked.value.length+' 个已选文件，原有分集保持不变。','拆成新组',{inputPlaceholder:'分组名称',inputPattern:/\S+/,inputErrorMessage:'请输入分组名称',confirmButtonText:'拆分',cancelButtonText:'取消'})
    const first=picked.value[0].id
    await request.put(url.value,{split:name,rows:picked.value,revision:data.value.revision})
    await read()
    active.value=data.value.rows.find(r=>r.id===first)?.group_id || ''
  })
}
function proposal(){
  try{
    changes.value=proposeNumbers(rows.value,newSeason.value,mode.value,value.value).map(r=>({...r,before:data.value.rows.find(p=>p.id===r.id)}))
    adjustmentVersion=data.value.revision
    adjust.value=true
  }catch(e){ElMessage.warning(e.message)}
}
function apply(){
  run(async()=>{
    const rules=remember.value&&group.value&&mode.value==='offset'?[{...group.value,season:newSeason.value,offset:group.value.offset+value.value}]:[]
    await persist(changes.value,rules,adjustmentVersion)
    adjust.value=false
    remember.value=false
    syncGroup()
  })
}
</script>

<template>
  <el-dialog v-model="visible" title="配集预览" width="min(1320px, 97vw)" top="3vh" class="tv-batches" destroy-on-close :close-on-click-modal="false" :show-close="!busy" :close-on-press-escape="!busy" @closed="reset">
    <div class="toolbar">
      <el-radio-group v-model="replacing" :disabled="busy" aria-label="配集操作">
        <el-radio-button :value="false">普通配集</el-radio-button>
        <el-radio-button :value="true">批量换源</el-radio-button>
      </el-radio-group>
      <el-select :model-value="data?.id" placeholder="恢复配集批次" style="width:265px" :disabled="busy" @change="id=>run(()=>read(id,true))">
        <el-option v-for="b in batches" :key="b.id" :value="b.id" :label="b.name+' · '+new Date(b.updated_at).toLocaleString('zh-CN')" />
      </el-select>
      <el-button :icon="Plus" :disabled="busy" @click="run(()=>start())">新建批次</el-button>
      <el-button v-if="origin.series_id" :disabled="busy" @click="run(()=>start(false))">新建多剧批次</el-button>
      <el-button :icon="Refresh" :loading="busy" @click="refresh">刷新</el-button>
    </div>
    <el-alert v-if="error" :title="error" type="error" @close="error=''" />
    <template v-if="data">
      <el-alert v-if="replacing && origin.series_id && origin.series_id === data.series_id && data.season && origin.season !== data.season"
        type="warning" :closable="false" :title="'本批次默认按第 ' + data.season + ' 季识别。要沿用刚选的第 ' + origin.season + ' 季，请先新建批次。'" />
      <div class="toolbar sources" :class="{locked:busy}">
        <el-button :icon="FolderOpened" @click="picker.open()">补选网盘文件</el-button>
        <el-switch v-model="multi" active-text="多剧总目录" inactive-text="单剧" />
        <CloudFolderPicker dialog-title="选择 115 配集目录" @select="folder" />
        <TvImportPanel :key="data.id" :batch-id="data.id" @changed="refresh" />
      </div>
      <div class="content">
        <aside>
          <button type="button" :disabled="busy" :class="{current:!active}" @click="active=''">全部分组 · {{ groups.length }}</button>
          <button v-for="g in groupLabels" :key="g.id" type="button" :title="g.name" :disabled="busy" :aria-pressed="g.id===active" :class="{current:g.id===active}" @click="active=g.id">
            <small v-if="g.parent" class="parent">{{ g.parent }}</small>
            <strong>{{ g.label }}</strong>
            <small v-if="states[g.id]">{{ states[g.id].seasons.size }} 季 · {{ states[g.id].total }} 个文件 · {{ replacing ? '可换 ' + states[g.id].replacements.size + ' 集' : '待办 ' + states[g.id].pending }}</small>
            <small>{{ g.busy ? '扫描中 · 已读 '+g.scanned : g.problem ? '扫描失败' : g.root ? '总目录' : !g.series_id ? '待确认剧名' : shows.find(s=>s.id===g.series_id)?.title }}{{ watchLabel(g) }}</small>
          </button>
        </aside>
        <section :class="{locked:busy}">
          <div v-if="group?.directory" class="toolbar scan">
            <CloudPathText :key="group.id" :path="group.name" />
            <span v-if="group.last_scan">{{ new Date(group.last_scan).toLocaleString('zh-CN') }} · 新增 {{ group.added }} 集</span>
            <span v-if="group.busy">扫描与复核中，已读 {{ group.scanned }} 项</span>
            <el-button size="small" :disabled="group.busy" @click="control(group,'scan')">立即重扫</el-button>
            <small v-if="tracking==='ended'">全剧已完结，已停止自动追更。重扫后可手动关联。</small>
            <template v-else>
              <TvWatchInterval v-if="!group.root && group.series_id" :key="group.series_id" small
                :series-id="group.series_id" :title="groupTitle" :revision="group.series_revision"
                :minutes="group.watch_interval_minutes" :disabled="busy" @refresh="refreshInterval" />
              <small v-if="tracking==='inherited'">跟随总目录追更</small>
              <el-button v-if="tracking==='active' || tracking==='inherited'" size="small" @click="control(group,'pause')">暂停追更</el-button>
              <el-button v-else size="small" :disabled="tracking==='unconfirmed'" @click="control(group,'watch')">开启追更</el-button>
              <el-button v-if="tracking==='active'" size="small" @click="control(group,'remove')">移除监控</el-button>
              <el-button v-if="tracking==='inherited'" size="small" @click="control(group,'watch')">独立追更</el-button>
            </template>
          </div>
          <el-alert v-if="group?.problem" :title="group.problem" type="warning" :closable="false" />
          <p v-if="group?.root">开启后每 30 分钟检查新目录。已确认的剧按各自间隔追更，已完结的剧会跳过。新剧保留在待办中，请在左侧分组确认归属。</p>
          <template v-if="group&&!group.root&&(!replacing||!group.series_id)">
            <div class="toolbar">
              <el-select v-model="target" filterable style="width:220px" placeholder="并入已有电视剧">
                <el-option v-for="s in shows" :key="s.id" :value="s.id" :label="s.title+' '+(s.year||'')" />
              </el-select>
              <span>默认季</span><el-input-number v-model="rule.season" :min="0" :max="999" :precision="0" :controls="false" class="num" />
              <el-button type="primary" :disabled="!target || group.busy" @click="run(()=>assign(target))">确认归属</el-button>
              <small>0 表示按目录或文件判断</small>
            </div>
            <div v-if="!replacing" class="toolbar">
              <el-input v-model="search" style="width:170px" placeholder="剧名" maxlength="150" />
              <el-input v-model.number="year" style="width:75px" placeholder="年份" />
              <el-input v-model="tmdb" style="width:125px" placeholder="TMDB 编号" />
              <el-button @click="find">查找资料</el-button>
              <el-button :disabled="!search.trim() || group.busy" @click="create()">手工建剧并关联</el-button>
            </div>
            <div v-if="!replacing && matches.length" class="choices">
              <button v-for="m in matches" :key="m.tmdb_id" type="button" @click="create(m)">
                <img v-if="m.poster" :src="m.poster" alt="" />
                <span>{{ m.title }} · {{ m.year }}<small>{{ m.original_title }}</small>{{ m.series_id?'关联已有剧':'确认并刮削' }}</span>
              </button>
            </div>
          </template>
          <TvBatchReplace v-if="replacing" ref="replacePanel" :key="data.id + '/' + active + '/' + data.revision"
            :base="url" :rows="groupRows" :groups="groupMap" :shows="shows" :busy="busy" :replaced="replacedEpisodes"
            :preferred-season="origin.season || data.season" :scanning="group ? group.busy : groups.some(g=>g.busy)"
            @preview="path=>preview=path" @ordinary="replacing=false" />
          <template v-else>
          <div class="toolbar">
            <el-checkbox v-if="group && pendingGroup.length" :model-value="marked===pendingGroup.length" :indeterminate="marked>0 && marked<pendingGroup.length" @change="value=>selectRows(pendingGroup,value)">整组（{{ marked }}/{{ pendingGroup.length }}）</el-checkbox>
            <el-select v-model="season" style="width:110px">
              <el-option label="全部季" :value="0" /><el-option v-for="s in seasons" :key="s" :label="'第 '+s+' 季'" :value="s" />
            </el-select>
            <el-select v-model="filter" style="width:125px">
              <el-option v-for="(label,key) in {all:'全部文件',pending:'待处理',abnormal:'仅看异常',conflict:'冲突',unknown:'未识别',ignored:'已忽略',failed:'确认失败'}" :label="label" :key="key" :value="key"/>
            </el-select>
            <small>冲突 {{ summary.conflicts }} 集 · 未识别 {{ summary.unknown }} 个 · 忽略 {{ summary.ignored }} 个</small>
            <el-popover trigger="click" width="280" :content="summary.gaps.join('、') || '当前分组没有缺号'">
              <template #reference><el-button link type="primary">本批缺号 {{ summary.missing }} 集</el-button></template>
            </el-popover>
          </div>
          <div v-if="rows.length" class="toolbar adjust">
            <el-button link type="primary" @click="selectRows(rows,true)">跨页全选</el-button>
            <el-button link @click="selectRows(rows,false)">取消勾选</el-button>
            <el-button size="small" :disabled="!picked.length" @click="split">拆分</el-button>
            <span>第</span><el-input-number v-model="newSeason" class="num" :min="1" :max="999" :controls="false" /><span>季</span>
            <el-select v-model="mode" style="width:122px" @change="value=mode==='sequence'?1:0">
              <el-option label="集号偏移" value="offset"/><el-option label="自然排序起点" value="sequence"/>
            </el-select>
            <el-input-number v-model="value" class="num" :min="mode==='offset'?-9999:1" :max="9999" :precision="0" :controls="false" />
            <el-button size="small" :disabled="!picked.length" @click="proposal">预览改号（{{ picked.length }}）</el-button>
          </div>
          <div class="files">
            <article v-for="r in chunk" :key="r.id" :class="{selected:r.selected&&!r.ignored&&!r.published}">
              <el-checkbox :id="'batch-file-'+r.id" :model-value="r.selected&&!r.ignored" :disabled="r.published||r.ignored" :aria-label="'选择 '+r.name" @change="selected=>patch(r,{selected})" />
              <div class="filename">
                <label :for="'batch-file-'+r.id">{{ r.name }}</label>
                <div class="location">
                  <span>{{ sources[r.source] }}</span>
                  <CloudPathText v-if="r.path" :path="r.path" />
                  <span v-else>单文件</span>
                </div>
                <small v-if="r.subtitle_names?.length">候选字幕 · {{ r.subtitle_names.join('、') }}</small>
              </div>
              <div class="result">
                <strong>{{ r.season && r.number ? '第 '+r.season+' 季 · 第 '+r.number+' 集' : '待指定' }}</strong> {{ r.title }}
                <small>
                  <span :class="{warn:!r.published&&!r.ignored&&(r.conflict||r.failure)}">{{ r.published?'已关联':r.ignored?'已忽略':r.failure||r.conflict||(r.selected?'可确认':'未勾选') }}</span>
                  <span v-if="r.manual || r.reason"> · {{ r.manual?'人工调整':r.reason }}</span>
                </small>
              </div>
              <div class="ops">
                <el-button link type="primary" @click="preview=url+'/preview/'+r.id+'/index.m3u8'">预览</el-button>
                <template v-if="!r.published">
                  <el-button v-if="r.conflict==='同集多个候选'" link type="primary" @click="choose(r)">选这版</el-button>
                  <el-button v-if="r.failure&&ready(r)" link type="primary" @click="publish([r])">重试</el-button>
                  <el-button v-if="!r.ignored" link @click="edit={...r,revision:data.revision}">改配</el-button>
                  <el-button link @click="patch(r,{ignored:!r.ignored})">{{ r.ignored?'恢复':'忽略' }}</el-button>
                </template>
              </div>
            </article>
            <el-empty v-if="!rows.length" :image-size="60" :description="data.rows.length?'当前范围没有候选':'选择文件或目录，或追加分享和磁力下载'" />
          </div>
          <el-pagination v-if="rows.length>40" v-model:current-page="page" layout="prev, pager, next, total" :pager-count="5" :page-size="40" :total="rows.length" small />
          </template>
        </section>
      </div>
    </template>
    <template #footer>
      <div class="footer">
        <small v-if="replacing">当前范围跨页勾选，保留进度和网盘原件。</small>
        <small v-else>勾选与改配自动保存。确认范围包含其他分组和页面。</small>
        <div><el-button :disabled="busy" @click="visible=false">{{ replacing ? '关闭' : '稍后继续' }}</el-button>
        <el-button v-if="replacing" type="primary" :loading="busy" :disabled="!replacePanel?.items.length" @click="replaceSelected">更换来源（{{ replacePanel?.items.length || 0 }} 集）</el-button>
        <el-button v-else type="primary" :loading="busy" :disabled="!readyRows.length" @click="publish(readyRows)">确认选中项（{{ readyRows.length }}）</el-button></div>
      </div>
    </template>
    <CloudPicker ref="picker" selection-only @selected="files" />
    <CloudPlayer v-if="preview" :key="preview" :path="preview" @close="preview=''" />
    <el-dialog :model-value="!!edit" title="改配分集" width="min(460px,95vw)" append-to-body @close="edit=null">
      <el-form v-if="edit" label-position="top">
        <el-form-item label="归属分组"><el-select v-model="edit.group_id"><el-option v-for="g in groups.filter(g=>!g.root)" :key="g.id" :label="g.name" :value="g.id"/></el-select></el-form-item>
        <el-form-item label="季号"><el-input-number v-model="edit.season" :min="1" :max="999" :precision="0"/></el-form-item>
        <el-form-item label="集号"><el-input-number v-model="edit.number" :min="1" :max="9999" :precision="0"/></el-form-item>
        <el-form-item label="分集标题"><el-input v-model="edit.title" maxlength="200"/></el-form-item>
      </el-form>
      <template #footer><el-button @click="edit=null">取消</el-button><el-button type="primary" :loading="busy" @click="saveEdit">保存改配</el-button></template>
    </el-dialog>
    <el-dialog v-model="adjust" title="核对批量改号" width="min(600px,96vw)" append-to-body>
      <div class="files"><p v-for="r in changes" :key="r.id">{{ r.name }}　{{ r.before.season }} 季 {{ r.before.number }} 集 → {{ r.season }} 季 {{ r.number }} 集</p></div>
      <el-checkbox v-if="mode==='offset' && group?.directory && !group.root" v-model="remember">后续扫描沿用本季与集号偏移</el-checkbox>
      <template #footer><el-button @click="adjust=false">撤销</el-button><el-button type="primary" :loading="busy" @click="apply">保存并检查冲突</el-button></template>
    </el-dialog>
  </el-dialog>
</template>

<style scoped>
:global(.tv-batches.el-dialog) {--el-dialog-padding-primary:0px;display:flex;flex-direction:column;max-height:94dvh;margin-bottom:3vh}
:global(.tv-batches > .el-dialog__body) {display:flex;flex-direction:column;overflow-y:auto}
.toolbar,.footer,.choices,.choices button,.ops {display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.toolbar {flex:none;margin-bottom:12px}
.scan .path-text {flex:1 1 180px}
.footer {justify-content:space-between}
.sources,.adjust {background:var(--el-fill-color-lighter);border-radius:8px;padding:10px}
.content {display:grid;grid-template-columns:220px minmax(0,1fr);grid-template-rows:minmax(0,1fr);gap:16px;max-height:65dvh;min-height:min(340px,48dvh)}
aside {border-right:1px solid var(--el-border-color-lighter);padding-right:10px;overflow:auto}
aside button,.choices button {display:block;background:transparent;border:1px solid transparent;border-radius:8px;text-align:left;width:100%;font:inherit;color:inherit;cursor:pointer;padding:10px;overflow-wrap:anywhere}
aside button:hover,.choices button:hover {background:var(--el-fill-color-light)}
aside button.current {background:var(--bg-surface-muted);color:var(--text-primary);border-color:var(--line-focus)}
aside .parent {white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
aside strong {display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden;line-height:1.5}
section {min-width:0;overflow:auto;display:flex;flex-direction:column;container-type:inline-size}
section .el-pagination {flex-wrap:wrap;row-gap:4px}
.files {max-height:39vh;overflow:auto;overflow-wrap:anywhere}
section .files {min-height:150px;max-height:none}
article {
  display:grid;
  grid-template-columns:20px minmax(0,1fr) minmax(160px,21%) 176px;
  gap:10px;
  align-items:center;
  padding:10px;
  border-bottom:1px solid var(--line-soft);
}
article.selected {background:var(--bg-surface-muted)}
article:hover {background:var(--bg-surface-strong)}
article .el-checkbox {margin:0;align-self:start;height:22px}
.filename label {display:block;font-weight:600;color:var(--text-primary);line-height:1.5;word-break:break-all}
.el-checkbox:not(.is-disabled) + .filename label {cursor:pointer}
.location {display:flex;align-items:baseline;gap:8px;color:var(--text-muted);font-size:var(--text-small);line-height:24px}
.location > span {flex:none}
.location > span + span::before {content:'·';margin-right:8px}
.result {line-height:1.5;font-size:var(--text-small)}
.result strong {font-size:var(--text-body);color:var(--text-primary)}
.ops {justify-content:flex-end}
small {font-size:12px;color:var(--el-text-color-secondary);display:block;line-height:1.65}
.warn {color:var(--el-color-danger)}
.choices {max-height:165px;overflow:auto;margin-bottom:12px}
.choices button {width:210px;display:flex;border-color:var(--el-border-color-lighter)}
.choices img {width:48px;height:68px;object-fit:cover}
.num {width:62px}
.toolbar :deep(.el-button+.el-button),.ops :deep(.el-button+.el-button){margin-left:0}
.locked{pointer-events:none;opacity:.78}
@container (max-width: 660px) {
  article {grid-template-columns:20px minmax(0,1fr) auto;gap:4px 8px}
  .filename {grid-column:2/-1}
  .result {grid-column:2}
}
@container (max-width: 490px) {
  article {grid-template-columns:20px minmax(0,1fr);padding:10px 6px}
  .ops {grid-column:2;justify-content:flex-start;gap:14px}
  .ops .el-button {min-height:32px}
  .scan .path-text {flex-basis:100%}
}
@media(max-width:800px) {
  :global(.tv-batches > .el-dialog__header),
  :global(.tv-batches > .el-dialog__body),
  :global(.tv-batches > .el-dialog__footer) {padding:12px}
  .content {display:block;max-height:none;min-height:auto}
  aside {max-height:140px;border-right:0;margin-bottom:12px;padding:0}
  section {display:block;overflow:visible}
  section .files {overflow:visible}
  .toolbar {gap:6px}
  .footer > div {margin-left:auto}
}
</style>
