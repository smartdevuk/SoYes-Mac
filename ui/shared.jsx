import React, { useContext, useState, useRef, useEffect, createContext } from 'react'
import {
  Play,
  Music2,
  Heart,
  Radio,
  Podcast,
  BookHeadphones,
  Disc3,
  ListMusic,
  Ellipsis,
  ChevronLeft,
  ChevronRight,
  LoaderCircle,
  ArrowRight,
  X,
  Headphones,
} from 'lucide-react'

export const ctx = createContext(null),
  useApp = () => useContext(ctx)
export const empty = {
  item: {},
  volume: 0,
  position: 0,
  duration: 0,
  state: 'STOPPED',
  mode: 'NORMAL',
  index: 0,
  total: 0,
}
export const blank = { items: [], total: 0, offset: 0 }
export const pc = 'this-pc'
export const kinds = {
  track: 'Song',
  radio: 'Radio',
  favorite: 'Sonos',
  playlist: 'Playlist',
  book: 'Audiobook',
  episode: 'Podcast',
  podcast: 'Show',
  album: 'Album',
  mix: 'Mix',
  artist: 'Artist',
  folder: 'Folder',
  genre: 'Genre',
  decade: 'Decade',
}
export const mixArt = {
  Indie: 0,
  Rock: 1,
  Pop: 2,
  Classical: 3,
  'UK indie': 4,
  Christmas: 5,
  Summer: 6,
  'All songs': 7,
}
export const time = (n) =>
  isFinite(n) && n >= 0
    ? [Math.floor(n / 3600) || null, Math.floor((n % 3600) / 60), Math.floor(n % 60)]
        .filter((x) => x !== null)
        .map((x, i) => (i ? ('0' + x).slice(-2) : x))
        .join(':')
    : '–:––'
export const number = (n) => (+n || 0).toLocaleString('en-GB')
export const sizeLabel = (i) =>
  i.kind === 'podcast' ? 'episodes' : i.source === 'book' ? 'chapters' : 'tracks'
export const key = (i) => (i?.id?.startsWith('local_') ? i.id : i?.uri || i?.id || i?.title)
export const isSpoken = (i) => ['episode', 'book'].includes(i?.kind)
export const artIcon = (i) =>
  ({
    radio: Radio,
    episode: Podcast,
    book: BookHeadphones,
    podcast: Podcast,
    album: Disc3,
    playlist: ListMusic,
  })[i?.kind] || Music2
export const textFor = (i) =>
  i?.artist || (i?.container && i?.track ? number(i.track) + ' ' + sizeLabel(i) : kinds[i?.kind] || '')
export const safe =
  (f) =>
  (...args) =>
    Promise.resolve()
      .then(() => f(...args))
      .catch((err) =>
        window.dispatchEvent(new CustomEvent('notice', { detail: err.message || String(err) })),
      )
export const date = (s) =>
  s ? new Date(s).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' }) : ''
