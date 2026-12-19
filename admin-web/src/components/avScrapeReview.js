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
