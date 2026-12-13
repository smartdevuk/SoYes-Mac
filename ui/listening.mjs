// Shared, I/O-free planning for room changes. Always look up fresh speaker IDs.
export function plan(scene, rooms) {
  const wanted = new Set(scene.rooms.map((r) => r.id))
  const byID = new Map(rooms.map((r) => [r.id, r]))
  if (!wanted.has(scene.leader) || wanted.size !== scene.rooms.length)
    throw Error('Check the saved rooms.')
  const join = [],
    leave = [],
    quieter = [],
    louder = []
  for (const r of scene.rooms) {
    const live = byID.get(r.id)
    if (
      !live ||
      !live.online ||
      live.volume < 0 ||
      !Number.isInteger(r.volume) ||
      r.volume < 0 ||
      r.volume > 100
    )
      throw Error((r.name || 'A saved room') + ' is unavailable. Check the room and its volume.')
    if (r.id !== scene.leader && live.coordinator !== scene.leader) {
      if (live.coordinator === r.id && rooms.some((x) => x.id !== r.id && x.coordinator === r.id))
        throw Error(live.name + ' leads another group. Separate it first.')
      join.push(r.id)
    }
    if (r.volume < live.volume) quieter.push(r)
    if (r.volume > live.volume) louder.push(r)
  }
  if (byID.get(scene.leader).coordinator !== scene.leader) leave.push(scene.leader)
  for (const r of rooms) if (r.coordinator === scene.leader && !wanted.has(r.id)) leave.push(r.id)
  return { join, leave, quieter, louder }
}

export async function recall(scene, call, confirm, items, direct, select) {
  let current = await call('rooms')
  const p = plan(scene, current)
  const names = (ids) => ids.map((id) => current.find((r) => r.id === id).name).join(', ')
  const effects = [
    p.leave.length ? 'Separate ' + names(p.leave) + '.' : '',
    p.join.length ? 'Join ' + names(p.join) + '.' : '',
    p.louder.length
      ? 'Raise ' + p.louder.map((r) => r.name + ' to ' + r.volume + '%').join(', ') + '.'
      : '',
    items?.length ? 'Start ' + scene.source.title + ' and change playback.' : '',
  ].filter(Boolean)
  if (effects.length && !(await confirm('Run ' + scene.title + '?', effects.join(' ')))) return false
  if (effects.length) {
    const latest = await call('rooms')
    const signature = (rs) =>
      rs
        .map((r) => [r.id, r.coordinator, r.volume, r.online].join(':'))
        .sort()
        .join('|')
    if (signature(latest) !== signature(current))
      throw Error('Rooms changed. Check the levels and try again.')
  }
  const id = scene.leader
  for (const r of p.quieter) await call('volume', { id: r.id, value: r.volume })
  for (const room of p.leave) current = await call('leave', { id: room })
  for (const room of p.join) current = await call('join', { id: room, target: id })
  const verify = plan(scene, current)
  if (verify.join.length || verify.leave.length) throw Error('Sonos did not confirm the group.')
  select(id)
  // Keep existing mutes. Do not raise a room until its membership is confirmed.
  for (const r of scene.rooms) {
    if (
      current.find((x) => x.id === r.id).volume !== r.volume &&
      (!p.quieter.includes(r) || p.leave.length || p.join.length)
    )
      await call('volume', { id: r.id, value: r.volume })
    if (scene.tone)
      for (const key of ['bass', 'treble'])
        await call('admin.set', { id: r.id, key, value: scene.tone[key] })
  }
  if (items?.length) await call('start', { id, items, direct })
  if (scene.minutes) await call('admin.set', { id, key: 'sleep', value: scene.minutes * 60 })
  return true
}

// A temporary interruption should never overwrite a later change made in a
// different controller. Only restore unmodified levels in the same group.
export function hushPlan(group, saved) {
  if (!saved)
    return group
      .filter((r) => r.online && r.volume > 1 && !r.mute)
      .map((r) => ({
        id: r.id,
        leader: r.coordinator,
        from: r.volume,
        to: Math.floor(r.volume / 3),
      }))
  return saved.filter((x) =>
    group.some(
      (r) => r.id === x.id && r.coordinator === x.leader && r.online && !r.mute && r.volume === x.to,
    ),
  )
}

// Avoid false precision for live sources, shuffled queues and unloaded pages.
export function upcoming(now, page, offset, clock = Date.now()) {
  const eta = {}
  const first = now.index - 1 - offset
  if (
    now.state !== 'PLAYING' ||
    !['NORMAL', 'REPEAT_ALL'].includes(now.mode) ||
    !now.duration ||
    now.index <= 0 ||
    first < 0 ||
    !page.items[first]
  )
    return eta
  let wait = now.duration - now.position
  for (let n = first + 1; n < page.items.length && wait >= 0; n++) {
    eta[n] = new Date(clock + wait * 1000)
    if (!page.items[n].duration) break
    wait += page.items[n].duration
  }
  return eta
}
