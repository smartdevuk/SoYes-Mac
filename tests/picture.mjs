import { test } from 'node:test'
import assert from 'node:assert/strict'
import { PictureClock, clampDelay, estimate } from '../ui/picture.mjs'

test('Delayed playback preserves seeks and pauses across the history buffer', () => {
  const clock = new PictureClock()
  for (let t = 0; t <= 30000; t += 25) clock.push(t, t / 1000, true)
  for (let t = 30025; t <= 31000; t += 25) clock.push(t, 30, false)
  for (let t = 31025; t <= 32500; t += 25) clock.push(t, 120 + (t - 31025) / 1000, true)
  assert.deepEqual(clock.at(32000, 8000), { seconds: 24, playing: true })
  assert.deepEqual(clock.at(32202, 2202), { seconds: 30.002, playing: true })
  assert.deepEqual(clock.at(32250, 2200), { seconds: 30, playing: false })
  assert.deepEqual(clock.at(32250, 1200), { seconds: 120.025, playing: true })
  assert.equal(clock.at(35000, 400).playing, false)
  assert.equal(clock.at(0, 400).playing, false)
})
test('Reject inconsistent cues and clamp per-room adjustments', () => {
  assert.equal(estimate([2370, 2380, 2500]), 2200)
  assert.equal(estimate([6800, 2310, 2300]), 2130)
  assert.equal(estimate([6200, 4800, 1500]), null)
  assert.equal(estimate([NaN, 320, 330]), null)
  assert.equal(estimate([1000]), null)
  assert.equal(clampDelay(-130), 0)
  assert.equal(clampDelay(9900), 8000)
  assert.equal(clampDelay(undefined), 1800)
})
