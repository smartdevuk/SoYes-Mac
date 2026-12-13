import test from 'node:test'
import assert from 'node:assert/strict'
import { timedMix } from '../ui/timedMix.mjs'
const song = (title, duration, artist = 'One') => ({ title, duration, id: title, artist })
test('Fits whole tracks, leaves the original list untouched and breaks artist runs', () => {
  const src = [song('A', 210), song('B', 197), song('C', 193, 'Two'), song('D', 450), song('E', 999)]
  const result = timedMix(src, 600)
  assert.deepEqual(
    result.map((s) => s.title),
    ['A', 'C', 'B'],
  )
  assert.equal(src[1].title, 'B')
  assert.equal(timedMix(src, 180).length, 0)
})
test('Fresh tracks get preference if they can finish within 15 seconds', () => {
  const src = [song('Old', 120), song('B', 280), song('C', 200), song('D', 107)]
  assert.deepEqual(
    timedMix(src, 600, new Set(['Old'])).map((s) => s.title),
    ['B', 'C', 'D'],
  )
  assert.deepEqual(
    timedMix(src.slice(0, 3), 600, new Set(['Old'])).map((s) => s.title),
    ['B', 'C', 'Old'],
  )
})
test('Skips duplicates and unknown lengths and never reuses a track', () => {
  assert.deepEqual(
    timedMix([song('A', 150), song(' a ', 150), song('B', 0), song('C', -1), song('D', 600.4)], 600),
    [song('A', 150)],
  )
  assert.deepEqual(timedMix([song('A', 150)], Number.MAX_SAFE_INTEGER), [])
})
test('Best possible length for every target on a small catalogue', () => {
  const pool = [47, 90, 133, 107, 512, 310, 302, 117].map((d, i) => song(String(i), d, String(i)))
  const options = new Set([0])
  for (const s of pool) for (const n of [...options]) options.add(n + s.duration)
  for (let n = 1; n < 1800; n += 3) {
    const mix = timedMix(pool, n)
    assert.equal(new Set(mix).size, mix.length)
    assert.equal(
      mix.reduce((sum, t) => sum + t.duration, 0),
      Math.max(...[...options].filter((s) => s <= n)),
    )
  }
})
