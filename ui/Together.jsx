import React, { useEffect, useState, useRef } from 'react'
import { QRCodeSVG } from 'qrcode.react'
import {
  Users,
  Tablet,
  Plus,
  QrCode,
  Heart,
  ListPlus,
  CircleStop,
  ListMusic,
  Speaker,
  Music2,
  Copy,
  Check,
} from 'lucide-react'
import { call, useApp, useQuery, safe, number } from './shared'

export default function Together() {
  const { room, group, go, prefs, catalog, notify, ask, poll, listening } = useApp()
  const [session, set] = useState(),
    [pick, source] = useState(''),
    [tablet, enable] = useState(false),
    [limit, cap] = useState(30)
  const [code, show] = useState('guest'),
    [busy, work] = useState(false),
    [error, warn] = useState(''),
    [term, filter] = useState('')
  const mixes = useQuery('catalog.list', { view: 'mixes' }, catalog.updated)
  const choices = [...(mixes.data?.items || []), ...prefs.lists.map((l) => ({ ...l, list: true }))]
  const selection = choices.find((i) => i.id === pick)
  const request = useRef(0)
  useEffect(() => {
    let stopped = false
    async function refresh() {
      const n = ++request.current
      try {
        const s = await call('party.status')
        if (!stopped && n === request.current) {
          set(s?.id ? s : null)
          listening.setSharing(s?.expires || 0)
        }
      } catch (e) {
        if (!stopped) warn(e.message)
      }
    }
    refresh()
    const t = setInterval(refresh, 2500)
    return () => {
      stopped = true
      clearInterval(t)
    }
  }, [])
  const perform = (fn) =>
    safe(async () => {
      work(true)
      warn('')
      try {
        const result = await fn()
        ++request.current
        listening.setSharing(result?.expires || 0)
        set(result?.id ? result : null)
      } catch (e) {
        warn(e.message)
      } finally {
        work(false)
      }
    })()
  function start() {
    perform(async () => {
      const items = selection?.list
        ? selection.items
        : selection
          ? (await call('catalog.list', { kind: 'track', parent: selection.id, limit: 100 })).items
          : []
      const tracks = items
        .filter((i) => i.id?.startsWith('local_') && i.kind === 'track' && !i.container)
        .slice(0, 500)
        .map((i) => i.id)
      if (selection && !tracks.length)
        throw Error('Select a playlist with music from the desktop index.')
      show(tracks.length ? 'guest' : 'tablet')
      return call('party.start', {
        id: room.id,
        members: group.map((r) => r.id),
        tracks,
        title: selection?.title || '',
        tablet,
        maxVolume: tablet ? limit : 0,
        direct: prefs.direct,
      })
    })
  }
  function enqueue(t, next) {
    perform(async () => {
      const result = await call('party.queue', { session: session.id, number: t.number, next })
      notify(t.title + (next ? ' will play next' : ' added to the queue'))
      poll(true)
      return result
    })
  }
  async function stop() {
    if (
      await ask(
        'End sharing?',
        'Both codes will stop working. The Sonos queue will keep playing.',
        null,
        'End sharing',
      )
    )
      perform(() => call('party.stop', { session: session.id }))
  }
  const kind = (code === 'tablet' && session?.tablet) || !session?.guest ? 'tablet' : 'guest'
  const active = session?.[kind]
  const tracks = session?.tracks || []
  const matched = tracks.filter((t) =>
    (t.title + ' ' + (t.artist || '')).toLowerCase().includes(term.trim().toLowerCase()),
  )
  const votes = tracks.reduce((n, t) => n + t.votes, 0)
  return (
    <div className="together">
      {error && (
        <p role="alert" className="notice">
          {error}
        </p>
      )}
      {session === undefined ? (
        <p>Checking for a session…</p>
      ) : !session ? (
        <>
          <div className="togetherHero">
            <span className="eyebrow">
              <Users />
              On your Wi-Fi
            </span>
            <h2>Pass the music around.</h2>
            <p>
              Let friends vote on your songs or turn a tablet into a room remote. You decide who gets the
              controls.
            </p>
          </div>
          {!room ? (
            <button className="btn primary" onClick={() => go('Speakers')}>
              <Speaker />
              Choose a Sonos room
            </button>
          ) : (
            <>
              <div className="roomSetting">
                <Speaker />
                <span>
                  <b>{group.map((r) => r.name).join(' + ')}</b>
                  <small>Sharing ends if you close SoYes. Keep this group together.</small>
                </span>
                <button className="see" onClick={() => go('Speakers')}>
                  Change
                </button>
              </div>
              <label className="roomSetting">
                <ListMusic />
                <span>
                  <b>Guest votes</b>
                  <small>
                    Share up to 100 mix picks or 500 indexed songs from one playlist. Only you can queue
                    them.
                  </small>
                </span>
                <select
                  aria-label="Songs for voting"
                  value={pick}
                  onChange={(e) => source(e.target.value)}
                >
                  <option value="">Off</option>
                  {choices.map((i) => (
                    <option key={i.id} value={i.id}>
                      {i.list ? 'Playlist' : 'Mix'} · {i.title}
                    </option>
                  ))}
                </select>
              </label>
              {!choices.length && (
                <button className="see" onClick={() => go('Settings')}>
                  Add music for guest voting
                </button>
              )}
              <label className="roomSetting">
                <Tablet />
                <span>
                  <b>Tablet remote</b>
                  <small>
                    Separate code for playback and group volume. Works in a browser on iPad, Android or a
                    phone.
                  </small>
                </span>
                <input type="checkbox" checked={tablet} onChange={(e) => enable(e.target.checked)} />
              </label>
              {tablet && (
                <label className="roomSetting">
                  <span>
                    <b>Highest group volume the remote can request</b>
                    <small>
                      Individual speaker levels may differ. Other controllers are unaffected.
                    </small>
                  </span>
                  <select value={limit} onChange={(e) => cap(+e.target.value)}>
                    {[0, 10, 15, 20, 25, 30, 40, 50, 60].map((x) => (
                      <option value={x} key={x}>
                        {x ? x + '%' : 'No volume control'}
                      </option>
                    ))}
                  </select>
                </label>
              )}
              <p className="localNote">
                Use trusted Wi-Fi only. Local HTTP is unencrypted. Anyone with the code can see what’s
                playing and use the access you give them. Codes expire in four hours.
              </p>
              <button className="btn primary" disabled={busy || (!selection && !tablet)} onClick={start}>
                <QrCode />
                Start sharing
              </button>
            </>
          )}
        </>
      ) : (
        <>
          <div className="linkHead line">
            <span className="tag">{session.now.available ? 'Live' : 'Waiting for room'}</span>
            <b>{session.room}</b>
            <span className="space" />
            <button className="btn" disabled={busy} onClick={safe(stop)}>
              <CircleStop />
              End sharing
            </button>
          </div>
          <div className="linkCard">
            <div className="codeBox">
              <QRCodeSVG value={active} size={210} level="M" marginSize={4} />
            </div>
            <div>
              {session.tablet && session.guest && (
                <div className="soTabs">
                  <button aria-pressed={kind === 'guest'} onClick={() => show('guest')}>
                    <Users />
                    Guests
                  </button>
                  <button aria-pressed={kind === 'tablet'} onClick={() => show('tablet')}>
                    <Tablet />
                    Remote
                  </button>
                </div>
              )}
              <h2>{kind === 'guest' ? 'Scan to vote' : 'Scan to control'}</h2>
              <p>
                {kind === 'guest'
                  ? 'Three votes per device address. You pick what joins the queue.'
                  : 'Share only with someone you trust. This code can control playback' +
                    (session.maxVolume
                      ? ' and request up to ' + session.maxVolume + '% group volume.'
                      : '.')}
              </p>
              <button
                className="see"
                onClick={safe(async () => {
                  try {
                    await navigator.clipboard.writeText(active)
                    notify('Private link copied')
                  } catch {
                    throw Error('Clipboard unavailable. Scan the QR code instead.')
                  }
                })}
              >
                <Copy />
                Copy {kind === 'guest' ? 'guest' : 'remote'} link
              </button>
              <small>
                Same Wi-Fi · Ends at{' '}
                {new Date(session.expires).toLocaleTimeString([], {
                  hour: '2-digit',
                  minute: '2-digit',
                })}
              </small>
            </div>
          </div>
          {session.now.title && (
            <div className="line liveTrack">
              <Music2 />
              <b>{session.now.title}</b>
              <span>{session.now.artist}</span>
            </div>
          )}
          {tracks.length > 0 && (
            <>
              <div className="line tally">
                <h2>{session.title}</h2>
                <span className="count">{number(votes)} votes</span>
                <span className="space" />
                <input
                  type="search"
                  placeholder="Find a pick"
                  aria-label="Find a pick"
                  value={term}
                  onChange={(e) => filter(e.target.value)}
                />
              </div>
              {matched.map((t) => (
                <div key={t.number} className="line pickRow">
                  <span>
                    <Heart />
                    {t.votes}
                  </span>
                  <div className="flexName">
                    <b>{t.title}</b>
                    <small>{t.artist || t.album}</small>
                  </div>
                  {t.queued ? (
                    <span className="tag">
                      <Check />
                      Queued
                    </span>
                  ) : (
                    <>
                      <button className="see" disabled={busy} onClick={() => enqueue(t, true)}>
                        <ListPlus />
                        Play next
                      </button>
                      <button className="btn" disabled={busy} onClick={() => enqueue(t, false)}>
                        <Plus />
                        Queue
                      </button>
                    </>
                  )}
                </div>
              ))}
              {!matched.length && <p>No matching picks</p>}
            </>
          )}
        </>
      )}
    </div>
  )
}
