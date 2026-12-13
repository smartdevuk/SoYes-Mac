import test from 'node:test'
import assert from 'node:assert/strict'
import { validVersion, newer, remaining, day } from '../ui/releases.mjs'

test('published releases compare numerically without offering downgrades', () => {
  for (const v of ['3.2.10', '3.10.0', '4.0.0']) assert.ok(newer(v, '3.2.9'))
  for (const v of ['3.2.9', '3.2.8', '2.99.900']) assert.ok(!newer(v, '3.2.9'))
  for (const v of [
    null,
    'x',
    '3.03.0',
    '3.3.0-rc.1',
    '4.0',
    '4.1.0/path',
    '3.2.1\n',
    '3.0.000',
    '3.2000000.1',
  ]) {
    assert.ok(!validVersion(v))
    assert.ok(!newer(v, '3.2.0'))
  }
})
test('updates wait a day after each attempt, including across restarts', () => {
  assert.equal(remaining(1, undefined), 0)
  assert.equal(remaining(5000, 5000), day)
  assert.equal(remaining(5000 + day - 1, 5000), 1)
  assert.equal(remaining(5000 + day, 5000), 0)
  assert.equal(remaining(3000, 5000), 0)
})
