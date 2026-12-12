import { empty, isSpoken } from './shared'
const node = new Audio()
node.volume = 0.25
let queue = [],
  index = -1,
  mode = 'NORMAL',
  timer,
  version = 0
let watch = () => {},
  listener = () => {}
let lastState = ''
function progress() {
  const i = queue[index]
  const sig = [
    index,
    version,
    node.paused,
    node.muted,
    node.volume,
    node.duration,
    Math.floor(node.currentTime),
    mode,
  ].join(':')
  if (lastState === sig) return
  lastState = sig
  watch(
    {
      ...empty,
      state: node.paused ? 'PAUSED_PLAYBACK' : 'PLAYING',
      position: Math.floor(node.currentTime || 0),
      duration: Math.floor(Number.isFinite(node.duration) ? node.duration : i?.duration || 0),
      item: i || {},
      volume: Math.round(node.volume * 100),
      mute: node.muted,
      index: index + 1,
      total: queue.length,
      mode,
    },
    { items: queue.slice(), total: queue.length, offset: 0, update: version },
  )
}
function source(i) {
  if (i.id?.startsWith('local_')) return '/audio/' + encodeURIComponent(i.id)
  if (/^https?:\/\//i.test(i.uri)) return i.uri
  if (i.uri?.startsWith('x-rincon-mp3radio://')) return i.uri.replace('x-rincon-mp3radio:', 'http:')
  throw Error('Choose a Sonos room to play this source.')
}
async function jump(n, sec = 0) {
  if (!queue[n]) throw Error('No more tracks in this direction.')
  const i = queue[n],
    src = source(i)
  index = n
  node.src = src
  if (sec > 0) node.currentTime = sec
  node.playbackRate = isSpoken(i) ? node.defaultPlaybackRate : 1
  await node.play()
  if (navigator.mediaSession)
    navigator.mediaSession.metadata = new MediaMetadata({
      title: i.title,
      artist: i.artist || '',
      album: i.album || '',
    })
  listener(i)
  progress()
}
function next(auto = false) {
  if (auto && mode.endsWith('ONE')) return jump(index)
  if (mode.includes('SHUFFLE') && queue.length > 1)
    return jump((index + 1 + Math.floor(Math.random() * (queue.length - 1))) % queue.length)
  if (index + 1 < queue.length) return jump(index + 1)
  if (mode === 'REPEAT_ALL') return jump(0)
  if (!auto) throw Error('End of queue')
}
node.onended = () =>
  Promise.resolve(next(true)).catch((e) =>
    window.dispatchEvent(new CustomEvent('notice', { detail: e.message })),
  )
node.onerror = () =>
  window.dispatchEvent(
    new CustomEvent('notice', {
      detail: 'This source could not be opened on this Mac. Check the connection and audio format.',
    }),
  )
for (const name of ['pause', 'playing', 'durationchange', 'volumechange', 'seeked'])
  node.addEventListener(name, progress)
export function monitor(f, onPlay) {
  watch = f
  listener = onPlay
  progress()
  timer = setInterval(progress, 1000)
  if (navigator.mediaSession)
    for (const [name, action] of Object.entries({
      play: 'play',
      pause: 'pause',
      nexttrack: 'next',
      previoustrack: 'previous',
    }))
      navigator.mediaSession.setActionHandler(name, () => local(action).catch(() => {}))
  return () => {
    clearInterval(timer)
    watch = listener = () => {}
  }
}
export async function local(action, { items, seconds, value, mode: m, index: n, to, next: after } = {}) {
  switch (action) {
    case 'start':
      source(items[0])
      queue = items.slice()
      version++
      await jump(0, seconds)
      break
    case 'append':
      if (!queue.length) {
        queue = items.slice()
        index = 0
        node.src = source(queue[0])
      } else queue.splice(after ? index + 1 : queue.length, 0, ...items)
      version++
      break
    case 'play':
      if (index < 0) throw Error('Choose something to play first.')
      await node.play()
      break
    case 'pause':
      node.pause()
      break
    case 'stop':
      node.pause()
      node.currentTime = 0
      break
    case 'previous':
      if (node.currentTime > 4 || index === 0) node.currentTime = 0
      else await jump(index - 1)
      break
    case 'next':
      await next()
      break
    case 'volume':
      node.volume = value / 100
      break
    case 'mute':
      node.muted = value
      break
    case 'mode':
      mode = m
      break
    case 'seek':
      node.currentTime = seconds
      break
    case 'speed':
      node.defaultPlaybackRate = value
      node.playbackRate = value
      break
    case 'queueJump':
      await jump(n - 1)
      break
    case 'queueClear':
      queue = []
      index = -1
      node.pause()
      node.removeAttribute('src')
      node.load()
      version++
      break
    case 'queueRemove': {
      const current = queue[index]
      queue.splice(n - 1, 1)
      version++
      if (!queue.length) await local('queueClear')
      else if (!queue.includes(current)) await jump(Math.min(index, queue.length - 1))
      else index = queue.indexOf(current)
      break
    }
    case 'queueMove': {
      const current = queue[index]
      queue.splice(to - 1, 0, ...queue.splice(n - 1, 1))
      index = queue.indexOf(current)
      version++
      break
    }
    default:
      throw Error('Choose a Sonos speaker for this control.')
  }
  progress()
}
