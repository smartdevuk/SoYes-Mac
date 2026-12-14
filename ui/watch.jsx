import React, { useState, useRef, useEffect } from 'react'
import { createRoot } from 'react-dom/client'
import {
  ArrowRight,
  ArrowLeft,
  MonitorPlay,
  Maximize,
  Minimize,
  ScreenShareOff,
  Speaker,
  AudioLines,
} from 'lucide-react'
import { Soundtrack } from './soundtrack.mjs'
import { TabFrames, tabDelay, MAX_TAB_DELAY, validateTab, tabConstraints } from './tabFrames.mjs'
import { SyncDial } from './SyncDial'
import './watch.css'

// The invitation only travels in the fragment. Exchange it once, erase
// the fragment and retain the independent, room-scoped key in memory.
let key = location.hash.slice(1)
history.replaceState(null, '', location.pathname)
async function request(path, body = {}) {
  const r = await fetch('/' + path, {
    method: 'POST',
    credentials: 'omit',
    cache: 'no-store',
    keepalive: path === 'stop',
    headers: { 'X-SoYes-Watch': key, 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  if (r.status === 403)
    throw Error(
      'This link has expired or has been used. Open the tab player again from Video in SoYes.',
    )
  const result = await r.json().catch(() => null)
  if (!r.ok || !result)
    throw Error(result?.error || 'Check SoYes is open and the room is connected.')
  return result
}
async function relay(op, data) {
  if (op === 'film.open') {
    await request('open')
    return { id: 'tab' }
  }
  if (op === 'film.push') return request('push', { audio: data.audio })
  if (op === 'film.close') return request('stop')
  throw Error('Unknown tab action')
}
function stopTracks(stream) {
  stream?.getTracks().forEach((t) => t.stop())
}

// An explicit local timing cue on the existing speaker stream. It can be
// checked with the original tab paused, without starting a second player.
function TimingCheck({ sound, delay, adjust, close }) {
  const box = useRef(),
    timer = useRef()
  const [phase, set] = useState('idle')
  const busy = phase === 'waiting' || phase === 'pulse'
  useEffect(() => {
    const dialog = box.current
    dialog.showModal()
    dialog.querySelector('button.start').focus()
    return () => {
      clearTimeout(timer.current)
      sound.node?.port.postMessage('cancel')
      dialog.close()
    }
  }, [sound])
  function cue() {
    if (busy || !sound.ready || sound.closed) return
    sound.node.port.postMessage('cue')
    set('waiting')
    timer.current = setTimeout(() => {
      set('pulse')
      timer.current = setTimeout(() => set('again'), 550)
    }, delay)
  }
  return (
    <dialog ref={box} className="timing" aria-labelledby="check-title" onCancel={close}>
      <h2 id="check-title">Check timing</h2>
      <p>
        Pause the original tab and check the room volume. The ring should light up on the first
        note.
      </p>
      <div className={'ring ' + phase} aria-hidden="true">
        <AudioLines />
      </div>
      <output>Picture +{delay} ms</output>
      <div className="timingButtons">
        <button disabled={busy || !delay} onClick={() => adjust(delay - 50)}>
          Sound first <small>−50 ms</small>
        </button>
        <button disabled={busy || delay >= MAX_TAB_DELAY} onClick={() => adjust(delay + 50)}>
          Ring first <small>+50 ms</small>
        </button>
      </div>
      <div className="timingButtons">
        <button className="start" disabled={busy} onClick={cue}>
          {busy ? 'Listen…' : phase === 'idle' ? 'Play test note' : 'Play again'}
        </button>
        <button onClick={close}>Done</button>
      </div>
    </dialog>
  )
}

function Watch({ info }) {
  const surface = useRef(),
    stage = useRef(),
    active = useRef(),
    timer = useRef()
  const [state, report] = useState(''),
    [problem, warn] = useState(''),
    [full, screen] = useState(false),
    [hidden, hide] = useState(false)
  const [firstFrame, scheduled] = useState(0)
  const [delay, change] = useState(tabDelay(info.delay))
  const [echo, local] = useState(false)
  const [checking, check] = useState(false)
  const running = ['Connecting', 'Buffering', 'Live'].includes(state)
  const supported = TabFrames.supported()
  function stop(message = '') {
    const s = active.current
    active.current = null
    scheduled(0)
    if (s) {
      s.frames?.close()
      stopTracks(s.stream)
      s.sound?.close()
    }
    if (document.fullscreenElement === stage.current) document.exitFullscreen().catch(() => {})
    clearTimeout(timer.current)
    check(false)
    hide(false)
    local(false)
    report('')
    warn(message)
  }
  useEffect(() => {
    const changed = () => screen(document.fullscreenElement === stage.current)
    const exit = () => stop()
    document.addEventListener('fullscreenchange', changed)
    window.addEventListener('pagehide', exit)
    return () => {
      document.removeEventListener('fullscreenchange', changed)
      window.removeEventListener('pagehide', exit)
      exit()
    }
  }, [])
  function tools() {
    clearTimeout(timer.current)
    hide(false)
    if (state === 'Live' && !checking) timer.current = setTimeout(() => hide(true), 3600)
  }
  useEffect(() => {
    tools()
    if (state !== 'Live') check(false)
  }, [state, full, checking])
  async function choose() {
    if (active.current) return
    const s = {}
    active.current = s
    const fail = (msg) => {
      if (active.current === s) stop(msg)
    }
    warn('')
    report('Choosing')
    try {
      const stream = await navigator.mediaDevices.getDisplayMedia(tabConstraints)
      if (active.current !== s) {
        stopTracks(stream)
        return
      }
      s.stream = stream
      const track = validateTab(stream)
      const audio = stream.getAudioTracks()[0]
      local(!audio.getSettings().suppressLocalAudioPlayback)
      for (const t of stream.getTracks())
        t.addEventListener('ended', () => fail('Sharing ended.'), { once: true })
      report('Connecting')
      s.frames = new TabFrames(surface.current, fail)
      s.frames.onFirstFrame = (tick) => {
        if (active.current === s) scheduled(tick)
      }
      s.frames.setDelay(delay)
      s.sound = new Soundtrack({}, [], relay, fail)
      s.sound.onStatus = (ready, connected) => {
        if (active.current === s) report(ready ? 'Live' : connected ? 'Buffering' : 'Connecting')
      }
      // Wait for the first valid frames before replacing the room's playback.
      s.frames.start(track)
      const start = performance.now()
      while (
        active.current === s &&
        !s.frames.shown &&
        !s.frames.bytes &&
        performance.now() - start < 6500
      ) {
        await new Promise((resolve) => setTimeout(resolve, 45))
      }
      if (active.current !== s) return
      if (!s.frames.shown && !s.frames.bytes) throw Error('No usable picture. Try a different tab.')
      await s.sound.start(null, stream)
    } catch (e) {
      if (e.name === 'NotAllowedError' || e.name === 'AbortError')
        fail('No tab shared. Your speakers were left alone.')
      else fail(e.message || 'Could not share this tab.')
    }
  }
  function adjust(value) {
    const d = tabDelay(value)
    active.current?.frames?.setDelay(d)
    change(d)
    tools()
  }
  async function expand() {
    try {
      if (document.fullscreenElement) await document.exitFullscreen()
      else await stage.current.requestFullscreen()
    } catch {
      warn('Full screen is unavailable in this window.')
    }
  }
  // The picker removes the launch button from the DOM. Keyboard focus
  // can land on the body, outside the player, after choosing a tab.
  useEffect(() => {
    if (!running || checking) return
    function keys(e) {
      if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey) return
      tools()
      if (e.key.toLowerCase() === 'f' && !e.repeat) {
        e.preventDefault()
        expand()
      }
      if (e.key === '+' || e.key === '-' || e.key === '=') {
        e.preventDefault()
        adjust(delay + (e.key === '-' ? -50 : 50))
      }
    }
    window.addEventListener('keydown', keys)
    return () => window.removeEventListener('keydown', keys)
  }, [state, checking, delay])
  return (
    <main
      ref={stage}
      className={(running ? 'watching ' : '') + (hidden ? 'hidden' : '')}
      onPointerMove={tools}
      onFocus={tools}
    >
      <canvas
        ref={surface}
        aria-label="Shared tab with picture delay"
        onDoubleClick={expand}
        onClick={tools}
      />
      {!running ? (
        <section className="intro">
          <div className="logo">
            <img src="/logo.svg" alt="" />
            So<span>Yes</span>
          </div>
          <h1>Watch a tab with Sonos</h1>
          <div className="room">
            <Speaker />
            {info.room}
          </div>
          {supported ? (
            <>
              <ol>
                <li>Open a video in another tab in this browser. Pause it while connecting.</li>
                <li>
                  Choose that tab below and turn on <b>Share tab audio</b>. This replaces playback
                  in your selected rooms.
                </li>
                <li>
                  Press play in the original tab, then return here to watch. Use the original tab to
                  pause or seek.
                </li>
              </ol>
              <button className="start" onClick={choose} disabled={!!state}>
                <MonitorPlay />
                {state ? 'Choose a tab…' : 'Choose a tab with sound'}
              </button>
              <p className="fine">
                Share only content you have permission to play. A rolling picture buffer stays in
                memory for timing. Only sound goes to Sonos. Keep SoYes open.
              </p>
            </>
          ) : (
            <p>
              Open a fresh link in desktop Chrome or Edge. This browser doesn’t provide the tab
              picker or low-latency video tools.
            </p>
          )}
          {info.limited && (
            <p>
              The room’s saved delay is over seven seconds. This player stops at seven seconds, so
              the picture may still be early.
            </p>
          )}
          {problem && <p role="alert">{problem}</p>}
        </section>
      ) : (
        <>
          <header>
            <span>
              <Speaker />
              {info.room}
            </span>
            {state === 'Live' && (
              <button
                className="check"
                onClick={() => check(true)}
                aria-label="Check timing"
                title="Check timing"
              >
                <AudioLines />
                <b>Check timing</b>
              </button>
            )}
            <button onClick={() => stop('Sharing stopped.')}>
              <ScreenShareOff />
              Stop sharing
            </button>
          </header>
          {checking && state === 'Live' && active.current?.sound && (
            <TimingCheck
              sound={active.current.sound}
              delay={delay}
              adjust={adjust}
              close={() => check(false)}
            />
          )}
          {state !== 'Live' ? (
            <SyncDial
              phase={state === 'Connecting' ? 'Connecting to Sonos…' : 'Preparing audio…'}
            />
          ) : firstFrame > 0 && !checking ? (
            <SyncDial startsAt={firstFrame + delay} delay={delay} />
          ) : null}
          <footer>
            <div className="controls">
              <span className="live">
                <i />
                {state}
              </span>
              <button
                disabled={!delay}
                onClick={() => adjust(delay - 50)}
                aria-label="Picture 50 ms earlier"
              >
                <ArrowLeft />
              </button>
              <label>
                Picture +{delay} ms
                <input
                  type="range"
                  min="0"
                  max={MAX_TAB_DELAY}
                  step="10"
                  aria-label="Picture delay in milliseconds"
                  value={delay}
                  onChange={(e) => adjust(+e.target.value)}
                />
              </label>
              <button
                disabled={delay >= MAX_TAB_DELAY}
                onClick={() => adjust(delay + 50)}
                aria-label="Picture 50 ms later"
              >
                <ArrowRight />
              </button>
              <button aria-label={full ? 'Exit full screen' : 'Full screen'} onClick={expand}>
                {full ? <Minimize /> : <Maximize />}
              </button>
            </div>
            <p>
              {delay === MAX_TAB_DELAY
                ? 'Maximum delay reached. If the picture is still early, this room may need a longer delay.'
                : 'Picture first? Increase the delay. Sound first? Decrease it.'}{' '}
              {echo ? 'If you hear an echo, turn down the computer’s speakers.' : ''}
            </p>
            {problem && <p role="alert">{problem}</p>}
          </footer>
        </>
      )}
    </main>
  )
}
async function start() {
  const root = createRoot(document.querySelector('#root'))
  if (!TabFrames.supported()) {
    root.render(
      <main>
        <section className="intro">
          <h1>Open in Chrome or Edge</h1>
          <p>
            This browser doesn’t support the tab player. Return to Video in SoYes and use Copy link.
            Paste it into desktop Chrome or Edge on this computer within five minutes.
          </p>
        </section>
      </main>,
    )
    return
  }
  try {
    const p = await request('claim')
    key = p.key
    root.render(<Watch info={p} />)
  } catch {
    root.render(
      <main>
        <section className="intro">
          <h1>Open a fresh player</h1>
          <p>
            Keep SoYes running. In Video, choose Open tab player. Each link works once on this
            computer for five minutes.
          </p>
        </section>
      </main>,
    )
  }
}
start()
