export const MAIN_GROUP = 'main'
export const cloneWorkspace = (value) => JSON.parse(JSON.stringify(value))
export const fileTitle = (name) => String(name || '').replace(/\.[^.]*$/, '').replace(/www\.98T\.la@/gi, '').replace(/\s+/g, ' ').trim()

export function descendantIDs(nodes, roots) {
  const children = new Map()
  for (const node of nodes || []) {
    if (!children.has(node.parent_id)) children.set(node.parent_id, [])
    children.get(node.parent_id).push(node.id)
  }
  // Set 迭代会访问新加入的成员，同时避免重复遍历重叠目录。
  const found = new Set(Array.isArray(roots) ? roots : [roots])
  for (const id of found) {
    for (const child of children.get(id) || []) found.add(child)
  }
  return found
}

export function flattenWorkspaceTree(tree, collapsed) {
  const stack = tree.map(node => ({ node, depth: 0 })).reverse()
  const rows = []
  while (stack.length) {
    const { node, depth } = stack.pop()
    const expanded = !collapsed.has(node.id)
    rows.push({ id: node.id, label: node.label, depth, expanded, hasChildren: !!node.children.length })
    if (!expanded) continue
    for (let i = node.children.length - 1; i >= 0; i--) {
      stack.push({ node: node.children[i], depth: depth + 1 })
    }
  }
  return rows
}

export function workspaceTree(nodes, rootID = '', rootLabel = '全部文件') {
  const byID = new Map((nodes || []).map((node) => [node.id, { ...node, label: node.name, children: [] }]))
  const root = { id: rootID, label: rootLabel, children: [] }
  for (const node of byID.values()) {
    if (node.id === rootID) continue
    const parent = byID.get(node.parent_id)
    if (parent) parent.children.push(node)
    else root.children.push(node)
  }
  if (byID.has(rootID)) return [{ ...byID.get(rootID) }]
  return [root]
}

export function directoryBreadcrumbs(directories, currentID) {
  const byID = new Map((directories || []).map((directory) => [directory.id, directory]))
  const path = [], seen = new Set()
  let id = currentID
  while (id && byID.has(id) && !seen.has(id)) {
    seen.add(id)
    const directory = byID.get(id)
    path.push({ id: directory.id, name: directory.name })
    id = directory.parent_id
  }
  return [{ id: '', name: '根目录' }, ...path.reverse()]
}

export function selectedWorkspaceFiles(draft, files, ids = [], directoryIDs = []) {
  if (!ids.length && !directoryIDs.length) return []
  const selected = new Set(ids)
  const directories = directoryIDs.length ? descendantIDs(draft.directories, directoryIDs) : new Set()
  return (files || []).filter((f) => draft.files[f.id] && (selected.has(f.id) || directories.has(draft.files[f.id].directory_id))).map((f) => f.id)
}

// 每个虚拟目录在两种状态下各向上遍历至多一次。排除只影响提交，不代表已入库。
export function completedWorkspaceDirectories(draft, files) {
  const parents = new Map(draft.directories.map(dir => [dir.id, dir.parent_id]))
  const imported = new Set(), incomplete = new Set()
  for (const file of files) {
    if (file.media_kind !== 'video' && file.media_kind !== 'image') continue
    const seen = file.status === 'ready' || file.status === 'existing' ? imported : incomplete
    let id = draft.files[file.id]?.directory_id
    while (id && parents.has(id) && !seen.has(id)) {
      seen.add(id)
      id = parents.get(id)
    }
  }
  for (const id of incomplete) imported.delete(id)
  return imported
}

// 仅剪切、移组、排除等批量操作沿用已勾选范围。右键本身不修改 selection。
export function workspaceContextRows(row, selection) {
  return row && !selection.has(row.rowID) ? [row] : Array.from(selection.values())
}

export function workspaceRowFiles(draft, files, rows) {
  return selectedWorkspaceFiles(draft, files,
    rows.filter(row => !row.isDirectory).map(row => row.id),
    rows.filter(row => row.isDirectory).map(row => row.id))
}

export function workspaceJobIndex(data) {
  const jobs = new Map()
  const active = new Set()
  const busyGroups = new Set()
  const lockedGroups = new Set()
  for (const job of data.jobs || []) {
    jobs.set(job.file_id, job)
    if (job.state !== 'queued' && job.state !== 'running') continue
    active.add(job.file_id)
    const group = data.draft.files[job.file_id]?.group_id
    const snapshot = job.snapshot?.group_id || group
    busyGroups.add(snapshot)
    if (snapshot) lockedGroups.add(snapshot)
    if (group) lockedGroups.add(group)
  }
  return { jobs, active, busyGroups, lockedGroups }
}

