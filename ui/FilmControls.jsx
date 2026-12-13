import React, { useEffect, useRef, useState } from 'react'
import { parseText } from 'media-captions'
import { Captions, FilePlus2, Maximize, Minimize } from 'lucide-react'
import { time } from './shared'
import { nativeScreen, setScreen } from './cinema'
import { destination } from './picture.mjs'

export function useCinemaScreen(stage, problem) {
  const [full, display] = useState(false)
  const owned = useRef(false),
    busy = useRef(false),
    current = useRef(false)
  function change(value) {
    current.current = !!value
    if (!value) owned.current = false
    display(!!value)
  }
  useEffect(() => {
    let ended = false
    const node = stage.current
    const native = (event) => change(event.detail)
    const html = () => change(document.fullscreenElement === node)
    window.addEventListener('soyes-fullscreen', native)
    document.addEventListener('fullscreenchange', html)
    if (nativeScreen)
      setScreen('query')
        .then((value) => {
          if (!ended && !busy.current && !owned.current) change(value)
        })
        .catch(() => {})
    return () => {
      ended = true
      window.removeEventListener('soyes-fullscreen', native)
      document.removeEventListener('fullscreenchange', html)
      if (!owned.current) return
      if (nativeScreen) setScreen('leave').catch(() => {})
      else if (document.fullscreenElement === node) document.exitFullscreen().catch(() => {})
    }
  }, [])
  async function toggle() {
    if (busy.current) return
    busy.current = true
    const want = !current.current
    if (want) owned.current = true
    try {
      if (nativeScreen) change(await setScreen(want ? 'enter' : 'leave'))
      else if (want) await stage.current.requestFullscreen()
      else await document.exitFullscreen()
    } catch {
      if (want) owned.current = false
      problem('Full screen is unavailable. You can still watch in the player window.')
    } finally {
      busy.current = false
    }
  }
  const label = full ? 'Exit full screen' : 'Full screen'
  return {
    full,
    toggle,
    button: (
      <button
        className="icon fullButton"
        title={label + ' (F)'}
        aria-label={label}
        aria-pressed={full}
        onClick={toggle}
      >
        {full ? <Minimize /> : <Maximize />}
      </button>
    ),
  }
}

// Native range controls can emit a final change *after* pointerup with
// React's previous controlled value. Commit from the pointer coordinate
// exactly once and only handle actual input events for assistive controls.
export function Timeline({ length, ready, position, movie, drag, onDrag, touch }) {
  const pointer = useRef(null)
  const [hover, over] = useState()
  const value = drag ?? position
  const percent = (t) => (100 * t) / Math.max(0.01, length)
  function at(e) {
    const box = e.currentTarget.getBoundingClientRect()
    return destination((length * (e.clientX - box.left)) / box.width, length)
  }
  function preview(e) {
    const t = at(e)
    over(t)
    if (pointer.current === e.pointerId) {
      onDrag(t)
      movie.preview(t)
    }
  }
  function release(e, cancel = false) {
    if (pointer.current !== e.pointerId) return
    pointer.current = null
    if (cancel || !ready) movie.cancelPreview()
    else movie.seek(at(e))
    onDrag(undefined)
    over(undefined)
    touch()
  }
  useEffect(() => {
    if (!ready && pointer.current !== null) {
      pointer.current = null
      movie?.cancelPreview()
      onDrag(undefined)
      over(undefined)
    }
  }, [ready])
  return (
    <div className="filmTimeline">
      <span>{time(value)}</span>
      <div className="filmTrack" style={{ '--progress': percent(value) + '%' }}>
        <div className="progressLine">
          <i />
        </div>
        {hover != null && ready && (
          <output className="seekBubble" style={{ left: percent(hover) + '%' }}>
            {time(hover)}
          </output>
        )}
        <input
          type="range"
          aria-label="Video position"
          aria-valuetext={time(value) + ' of ' + time(length)}
          min="0"
          step="any"
          max={length}
          disabled={!ready}
          value={Math.min(length, value)}
          onPointerDown={(e) => {
            if (e.button !== 0 || !ready || pointer.current !== null) return
            e.preventDefault()
            pointer.current = e.pointerId
            e.currentTarget.setPointerCapture(e.pointerId)
            e.currentTarget.focus({ preventScroll: true })
            preview(e)
          }}
          onPointerMove={preview}
          onPointerLeave={() => {
            if (pointer.current === null) over(undefined)
          }}
          onPointerUp={(e) => release(e)}
          onPointerCancel={(e) => release(e, true)}
          onLostPointerCapture={(e) => release(e, true)}
          onInput={(e) => {
            if (pointer.current === null && e.nativeEvent.isTrusted) movie.seek(+e.currentTarget.value)
          }}
          onKeyDown={(e) => {
            const delta = {
              ArrowLeft: -5,
              ArrowRight: 5,
              ArrowDown: -5,
              ArrowUp: 5,
              PageUp: 60,
              PageDown: -60,
            }[e.key]
            if (delta != null || e.key === 'End' || e.key === 'Home') {
              e.stopPropagation()
              e.preventDefault()
              if (delta != null) movie.skip(delta)
              else movie.seek(e.key === 'Home' ? 0 : length)
            }
          }}
          readOnly
        />
      </div>
      <span>{time(length)}</span>
    </div>
  )
}

