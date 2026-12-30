const maximum = 7 * 24 * 60

export function watchMinutes(amount: number | string, unit: number) {
  if (typeof amount === 'string' && !/^\d+$/.test(amount.trim())) return null
  const n = Number(amount)
  const minutes = n * unit
  return Number.isInteger(n) && [1, 60, 1440].includes(unit) && minutes >= 30 && minutes <= maximum
    ? minutes : null
}

export function watchInput(minutes = 30) {
  const unit = minutes % 1440 === 0 ? 1440 : minutes % 60 === 0 ? 60 : 1
  return { amount: minutes / unit, unit }
}

export function formatWatchInterval(minutes = 30) {
  const { amount, unit } = watchInput(minutes)
  return amount + (unit === 1440 ? ' 天' : unit === 60 ? ' 小时' : ' 分钟')
}

type WatchGroup = {
  root?: boolean, series_id?: string, confirmed?: boolean, series_completed?: boolean,
  watching?: boolean, inherited_watch?: boolean
}

export function watchState(group: WatchGroup) {
  if (group.series_completed) return 'ended'
  if (!group.root && (!group.series_id || !group.confirmed)) return 'unconfirmed'
  if (group.watching) return 'active'
  return group.inherited_watch ? 'inherited' : 'off'
}
