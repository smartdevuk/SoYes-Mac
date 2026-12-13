import React, { useState, useEffect, useRef } from 'react'
import { createRoot } from 'react-dom/client'
import {
  SkipBack,
  SkipForward,
  Play,
  Pause,
  Search,
  Heart,
  Check,
  Speaker,
  Volume2,
  RefreshCw,
  Radio,
  Users,
  Music2,
  Expand,
  Shrink,
} from 'lucide-react'
import './remote.css'

// The capability is never sent as part of a URL or persisted to storage.
const key = window.location.hash.slice(1)
history.replaceState(null, '', '/')
const clock = (n) => Math.floor(n / 60) + ':' + String(n % 60).padStart(2, '0')

function Remote() {
  const [data, set] = useState(),
    [err, warn] = useState(''),
    [term, filter] = useState(''),
    [busy, working] = useState(false),
    [invalid, ended] = useState(!key)
  const [focus, expand] = useState(false),
    [draft, change] = useState(null)
  const gate = useRef(''),
    pending = useRef(),
    last = useRef(0),
    retry = useRef(0)
  async function request(action = 'read', extra = {}) {
    const read = action === 'read'
    if (!key || invalid || (read && Date.now() - last.current < 1000)) return
    if (gate.current) {
      // A poll can finish between touch-down and touch-up. Keep that tap
      // only until this read succeeds. Never replay a command on reconnect.
      if (!read && gate.current === 'read' && !pending.current) {
        pending.current = { action, extra }
        working(true)
      }
      return
    }
    gate.current = action
    let success = false
    if (!read) working(true)
    try {
      // A tap just after a poll should not count as a burst.
      const pause = 140 - (Date.now() - last.current)
      if (pause > 0) await new Promise((r) => setTimeout(r, pause))
      const ctrl = new AbortController()
      const timeout = setTimeout(() => ctrl.abort(), 12000)
      let res
      try {
        res = await fetch('/listen', {
          method: 'POST',
          headers: { 'X-SoYes-Link': key, 'Content-Type': 'application/json' },
          body: JSON.stringify({ action, ...extra }),
          signal: ctrl.signal,
        })
      } finally {
        clearTimeout(timeout)
      }
      if (res.status === 403 || res.status === 410) {
        ended(true)
        set(null)
        return
      }
      if (!res.ok) {
        warn((await res.text()).slice(0, 150))
        retry.current = Date.now() + 3500
        return
      }
      const board = await res.json()
      if (!read || Date.now() > retry.current) warn('')
      set(board)
      success = true
    } catch {
      set(null)
      warn('Connection lost. Keep SoYes open on the same Wi-Fi, or scan a new code.')
    } finally {
      gate.current = ''
      last.current = Date.now()
      const next = pending.current
      pending.current = null
      if (next && success) request(next.action, next.extra)
      else working(false)
    }
  }
  useEffect(() => {
    if (invalid) return
    request()
    const refresh = () => {
      if (!document.hidden) request()
    }
    const id = setInterval(refresh, 2100)
    document.addEventListener('visibilitychange', refresh)
    return () => {
      clearInterval(id)
      document.removeEventListener('visibilitychange', refresh)
    }
  }, [invalid])
  const now = data?.now || {},
    tracks = data?.tracks || [],
    votes = tracks.filter((t) => t.mine).length
  const matches = tracks.filter((t) =>
    [t.title, t.artist, t.album].join(' ').toLowerCase().includes(term.trim().toLowerCase()),
  )
  const remote = data?.remote
  const disable = busy || !now.available
  const pct = now.duration > 0 ? Math.min(100, Math.max(0, (100 * now.position) / now.duration)) : 0
  return (
    <main className={focus ? 'focus' : ''}>
      <header>
        <div className="brand">
          <img src="/logo.svg" alt="" />
          So<b>Yes</b>
        </div>
        {data && (
          <span className="room">
            <Speaker />
            {data.room}
          </span>
        )}
        {data && (
          <button
            onClick={() => expand(!focus)}
            title={focus ? 'Show list' : 'Show player only'}
            aria-label={focus ? 'Show list' : 'Show player only'}
          >
            {focus ? <Shrink /> : <Expand />}
          </button>
        )}
      </header>
      {err && (
        <div role="alert">
          {err} <button onClick={() => request()}>Retry</button>
        </div>
      )}
      {!data ? (
        <section className="empty">
          <Radio />
          <h1>{invalid ? 'Scan a new code' : 'Connecting to SoYes…'}</h1>
          <p>
            {invalid
              ? 'Open Listen together on the desktop and scan the code for this room.'
              : 'Stay on the same Wi-Fi as the host.'}
          </p>
        </section>
      ) : (
        <div className={'cols ' + (focus ? 'single' : '')}>
          <section className={'player ' + (now.playing ? 'playing' : '')}>
            <div className="record" aria-hidden="true">
              <div>
                <img src="/logo.svg" alt="" />
              </div>
            </div>
            <div className="caption">
              {now.available ? (now.playing ? 'Now playing' : 'Ready') : 'Waiting for the group'}
            </div>
            <h1>{now.title || (now.available ? 'Choose a song' : 'Check the desktop')}</h1>
            <p>{[now.artist, now.album].filter(Boolean).join(' · ') || data.room}</p>
            {now.duration > 0 && (
              <div className="timeline">
                <span>{clock(now.position)}</span>
                <div>
                  <i style={{ width: pct + '%' }} />
                </div>
                <span>{clock(now.duration)}</span>
              </div>
            )}
            {remote ? (
              <>
                <div className="controls">
                  <button disabled={disable} aria-label="Previous" onClick={() => request('previous')}>
                    <SkipBack />
                  </button>
                  <button
                    className="mint"
                    disabled={disable}
                    aria-label={now.playing ? 'Pause' : 'Play'}
                    onClick={() => request(now.playing ? 'pause' : 'play')}
                  >
                    {now.playing ? <Pause /> : <Play />}
                  </button>
                  <button disabled={disable} aria-label="Next" onClick={() => request('next')}>
                    <SkipForward />
                  </button>
                </div>
                {data.maxVolume > 0 && now.volume >= 0 && (
                  <div className="volume">
                    <Volume2 />
                    <input
                      type="range"
                      disabled={disable}
                      min="0"
                      max={data.maxVolume}
                      aria-label="Group volume"
                      value={draft ?? Math.min(now.volume, data.maxVolume)}
                      onChange={(e) => change(+e.target.value)}
                      onPointerCancel={() => change(null)}
                      onPointerUp={(e) => {
                        request('volume', { volume: +e.target.value })
                        change(null)
                      }}
                      onKeyUp={(e) => {
                        if (draft !== null) {
                          request('volume', { volume: +e.target.value })
                          change(null)
                        }
                      }}
                    />
                    <b>{draft ?? now.volume}</b>
                    <small>Max {data.maxVolume}</small>
                  </div>
                )}
              </>
            ) : (
              <div className="guest">
                <Users />
                Guest voting · The host queues songs
              </div>
            )}
          </section>
          {!focus && (
            <section className="list">
              {remote && (
                <>
                  <div className="caption">Up next</div>
                  {now.upNext?.length ? (
                    now.upNext.map((i, n) => (
                      <div className="next" key={n}>
                        <Music2 />
                        <span>
                          <b>{i.title}</b>
                          <small>{i.artist}</small>
                        </span>
                        <small>{i.duration ? clock(i.duration) : ''}</small>
                      </div>
                    ))
                  ) : (
                    <p>The next tracks appear here when a queue is playing.</p>
                  )}
                </>
              )}
              {!!tracks.length && (
                <>
                  <div className="heading">
                    <h2>{data.title || 'Guest picks'}</h2>
                    <span aria-live="polite">
                      {3 - votes} {votes === 2 ? 'vote' : 'votes'} left
                    </span>
                  </div>
                  <label>
                    <Search />
                    <input
                      type="search"
                      placeholder="Find a song or artist"
                      aria-label="Find a song or artist"
                      onChange={(e) => filter(e.target.value)}
                      value={term}
                    />
                  </label>
                  <p>Tap a heart to vote. Tap again to change your mind.</p>
                  {matches.map((t, n) => (
                    <button
                      className={'track ' + (t.mine ? 'chosen' : '')}
                      key={t.number}
                      aria-pressed={!!t.mine}
                      disabled={busy || t.queued}
                      onClick={() => request('vote', { number: t.number })}
                    >
                      <small>{t.queued ? <Check /> : String(n + 1).padStart(2, '0')}</small>
                      <span>
                        <b>{t.title}</b>
                        <small>{t.artist || t.album || 'Song'}</small>
                      </span>
                      {t.queued ? (
                        <small>Queued</small>
                      ) : (
                        <strong>
                          {t.votes} <Heart />
                        </strong>
                      )}
                    </button>
                  ))}
                  {!matches.length && <p>No matching songs</p>}
                </>
              )}
              <footer>
                <RefreshCw />
                Link ends at{' '}
                {new Date(data.expires).toLocaleTimeString([], {
                  hour: '2-digit',
                  minute: '2-digit',
                })}{' '}
                or when the host stops sharing.
              </footer>
            </section>
          )}
        </div>
      )}
    </main>
  )
}
createRoot(document.getElementById('root')).render(<Remote />)
