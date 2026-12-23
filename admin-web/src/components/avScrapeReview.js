export function reviewChoices(fields) {
  try {
    const list = JSON.parse(fields?.choices || '[]')
    return Array.isArray(list) ? list.filter((c) => c && typeof c === 'object') : []
  } catch {
    return []
  }
}

export function candidateDraft(draft, choice, keys) {
  const fields = { ...draft.fields }
  const sources = { ...draft.sources }
  for (const key of keys) {
    if (key === 'poster_url' || draft.locks[key] || sources[key] === '手动' || !choice[key]) continue
    fields[key] = choice[key]
    sources[key] = '手动'
  }
  return { ...draft, fields, sources }
}

export function jobCounts(batch) {
  const counts = {}
  for (const { state } of batch) counts[state] = (counts[state] || 0) + 1
  return counts
}

export function retryMode(mode) {
  if (mode === 'fc2_missing') return mode
  return ['preview', 'preview_retry'].includes(mode) ? 'preview_retry' : 'retry'
}

function jobGroup(state) {
  if (['等待', '执行中'].includes(state)) return 'active'
  if (['成功', '跳过'].includes(state)) return 'done'
  return 'attention'
}

export function jobHistory(jobs, filter, search) {
  const keyword = search.trim().toLowerCase()
  const counts = { all: 0, active: 0, attention: 0, done: 0 }
  const batches = new Map()
  for (const job of jobs) {
    if (!batches.has(job.batch)) {
      batches.set(job.batch, { id: job.batch, total: 0, ended: 0, rows: [] })
    }
    const batch = batches.get(job.batch)
    const group = jobGroup(job.state)
    // 整批进度始终以完整批次为准，筛选只改变可见行。
    batch.total++
    if (group !== 'active') batch.ended++
    if (keyword && ![job.title, job.batch].some(value => value?.toLowerCase().includes(keyword))) continue
    counts.all++
    counts[group]++
    if (filter === 'all' || group === filter) batch.rows.push(job)
  }
  return { counts, batches: [...batches.values()].filter(batch => batch.rows.length) }
}
