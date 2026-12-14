import React, { useLayoutEffect, useRef } from 'react'
import './SyncDial.css'

// Only the dial paints on animation frames. Keep the transport, captions
// and screen reader announcements independent of the changing digits.
export function SyncDial({ startsAt = 0, delay = 0, phase }) {
  const dial = useRef(),
    time = useRef(),
    arc = useRef()
  useLayoutEffect(() => {
    dial.current.hidden = false
    if (!startsAt) return
    const reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches
    let frame,
      previous = -Infinity
    function paint() {
      const now = performance.now()
      const remaining = Math.ceil(startsAt - now)
      if (remaining <= 0) {
        dial.current.hidden = true
        return
      }
      if (now - previous >= (reduced ? 200 : 30)) {
        previous = now
        time.current.textContent = (remaining / 1000).toFixed(3)
        arc.current.style.strokeDashoffset = String(Math.max(0, 1 - remaining / Math.max(delay, 1)))
        dial.current.hidden = false
      }
      frame = requestAnimationFrame(paint)
    }
    paint()
    return () => cancelAnimationFrame(frame)
  }, [startsAt, delay])
  return (
    <div
      className={'syncDial' + (startsAt ? ' counting' : ' preparing')}
      data-phase={startsAt ? 'counting' : 'preparing'}
      role="status"
      ref={dial}
    >
      <svg viewBox="0 0 64 64" fill="none" aria-hidden="true">
        <circle className="syncTrack" cx="32" cy="32" r="28" />
        <circle
          ref={arc}
          className="syncArc"
          cx="32"
          cy="32"
          r="28"
          pathLength="1"
          transform="rotate(-90 32 32)"
        />
        <path d="M20 29v6m6-13v20m6-24v28m6-21v14m6-10v6" />
      </svg>
      <div>
        <div className="syncLabel">{startsAt ? 'Syncing with Sonos' : phase}</div>
        {startsAt > 0 && (
          <div className="syncReadout" aria-hidden="true">
            <span ref={time} />
            <span className="syncUnit">s</span>
          </div>
        )}
      </div>
    </div>
  )
}
