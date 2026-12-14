// Tab-only display delay. Compressed frames stay in a small RAM queue.
// The selected surface is never persisted, uploaded or read via a site API.
import { ONLINE_DELAY_LIMIT } from './picture.mjs'
export const MAX_TAB_DELAY = ONLINE_DELAY_LIMIT
// Even a source producing one frame every 25 ms fits at maximum delay.
// The byte limit below still caps the compressed queue at 12 MiB.
const MAX_QUEUED_FRAMES = Math.ceil((MAX_TAB_DELAY + 500) / 25)
export function tabDelay(value) {
  return Number.isFinite(value)
    ? Math.max(0, Math.min(MAX_TAB_DELAY, Math.round(value / 10) * 10))
    : 1800
}
export const tabConstraints = {
  video: {
    displaySurface: 'browser',
    width: { max: 1280 },
    height: { max: 720 },
    frameRate: { max: 30 },
  },
  audio: {
    suppressLocalAudioPlayback: true,
    echoCancellation: false,
    autoGainControl: false,
    noiseSuppression: false,
  },
  selfBrowserSurface: 'exclude',
  systemAudio: 'exclude',
  surfaceSwitching: 'exclude',
  monitorTypeSurfaces: 'exclude',
}
export function validateTab(stream) {
  const track = stream.getVideoTracks()[0]
  if (!track || track.getSettings().displaySurface !== 'browser')
    throw Error('Choose a single browser tab. Windows and screens aren’t shared.')
  if (!stream.getAudioTracks().length) throw Error('Choose a tab with “Share tab audio” turned on.')
  return track
}
export class TabFrames {
  closed = false
  queue = []
  bytes = 0
  delay = 1800
  lastKey = -Infinity
  lastTime = -Infinity
  constructor(canvas, fail) {
    this.canvas = canvas
    this.ctx = canvas.getContext('2d', { alpha: false, desynchronized: true })
    this.fail = fail
  }
  static supported() {
    return !!(
      globalThis.VideoEncoder &&
      globalThis.VideoDecoder &&
      globalThis.MediaStreamTrackProcessor &&
      navigator.mediaDevices?.getDisplayMedia
    )
  }
  async start(track) {
    try {
      this.reader = new MediaStreamTrackProcessor({ track, maxBufferSize: 1 }).readable.getReader()
      const error = () => {
        if (!this.closed)
          this.fail(
            'The browser could not delay this tab. Try a smaller video or reopen in Chrome or Edge.',
          )
      }
      this.decoder = new VideoDecoder({ output: (frame) => this.draw(frame), error })
      this.encoder = new VideoEncoder({ output: (chunk) => this.enqueue(chunk), error })
      this.decoder.configure({ codec: 'vp8', optimizeForLatency: true })
      this.wait = setTimeout(() => {
        if (!this.shown && !this.closed)
          this.fail('No picture from this tab. Try another unprotected video.')
      }, 11000)
      while (!this.closed) {
        const { done, value } = await this.reader.read()
        if (done) break
        try {
          if (this.closed || this.encoder.encodeQueueSize > 3) continue
          const now = performance.now()
          if (now - this.lastTime < 25) continue
          this.lastTime = now
          const w = value.displayWidth,
            h = value.displayHeight
          const scale = Math.min(1, 1280 / w, 720 / h)
          const width = Math.max(2, 2 * Math.floor((w * scale) / 2)),
            height = Math.max(2, 2 * Math.floor((h * scale) / 2))
          if (!this.width || Math.abs(width / height - this.width / this.height) > 0.02) {
            this.width = width
            this.height = height
            this.encoder.configure({
              codec: 'vp8',
              width,
              height,
              bitrate: 3800000,
              framerate: 30,
              latencyMode: 'realtime',
            })
            this.lastKey = -Infinity
          }
          const keyFrame = now - this.lastKey >= 700
          if (keyFrame) this.lastKey = now
          const frame = new VideoFrame(value, { timestamp: Math.round(now * 1000) })
          try {
            this.encoder.encode(frame, { keyFrame })
          } finally {
            frame.close()
          }
        } finally {
          value.close()
        }
      }
      if (!this.closed) this.fail('Sharing ended.')
    } catch {
      if (!this.closed)
        this.fail('The browser cannot process this picture. Try Chrome or Edge on this computer.')
    }
  }
  enqueue(chunk) {
    if (this.closed) return
    const now = performance.now()
    if (
      this.queue.length >= MAX_QUEUED_FRAMES ||
      this.bytes + chunk.byteLength > 12 * 1024 * 1024 ||
      now - chunk.timestamp / 1000 > MAX_TAB_DELAY + 250
    ) {
      this.resync()
      return
    }
    this.queue.push(chunk)
    if (!this.shown && this.queue.length === 1) this.onFirstFrame?.(chunk.timestamp / 1000)
    this.bytes += chunk.byteLength
    this.drain()
  }
  setDelay(ms) {
    this.delay = tabDelay(ms)
    this.drain()
  }
  resync() {
    this.queue.length = 0
    this.bytes = 0
    this.lastKey = -Infinity
    this.needKey = true
    if (!this.shown) this.onFirstFrame?.(0)
  }
  drain() {
    clearTimeout(this.next)
    if (this.closed || !this.decoder) return
    const now = performance.now()
    while (this.queue.length) {
      const oldest = this.queue[0]
      const age = now - oldest.timestamp / 1000
      const remaining = this.delay - age - 4
      if (remaining > 1) {
        this.next = setTimeout(() => this.drain(), remaining)
        return
      }
      if (age > MAX_TAB_DELAY + 240 || this.decoder.decodeQueueSize > 12) {
        this.resync()
        return
      }
      this.queue.shift()
      this.bytes -= oldest.byteLength
      if (this.needKey && oldest.type !== 'key') continue
      this.needKey = false
      try {
        this.decoder.decode(oldest)
      } catch {
        this.fail('This tab stopped sending usable frames. Choose the tab again.')
        return
      }
    }
  }
  draw(frame) {
    try {
      if (this.closed) return
      if (this.canvas.width !== frame.displayWidth || this.canvas.height !== frame.displayHeight) {
        this.canvas.width = frame.displayWidth
        this.canvas.height = frame.displayHeight
      }
      this.ctx.drawImage(frame, 0, 0)
      if (!this.shown) this.onFirstFrame?.(0)
      this.shown = true
    } finally {
      frame.close()
    }
  }
  close() {
    if (this.closed) return
    this.closed = true
    clearTimeout(this.wait)
    clearTimeout(this.next)
    this.reader?.cancel().catch(() => {})
    for (const codec of [this.encoder, this.decoder])
      if (codec && codec.state !== 'closed') codec.close()
    this.queue.length = 0
    this.bytes = 0
    this.canvas.width = 1
    this.canvas.height = 1
  }
}
