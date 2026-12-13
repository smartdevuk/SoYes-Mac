import React, { useRef, useEffect, useState } from 'react'
import { createPortal } from 'react-dom'
import { Film, AudioLines, Play, Pause, Maximize, X, ArrowLeft, ArrowRight } from 'lucide-react'
import { call, useApp, time } from './shared'
import { Movie } from './movie.mjs'
import { clampDelay, estimate } from './picture.mjs'
import './Video.css'

function Delay({ movie, accept, done }) {
  const [phase, set] = useState('idle'),
    [count, total] = useState(0),
    [value, result] = useState(),
    [check, pulse] = useState('')
  const samples = useRef([]),
    start = useRef(0),
    timer = useRef()
  useEffect(() => {
    movie.sound.pause()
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
      result(n)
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
              disabled={!!check || value === 8000}
              onClick={() => result(clampDelay(value + 50))}
            >
              Later <ArrowRight />
            </button>
          </div>
        </>
      )}
      <button autoFocus className="btn primary" disabled={phase === 'between' || !!check} onClick={tap}>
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
  const { prefs, patch } = useApp()
  const ref = useRef(),
    screen = useRef(),
    movie = useRef()
  const [length, duration] = useState(0),
    [started, launch] = useState(false),
    [error, warn] = useState(''),
    [status, report] = useState({})
  const [measure, test] = useState(false),
    [draft, change] = useState(),
    [clean, hide] = useState(false)
  const [delay, update] = useState(() => clampDelay(prefs.pictureDelay?.[room.coordinator]))
  const drag = useRef(false),
    timer = useRef(),
    loading = useRef()
  useEffect(() => {
    const d = ref.current,
      video = screen.current
    d.showModal()
    const url = URL.createObjectURL(file)
    video.muted = true
    loading.current = setTimeout(() => {
      fail('The video did not finish opening. Try a shorter local MP4 with H.264 video and stereo AAC sound.')
    }, 15000)
    video.src = url
    return () => {
      clearTimeout(timer.current)
      clearTimeout(loading.current)
      movie.current?.close()
      video.removeAttribute('src')
      video.load()
      URL.revokeObjectURL(url)
      d.close()
    }
  }, [])
  function fail(message) {
    clearTimeout(loading.current)
    movie.current?.close()
    test(false)
    warn(message || 'This video could not be played. Try MP4 with stereo AAC.')
  }
  function inspect(e) {
    // On some WebKit builds track lists and picture dimensions do not
    // settle in the same event. Recheck once the first frame is available.
    const v = e.currentTarget
    if (v.videoWidth && Number.isFinite(v.duration) && v.duration > 0 && v.audioTracks?.length !== 0) {
      clearTimeout(loading.current)
      duration(v.duration)
      return
    }
    if (e.type !== 'canplay') return
    clearTimeout(loading.current)
    loading.current = setTimeout(() => {
      if (!v.videoWidth || !Number.isFinite(v.duration) || v.duration <= 0)
        fail('Choose a video with a picture and a known length.')
      else if (v.audioTracks?.length === 0)
        fail('No playable soundtrack found. Try an MP4 with stereo AAC sound.')
      else duration(v.duration)
    }, 650)
  }
  function connect() {
    if (started || !length) return
    launch(true)
    const m = new Movie(
      screen.current,
      room,
      group.map((r) => r.id),
      delay,
      call,
      report,
      fail,
    )
    movie.current = m
    m.start(screen.current.src)
  }
  function adjust(value, save = true) {
    const n = clampDelay(value)
    update(n)
    if (movie.current) movie.current.delay = n
    if (save) patch((p) => ({ pictureDelay: { ...p.pictureDelay, [room.coordinator]: n } }))
  }
  function tools() {
    clearTimeout(timer.current)
    hide(false)
    if (status.playing && status.moving && !measure) timer.current = setTimeout(() => hide(true), 3500)
  }
  useEffect(() => {
    tools()
  }, [status.playing, status.moving, measure])
  const summary = !status.connected
    ? 'Connecting to Sonos…'
    : !status.ready
      ? 'Filling the speaker buffer…'
      : status.playing && !status.moving
        ? 'Waiting for sound…'
        : !status.playing && status.moving
          ? 'Pausing after buffered audio…'
          : group.map((r) => r.name).join(' + ')
  const showClean = clean && status.playing && status.moving && !measure && !error
  return (
    <dialog
      className={'videoSync' + (showClean ? ' clean' : '')}
      ref={ref}
      onCancel={(e) => {
        e.preventDefault()
        if (measure) test(false)
        else done()
      }}
      onKeyDown={(e) => {
        tools()
        if (!status.ready || measure || error || ['INPUT', 'BUTTON'].includes(e.target.tagName)) return
        if (e.key === ' ') {
          e.preventDefault()
          movie.current.toggle()
        }
        if (e.key === 'ArrowRight' || e.key === 'ArrowLeft')
          movie.current.seek(movie.current.sound.currentTime + (e.key === 'ArrowRight' ? 10 : -10))
      }}
      onPointerMove={tools}
      onFocusCapture={tools}
    >
      <video
        playsInline
        muted
        ref={screen}
        preload="auto"
        onLoadedMetadata={inspect}
        onLoadedData={inspect}
        onCanPlay={inspect}
        onError={() => {
          if (screen.current?.getAttribute('src')) fail('This desktop player cannot decode the video. Try a local H.264 MP4 with stereo AAC.')
        }}
        onClick={() => {
          if (!measure) hide(!clean)
        }}
      />
      <div className="movieTitle line">
        <Film />
        <b>{file.name}</b>
        <span className="space" />
        {document.fullscreenEnabled && (
          <button
            className="icon"
            title="Full screen"
            onClick={async () => {
              try {
                if (document.fullscreenElement) await document.exitFullscreen()
                else await ref.current.parentElement.requestFullscreen()
              } catch {}
            }}
          >
            <Maximize />
          </button>
        )}
        <button className="icon" aria-label="Close video" title="Close video" onClick={done}>
          <X />
        </button>
      </div>
      {error ? (
        <div className="cue">
          <h2>Video sync</h2>
          <p role="alert">{error}</p>
          <button className="btn primary" onClick={done}>
            Close
          </button>
        </div>
      ) : !started ? (
        <div className="cue">
          <Film />
          <h2>Sound on {group.map((r) => r.name).join(' + ')}</h2>
          <p>
            SoYes will replace playback in these rooms. The video stays here. Only its soundtrack goes to
            Sonos. Keep this window open.
          </p>
          <button className="btn primary" disabled={!length} onClick={connect}>
            {length ? 'Connect soundtrack' : 'Opening video…'}
          </button>
          <button className="see" onClick={done}>
            Cancel
          </button>
        </div>
      ) : measure ? (
        <Delay movie={movie.current} accept={adjust} done={() => test(false)} />
      ) : (
        <div className="movieControls" onPointerDown={() => clearTimeout(timer.current)}>
          <div className="line">
            <button
              className="btn primary"
              disabled={!status.ready}
              onClick={() => movie.current.toggle()}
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
            <span>{time(draft ?? status.position ?? 0)}</span>
            <input
              type="range"
              aria-label="Video position"
              disabled={!status.ready}
              min="0"
              max={length}
              step=".1"
              value={draft ?? status.position ?? 0}
              onKeyDown={(e) => {
                const m = movie.current
                const next = {
                  Home: 0,
                  End: length,
                  ArrowLeft: m.sound.currentTime - 5,
                  ArrowRight: m.sound.currentTime + 5,
                }[e.key]
                if (next !== undefined) {
                  e.preventDefault()
                  m.seek(next)
                }
              }}
              onPointerDown={(e) => {
                drag.current = true
                e.currentTarget.setPointerCapture(e.pointerId)
              }}
              onChange={(e) => {
                const n = +e.target.value
                if (drag.current) change(n)
                else movie.current.seek(n)
              }}
              onPointerUp={(e) => {
                drag.current = false
                movie.current.seek(+e.currentTarget.value)
                change()
              }}
              onPointerCancel={() => {
                drag.current = false
                change()
              }}
            />
            <span>{time(length)}</span>
          </div>
          <div className="line syncAdjust">
            <small>{summary}</small>
            <span className="space" />
            <button className="btn" disabled={!status.ready} onClick={() => test(true)}>
              <AudioLines />
              Measure
            </button>
            <button
              className="icon"
              disabled={delay === 0}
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
                max="8000"
                value={delay}
                onChange={(e) => adjust(+e.target.value, false)}
                onBlur={(e) => adjust(+e.target.value)}
                onPointerUp={(e) => adjust(+e.target.value)}
                onKeyUp={(e) => adjust(+e.target.value)}
              />
            </label>
            <button
              className="icon"
              disabled={delay === 8000}
              aria-label="Picture 50 ms later"
              title="Picture 50 ms later"
              onClick={() => adjust(delay + 50)}
            >
              <ArrowRight />
            </button>
          </div>
          <p>
            Picture first? Increase the delay. Sound first? Decrease it. Changes are saved for{' '}
            {room.name}.
          </p>
        </div>
      )}
    </dialog>
  )
}

export default function Video() {
  const { room, group } = useApp()
  const pick = useRef()
  const [active, set] = useState()
  if (!room && !active) return null
  return (
    <>
      <input
        hidden
        type="file"
        accept="video/*"
        ref={pick}
        aria-label="Choose a local video"
        onChange={(e) => {
          const file = e.target.files?.[0]
          if (file && room) set({ file, room, group })
          e.target.value = ''
        }}
      />
      <button className="see" onClick={() => pick.current.click()}>
        <Film />
        Sync a local video
      </button>
      {active &&
        createPortal(
          <Player
            {...active}
            done={() => {
              if (document.fullscreenElement) document.exitFullscreen().catch(() => {})
              set(null)
            }}
          />,
          document.body,
        )}
    </>
  )
}
