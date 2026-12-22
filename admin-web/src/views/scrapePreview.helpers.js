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
