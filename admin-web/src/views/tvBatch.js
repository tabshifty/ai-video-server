const natural = new Intl.Collator('zh-CN', { numeric:true, sensitivity:'base' })

export function proposeNumbers(rows, season, mode, value) {
  const picked = rows.filter(r => r.selected && !r.ignored && !r.published)
  if (!picked.length) throw new Error('请先勾选文件')
  if (mode === 'sequence') picked.sort((a,b) => natural.compare(a.name,b.name))
  return picked.map((r,i) => {
    const number = mode === 'sequence' ? value + i : r.number + value
    if (!Number.isInteger(season) || season<1 || season>999 || !Number.isInteger(number) || number<1 || number>9999 ||
        (mode === 'offset' && !r.number)) throw new Error('请检查季集号，未识别集号的文件可以按自然顺序编号')
    return {...r, season, number, title: r.manual ? r.title : ''}
  })
}
export function changeSeason(row, season) {
  const bare = /^(?:ep?)?(\d{1,3})\.[^.]+$/i.exec(row.name)
  return {...row, season, number:row.number || Number(bare?.[1] || 0), selected:!!(row.number || bare)}
}
function series(row, groups) { return groups[row.group_id]?.series_id || row.group_id }
export function clash(a, b, groups) {
  return !!a.number && series(a,groups) === series(b,groups) && a.season === b.season && a.number === b.number
}
export function summarize(rows, groups) {
  const coverage = new Map(), conflicts = new Set(), picked = new Set()
  let ignored = 0, unknown = 0, missing = 0
  const gaps = []
  for (const row of rows) {
    if (row.ignored) { ignored++; continue }
    if (!row.season || !row.number) { unknown++; continue }
    const key = series(row,groups)+'/'+row.season
    if (!coverage.has(key)) coverage.set(key, new Set())
    coverage.get(key).add(row.number)
    const target = key+'/'+row.number
    if (row.selected && !row.published) {
      if (picked.has(target) || row.occupied) conflicts.add(target)
      picked.add(target)
    }
  }
  for (const [key, nums] of coverage) {
    const max = Math.max(...nums)
    missing += max - nums.size
    for (let i=1;i<max && gaps.length<24;i++) {
      if (!nums.has(i)) gaps.push('第 '+key.split('/').pop()+' 季第 '+i+' 集')
    }
  }
  return { conflicts:conflicts.size, missing, ignored, unknown, gaps }
}
