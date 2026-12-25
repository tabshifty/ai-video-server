const clean = value => String(value || '').trim().replace(/\s+/g, ' ')
export const collectionKey = (kind, name) => kind + ':' + clean(name).toLowerCase()

export function collectionRow(target, config, template, catalog = new Map()) {
  const dedicated = kind => {
    const key = kind + '_collection_ids'
    return (config[key] || []).filter(id => !(template[key] || []).includes(id))
  }
  // 已有同名合集优先于模型润色后的名称，专属目标不占用 ZIP 的共用编号。
  const reusable = (kind, name) => {
    const item = catalog.get(collectionKey(kind, name))
    return item?.active && !item.assigned && !(template[kind + '_collection_ids'] || []).includes(item.id) ? item.name : ''
  }
  function suggest(kind) {
    if (!target[kind + 's'] || dedicated(kind).length) return ''
    const other = kind === 'video' ? 'image' : 'video'
    return reusable(kind, target.rule_name) || reusable(kind, target.suggested_name) ||
      (target[other + 's'] && reusable(other, target.rule_name)) || target.suggested_name
  }
  const current = new Set((config.tags || []).map(tag => tag.toLowerCase()))
  return {
    ...target, selected: false, edited: false,
    video: suggest('video'),
    image: suggest('image'),
    tags: target.videos ? (target.tags || []).filter(tag => !current.has(tag.toLowerCase())) : [],
    kept: { video: dedicated('video'), image: dedicated('image'), tags: config.tags || [] }
  }
}

// 只把新增的目标和标签交给后端，保留配置与模板由保存事务重新读取。
export function selectedAdditions(rows, catalog, template) {
  const result = { changes: [], created: [], reused: 0, error: '' }
  const used = new Set()
  for (const row of rows) {
    if (!row.selected) continue
    const change = { group_id: row.id, tags: row.tags }
    for (const kind of ['video', 'image']) {
      const name = clean(row[kind])
      if (!name) continue
      const key = collectionKey(kind, name)
      const match = catalog.get(key)
      const label = kind === 'video' ? '视频' : '图片'
      if (used.has(key)) result.error = '多个组选择了同一个专属' + label + '合集「' + name + '」，请修改名称'
      else if (match?.assigned) result.error = '「' + name + '」已分配给分组，请选择其他专属合集'
      else if (match && !match.active) result.error = '「' + name + '」已停用，请选择其他合集'
      else if (match && (template[kind + '_collection_ids'] || []).includes(match.id)) result.error = '「' + name + '」已是共用合集，请修改专属名称'
      else if ([...name].length > 120) result.error = '「' + row.name + '」的合集名称超过 120 字'
      if (result.error) return result
      used.add(key)
      if (match) {
        change[kind] = { id: match.id }
        result.reused++
      } else {
        change[kind] = { name }
        result.created.push(label + ' · ' + name)
      }
    }
    if (!change.video && !change.image && !change.tags.length) {
      result.error = '「' + row.name + '」没有新增配置，请取消勾选或补充合集、标签'
      return result
    }
    result.changes.push(change)
  }
  return result
}
