// One worklet block covers 96–105 ms. A window or full-screen change
// can deliver many callbacks at once. Share a single bounded allowance
// between the encoder and the relay, including when HTTP is slow.
const MAX_PENDING = 24
const MAX_PUSH_BYTES = 16384

// Never wait to fill a batch. If a previous request was delayed, drain
// several whole MP3 blocks at once, in order, within the relay's byte cap.
// Padded Base64 blocks must be decoded before joining.
export function nextAudioBatch(queue) {
  const first = queue.shift()
  if (!queue.length) return first
  let bytes = atob(first)
  while (queue.length && bytes.length + (queue[0].length * 3) / 4 <= MAX_PUSH_BYTES)
    bytes += atob(queue.shift())
  return btoa(bytes)
}

// Live PCM goes straight to the existing encoder. The output to the device
// stays silent. Camera, microphone and filesystem access are not needed.
export class Soundtrack {
  closed = false
  connected = false
  ready = false
  queue = []
  sent = 0
  received = 0
  buffered = 0

  constructor(room, ids, call, fail) {
    Object.assign(this, { room, ids, call, fail })
    this.exit = () => this.close()
    window.addEventListener('pagehide', this.exit)
  }
  tick() {
    this.onStatus?.(this.ready, this.connected)
  }
  async start(url, stream) {
    try {
      const Context = window.AudioContext || window.webkitAudioContext
      if (!Context) throw Error('This desktop player does not support Web Audio.')
      try {
        this.context = new Context({ sampleRate: 44100 })
      } catch {
        this.context = new Context()
      }
      const ctx = this.context
      if (!ctx.audioWorklet || ![44100, 48000].includes(ctx.sampleRate))
        throw Error('Video sync needs Web Audio at 44.1 or 48 kHz.')
      const resume = ctx.resume()
      if (!stream) this.sound.src = url
      this.worker = new Worker('/film-worker.js')
      const workerReady = new Promise((resolve, reject) => {
        this.worker.onmessage = ({ data }) => {
          if (this.closed) return
          if (data === 'ready') {
            resolve()
            return
          }
          this.received++
          this.queue.push(data)
          if (this.queue.length > MAX_PENDING) {
            this.fault('Audio fell behind. Close other busy apps and try again.')
            return
          }
          this.send()
        }
        this.worker.onerror = () => {
          reject(Error('Encoder unavailable.'))
          this.fault('The soundtrack encoder stopped.')
        }
        this.worker.postMessage({ rate: ctx.sampleRate })
      })
      await Promise.all([resume, workerReady, ctx.audioWorklet.addModule('/film-tap.js')])
      if (this.closed) return
      this.node = new AudioWorkletNode(ctx, 'soyes-soundtrack', {
        outputChannelCount: [2],
        channelCount: 2,
        channelCountMode: 'explicit',
      })
      this.source = stream
        ? ctx.createMediaStreamSource(stream)
        : ctx.createMediaElementSource(this.sound)
      this.source.connect(this.node)
      this.node.onprocessorerror = () => this.fault('Audio processing stopped.')
      this.node.port.onmessage = ({ data }) => {
        if (this.closed) return
        if (++this.sent - this.received + this.queue.length > MAX_PENDING) {
          this.fault('Audio fell behind. Close other busy apps and try again.')
          return
        }
        this.worker.postMessage(data, [data[0].buffer, data[1].buffer])
      }
      const s = await this.call('film.open', { id: this.room.id, members: this.ids })
      this.id = s.id
      if (this.closed) {
        this.call('film.close', { id: s.id }).catch(() => {})
        return
      }
      this.node.connect(ctx.destination)
      this.interval = setInterval(() => this.tick(), this.sound ? 30 : 180)
      this.timeout = setTimeout(() => {
        if (!this.ready)
          this.fault('No soundtrack connection. Check the speaker, network and desktop firewall.')
      }, 25000)
      this.tick()
    } catch (e) {
      this.fault(e.message || 'Could not start this video.')
    }
  }

  async send() {
    if (this.sending || !this.id || this.closed) return
    this.sending = true
    try {
      while (!this.closed && this.queue.length) {
        const r = await this.call('film.push', { id: this.id, audio: nextAudioBatch(this.queue) })
        if (this.closed) return
        if (!r.ready) {
          this.buffered = 0
          if (this.ready) this.sound?.pause()
          this.ready = false
          this.connected = false
        } else {
          this.connected = true
          if (!this.buffered) this.buffered = performance.now()
          this.ready = performance.now() - this.buffered > 1500
        }
      }
    } catch (e) {
      this.fault(e.message)
    } finally {
      this.sending = false
    }
  }

  fault(message) {
    if (this.closed) return
    this.close()
    this.fail(message)
  }
  close() {
    if (this.closed) return
    this.closed = true
    window.removeEventListener('pagehide', this.exit)
    clearInterval(this.interval)
    clearTimeout(this.timeout)
    this.worker?.terminate()
    this.node?.disconnect()
    this.source?.disconnect()
    this.context?.close().catch(() => {})
    if (this.id) this.call('film.close', { id: this.id }).catch(() => {})
    this.queue.length = 0
  }
}
