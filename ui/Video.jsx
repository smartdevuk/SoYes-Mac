import React, { useRef, useEffect, useState } from 'react'
import { createPortal } from 'react-dom'
import {
  Film,
  AudioLines,
  Play,
  Pause,
  X,
  ArrowLeft,
  ArrowRight,
  RotateCcw,
  RotateCw,
  Speaker,
  Scan,
  Volume2,
  VolumeX,
} from 'lucide-react'
import { Timeline, useCinemaScreen, useSubtitles } from './FilmControls'
import { call, useApp, time, Range } from './shared'
import { Movie } from './movie.mjs'
import { clampDelay, estimate, ONLINE_DELAY_LIMIT, LOCAL_DELAY_LIMIT } from './picture.mjs'
import { SyncDial } from './SyncDial'
import './Video.css'

function Delay({ movie, accept, done, maximum = LOCAL_DELAY_LIMIT }) {
  const [phase, set] = useState('idle'),
    [measured, remember] = useState(0),
    [count, total] = useState(0),
    [value, result] = useState(),
    [check, pulse] = useState('')
  const samples = useRef([]),
    start = useRef(0),
    timer = useRef()
  useEffect(() => {
    movie.pause()
    return () => {
      clearTimeout(timer.current)
      movie.node?.port.postMessage('cancel')
    }
  }, [])
  function emit() {
    if (!movie.ready || movie.closed) {
      set('retry')
      return
    }
    start.current = performance.now()
    movie.node.port.postMessage('cue')
    set('listen')
    timer.current = setTimeout(() => set('retry'), 9000)
  }
  function compare() {
    if (check || !movie.ready || movie.closed) return
    pulse('waiting')
    movie.node.port.postMessage('cue')
    timer.current = setTimeout(() => {
      pulse('beat')
      timer.current = setTimeout(() => pulse(''), 550)
    }, value)
  }
  function tap() {
    if (phase === 'idle' || phase === 'retry') {
      samples.current = []
      total(0)
      emit()
      return
    }
    if (phase === 'result') {
      accept(value)
      done()
      return
    }
    if (phase !== 'listen') return
    const delta = performance.now() - start.current
    if (delta < 90) return
    clearTimeout(timer.current)
    if (!movie.ready) {
      set('retry')
      return
    }
    samples.current.push(delta)
    if (samples.current.length === 3) {
      const n = estimate(samples.current)
      if (n === null) {
        set('retry')
        return
      }
      remember(n)
      result(Math.min(n, maximum))
      set('result')
    } else {
      total(samples.current.length)
      set('between')
      timer.current = setTimeout(emit, 850)
    }
  }
  return (
    <div className="cue">
      <AudioLines aria-hidden="true" />
      <h2>
        {phase === 'result'
          ? 'About ' + value + ' ms'
          : phase === 'retry'
            ? 'Let’s try that again'
            : phase === 'idle'
              ? 'Measure speaker delay'
              : 'Cue ' + (count + 1) + ' of 3'}
      </h2>
      <p>
        {phase === 'result'
          ? 'Check the timing by ear. The button should light up with the first note. Saw it first? Move the picture later.'
          : phase === 'retry'
            ? 'Check the speaker volume and wait for the first note each time.'
            : 'Check the volume. Listen for a soft double note from Sonos. Tap at the first note, three times. No microphone is used.'}
      </p>
      {phase === 'result' && (
        <>
          {measured > maximum && (
            <p>
              The estimate was {measured} ms. This player can delay the picture by up to{' '}
              {maximum / 1000} seconds.
            </p>
          )}
          <button
            className={'btn pulseCheck ' + check}
            onClick={compare}
            disabled={!!check}
            aria-live="polite"
          >
            {check === 'beat' ? 'Now' : check === 'waiting' ? 'Listen…' : 'Check timing'}
          </button>
          <div className="line cueAdjust" aria-label="Picture timing">
            <button
              className="btn"
              disabled={!!check || value === 0}
              onClick={() => result(clampDelay(value - 50))}
            >
              <ArrowLeft /> Earlier
            </button>
            <button
              className="btn"
              disabled={!!check || value === maximum}
              onClick={() => result(Math.min(maximum, clampDelay(value + 50)))}
            >
              Later <ArrowRight />
            </button>
          </div>
        </>
      )}
      <button
        autoFocus
        className="btn primary"
        disabled={phase === 'between' || !!check}
        onClick={tap}
      >
        {
          {
            idle: 'Play first cue',
            listen: 'I hear it',
            between: 'Listen…',
            result: 'Use ' + value + ' ms',
            retry: 'Try again',
          }[phase]
        }
      </button>
      <button className="see" onClick={done}>
        Cancel
      </button>
    </div>
  )
}

