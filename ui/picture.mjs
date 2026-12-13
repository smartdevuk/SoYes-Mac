// Read the same timeline the buffered speaker should be playing. A seek
// or a pause on the input becomes visible only when its sound is due.
export class PictureClock {
  samples = new Array(512)
  index = 0
  count = 0

  push(tick, seconds, playing) {
    this.samples[this.index] = { tick, seconds, playing }
    this.index = (this.index + 1) % this.samples.length
    this.count = Math.min(this.count + 1, this.samples.length)
  }

  at(tick, delay) {
    const max = this.samples.length
    for (let i = 0; i < this.count; i++) {
      const point = this.samples[(this.index + max - i - 1) % max]
      const age = tick - clampDelay(delay) - point.tick
      if (age >= 0) {
        return {
          seconds: point.seconds + (point.playing ? Math.min(45, age) / 1000 : 0),
          playing: point.playing && age < 140,
        }
      }
    }
    return { seconds: 0, playing: false }
  }
}

export const clampDelay = (n) =>
  Number.isFinite(n) ? Math.min(8000, Math.max(0, Math.round(n / 10) * 10)) : 1800

export function estimate(samples) {
  if (samples.length !== 3 || !samples.every(Number.isFinite)) return null
  const [a, b, c] = [...samples].sort((x, y) => x - y)
  if (a < 90 || c > 8500 || Math.min(b - a, c - b) > 280) return null
  // Tapping adds reaction time. Give an editable estimate, never a
  // promise about the actual speaker's buffer depth.
  return clampDelay(b - 180)
}