const token = location.hash.slice(1)
export async function call(action, body = {}, signal) {
  const r = await fetch('/api/' + action, {
    signal,
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-SoYes': token },
    body: JSON.stringify(body),
  })
  const payload = await r.json().catch(() => null)
  if (!r.ok) {
    const error = Error(payload?.error || 'Cannot reach the desktop controller. Reopen SoYes and try again.')
    error.retry = payload?.retry === true
    throw error
  }
  return payload
}
export function useQuery(action, params = {}, rev = 0, delay = 0) {
  const [state, set] = useState({})
  const id = JSON.stringify([action, params, rev])
  useEffect(() => {
    let alive = true
    if (!action) {
      set({})
      return
    }
    let t = setTimeout(async () => {
      try {
        const data = await call(action, params)
        if (alive) set({ id, data })
      } catch (e) {
        if (alive) set({ id, error: e.message })
      }
    }, delay)
    return () => {
      alive = false
      clearTimeout(t)
    }
  }, [id])
  return state.id === id ? { ...state, loading: false } : { loading: Boolean(action) }
}
export function Icon({ title, children, onClick, className = '', ...p }) {
  return (
    <button
      type="button"
      aria-label={title}
      title={title}
      className={'icon ' + className}
      onClick={onClick}
      {...p}
    >
      {children}
    </button>
  )
}
export function Art({ item = {}, className = '', size, index = item.artIndex }) {
  const [failed, set] = useState('')
  const I = artIcon(item)
  const url = item.art
  const show = url && url !== failed && /^(https?:\/\/|\/cover\/)/i.test(url)
  const sheet = index != null
  const style = {
    ...(size ? { width: size, height: size } : {}),
    ...(sheet
      ? {
          '--tile-x': ((index % 4) / 3) * 100 + '%',
          '--tile-y': (Math.floor(index / 4) / 3) * 100 + '%',
        }
      : {}),
  }
  return (
    <span aria-hidden="true" className={'art ' + (sheet ? 'sheet ' : '') + className} style={style}>
      {show ? (
        <img loading="lazy" referrerPolicy="no-referrer" src={url} onError={() => set(url)} alt="" />
      ) : (
        !sheet && <I />
      )}
    </span>
  )
}
export function Bars() {
  return (
    <i className="bars" aria-hidden="true">
      {[0, 1, 2, 3, 4].map((i) => (
        <i key={i} />
      ))}
    </i>
  )
}
export function Like({ item }) {
  const { toggle, isLiked } = useApp(),
    yes = isLiked(item)
  return (
    <Icon
      title={yes ? 'Remove from favourites' : 'Save to favourites'}
      onClick={() => toggle(item)}
      className={yes ? 'lit' : ''}
    >
      <Heart fill={yes ? 'currentColor' : 'none'} />
    </Icon>
  )
}
export function Range({ value, onChange, label, disabled = false, max = 100 }) {
  const [temp, set] = useState(null),
    t = useRef(),
    update = useRef(0)
  useEffect(() => () => clearTimeout(t.current), [])
  const level = Math.max(0, temp ?? value ?? 0)
  return (
    <input
      aria-label={label}
      type="range"
      title={label + ' · ' + level}
      style={{ '--x': (level / max) * 100 + '%' }}
      min="0"
      max={max}
      disabled={disabled}
      value={level}
      onChange={(e) => {
        let n = +e.target.value
        set(n)
        clearTimeout(t.current)
        let rev = ++update.current
        t.current = setTimeout(async () => {
          await onChange(n)
          if (update.current === rev) set(null)
        }, 170)
      }}
    />
  )
}
export function Section({ title, icon: Symbol, action, onClick, extra, children }) {
  return (
    <section className="shelf">
      <div className="line heading">
        {Symbol && <Symbol />}
        <h2>{title}</h2>
        <span className="space" />
        {extra}
        {action && (
          <button className="see" onClick={onClick}>
            {action}
            <ChevronRight />
          </button>
        )}
      </div>
      {children}
    </section>
  )
}
export function Empty({ title, text, action, onClick, icon: I = Headphones }) {
  return (
    <div className="empty">
      <I />
      <h3>{title}</h3>
      {text && <p>{text}</p>}
      {action && (
        <button className="btn primary" onClick={onClick}>
          {action}
          <ArrowRight />
        </button>
      )}
    </div>
  )
}
export function Loading({ query }) {
  return query.error ? (
    <div className="error">{query.error}</div>
  ) : query.loading ? (
    <div className="loading">
      <LoaderCircle className="spin" />
      Loading…
    </div>
  ) : null
}
export function More({ item, extra = [] }) {
  const { menu } = useApp()
  return (
    <Icon title={'Options for ' + item.title} onClick={(e) => menu(e, item, extra)}>
      <Ellipsis />
    </Icon>
  )
}
export function Tile({ item }) {
  const { open, play, menu, prefs } = useApp()
  const i = item,
    I = artIcon(i),
    pos = prefs.progress[key(i)]
  return (
    <article className="tile" onContextMenu={(e) => menu(e, i)}>
      <button className="face" onClick={() => open(i)} title={i.title}>
        <Art item={i} />
        <span className="category">
          <I />
          {i.source === 'book' ? 'Audiobook' : kinds[i.kind] || 'Sonos'}
        </span>
        {pos > 0 && i.duration > 0 && (
          <span className="progress" style={{ width: Math.min(100, (pos * 100) / i.duration) + '%' }} />
        )}
      </button>
      {(!i.container || i.kind !== 'podcast') && (
        <button className="spot" aria-label={'Play ' + i.title} onClick={() => play(i)}>
          <Play fill="currentColor" />
        </button>
      )}
      <div className="line">
        <button className="flexName" onClick={() => open(i)}>
          <b>{i.title}</b>
          <small>{pos > 0 ? 'Resume at ' + time(pos) : textFor(i)}</small>
        </button>
        <More item={i} />
      </div>
    </article>
  )
}
export function Tiles({ items }) {
  return (
    <div className="tiles">
      {items.map((i, n) => (
        <Tile key={key(i) + n} item={i} />
      ))}
    </div>
  )
}
export function Rows({ items, extras, sequence = false, compact = false }) {
  const { play, open, menu, prefs, now } = useApp()
  return (
    <div className={'rows ' + (compact ? 'smallRows' : '')}>
      {items.map((i, n) => {
        const opts = extras?.(i, n) || [],
          pos = prefs.progress[key(i)],
          active = key(now.item) === key(i)
        const start = () =>
          i.podcastHint && !i.uri ? open(i) : play(i, sequence ? { items: items.slice(n) } : {})
        return (
          <div
            key={key(i) + n}
            className={'row ' + (active ? 'active' : '')}
            onContextMenu={(e) => menu(e, i, opts)}
          >
            <button
              title={(i.container ? 'Open ' : 'Play ') + i.title}
              onClick={i.container ? () => open(i) : start}
              className="rowplay"
            >
              <Art item={i} size={compact ? 38 : 46} />
              <Play fill="currentColor" />
            </button>
            <button
              className="flexName"
              onClick={i.container || i.kind === 'episode' ? () => open(i) : start}
            >
              <b title={i.title}>{i.title}</b>
              <small>
                {pos > 0 ? 'Resume at ' + time(pos) + ' · ' : ''}
                {textFor(i)}
              </small>
            </button>
            {!compact && <span className="note">{i.date ? date(i.date) : i.album}</span>}
            {i.container && i.track > 0 && !!i.artist && (
              <small>
                {number(i.track)} {sizeLabel(i)}
              </small>
            )}
            {i.duration > 0 && <span className="time">{time(i.duration)}</span>}
            {!i.container && <Like item={i} />}
            <More item={i} extra={opts} />
            {i.container && (
              <Icon title="Open" onClick={() => open(i)}>
                <ChevronRight />
              </Icon>
            )}
          </div>
        )
      })}
    </div>
  )
}
export function Pager({ offset, total, limit, set }) {
  if (total <= limit) return null
  return (
    <div className="line pager">
      <Icon title="Previous page" onClick={() => set(Math.max(0, offset - limit))} disabled={!offset}>
        <ChevronLeft />
      </Icon>
      <select aria-label="Page" value={offset} onChange={(e) => set(+e.target.value)}>
        {Array.from({ length: Math.ceil(total / limit) }, (_, i) => (
          <option key={i} value={i * limit}>
            {number(i * limit + 1)} – {number(Math.min(total, (i + 1) * limit))}
          </option>
        ))}
      </select>
      <span className="muted">of {number(total)}</span>
      <Icon title="Next page" onClick={() => set(offset + limit)} disabled={offset + limit >= total}>
        <ChevronRight />
      </Icon>
    </div>
  )
}
