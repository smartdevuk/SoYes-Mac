// Whole-song selection. The first path to each total wins, so the
// already-shuffled library stays varied and fresh songs have priority.
export function timedMix(pool, seconds, recent = new Set()) {
  if (!Number.isInteger(seconds) || seconds < 1 || seconds > 3600) return []
  const seen = new Set(),
    fresh = [],
    repeats = []
  const lower = (s) =>
    String(s || '')
      .trim()
      .toLowerCase()
      .replace(/\s+/g, ' ')
  for (const song of pool.slice(0, 100)) {
    if (!Number.isInteger(song.duration) || song.duration <= 0 || song.duration > seconds) continue
    const key = lower(song.artist) + '\n' + lower(song.title || song.id)
    if (seen.has(key)) continue
    seen.add(key)
    if (recent.has(song.id)) repeats.push(song)
    else fresh.push(song)
  }
  const via = new Int16Array(seconds + 1).fill(-1)
  via[0] = 0
  const songs = fresh.concat(repeats)
  let best = 0
  for (let i = 0; i < songs.length && best < seconds; i++) {
    if (i === fresh.length && best && seconds - best <= 15) break
    const d = songs[i].duration
    for (let t = seconds; t >= d; t--) {
      if (via[t] === -1 && via[t - d] !== -1) {
        via[t] = i
        if (t > best) best = t
      }
    }
  }
  const found = []
  for (let t = best; t > 0;) {
    const song = songs[via[t]]
    found.unshift(song)
    t -= song.duration
  }
  // Skip to a different artist when a nearby song can break a run.
  for (let i = 1; i < found.length; i++) {
    const last = lower(found[i - 1].artist)
    if (!last || lower(found[i].artist) !== last) continue
    const next = found.findIndex((s, j) => j > i && lower(s.artist) !== last)
    if (next >= 0) found.splice(i, 0, found.splice(next, 1)[0])
  }
  return found
}
