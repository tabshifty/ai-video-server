function nameKey(value) {
  return value.trim().replace(/\s+/g, ' ').toLowerCase()
}

export function pendingActorNames(names, actors) {
  const seen = new Set(actors.flatMap(actor => [actor.name, ...(actor.aliases || [])]).map(nameKey))
  return (names || '').split('、').filter(name => {
    const key = nameKey(name)
    if (!key || seen.has(key)) return false
    seen.add(key)
    // 后端用发行资料的原始姓名校验核对请求。
    return true
  })
}

export function actorsChanged(tokens, actors) {
  const saved = new Set(actors.map(actor => actor.id))
  return tokens.length !== saved.size || tokens.some(token => !saved.has(token))
}

// 已保存的名单由服务端决定，保留基本信息里尚未提交的手动增加与移除。
export function reconcileActorTokens(previous, tokens, current) {
  const saved = new Set(previous.map(actor => actor.id))
  const selected = new Set(tokens)
  const names = new Set(current.map(actor => nameKey(actor.name)))
  const result = new Set()
  for (const actor of current) {
    if (!saved.has(actor.id) || selected.has(actor.id)) result.add(actor.id)
  }
  for (const token of tokens) {
    if (!saved.has(token) && !names.has(nameKey(token))) result.add(token)
  }
  return [...result]
}
