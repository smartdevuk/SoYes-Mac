import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  PictureClock,
  clampDelay,
  estimate,
  ONLINE_DELAY_LIMIT,
  LOCAL_DELAY_LIMIT,
} from '../ui/picture.mjs'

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

test('the countdown starts on the first moving sample and tracks a changed delay', () => {
  const clock = new PictureClock()
  assert.equal(estimate([5580, 5615, 5560]), 5400)
  assert.equal(ONLINE_DELAY_LIMIT, 7000)
  assert.equal(LOCAL_DELAY_LIMIT, 8000)
  // Long connection and decoder waits must not consume the picture delay.
  for (let t = 0; t < 30000; t += 25) clock.push(t, 31, false)
  assert.equal(clock.startsAt(30000, 5400), 0)
  for (let t = 30000; t <= 31500; t += 25) clock.push(t, 31 + (t - 30000) / 1000, true)
  assert.equal(clock.startsAt(31500, 5400), 35400)
  assert.equal(clock.startsAt(31500, 7000), 37000)
  assert.equal(clock.startsAt(31500, 0), 0)
  assert.equal(clock.at(36999, 7000).playing, false)
  assert.deepEqual(clock.at(37000, 7000), { seconds: 31, playing: true })
  clock.reset(125)
  assert.equal(clock.startsAt(31501, 7000), 0)
  clock.push(31600, 125, true)
  clock.reset(375)
  clock.push(31700, 375, false)
  assert.equal(clock.startsAt(32000, 5400), 0)
  clock.push(35000, 375, true)
  assert.equal(clock.startsAt(35000, 5400), 40400)
  assert.equal(clock.startsAt(40400, 5400), 0)
})

test('a wrapped history follows the first queued play, including brief pauses', () => {
  const c = new PictureClock()
  for (let t = 0; t <= 90000; t += 20) c.push(t, t / 1000, false)
  c.push(90010, 90, true)
  c.push(90300, 90.29, false)
  c.push(90500, 90.29, true)
  assert.equal(c.startsAt(90500, 8000), 98010)
  assert.equal(c.at(98010, 8000).playing, true)
  assert.equal(c.at(98305, 8000).playing, false)
  assert.equal(c.startsAt(98305, 8000), 98500)
  assert.equal(c.at(98500, 8000).playing, true)
})

test('an early playing event, stalled cursor and seek landing do not start a countdown', () => {
  const clock = new PictureClock()
  clock.reset(38)
  clock.observe(0, 38, false)
  for (let t = 30; t <= 750; t += 30) clock.observe(t, 38, true)
  assert.equal(clock.startsAt(750, 5400), 0)
  assert.deepEqual(clock.at(750, 0), { seconds: 38, playing: false })
  clock.observe(780, 38.02, true)
  assert.equal(clock.startsAt(780, 5400), 6180)
  clock.observe(870, 38.02, true)
  assert.ok(clock.at(870, 0).playing)
  clock.observe(930, 38.02, true)
  assert.equal(clock.at(930, 0).playing, false)
  clock.observe(1000, 38.03, false)
  clock.observe(1030, 38.03, true)
  assert.equal(clock.at(1030, 0).playing, false)
  clock.observe(1060, 38.04, true)
  assert.ok(clock.at(1060, 0).playing)
  clock.reset(64)
  clock.observe(1090, 64.0001, true)
  assert.equal(clock.startsAt(1090, 7000), 0)
  clock.observe(1120, 64.025, true)
  assert.equal(clock.startsAt(1120, 7000), 8120)
  clock.reset(0)
  clock.observe(1150, 0, true)
  assert.deepEqual(clock.at(1150, 0), { seconds: 0, playing: false })
})
