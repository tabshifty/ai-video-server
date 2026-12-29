import { fileTitle, resolveWorkspaceValues, workspaceJobIndex } from '../views/archiveWorkspace.helpers'

// 本地兜底只用规范化文本比较命名模式，智能标题由服务端逐文件展开。
const key = text => text.normalize('NFKC').toLowerCase().replace(/[^\p{L}\p{N}]/gu, '')
const device = /^(?:img|image|pic|photo|dscf?|dscn|pxl|mvimg|vid|video|mov|mvi|mp4|mmexport|wxid|wxcamera|screenshot|screenrecording|微信图片|微信视频|屏幕截图|截屏|录屏|录像|相机|图片|照片|视频|文件|剪辑|片段|短视频|新建(?:视频|图片|文件)?|未命名|无标题|默认|untitled|default|file|clip|export|output|copy|download|temp)(?:\d|copy|副本|edited|hdr|原图|修复)*$/
const sequence = /^(?:s\d+e|ep?|part|pt|vol|第)\d+(?:集|期|话|章|季|部|段|课)?$/

// 与服务端 assistantChildTitle 同步。保留自然写法，避免“海边 · 海边日落”。
export function subsetTitle(parent, child) {
  parent = parent.trim()
  child = child.trim()
  const parts = parent.split(' · ')
  for (const [index, part] of parts.entries()) {
    if (!part || !child || !child.toLowerCase().startsWith(part.toLowerCase())) continue
    if (child.length === part.length) return parent
    const tail = child.slice(part.length)
    const rest = tail.replace(/^[ ·_—/／|｜:：-]+/, '')
    if (rest !== tail) child = rest
    else if (index < parts.length - 1 && tail.toLowerCase().startsWith(parts[index + 1].toLowerCase())) child = tail
    else if (index === parts.length - 1 && !/\d/.test(part)) {
      parts[index] = child
      return parts.join(' · ')
    }
  }
  return [parent, child].filter(Boolean).join(' · ')
}

function recommend(row, siblings) {
  const text = key(row.fromName)
  if (!text) return ['uniform', '清理后没有可用文字', 'generic']
  if (/^\d+$/.test(text)) return ['uniform', '只有数字、日期或流水号', text.length <= 4 ? 'number' : 'generic']
  if (device.test(text) || /^(?:\d{3,4}p|[248]k|hd|fhd|uhd|mp4|jpg|jpeg|png)$/.test(text)) return ['uniform', '通用名称、设备编号或格式标记', 'generic']
  if (/^[0-9a-f]{24,}$/.test(text)) return ['uniform', '长串十六进制标识', 'generic']
  if (/www\.|[a-z0-9-]+\.[a-z]{2,}@/i.test(row.fromName)) return ['review', '疑似含站点标记']
  if (sequence.test(text)) return ['review', '仅有分集或分段编号', 'episode']
  if (row.stem && siblings.get(row.kind + ':' + row.stem)?.size >= 3) {
    if (row.kind === 'image' && [row.group.name, ...row.group.uniform.split(' · ')].some(name => key(name) === row.stem)) {
      return ['uniform', '同组图片只有组名和流水号', 'generic']
    }
    return ['review', '同组多项仅尾号不同，可能是独立内容', 'series']
  }
  if (/[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}]{2,}/u.test(text) ||
      /\p{L}{3,}[\s._-]+\p{L}{2,}/u.test(row.fromName) || /^[A-Z]?[a-z]{4,14}$/.test(row.fromName)) {
    return ['filename', '文件名中有可辨识的主题文字', 'text']
  }
  return ['review', '短名称或混合编码，含义不明确']
}

const allowed = {
  number: ['uniform', 'prefix', 'review'], generic: ['uniform', 'review'],
  text: ['filename', 'prefix', 'review'], episode: ['filename', 'prefix', 'review'], series: ['filename', 'prefix', 'review']
}

