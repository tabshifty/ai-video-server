export function toPositiveInt(value) {
  const parsed = Number(value)
  if (!Number.isInteger(parsed) || parsed <= 0) {
    return 0
  }
  return parsed
}

export function buildScrapePreviewPayload(form) {
  const payload = {
    video_id: normalizeText(form?.video_id),
    title: normalizeText(form?.title),
    type: normalizeText(form?.type),
  }

  const year = toPositiveInt(form?.year)
  if (year > 0) {
    payload.year = year
  }

  if (payload.type === 'movie') {
    payload.bypass_cache = true
  }

  return payload
}

export function buildScrapeConfirmPayload(form, edit, selected) {
  const payload = {
    video_id: normalizeText(edit?.video_id),
    tmdb_id: toPositiveInt(edit?.tmdb_id),
    external_id: normalizeText(edit?.external_id),
    title: normalizeText(edit?.title),
    overview: normalizeText(edit?.overview),
    poster_url: normalizeText(edit?.poster_url),
    backdrop_url: normalizeText(edit?.backdrop_url),
    release_date: normalizeText(edit?.release_date),
    metadata: edit?.metadata && typeof edit.metadata === 'object' ? edit.metadata : {}
  }

  // 未改动的预览值交给服务端重新优选，避免把英文缺省值当作人工译名。
  if (form?.type === 'movie' && selected) {
    const originals = {
      title: selected.title,
      overview: selected.overview,
      release_date: selected.release_date,
      poster_url: selected.poster_url || selected.poster_path,
      backdrop_url: selected.backdrop_url || selected.backdrop_path
    }
    for (const [key, value] of Object.entries(originals)) {
      if (payload[key] === normalizeText(value)) payload[key] = ''
    }
    if (payload.tmdb_id !== selected.tmdb_id) payload.metadata = {}
  }
  return payload
}

function normalizeText(value) {
  return typeof value === 'string' ? value.trim() : ''
}

export function scrapeBlocker(form, edit, candidate) {
  const videoID = normalizeText(form.video_id)
  if (videoID && !/^(?:[a-f0-9]{32}|[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12})$/i.test(videoID)) {
    return '视频 ID 格式有误，请从视频管理复制完整 ID。'
  }
  if (!edit) return videoID || normalizeText(form.title) ? '' : '请输入标题或视频 ID 后查询。'
  if (!candidate) return '请先查询并选择一个候选。'
  if (!videoID) return '仅标题查询可预览。填写视频 ID 并重新查询后才能写入。'
  if (normalizeText(edit.video_id).toLowerCase().replaceAll('-', '') !== videoID.toLowerCase().replaceAll('-', '')) return '视频已切换，请重新查询候选。'
  if (form.type === 'av') return normalizeText(edit.external_id) ? '' : '请核对候选的 AVID。'
  return toPositiveInt(edit.tmdb_id) ? '' : '请填写有效的 TMDB ID。'
}
