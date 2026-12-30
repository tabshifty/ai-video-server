export type ReplaceRow = {
  id: string
  group_id: string
  season: number
  number: number
  name: string
  size: number
  path: string
  title: string
  failure: string
  ignored: boolean
  published: boolean
  replace_target?: {
    episode_id: string
    revision: number
    name: string
    size: number
    invalid: boolean
  }
}
export type Candidate = ReplaceRow & Required<Pick<ReplaceRow, 'replace_target'>>
export type Selection = Record<string, { id: string, revision: number }>
export type Groups = Record<string, { series_id?: string }>
type Season = { key: string, seriesId: string, season: number, rows: Candidate[] }

// 文件名标注仅供核对，不推测原画或 115 转码档位。
export function fileQuality(name: string) {
  const dimensions = name.match(/(?:^|\D)(\d{3,4})[x×](\d{3,4})(?!\d)/i)
  if (dimensions) return dimensions[1] + '×' + dimensions[2]
  const label = name.match(/(?:^|[^a-z0-9])((?:360|480|540|576|720|1080|1440|2160|4320)[pi]|[248]k)(?![a-z0-9])/i)
  return label?.[1].toUpperCase() || ''
}

export function replaceSeasons(rows: ReplaceRow[], groups: Groups) {
  const seasons = new Map<string, Season>()
  for (const row of rows) {
    const seriesId = groups[row.group_id]?.series_id
    if (!seriesId || !row.replace_target || row.published || row.ignored) continue
    const key = seriesId + '/' + row.season
    if (!seasons.has(key)) seasons.set(key, { key, seriesId, season: row.season, rows: [] })
    seasons.get(key)!.rows.push(row as Candidate)
  }
  for (const group of seasons.values()) group.rows.sort((a, b) => a.number - b.number)
  return [...seasons.values()].sort((a, b) => a.seriesId.localeCompare(b.seriesId) || a.season - b.season)
}

export function isChosen(row: Candidate, chosen: Selection) {
  const item = chosen[row.replace_target.episode_id]
  return item?.id === row.id && item.revision === row.replace_target.revision
}

export function episodeCounts(rows: Candidate[]) {
  const counts = new Map<string, number>()
  for (const { replace_target: t } of rows) counts.set(t.episode_id, (counts.get(t.episode_id) || 0) + 1)
  return counts
}

// 同集多版本只保留有效的手动选择。普通配集的 selected 不参与换源。
export function selectSeason(rows: Candidate[], chosen: Selection, replaced = new Set<string>()) {
  const counts = episodeCounts(rows)
  const next: Selection = {}
  for (const row of rows) {
    const { episode_id, revision } = row.replace_target
    const unique = counts.get(episode_id) === 1 && !replaced.has(episode_id)
    if (unique || isChosen(row, chosen)) next[episode_id] = { id: row.id, revision }
  }
  return next
}

export function replacementItems(rows: Candidate[], chosen: Selection) {
  return rows.filter(row => isChosen(row, chosen)).map(({id, replace_target: t}) => ({
    id, episode_id: t.episode_id, revision: t.revision
  }))
}
