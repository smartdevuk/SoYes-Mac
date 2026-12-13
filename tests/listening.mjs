import test from 'node:test'
import assert from 'node:assert/strict'
import { hushPlan, plan, recall, upcoming } from '../ui/listening.mjs'
const r = (id, coord = id, volume = 24) => ({ id, coordinator: coord, volume, name: id, online: true })
const rooms = [r('A'), r('B', 'A'), r('C')]
const scene = {
  title: 'Coffee',
  leader: 'A',
  rooms: [r('A', 'A', 16), r('C', 'A', 12)],
  minutes: 30,
  tone: { bass: -1, treble: 2 },
}
test('preflight every speaker, keep other groups intact', () => {
  assert.throws(() => plan(scene, rooms.slice(0, 2)), /unavailable/)
  assert.throws(() => plan(scene, [...rooms, r('D', 'C')]), /another group/)
  assert.throws(() => plan(scene, [rooms[0], { ...rooms[2], online: false }]))
})
test('reduce before joining, keep mute and time the new group', async () => {
  const live = structuredClone(rooms),
    calls = []
  const call = async (op, q) => {
    if (op === 'rooms') return structuredClone(live)
    calls.push([op, q.id, q.key, q.value])
    const x = live.find((r) => r.id === q.id)
    if (op === 'volume') x.volume = q.value
    if (op === 'join' || op === 'leave') x.coordinator = q.target || q.id
    return structuredClone(live)
  }
  assert.equal(
    await recall(
      scene,
      call,
      async () => true,
      null,
      false,
      () => {},
    ),
    true,
  )
  assert.deepEqual(
    calls.map((a) => a[0]),
    [
      'volume',
      'volume',
      'leave',
      'join',
      'admin.set',
      'admin.set',
      'admin.set',
      'admin.set',
      'admin.set',
    ],
  )
  assert.deepEqual(calls.at(-1), ['admin.set', 'A', 'sleep', 1800])
  assert.deepEqual(
    live.map((x) => x.coordinator),
    ['A', 'B', 'A'],
  )
})
test('no writes on cancellation or group drift', async () => {
  let reads = 0
  const call = async (op) => {
    assert.equal(op, 'rooms')
    return ++reads === 3 ? [...rooms, r('D', 'C')] : rooms
  }
  assert.equal(await recall(scene, call, async () => false), false)
  await assert.rejects(
    recall(scene, call, async () => true),
    /changed/,
  )
})
test('temporary dip ignores manual changes, mutes and regrouping', () => {
  const moves = hushPlan(rooms)
  assert.equal(moves[0].to, 8)
  assert.equal(hushPlan([r('A', 'A', 8), r('B', 'A', 7), r('C', 'A', 8)], moves).length, 1)
  assert.equal(hushPlan([{ ...r('A', 'A', 8), mute: true }], moves).length, 0)
})
test('queue estimates stop when a duration is missing', () => {
  const n = { state: 'PLAYING', mode: 'NORMAL', duration: 120, position: 60, index: 81 }
  const page = { items: [{}, { duration: 30 }, {}, { duration: 42 }] }
  assert.deepEqual(upcoming(n, page, 80, 0), { 1: new Date(60000), 2: new Date(90000) })
  assert.deepEqual(upcoming({ ...n, mode: 'SHUFFLE' }, page, 80), {})
  assert.deepEqual(upcoming(n, page, 160), {})
})