export function useSubtitles(screen, problem) {
  const [captions, set] = useState([]),
    [visible, show] = useState(false),
    [line, render] = useState('')
  const pick = useRef()
  useEffect(() => {
    const video = screen.current
    if (!visible || !captions.length) {
      render('')
      return
    }
    let handle,
      previous = ''
    function tick() {
      const t = video.currentTime
      // Binary search is independent of the direction of the last jump.
      let a = 0,
        b = captions.length
      while (a < b) {
        const m = (a + b) >> 1
        if (captions[m].startTime <= t) a = m + 1
        else b = m
      }
      const current = []
      for (let i = a - 1; i >= Math.max(0, a - 8); i--) {
        const c = captions[i]
        if (c.endTime > t) current.unshift(c.text)
      }
      const words = current.join('\n')
      if (words !== previous) {
        render(words)
        previous = words
      }
      handle = requestAnimationFrame(tick)
    }
    render('')
    tick()
    return () => cancelAnimationFrame(handle)
  }, [visible, captions])
  async function load(e) {
    const file = e.target.files?.[0]
    e.target.value = ''
    if (!file) return
    try {
      if (file.size > 4 * 1024 * 1024) throw Error()
      const type = file.name.toLowerCase().endsWith('.srt') ? 'srt' : 'vtt'
      const { cues } = await parseText(await file.text(), { type })
      const list = cues
        .filter(
          (c) => Number.isFinite(c.startTime) && Number.isFinite(c.endTime) && c.endTime > c.startTime,
        )
        .map((c) => ({
          startTime: c.startTime,
          endTime: c.endTime,
          // Plain text only. No caption markup is inserted into the page.
          text: c.text
            .slice(0, 2048)
            .replace(/<[^>\n]{1,100}>/g, '')
            .replace(/&amp;/g, '&')
            .replace(/&lt;/g, '<')
            .replace(/&gt;/g, '>'),
        }))
      if (!list.length) throw Error()
      set(list.sort((a, b) => a.startTime - b.startTime))
      show(true)
    } catch {
      problem('Choose a UTF-8 .srt or .vtt subtitle file up to 4 MB.')
    }
  }
  function toggle() {
    if (!captions.length) pick.current.click()
    else show((x) => !x)
  }
  const title = !captions.length ? 'Open subtitles' : visible ? 'Hide subtitles' : 'Show subtitles'
  return {
    line,
    toggle,
    button: (
      <>
        <input
          hidden
          type="file"
          accept=".srt,.vtt"
          ref={pick}
          aria-label="Choose subtitle file"
          onChange={load}
        />
        <button
          className="icon"
          title={title + ' (C)'}
          aria-label={title}
          aria-pressed={visible}
          onClick={toggle}
        >
          <Captions />
        </button>
        {!!captions.length && (
          <button
            className="icon"
            title="Replace subtitles"
            aria-label="Replace subtitles"
            onClick={() => pick.current.click()}
          >
            <FilePlus2 />
          </button>
        )}
      </>
    ),
  }
}