function Player({ file, room, group, done }) {
  const { prefs, patch, now, send, room: currentRoom, group: currentGroup } = useApp()
  const ref = useRef(),
    screen = useRef(),
    stage = useRef(),
    movie = useRef()
  const [length, duration] = useState(0),
    [started, launch] = useState(false),
    [needsAudio, requestAudio] = useState(false),
    [error, warn] = useState(''),
    [status, report] = useState({})
  const [measure, test] = useState(false),
    [draft, change] = useState(),
    [clean, hide] = useState(false),
    [hint, say] = useState(''),
    [fill, crop] = useState(false)
  const online = file.online === true
  const maximum = online ? ONLINE_DELAY_LIMIT : LOCAL_DELAY_LIMIT
  const setting = online ? 'webPictureDelay' : 'pictureDelay'
  const track = online ? '/movie/' + file.key + '/' : ''
  const [delay, update] = useState(() =>
    Math.min(
      maximum,
      clampDelay(prefs[setting]?.[room.coordinator] ?? prefs.pictureDelay?.[room.coordinator]),
    ),
  )
  const firstAction = useRef(null)
  const opened = useRef(false)
  const timer = useRef(),
    loading = useRef(),
    notice = useRef(),
    tap = useRef()
  const busy = useRef(false)
  function message(text) {
    clearTimeout(notice.current)
    say(text)
    notice.current = setTimeout(() => say(''), 3500)
  }
  const cinema = useCinemaScreen(stage, message)
  const captions = useSubtitles(screen, message)
  const sameRoom =
    currentRoom?.id === room.id &&
    currentGroup.length === group.length &&
    group.every((r) => currentGroup.some((c) => c.id === r.id))
  const hasVolume = status.ready && sameRoom && Number.isFinite(now?.volume) && now.volume >= 0
  async function volume(action, value) {
    if (!hasVolume) return
    try {
      await send(action, { id: room.id, group: group.length > 1, value })
    } catch (e) {
      message(e.message || 'Check the room connection.')
    }
  }
  useEffect(() => {
    const d = ref.current,
      video = screen.current
    d.showModal()
    const url = online ? track + 'video' : URL.createObjectURL(file)
    video.muted = true
    loading.current = setTimeout(
      () =>
        fail('The video did not finish opening. Try an MP4 with H.264 video and stereo AAC sound.'),
      15000,
    )
    video.src = url
    return () => {
      for (const h of [timer, loading, notice, tap]) clearTimeout(h.current)
      movie.current?.close()
      video.removeAttribute('src')
      video.load()
      if (online) call('film.releaseVideo', { key: file.key }).catch(() => {})
      else URL.revokeObjectURL(url)
      d.close()
    }
  }, [])
  function fail(message) {
    clearTimeout(loading.current)
    movie.current?.close()
    test(false)
    const decode = online && /mp4|decode|soundtrack\.|play this video/i.test(message || '')
    warn(
      decode
        ? 'This YouTube stream stopped or could not be decoded. Reopen the video or try another result.'
        : message || 'This video could not be played. Try MP4 with stereo AAC.',
    )
  }
  function inspect(e) {
    const v = e.currentTarget
    if (
      v.videoWidth &&
      Number.isFinite(v.duration) &&
      v.duration > 0 &&
      (online || v.audioTracks?.length !== 0)
    ) {
      clearTimeout(loading.current)
      if (!opened.current && online && file.start && file.start < v.duration)
        v.currentTime = file.start
      opened.current = true
      duration(v.duration)
    } else if (e.type === 'canplay') {
      clearTimeout(loading.current)
      loading.current = setTimeout(() => {
        if (!v.videoWidth || !Number.isFinite(v.duration) || v.duration <= 0)
          fail('Choose a video with a picture and a known length.')
        else if (!online && v.audioTracks?.length === 0)
          fail('No playable soundtrack found. Try an MP4 with stereo AAC sound.')
        else duration(v.duration)
      }, 650)
    }
  }
  // Start only after an explicit choice, once the speaker has its buffer.
  useEffect(() => {
    const m = movie.current
    if (!online || !status.ready || !firstAction.current || !m || m.closed) return
    const action = firstAction.current
    firstAction.current = null
    if (file.start && file.start < length) m.seek(file.start)
    if (action === 'measure') test(true)
    else m.toggle()
  }, [status.ready])
  // The focused confirmation, Enable audio, or Measure button disappears
  // on playback. Return shortcuts to the stage without stealing focus
  // from the volume, timeline or other controls the user is still using.
  useEffect(() => {
    if (
      started &&
      !needsAudio &&
      !error &&
      !measure &&
      !stage.current?.contains(document.activeElement)
    ) {
      stage.current?.focus({ preventScroll: true })
    }
  }, [started, needsAudio, error, measure, status.ready])
  function connect(action) {
    if (started || !length || movie.current || !sameRoom) return
    firstAction.current = online ? action : null
    launch(true)
    const m = new Movie(
      screen.current,
      room,
      group.map((r) => r.id),
      delay,
      call,
      report,
      fail,
      online,
    )
    movie.current = m
    if (online && file.start && file.start < length) {
      m.prepareStart(file.start)
    }
    m.preparePicture()
    const starting = m.start(online ? track + 'audio' : screen.current.src)
    // A suspended audio device can leave resume() pending indefinitely.
    // Offer a fresh direct gesture before anything is sent to the room.
    m.gestureTimer = setTimeout(() => {
      if (m.closed || m.context?.state !== 'suspended') return
      clearTimeout(m.connectTimer)
      requestAudio(true)
    }, 1200)
    m.connectTimer = setTimeout(
      () => m.fault('Couldn’t start audio. Check your sound output and room connection.'),
      20000,
    )
    starting.finally(() => {
      clearTimeout(m.gestureTimer)
      clearTimeout(m.connectTimer)
      if (!m.closed) requestAudio(false)
    })
  }
  function enableAudio() {
    const m = movie.current
    if (!m || m.closed) return
    requestAudio(false)
    m.preparePicture()
    m.connectTimer = setTimeout(
      () =>
        m.fault('Audio is still paused. Check your computer’s sound output and reopen the video.'),
      10000,
    )
    m.context
      .resume()
      .catch(() => m.fault('Audio could not start. Check your computer’s sound output.'))
  }
  function adjust(value, save = true) {
    const n = Math.min(maximum, clampDelay(value))
    update(n)
    if (movie.current) movie.current.delay = n
    if (save) patch((p) => ({ [setting]: { ...p[setting], [room.coordinator]: n } }))
  }
  function tools() {
    clearTimeout(timer.current)
    hide(false)
    if (status.playing && status.moving && !measure && draft === undefined && !busy.current)
      timer.current = setTimeout(() => hide(true), 3300)
  }
  useEffect(() => {
    tools()
  }, [status.playing, status.moving, measure, draft != null, cinema.full])
  function escape() {
    if (measure) test(false)
    else if (cinema.full) cinema.toggle()
    else done()
  }
  function keydown(e) {
    tools()
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      if (!e.repeat) escape()
      return
    }
    if (measure || error || e.altKey || e.ctrlKey || e.metaKey) return
    const k = e.key.toLowerCase()
    if (k === 'f' || e.key === 'F11') {
      e.preventDefault()
      if (!e.repeat) cinema.toggle()
      return
    }
    if (!status.ready || draft != null) return
    const m = movie.current
    if (
      e.target.tagName === 'INPUT' &&
      e.target.getAttribute('aria-label') !== 'Video position' &&
      k.startsWith('arrow')
    )
      return
    if (k === ' ' || k === 'k' || e.code === 'MediaPlayPause') {
      // Space still activates a button reached using keyboard navigation.
      if (
        k === ' ' &&
        e.target.tagName === 'BUTTON' &&
        e.target.matches(':focus-visible') &&
        e.target !== e.target.closest('.moviePlay')
      )
        return
      e.preventDefault()
      if (!e.repeat) m.toggle()
    } else if (['arrowleft', 'arrowright', 'j', 'l'].includes(k)) {
      e.preventDefault()
      m.skip((k === 'arrowright' || k === 'l' ? 1 : -1) * (e.shiftKey ? 60 : 10))
    } else if (/^[0-9]$/.test(k)) {
      e.preventDefault()
      m.seek((length * Number(k)) / 10)
    } else if (k === 'c' && !e.repeat) {
      e.preventDefault()
      captions.toggle()
    } else if (k === 'm' && !e.repeat && hasVolume) {
      e.preventDefault()
      volume('mute', !now.mute)
    }
  }
  const names = group.map((r) => r.name).join(' + ')
  const summary =
    draft != null
      ? 'Release to jump'
      : !status.connected
        ? 'Connecting to Sonos…'
        : !status.ready
          ? 'Filling the speaker buffer…'
          : status.seeking
            ? 'Finding frame…'
            : !status.playing && status.moving
              ? 'Playing buffered audio…'
              : names
  const phase = !status.ready
    ? status.connected
      ? 'Preparing audio…'
      : 'Connecting to Sonos…'
    : status.seeking
      ? 'Finding frame…'
      : status.playing && !status.moving
        ? 'Preparing video…'
        : ''
  const showClean = clean && status.playing && status.moving && !measure && !error && draft == null
  const m = movie.current
  return (
    <dialog
      className={'videoSync' + (showClean ? ' clean' : '')}
      ref={ref}
      aria-label="Video player"
      onCancel={(e) => {
        e.preventDefault()
        escape()
      }}
      onKeyDown={keydown}
      onPointerMove={tools}
      onFocusCapture={tools}
      onPointerUp={() => {
        busy.current = false
        tools()
      }}
      onPointerCancel={() => {
        busy.current = false
        tools()
      }}
    >
      <div ref={stage} className="movieStage" tabIndex={-1}>
        <video
          playsInline
          muted
          ref={screen}
          preload={online && !started ? 'metadata' : 'auto'}
          style={{ objectFit: fill ? 'cover' : 'contain' }}
          onLoadedMetadata={inspect}
          onLoadedData={inspect}
          onCanPlay={inspect}
          onError={() => {
            if (screen.current?.getAttribute('src'))
              fail(
                'This desktop player cannot decode the video. Try a local H.264 MP4 with stereo AAC.',
              )
          }}
          onDoubleClick={() => {
            clearTimeout(tap.current)
            if (!measure && !error) cinema.toggle()
          }}
          onClick={(e) => {
            if (measure || error) return
            tools()
            clearTimeout(tap.current)
            if (e.detail === 1 && status.ready) {
              stage.current.focus({ preventScroll: true })
              tap.current = setTimeout(() => movie.current?.toggle(), 260)
            }
          }}
        />
        {online && !started && !error && file.id && (
          <img
            className="movieArtwork"
            alt=""
            referrerPolicy="no-referrer"
            src={'https://i.ytimg.com/vi/' + file.id + '/hqdefault.jpg'}
            onError={(e) => {
              e.currentTarget.hidden = true
            }}
          />
        )}
        {captions.line && (
          <div className="movieCaptions">
            <span>{captions.line}</span>
          </div>
        )}
        {started &&
          !error &&
          !measure &&
          !needsAudio &&
          draft == null &&
          !hint &&
          (phase || status.startsAt > 0) && (
            <SyncDial startsAt={status.startsAt} delay={delay} phase={phase} />
          )}
        <div className="movieTitle line">
          <Film />
          <b dir="auto">{file.name}</b>
          {online && <span className="onlineQuality">{file.quality}</span>}
          <span className="space" />
          {draft != null && <span className="moveHint">{time(draft)}</span>}
          {(!started || measure || error) && cinema.button}
          <button className="icon" aria-label="Close video" title="Close video" onClick={done}>
            <X />
          </button>
        </div>
        {hint && (
          <div className="movieHint" role="status">
            {hint}
          </div>
        )}
        {error ? (
          <div className="cue">
            <h2>Video</h2>
            <p role="alert">{error}</p>
            <button className="btn primary" onClick={done}>
              Close
            </button>
          </div>
        ) : needsAudio ? (
          <div className="cue">
            <AudioLines />
            <h2>Start the soundtrack</h2>
            <p>Audio is paused on this computer. Enable it to connect to {names}.</p>
            <button className="btn primary enableAudio" onClick={enableAudio}>
              <Play /> Enable audio
            </button>
            <button className="see" onClick={done}>
              Cancel
            </button>
          </div>
        ) : !started ? (
          <div className="cue">
            {online ? (
              <>
                <span className="ytChannel">YouTube · {file.author || file.quality}</span>
                <h2 className="ytTitle" dir="auto">
                  {file.name}
                </h2>
              </>
            ) : (
              <>
                <Film />
                <h2>Sound on {names}</h2>
              </>
            )}
            <p>
              {!sameRoom ? (
                'The room changed. Close the player and select the video again.'
              ) : online ? (
                <>
                  This will replace what’s playing on <b>{names}</b>. Picture delay is {delay} ms.
                  {file.start > 0 ? ' Start at ' + time(file.start) + '.' : ''}
                </>
              ) : (
                'SoYes will replace playback in these rooms. Only the soundtrack goes to Sonos. Keep this window open.'
              )}
            </p>
            <button
              className="btn primary"
              disabled={!length || !sameRoom}
              onClick={() => connect('play')}
            >
              {length ? (
                online ? (
                  <>
                    <Play />
                    Play on {names}
                  </>
                ) : (
                  'Connect soundtrack'
                )
              ) : (
                'Opening video…'
              )}
            </button>
            {online && (
              <button
                className="btn"
                disabled={!length || !sameRoom}
                onClick={() => connect('measure')}
              >
                <AudioLines /> Measure
              </button>
            )}
            <button className="see" onClick={done}>
              Cancel
            </button>
          </div>
        ) : measure ? (
          <Delay movie={m} maximum={maximum} accept={adjust} done={() => test(false)} />
        ) : (
          <div
            className="movieControls"
            onPointerDown={() => {
              busy.current = true
              clearTimeout(timer.current)
            }}
          >
            <Timeline
              length={length}
              position={status.position ?? 0}
              ready={!!status.ready}
              movie={m}
              drag={draft}
              onDrag={change}
              touch={tools}
            />
            <div className="line transportRow">
              <button
                className="icon skip"
                aria-label="Back 10 seconds"
                title="Back 10 seconds (J)"
                disabled={!status.ready}
                onClick={() => m.skip(-10)}
              >
                <RotateCcw />
                <span>10</span>
              </button>
              <button
                className="btn primary moviePlay"
                disabled={!status.ready}
                onClick={() => m.toggle()}
                title="Play or pause (K)"
              >
                {status.playing ? (
                  <>
                    <Pause />
                    Pause
                  </>
                ) : (
                  <>
                    <Play />
                    {status.ended ? 'Replay' : 'Play'}
                  </>
                )}
              </button>
              <button
                className="icon skip"
                aria-label="Forward 10 seconds"
                title="Forward 10 seconds (L)"
                disabled={!status.ready}
                onClick={() => m.skip(10)}
              >
                <RotateCw />
                <span>10</span>
              </button>
              <small className="filmStatus">
                <Speaker />
                {summary}
              </small>
              <span className="space" />
              {hasVolume && (
                <div className="movieVolume">
                  <button
                    className="icon"
                    aria-label={(now.mute ? 'Unmute' : 'Mute') + ' video rooms'}
                    title={(now.mute ? 'Unmute' : 'Mute') + ' ' + names + ' (M)'}
                    onClick={() => volume('mute', !now.mute)}
                  >
                    {now.mute ? <VolumeX /> : <Volume2 />}
                  </button>
                  <Range
                    label="Video room volume"
                    value={now.volume}
                    onChange={(n) => volume('volume', n)}
                  />
                </div>
              )}
              {captions.button}
              <button
                className="icon"
                title={fill ? 'Fit to screen' : 'Fill screen'}
                aria-label={fill ? 'Fit video' : 'Fill screen'}
                aria-pressed={fill}
                onClick={() => crop((x) => !x)}
              >
                <Scan />
              </button>
              {cinema.button}
            </div>
            <div className="line syncAdjust">
              <button className="btn" disabled={!status.ready} onClick={() => test(true)}>
                <AudioLines /> Measure
              </button>
              <span className="syncTip">
                Picture first? Increase the delay. Sound first? Decrease it.
              </span>
              <span className="space" />
              <button
                className="icon"
                disabled={!delay}
                aria-label="Picture 50 ms earlier"
                title="Picture 50 ms earlier"
                onClick={() => adjust(delay - 50)}
              >
                <ArrowLeft />
              </button>
              <label>
                Picture +{delay} ms
                <input
                  type="range"
                  aria-label="Picture delay in milliseconds"
                  min="0"
                  step="10"
                  max={maximum}
                  value={delay}
                  onChange={(e) => adjust(+e.target.value, false)}
                  onBlur={(e) => adjust(+e.target.value)}
                  onPointerUp={(e) => adjust(+e.target.value)}
                  onKeyUp={(e) => adjust(+e.target.value)}
                />
              </label>
              <button
                className="icon"
                disabled={delay === maximum}
                aria-label="Picture 50 ms later"
                title="Picture 50 ms later"
                onClick={() => adjust(delay + 50)}
              >
                <ArrowRight />
              </button>
            </div>
          </div>
        )}
      </div>
    </dialog>
  )
}

export function VideoHub() {
  const { room, group, show } = useApp()
  const [active, set] = useState()
  const input = useRef()
  useEffect(() => {
    function select(event) {
      if (active) return
      if (!room) {
        show({ type: 'group' })
        return
      }
      if (event.detail?.file) set({ file: event.detail.file, room, group })
      else input.current.click()
    }
    window.addEventListener('soyes-video', select)
    return () => window.removeEventListener('soyes-video', select)
  }, [active, room, group, show])
  return (
    <>
      <input
        hidden
        type="file"
        accept="video/*,.mkv,.m4v"
        ref={input}
        aria-label="Choose a local video"
        onChange={(e) => {
          const file = e.target.files?.[0]
          if (file && room) set({ file, room, group })
          e.target.value = ''
        }}
      />
      {active && createPortal(<Player {...active} done={() => set(null)} />, document.body)}
    </>
  )
}

export function openVideo(file) {
  window.dispatchEvent(new CustomEvent('soyes-video', { detail: { file } }))
}
export default function Video() {
  return (
    <button className="see" onClick={() => openVideo()}>
      <Film />
      Sync a local video
    </button>
  )
}