function importIndex(data, directConfig) {
  const groups = new Map(data.draft.groups.map(g => [g.id, g]))
  return {
    ...workspaceJobIndex(data),
    sources: new Map(data.files.map(f => [f.id, f])),
    groups,
    directConfig,
    values: (id, kind) => resolveWorkspaceValues(data.draft, id, kind, groups, directConfig)
  }
}

export function importableWorkspaceFiles(data, ids, index = importIndex(data)) {
  const { active, busyGroups, jobs, sources, groups } = index
  return [...new Set(ids)].filter((id) => {
    const f = sources.get(id), node = data.draft.files[id]
    if (!f || !node || node.excluded || !['video', 'image'].includes(f.media_kind) || active.has(id)) return false
    if (data.draft.layout_version >= 2) {
      if (!index.directConfig && (!node.group_id || !groups.has(node.group_id) || busyGroups.has(node.group_id))) return false
      if (['processing', 'skipped'].includes(f.status)) return false
      if (['pending', 'failed'].includes(f.status)) return true
      const job = jobs.get(id)
      if (job?.state === 'failed') return true
      return ['ready', 'existing'].includes(f.status) && !workspaceRelationsApplied(job?.state === 'completed' ? job.snapshot : null, index.values(id, f.media_kind))
    }
    return ['pending', 'failed'].includes(f.status)
  })
}

export function summarizeWorkspaceImport(data, ids, directConfig) {
  const index = importIndex(data, directConfig)
  const selected = importableWorkspaceFiles(data, ids, index)
  const summary = { ids: selected, videos: 0, images: 0, missingVideoCollections: 0, missingImageCollections: 0, missingVideoImageCollections: 0, emptyTitles: [] }
  for (const id of selected) {
    const f = index.sources.get(id)
    const values = (!directConfig && data.effective?.[id]) || index.values(id, f.media_kind)
    if (!['ready', 'existing'].includes(f.status) && !String(values.title || '').trim()) summary.emptyTitles.push(data.draft.files[id].name)
    if (f.media_kind === 'video') {
      summary.videos++
      if (!values.video_collection_ids?.length) summary.missingVideoCollections++
      if (!values.image_collection_ids?.length) summary.missingVideoImageCollections++
    } else {
      summary.images++
      if (!values.image_collection_ids?.length) summary.missingImageCollections++
    }
  }
  if (!directConfig && data.draft.layout_version >= 2) {
    const groups = new Set(selected.map((id) => data.draft.files[id].group_id))
    for (const f of data.files) {
      const node = data.draft.files[f.id]
      if (!node || node.excluded || !groups.has(node.group_id)) continue
      const values = resolveWorkspaceValues(data.draft, f.id, f.media_kind, index.groups)
      if (f.media_kind === 'video' && !values.video_collection_ids.length) summary.missingVideoCollections = Math.max(1, summary.missingVideoCollections)
      if (f.media_kind === 'image' && !values.image_collection_ids.length) summary.missingImageCollections = Math.max(1, summary.missingImageCollections)
    }
  }
  return summary
}

export function resolveWorkspaceValues(draft, fileID, kind, byID = new Map(draft.groups.map(g => [g.id, g])), directConfig) {
  const file = draft.files[fileID]
  const chain = [], seen = new Set()
  let id = directConfig ? '' : file?.group_id || (draft.layout_version >= 2 ? '' : MAIN_GROUP)
  while (id && byID.has(id) && !seen.has(id)) { seen.add(id); const group = byID.get(id); chain.unshift(group); id = group.parent_id }
  let values = { title_mode: 'uniform', title: '', description: '', tags: [], video_type: 'short', video_collection_ids: [], image_collection_ids: [] }
  for (const group of chain) Object.assign(values, group.config)
  if (directConfig) Object.assign(values, directConfig)
  const target = !directConfig && byID.get(file?.group_id)
  if (target?.separate_collections) {
    values.shared_videos = [...new Set([...(draft.template?.video_collection_ids || []), ...(target.shared_videos || [])])]
    values.shared_images = [...new Set([...(draft.template?.image_collection_ids || []), ...(target.shared_images || [])])]
  }
  if (kind === 'image') values.title_mode = 'filename'
  const config = { ...file?.config }
  if (draft.layout_version >= 2) { delete config.video_collection_ids; delete config.image_collection_ids }
  Object.assign(values, config)
  if (file?.config?.title !== undefined && file?.config?.title_mode === undefined) values.title_mode = 'uniform'
  if (values.title_mode === 'filename') values.title = fileTitle(file?.name)
  values.title = String(values.title || '').trim()
  return values
}

