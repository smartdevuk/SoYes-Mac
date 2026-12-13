import { PictureClock } from './picture.mjs'

// No filesystem paths cross the bridge. An audio element decodes the chosen
// file into a silent graph. The picture has a separate, permanently muted
// cursor. Only small encoded audio batches reach the native controller.
export class Movie {
  clock = new PictureClock()
  sound = new Audio()
  closed = false
  connected = false
  ready = false
  queue = []
  sent = 0
  received = 0
  buffered = 0
  stalls = 0
  correction = 0
  moving = false
  position = 0

  constructor(picture, room, ids, delay, call, render, fail) {
    Object.assign(this, { picture, room, ids, delay, call, render, fail })
    this.sound.preload = 'auto'
    this.sound.onerror = () =>
      this.fault('This file cannot be decoded here. Try an MP4 with stereo AAC.')
    this.sound.onplaying = () => {
      this.moving = true
    }
    for (const evt of ['pause', 'ended', 'waiting', 'seeking'])
      this.sound.addEventListener(evt, () => {
        this.moving = false
      })
    this.picture.muted = true
    this.exit = () => this.close()
    window.addEventListener('pagehide', this.exit)
  }

  async start(url) {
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
      this.sound.src = url
      this.worker = new Worker('/film-worker.js')
      const workerReady = new Promise((resolve, reject) => {
        this.worker.onmessage = ({ data }) => {
          if (data === 'ready') {
            resolve()
            return
          }
          this.received++
          this.queue.push(data)
          if (this.queue.length > 12) {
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
      this.source = ctx.createMediaElementSource(this.sound)
      this.source.connect(this.node)
      this.node.onprocessorerror = () => this.fault('Audio processing stopped.')
      this.node.port.onmessage = ({ data }) => {
        if (this.closed) return
        if (++this.sent - this.received > 15) {
          this.fault('This device cannot encode the soundtrack fast enough.')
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
      this.interval = setInterval(() => this.tick(), 30)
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
        const r = await this.call('film.push', { id: this.id, audio: this.queue.shift() })
        if (this.closed) return
        if (!r.ready) {
          this.buffered = 0
          if (this.ready) this.sound.pause()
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
  seek(seconds) {
    if (!this.closed && this.ready)
      this.sound.currentTime = Math.max(0, Math.min(this.picture.duration - 0.05, seconds))
  }
  async toggle() {
    if (!this.ready || this.closed) return
    if (!this.sound.paused) {
      this.sound.pause()
      return
    }
    if (this.sound.ended) this.sound.currentTime = 0
    try {
      await this.context.resume()
      if (!this.closed) await this.sound.play()
    } catch (e) {
      if (e.name !== 'AbortError') this.fault('Unable to play the soundtrack.')
    }
  }
  tick() {
    if (this.closed) return
    const now = performance.now(),
      s = this.sound,
      p = this.picture
    this.clock.push(now, s.currentTime, this.moving && !s.paused && !s.seeking)
    const target = this.clock.at(now, this.delay)
    const moving = this.ready && target.playing && target.seconds < p.duration - 0.05
    if (!moving && !p.paused) p.pause()
    const error = target.seconds - p.currentTime
    const drift = Math.abs(error)
    // Correct small errors gradually. A discontinuity like a seek needs
    // a new frame now, rather than a long period of sped-up playback.
    if (
      !p.seeking &&
      (drift > 0.75 || (drift > (moving ? 0.135 : 0.045) && now - this.correction > 600))
    ) {
      this.correction = now
      p.currentTime = Math.min(target.seconds, p.duration - 0.02)
    }
    const rate = moving && drift > 0.035 && drift < 0.135 ? 1 + Math.sign(error) * 0.025 : 1
    if (Math.abs(p.playbackRate - rate) > 0.001) p.playbackRate = rate
    if (moving && p.paused)
      p.play().catch((e) => {
        if (e.name !== 'AbortError') this.fault('Cannot show this video. Try an MP4 file.')
      })
    this.position = target.seconds
    if (!(this.lastRender > now - 120)) {
      this.lastRender = now
      this.render({
        playing: !s.paused,
        ended: s.ended,
        ready: this.ready,
        position: target.seconds,
        moving,
        connected: this.connected,
      })
    }
  }
  close() {
    if (this.closed) return
    this.closed = true
    window.removeEventListener('pagehide', this.exit)
    clearInterval(this.interval)
    clearTimeout(this.timeout)
    this.sound.pause()
    this.picture.pause()
    this.sound.onerror = null
    this.sound.removeAttribute('src')
    this.sound.load()
    this.worker?.terminate()
    this.node?.disconnect()
    this.source?.disconnect()
    this.context?.close().catch(() => {})
    if (this.id) this.call('film.close', { id: this.id }).catch(() => {})
    this.queue.length = 0
  }
}