export function titleReview(data, scope = '', planGroups = null) {
  const { draft } = data
  const parent = String(draft.template?.title || data.batch?.default_title_prefix || data.batch?.title || '').trim()
  const { lockedGroups } = workspaceJobIndex(data)
  const groups = new Map(draft.groups.map(g => [g.id, g]))
  // 规则以预览中的新组统计尾号。“当前标题”仍从原草稿读取。
  const targets = new Map(), files = new Map()
  planGroups?.forEach((group, index) => {
    for (const source of group.sources || []) {
      if (source.files) {
        for (const id of source.files) files.set(id, { index, group, origin: source.id, suggested: group.suggestions?.[id] })
      } else {
        // 兼容仍按来源组与媒体类型返回策略的旧服务端。
        targets.set(group.kind + ':' + source.id, { index, group, rules: source.rules })
      }
    }
  })
  const buckets = new Map()
  let manual = 0, skipped = 0
  for (const source of data.files) {
    const file = draft.files[source.id]
    if (!file || (scope && file.group_id !== scope) || source.entry_type !== 'file' || !['image', 'video'].includes(source.media_kind)) continue
    const group = groups.get(file.group_id)
    const kind = source.media_kind
    const exact = files.get(source.id)
    const target = exact && exact.origin === file.group_id ? exact : targets.get(kind + ':' + file.group_id)
    if ((planGroups && !target) || !group || !file.group_id || lockedGroups.has(file.group_id) || file.excluded ||
        source.status !== 'pending' || source.linked_video_id || source.linked_image_id) {
      skipped++
      continue
    }
    if (file.config?.title != null || file.config?.title_mode != null) { manual++; continue }
    const id = target?.index ?? group.id
    if (!buckets.has(id)) {
      const title = String(group.config.title || '').trim()
      const name = target?.group.name || group.name
      const child = title && title !== parent ? title : group.name.trim()
      const uniform = target?.group.title || subsetTitle(parent, child)
      buckets.set(id, { group: { id, name, title, uniform }, rows: [], stems: new Map() })
    }
    const bucket = buckets.get(id)
    const fromName = fileTitle(file.name)
    const match = key(fromName).match(/^(.*\p{L})(\d+)$/u)
    const stem = match ? match[1] : ''
    if (stem) {
      const stemKey = kind + ':' + stem
      if (!bucket.stems.has(stemKey)) bucket.stems.set(stemKey, new Set())
      bucket.stems.get(stemKey).add(match[2])
    }
    const effective = resolveWorkspaceValues(draft, source.id, kind, groups)
    bucket.rows.push({ id: source.id, name: file.name, kind, group: bucket.group, fromName, stem, rules: target?.rules, suggested: target?.suggested,
      current: effective.title, currentMode: effective.title_mode })
  }
  const rows = []
  const ordered = planGroups ? planGroups.map((_, i) => buckets.get(i)).filter(Boolean) : buckets.values()
  for (const bucket of ordered) {
    for (const row of bucket.rows) {
      if (row.suggested) {
        rows.push({ ...row, suggestion: 'suggested', choice: 'suggested', modeled: true, reason: '按内容归属和文件特征生成' })
        continue
      }
      const [local, reason, pattern] = recommend(row, bucket.stems)
      const mode = row.rules?.[pattern]
      const modeled = !!allowed[pattern]?.includes(mode)
      let suggestion = modeled ? mode : local
      if (suggestion === 'filename' && parent && subsetTitle(row.group.uniform, row.fromName) !== row.fromName) suggestion = 'prefix'
      const choice = suggestion === 'review' ? 'keep' : suggestion
      const result = { ...row, suggestion, reason, choice, modeled }
      if (choice !== 'keep' && [...previewTitle(result)].length > 200) {
        result.suggestion = 'review'
        result.choice = 'keep'
        result.reason = '建议超过 200 字，请精简统一标题或改选'
      }
      rows.push(result)
    }
  }
  return { rows, manual, skipped, parent }
}

export function previewTitle(row) {
  if (row.choice === 'keep') return row.current
  if (row.choice === 'suggested') return row.suggested
  if (row.choice === 'prefix') return subsetTitle(row.group.uniform, row.fromName)
  return row.choice === 'filename' ? row.fromName : row.group.uniform.trim()
}

export function planTitleSelections(rows, groups, answer = titleChanges(rows)) {
  const selections = groups.map(() => null)
  const changed = new Set(answer.changes.map(c => c.id))
  for (const row of rows) {
    if (!changed.has(row.id)) continue
    const selection = selections[row.group.id] ??= { uniform: '', choices: {} }
    if (['prefix', 'uniform'].includes(row.choice)) selection.uniform = row.group.uniform.trim()
    selection.choices[row.id] = row.choice
  }
  return selections
}

export function titleChanges(rows) {
  const changes = []
  for (const row of rows) {
    if (row.choice === 'keep') continue
    const title = previewTitle(row)
    const prefix = '「' + row.group.name + ' / ' + row.name + '」'
    if (['prefix', 'filename'].includes(row.choice) && !row.fromName) return { changes, error: prefix + '文件名清理后为空' }
    if (['prefix', 'uniform'].includes(row.choice) && !row.group.uniform.trim()) return { changes, error: prefix + '请填写统一标题' }
    if (!title) return { changes, error: prefix + '标题不能为空' }
    if (/\p{Cc}/u.test(title)) return { changes, error: prefix + '标题不能包含控制字符' }
    if ([...title].length > 200) return { changes, error: prefix + '标题不能超过 200 字' }
    const mode = row.choice === 'filename' ? 'filename' : 'uniform'
    if (row.currentMode === mode && title === row.current) continue
    const fields = { title_mode: mode }
    // 优先继承组内标题，只在使用替代文本时写入单文件标题。
    if (mode === 'uniform' && title !== row.group.title) fields.title = title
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
