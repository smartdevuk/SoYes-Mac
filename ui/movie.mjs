import { Soundtrack } from './soundtrack.mjs'
import { PictureClock, destination } from './picture.mjs'

// No filesystem paths cross the bridge. An audio element decodes the chosen
// file into a silent graph. The picture has a separate, permanently muted
// cursor. Only small encoded audio batches reach the native controller.
export class Movie extends Soundtrack {
  clock = new PictureClock()
  sound = new Audio()
  correction = 0
  moving = false
  position = 0

  constructor(picture, room, ids, delay, call, render, fail, online = false) {
    super(room, ids, call, fail)
    Object.assign(this, { picture, delay, render, online })
    this.sound.preload = 'auto'
    this.sound.onerror = () =>
      this.fault('This file cannot be decoded here. Try an MP4 with stereo AAC.')
    this.sound.onplaying = () => {
      this.moving = true
    }
    this.sound.onseeked = () => {
      if (!this.sound.seeking) {
        this.moving = !this.sound.paused && this.sound.readyState >= 3
        this.waitingForSeek = false
      }
    }
    for (const evt of ['pause', 'ended', 'waiting', 'seeking'])
      this.sound.addEventListener(evt, () => {
        this.moving = false
      })
    this.picture.muted = true
  }

  // Some desktop engines need the initial media request during the user's
  // confirmation, before the asynchronous room handshake. The picture is
  // muted and held immediately. Only the soundtrack advances on connection.
  preparePicture() {
    const p = this.picture
    p.muted = true
    p.play().catch(() => {})
    p.pause()
  }
  preview(seconds) {
    if (this.closed || !this.ready) return
    this.previewAt = destination(seconds, this.picture.duration)
    this.showPreview()
  }
  showPreview() {
    const p = this.picture
    if (!p.paused) p.pause()
    // Coalesce input to one outstanding decode. This cursor is muted and
    // independent of the soundtrack. Nothing is sent to Sonos on a drag.
    if (!p.seeking && Math.abs(this.previewAt - p.currentTime) > 0.04) {
      p.currentTime = this.previewAt
    }
  }
  cancelPreview() {
    this.previewAt = undefined
    this.correction = -Infinity
  }
  seek(seconds) {
    this.cancelPreview()
    if (this.closed || !this.ready || !Number.isFinite(seconds)) return
    this.holdStart = false
    const cursor = destination(seconds, this.picture.duration)
    if (this.online) {
      this.resumeAfterSeek = !!this.resumeAfterSeek || !this.sound.paused
      this.sound.pause()
      this.seekStarted = performance.now()
    }
    this.clock.reset(cursor)
    this.position = cursor
    this.moving = false
    this.picture.pause()
    this.picture.currentTime = cursor
    this.sound.currentTime = cursor
    this.waitingForSeek = this.sound.seeking
    this.lastRender = -Infinity
    this.tick()
  }
  skip(seconds) {
    this.seek(this.position + seconds)
  }
  async toggle() {
    if (!this.ready || this.closed) return
    if (!this.sound.paused || this.resumeAfterSeek) {
      this.resumeAfterSeek = false
      this.sound.pause()
      return
    }
    if (this.sound.ended) this.seek(0)
    if (this.online && (this.picture.seeking || this.sound.seeking)) {
      this.resumeAfterSeek = true
      this.seekStarted = performance.now()
      return
    }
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
    // For remote media, do not send speech over the old frame during a
    // network seek. A second pause or Measure cancels the pending resume.
    if (this.resumeAfterSeek && this.ready && this.previewAt === undefined) {
      if (!s.seeking && !p.seeking && p.readyState >= 2) {
        this.resumeAfterSeek = false
        this.toggle()
      } else if (now - this.seekStarted > 15000) {
        this.resumeAfterSeek = false
        this.fault('The video stalled. Check the connection and reopen this result.')
        return
      }
    }
    if (!this.holdStart && !this.waitingForSeek && !s.seeking) {
      this.clock.push(now, s.currentTime, this.moving && !s.paused)
    }
    if (this.previewAt !== undefined && this.ready) {
      this.showPreview()
      return
    }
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
    if (moving && p.paused && !p.seeking)
      p.play().catch((e) => {
        if (e.name !== 'AbortError') this.fault('Cannot show this video. Try an MP4 file.')
      })
    this.position = target.seconds
    if (!(this.lastRender > now - 120)) {
      this.lastRender = now
      this.render({
        playing: !s.paused || !!this.resumeAfterSeek,
        seeking: this.waitingForSeek || !!this.resumeAfterSeek,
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
    clearTimeout(this.gestureTimer)
    clearTimeout(this.connectTimer)
    super.close()
    this.sound.pause()
    this.picture.pause()
    this.sound.onerror = null
    this.sound.onseeked = null
    this.sound.removeAttribute('src')
    this.sound.load()
  }
}
