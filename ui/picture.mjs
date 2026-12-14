export const ONLINE_DELAY_LIMIT = 7000
export const LOCAL_DELAY_LIMIT = 8000

// Hold a new seek target immediately, then follow the buffered speaker's
// timeline as the corresponding audio starts or pauses.
export class PictureClock {
  samples = new Array(512)
  index = 0
  count = 0
  anchor = 0
  advancedAt = -Infinity

  // After a deliberate jump there are no valid samples before the new
  // cursor. Show that frame until its soundtrack reaches the speakers.
  reset(seconds = 0) {
    this.index = this.count = 0
    this.anchor = seconds
    this.advancedAt = -Infinity
  }

  // WebKit can fire "playing" hundreds of milliseconds before its
  // media cursor moves. Require real progress first, then tolerate
  // harmless rounding between samples. Never infer motion from volume,
  // since a film may open in complete silence.
  observe(tick, seconds, requested) {
    const previous = this.count ? this.point(this.count - 1).seconds : this.anchor
    if (!requested) this.advancedAt = -Infinity
    else if (seconds - previous > 0.001) this.advancedAt = tick
    this.push(tick, seconds, requested && tick - this.advancedAt < 140)
  }

  push(tick, seconds, playing) {
    this.samples[this.index] = { tick, seconds, playing }
    this.index = (this.index + 1) % this.samples.length
    this.count = Math.min(this.count + 1, this.samples.length)
  }

  // Split the circular history at the audible time. A 7 s delay spans
  // hundreds of samples, but only the neighbouring samples matter here.
  upperBound(wanted) {
    let lo = 0,
      hi = this.count
    while (lo < hi) {
      const mid = (lo + hi) >> 1
      if (this.point(mid).tick <= wanted) lo = mid + 1
      else hi = mid
    }
    return lo
  }
  point(offset) {
    const n = this.samples.length
    return this.samples[(this.index + n - this.count + offset) % n]
  }
  at(tick, delay) {
    const wanted = tick - clampDelay(delay)
    const end = this.upperBound(wanted)
    if (!end) return { seconds: this.anchor, playing: false }
    const point = this.point(end - 1)
    const age = wanted - point.tick
    return {
      seconds: point.seconds + (point.playing ? Math.min(45, age) / 1000 : 0),
      playing: point.playing && age < 140,
    }
  }

  // Only an advancing sample schedules a picture. Silence during a
  // connection, decoder stall or seek has no countdown of its own.
  startsAt(tick, delay) {
    const offset = clampDelay(delay)
    for (let i = this.upperBound(tick - offset); i < this.count; i++) {
      const point = this.point(i)
      if (point.playing) return point.tick + offset
    }
    return 0
  }
}

export const destination = (seconds, duration) =>
  Number.isFinite(seconds) && Number.isFinite(duration)
    ? Math.max(0, Math.min(duration - 0.05, seconds))
    : 0

export const clampDelay = (n) =>
  Number.isFinite(n) ? Math.min(LOCAL_DELAY_LIMIT, Math.max(0, Math.round(n / 10) * 10)) : 1800

export function estimate(samples) {
  if (samples.length !== 3 || !samples.every(Number.isFinite)) return null
  const [a, b, c] = [...samples].sort((x, y) => x - y)
  if (a < 90 || c > LOCAL_DELAY_LIMIT + 500 || Math.min(b - a, c - b) > 280) return null
  // Tapping adds reaction time. Give an editable estimate, never a
  // promise about the actual speaker's buffer depth.
  return clampDelay(b - 180)
}
