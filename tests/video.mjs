import test from 'node:test'
import assert from 'node:assert/strict'
import { Movie } from '../ui/movie.mjs'
import { PictureClock, destination } from '../ui/picture.mjs'
import { nextAudioBatch, Soundtrack } from '../ui/soundtrack.mjs'
import { TabFrames, tabConstraints, tabDelay, validateTab } from '../ui/tabFrames.mjs'

test('a seek paints its target now, then plays at speaker time without a stale frame', () => {
  const c = new PictureClock()
  c.push(1010, 111, true)
  c.reset(24)
  assert.deepEqual(c.at(3090, 1700), { seconds: 24, playing: false })
  c.push(3100, 24, true)
  assert.deepEqual(c.at(4799, 1700), { seconds: 24, playing: false })
  assert.deepEqual(c.at(4805, 1700), { seconds: 24.005, playing: true })
  c.reset(75)
  c.reset(0)
  assert.deepEqual(c.at(7000, 3000), { seconds: 0, playing: false })
  assert.equal(destination(100, 60), 59.95)
  assert.equal(destination(-20, 68), 0)
  assert.equal(destination(Infinity, 68), 0)
  assert.equal(destination(20, NaN), 0)
})

test('only a single browser tab with audio can be used', () => {
  assert.equal(tabConstraints.selfBrowserSurface, 'exclude')
  assert.equal(tabConstraints.surfaceSwitching, 'exclude')
  assert.equal(tabConstraints.systemAudio, 'exclude')
  assert.ok(tabConstraints.audio.suppressLocalAudioPlayback)
  const make = (kind, audio) => ({
    getVideoTracks: () => [{ getSettings: () => ({ displaySurface: kind }) }],
    getAudioTracks: () => (audio ? [{}] : []),
  })
  for (const kind of ['window', 'monitor', undefined])
    assert.throws(() => validateTab(make(kind, true)), /single browser tab/)
  assert.throws(() => validateTab(make('browser', false)), /Share tab audio/)
  assert.ok(validateTab(make('browser', true)))
})

test('tab timing is capped, and an overloaded video queue discards stale data', () => {
  assert.equal(tabDelay(-10), 0)
  assert.equal(tabDelay(1332), 1330)
  assert.equal(tabDelay(5400), 5400)
  assert.equal(tabDelay(8000), 7000)
  assert.equal(tabDelay(NaN), 1800)
  const canvas = { getContext: () => ({}), width: 800, height: 600 }
  const frames = new TabFrames(canvas, () => assert.fail('unexpected error'))
  const chunk = (size, age = 0) => ({
    timestamp: (performance.now() - age) * 1000,
    byteLength: size,
    type: 'key',
  })
  frames.setDelay(8000)
  assert.equal(frames.delay, 7000)
  for (let i = 0; i < 211; i++) frames.enqueue(chunk(1024, 7000 - i * 33))
  assert.equal(frames.queue.length, 211)
  assert.equal(frames.bytes, 211 * 1024)
  frames.enqueue(chunk(12 * 1024 * 1024))
  assert.equal(frames.queue.length, 0)
  assert.equal(frames.bytes, 0)
  frames.enqueue(chunk(1024, 7800))
  assert.equal(frames.queue.length, 0)
  assert.ok(frames.needKey)
  frames.enqueue(chunk(1024))
  frames.close()
  frames.close()
  assert.equal(frames.bytes, 0)
  assert.equal(canvas.width, 1)
})

test('a burst after a window resize drains without waiting, reordering or losing MP3 bytes', async () => {
  const original = Array.from({ length: 22 }, (_, i) =>
    String.fromCharCode(132 + i).repeat(2505 + (i % 4)),
  )
  const received = []
  let ready
  const block = new Promise((resolve) => {
    ready = resolve
  })
  const stream = Object.create(Soundtrack.prototype)
  Object.assign(stream, {
    id: 'room',
    queue: [],
    closed: false,
    async call(action, { audio }) {
      assert.equal(action, 'film.push')
      received.push(atob(audio))
      if (received.length === 1) await block
      return { ready: true }
    },
  })
  stream.queue.push(btoa(original[0]))
  const first = stream.send()
  assert.deepEqual(received, [original[0]])
  for (const s of original.slice(1)) {
    stream.queue.push(btoa(s))
    await stream.send()
  }
  assert.equal(received.length, 1)
  ready()
  await first
  assert.equal(stream.queue.length, 0)
  assert.ok(received.length < 7)
  assert.ok(received.every((d) => d.length <= 16384))
  assert.equal(received.join(''), original.join(''))
  const large = btoa('x'.repeat(16384))
  const pending = [large, large]
  assert.equal(nextAudioBatch(pending), large)
  assert.deepEqual(pending, [large])
})

test('metadata alone permits first play while a real online seek waits for its frame', async () => {
  let starts = 0
  const movie = Object.create(Movie.prototype)
  Object.assign(movie, {
    online: true,
    ready: true,
    closed: false,
    context: { state: 'running' },
    picture: { readyState: 1, seeking: false },
    sound: {
      paused: true,
      seeking: false,
      play() {
        starts++
      },
      pause() {},
    },
  })
  await movie.toggle()
  assert.equal(starts, 1)
  movie.picture.seeking = true
  await movie.toggle()
  assert.equal(starts, 1)
  assert.ok(movie.resumeAfterSeek)
  await movie.toggle()
  assert.equal(movie.playing, false)
  assert.equal(starts, 1)
})