// randomUUID is unavailable on the LAN HTTP origin used by the admin UI.
export function newWorkspaceID(cryptoProvider = globalThis.crypto) {
  if (typeof cryptoProvider?.randomUUID === 'function') return cryptoProvider.randomUUID()
  const bytes = new Uint8Array(16)
  if (cryptoProvider?.getRandomValues) cryptoProvider.getRandomValues(bytes)
  else for (let i = 0; i < bytes.length; i++) bytes[i] = Math.floor(Math.random() * 256)
  bytes[6] = (bytes[6] & 15) | 64
  bytes[8] = (bytes[8] & 63) | 128
  const hex = [...bytes].map((b) => b.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}


export function workspaceRelationsApplied(have, want) {
  if (!have?.group_relations || !['video_collection_ids', 'image_collection_ids'].every((key) => (want[key] || []).every((id) => (have[key] || []).includes(id)))) return false
  if ((have.shared_videos?.length || have.shared_images?.length) && !want.shared_videos?.length && !want.shared_images?.length) {
    return (want.video_collection_ids || []).every(video => (want.image_collection_ids || []).every(image =>
      (have.shared_videos || []).includes(video) === (have.shared_images || []).includes(image)))
  }
  return true
}

export function workspaceGroupStatuses(data) {
  const index = importIndex(data)
  const states = new Map(data.draft.groups.map(g => [g.id, '空分组']))
  const pending = new Set(importableWorkspaceFiles(data, Object.keys(data.draft.files), index))
  for (const file of data.files) {
    const node = data.draft.files[file.id]
    if (!node?.group_id || node.excluded || !['video', 'image'].includes(file.media_kind)) continue
    const group = node.group_id
    const state = states.get(group)
    if (state === '有失败') continue
    if (index.jobs.get(file.id)?.state === 'failed') states.set(group, '有失败')
    else if (pending.has(file.id) && state !== '待补充关联') {
      states.set(group, ['ready', 'existing'].includes(file.status) ? '待补充关联' : '待入库')
    } else if (state === '空分组') states.set(group, '已完成')
  }
  for (const id of index.busyGroups) states.set(id, '处理中')
  return states
}

// 同一作业的快照不可变。新作业只有在增量缺少快照时才需要拉取完整工作台。
export function applyArchiveProgress(data, progress) {
  if (!data || data.draft.layout_version < 2 || progress.attempt !== data.attempt ||
      progress.version !== data.version || progress.revision < data.revision) return null
  if (progress.revision === data.revision && progress.status === data.batch.status) return data
  const changes = new Map(progress.changes.map(c => [c.file_id, c]))
  const byFile = new Map(data.jobs.map(job => [job.file_id, job]))
  for (const change of changes.values()) {
    const job = byFile.get(change.file_id)
    const sameJob = job?.id === change.id
    if (!sameJob && (!change.snapshot || !data.draft.files?.[change.file_id])) return null
    const current = sameJob ? job : { id: change.id, file_id: change.file_id, snapshot: change.snapshot }
    byFile.set(change.file_id, { ...current, state: change.state, last_error: change.last_error })
  }
  const jobs = [...byFile.values()]
  const files = data.files.map(file => {
    const change = changes.get(file.id)
    if (!change) return file
    return { ...file, status: change.status, reason: change.reason, linked_video_id: change.linked_video_id, linked_image_id: change.linked_image_id }
  })
  return { ...data, revision: progress.revision, jobs, files, batch: { ...data.batch, status: progress.status } }
}

export function archiveExtractMetrics(progress, now = Date.now()) {
  const { done_bytes: done = 0, total_bytes: total = 0, started_at: started } = progress || {}
  const elapsed = (now - Date.parse(started)) / 1000
  const rate = elapsed >= 1 ? done / elapsed : 0
  const seconds = rate > 0 && total > done ? Math.ceil((total - done) / rate) : 0
  const size = bytes => bytes >= 2 ** 30 ? (bytes / 2 ** 30).toFixed(2) + ' GiB' : (bytes / 2 ** 20).toFixed(1) + ' MiB'
  return {
    percent: total > 0 ? Math.min(done < total ? 99 : 100, Math.round(done * 100 / total)) : null,
    volume: total ? size(done) + ' / ' + size(total) : size(done),
    speed: rate ? size(rate) + '/s' : '',
    remaining: !seconds ? '' : seconds < 60 ? seconds + ' 秒' : Math.ceil(seconds / 60) + ' 分钟'
  }
}

export function sameOrganizationSnapshot(a, b) {
  return !!a && !!b && a.version === b.version && a.revision === b.revision && a.attempt === b.attempt
}

export function organizationSelection(plan, selected) {
  const checked = new Set(selected)
  const ids = []
  let reduction = 0, files = 0
  for (const item of plan?.items || []) {
    if (item.action !== 'merge' || !checked.has(item.id)) continue
    ids.push(item.id)
    reduction += item.groups.length - 1
    files += item.videos + item.images
  }
  return { ids, reduction, files }
}
