import { fileTitle, resolveWorkspaceValues, workspaceJobIndex } from '../views/archiveWorkspace.helpers'

// 只用规范化文本比较命名模式，实际标题始终由工作台原有的文件名规则生成。
const key = text => text.normalize('NFKC').toLowerCase().replace(/[^\p{L}\p{N}]/gu, '')
const device = /^(?:img|image|pic|photo|dscf?|dscn|pxl|mvimg|vid|video|mov|mvi|mp4|mmexport|wxid|wxcamera|screenshot|screenrecording|微信图片|微信视频|屏幕截图|截屏|录屏|录像|相机|图片|照片|视频|文件|剪辑|片段|短视频|新建(?:视频|图片|文件)?|未命名|无标题|默认|untitled|default|file|clip|export|output|copy|download|temp)(?:\d|copy|副本|edited|hdr|原图|修复)*$/
const sequence = /^(?:s\d+e|ep?|part|pt|vol|第)\d+(?:集|期|话|章|季|部|段|课)?$/

function recommend(row, siblings) {
  const text = key(row.fromName)
  if (!text) return ['uniform', '清理后没有可用文字']
  if (/^\d+$/.test(text)) return ['uniform', '只有数字、日期或流水号']
  if (device.test(text) || /^(?:\d{3,4}p|[248]k|hd|fhd|uhd|mp4|jpg|jpeg|png)$/.test(text)) return ['uniform', '通用名称、设备编号或格式标记']
  if (/^[0-9a-f]{24,}$/.test(text)) return ['uniform', '长串十六进制标识']
  if (/www\.|[a-z0-9-]+\.[a-z]{2,}@/i.test(row.fromName)) return ['review', '疑似含站点标记']
  if (sequence.test(text)) return ['review', '仅有分集或分段编号']
  if (row.stem && siblings.get(row.kind + ':' + row.stem)?.size >= 3) {
    if (row.kind === 'image' && [row.group.name, row.group.uniform].some(name => key(name) === row.stem)) {
      return ['uniform', '同组图片只有组名和流水号']
    }
    return ['review', '同组多项仅尾号不同，可能是独立内容']
  }
  if (/[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}]{2,}/u.test(text) ||
      /\p{L}{3,}[\s._-]+\p{L}{2,}/u.test(row.fromName) || /^[A-Z]?[a-z]{4,14}$/.test(row.fromName)) {
    return ['filename', '文件名中有可辨识的主题文字']
  }
  return ['review', '短名称或混合编码，含义不明确']
}

export function titleReview(data, scope = '') {
  const { draft } = data
  const { lockedGroups } = workspaceJobIndex(data)
  const groups = new Map(draft.groups.map(g => [g.id, g]))
  const buckets = new Map()
  let manual = 0, skipped = 0
  for (const source of data.files) {
    const file = draft.files[source.id]
    if (!file || (scope && file.group_id !== scope) || source.entry_type !== 'file' || !['image', 'video'].includes(source.media_kind)) continue
    const group = groups.get(file.group_id)
    if (!group || !file.group_id || lockedGroups.has(file.group_id) || file.excluded ||
        source.status !== 'pending' || source.linked_video_id || source.linked_image_id) {
      skipped++
      continue
    }
    if (file.config?.title != null || file.config?.title_mode != null) { manual++; continue }
    if (!buckets.has(group.id)) {
      const title = String(group.config.title || '').trim()
      const uniform = title || group.name.trim()
      buckets.set(group.id, { group: { id: group.id, name: group.name, title, uniform }, rows: [], stems: new Map() })
    }
    const bucket = buckets.get(group.id)
    const fromName = fileTitle(file.name)
    const kind = source.media_kind
    const match = key(fromName).match(/^(.*\p{L})(\d+)$/u)
    const stem = match ? match[1] : ''
    if (stem) {
      const stemKey = kind + ':' + stem
      if (!bucket.stems.has(stemKey)) bucket.stems.set(stemKey, new Set())
      bucket.stems.get(stemKey).add(match[2])
    }
    const effective = resolveWorkspaceValues(draft, source.id, kind, groups)
    bucket.rows.push({ id: source.id, name: file.name, kind, group: bucket.group, fromName, stem,
      current: effective.title, currentMode: effective.title_mode })
  }
  const rows = []
  for (const bucket of buckets.values()) {
    for (const row of bucket.rows) {
      const [suggestion, reason] = recommend(row, bucket.stems)
      rows.push({ ...row, suggestion, reason, choice: suggestion === 'review' ? 'keep' : suggestion })
    }
  }
  return { rows, manual, skipped }
}

export function applyTitleAdvice(rows, modes) {
  for (const row of rows) {
    const mode = modes?.[row.id]
    if (row.edited || row.suggestion !== 'review' || !['filename', 'uniform', 'review'].includes(mode)) continue
    row.modeled = true
    row.suggestion = mode
    row.choice = mode === 'review' ? 'keep' : mode
  }
}

export function previewTitle(row) {
  if (row.choice === 'keep') return row.current
  return row.choice === 'filename' ? row.fromName : row.group.uniform.trim()
}

export function titleChanges(rows) {
  const changes = []
  for (const row of rows) {
    if (row.choice === 'keep') continue
    const title = previewTitle(row)
    const prefix = '「' + row.group.name + ' / ' + row.name + '」'
    if (!title) return { changes, error: prefix + (row.choice === 'filename' ? '文件名清理后为空' : '请填写统一标题') }
    if ([...title].length > 200) return { changes, error: prefix + '标题不能超过 200 字' }
    if (row.currentMode === row.choice && title === row.current) continue
    const fields = { title_mode: row.choice }
    // 优先继承组内标题，只在使用替代文本时写入单文件标题。
    if (row.choice === 'uniform' && title !== row.group.title) fields.title = title
    changes.push({ id: row.id, fields })
  }
  return { changes, error: '' }
}

export function draftWithTitles(draft, changes) {
  const files = { ...draft.files }
  for (const { id, fields } of changes) {
    files[id] = { ...files[id], config: { ...files[id].config, ...fields } }
  }
  return { ...draft, files }
}
