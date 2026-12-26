const clean = value => String(value || '').trim().replace(/\s+/g, ' ')
export const collectionKey = (kind, name) => kind + ':' + clean(name).toLowerCase()
const kinds = ['video', 'image']

// 整批关闭新建时，显示和提交都跳过新建项，保留原先输入供切回。
export const collectionMode = (pick, skipNew) => skipNew && pick.mode === 'create' ? 'skip' : pick.mode
export const rowHasAdditions = (row, skipNew) =>
  row.tags.length > 0 || kinds.some(kind => collectionMode(row[kind], skipNew) !== 'skip')

export function collectionRow(target, config, template, catalog = new Map()) {
  const dedicated = kind => {
    const key = kind + '_collection_ids'
    return (config[key] || []).filter(id => !(template[key] || []).includes(id))
  }
  // 已有同名合集优先于模型润色后的名称，专属目标不占用 ZIP 的共用编号。
  const reusable = (kind, name) => {
    const item = catalog.get(collectionKey(kind, name))
    return item?.active && !item.assigned && !(template[kind + '_collection_ids'] || []).includes(item.id) ? item : null
  }
  function suggest(kind) {
    const other = kind === 'video' ? 'image' : 'video'
    const existing = reusable(kind, target.rule_name) || reusable(kind, target.suggested_name)
    const paired = target[other + 's'] && reusable(other, target.rule_name)
    const name = paired?.name || target.suggested_name
    const skip = !target[kind + 's'] || dedicated(kind).length || (!existing && catalog.has(collectionKey(kind, name)))
    return { mode: skip ? 'skip' : existing ? 'existing' : 'create', existing, name }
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

// 只有新建模式能提交名称，搜索词和隐藏控件中的值不能改变保存动作。
export function selectedAdditions(rows, catalog, template, skipNew = false) {
  const result = { changes: [], created: [], reused: 0, error: '' }
  const used = new Set()
  for (const row of rows) {
    if (!row.selected || !rowHasAdditions(row, skipNew)) continue
    const change = { group_id: row.id, tags: row.tags }
    const created = []
    let reused = 0
    for (const kind of kinds) {
      const pick = row[kind]
      const mode = collectionMode(pick, skipNew)
      if (mode === 'skip') continue
      const name = clean(mode === 'existing' ? pick.existing?.name : pick.name)
      const key = collectionKey(kind, name)
      const match = catalog.get(key)
      const label = kind === 'video' ? '视频' : '图片'
      if (mode === 'existing' && (!match || match.id !== pick.existing?.id)) result.error = '「' + row.name + '」请选择已有' + label + '合集'
      else if (mode === 'create' && !name) result.error = '「' + row.name + '」请输入' + label + '合集名称'
      else if (used.has(key)) result.error = '多个组选择了同一个专属' + label + '合集「' + name + '」，请更换合集或修改名称'
      else if (match?.assigned) result.error = '「' + name + '」已分配给分组，请选择其他专属合集'
      else if (match && !match.active) result.error = '「' + name + '」已停用，请选择其他合集'
      else if (match && (template[kind + '_collection_ids'] || []).includes(match.id)) result.error = '「' + name + '」已是共用合集，请选择其他合集或不创建'
      else if (mode === 'create' && match) result.error = '已有同名' + label + '合集「' + name + '」，请切换到「选择已有」或修改名称'
      else if (mode === 'create' && [...name].length > 120) result.error = '「' + row.name + '」的合集名称超过 120 字'
      if (result.error) return result
      used.add(key)
      if (mode === 'existing') {
        change[kind] = { id: match.id }
        reused++
      } else if (mode === 'create') {
        change[kind] = { name }
        created.push(label + ' · ' + name)
      }
    }
    result.changes.push(change)
    result.reused += reused
    result.created.push(...created)
  }
  return result
}
