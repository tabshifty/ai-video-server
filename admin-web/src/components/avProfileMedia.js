export function avMediaOptions(snapshots) {
  const seen = new Set()
  const images = []
  const trailers = []
  function add(h, field, title) {
    const links = h.fields?.[field]?.split('、') || []
    links.forEach((key, index) => {
      if (!key || seen.has(key)) return
      seen.add(key)
      const list = field === 'trailer_url' ? trailers : images
      const item = { site: h.site, field, index, key, title: links.length > 1 ? title + ' ' + (index + 1) : title }
      if (h.choice != null) {
        item.job_id = h.job_id
        item.choice = h.choice
        item.title = '候选 ' + (h.choice + 1) + ' · ' + (h.fields.release_date || '日期未知') + ' · ' + item.title
      }
      list.push(item)
    })
  }
  // 所有站点的主图优先。剧照可能重复引用封面，保留最初的下载索引。
  for (const h of snapshots) {
    add(h, 'poster_url', '海报')
    add(h, 'thumb_url', '封面')
  }
  for (const h of snapshots) {
    add(h, 'extrafanart', '剧照')
    add(h, 'trailer_url', '预告片')
  }
  return { images, trailers }
}

export function avSortedImages(artwork = []) {
  return (artwork || [])
    .filter((item) => item.kind !== 'trailer')
    .sort((a, b) => b.width * b.height - a.width * a.height)
}
