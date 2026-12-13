import { version as appVersion } from '../package.json'
import { Scenes } from './Listening'
import { timedMix } from './timedMix.mjs'
import React, { useState, useRef, useEffect } from 'react'
import {
  Play,
  Pause,
  ChevronRight,
  Disc3,
  RadioTower,
  Radio,
  History,
  ArrowUp,
  ArrowDown,
  Check,
  FolderPlus,
  FolderOpen,
  Database,
  AudioLines,
  Layers,
  Heart,
  Music2,
  BookHeadphones,
  Download,
  Upload,
  Podcast,
  Search,
  Monitor,
  ListMusic,
  Plus,
  RefreshCw,
  Shuffle,
  Trash2,
  Rss,
  Bookmark,
  BookmarkPlus,
  Speaker,
  Globe2,
  Zap,
  Timer,
  X,
  PenLine,
} from 'lucide-react'
import {
  useApp,
  useQuery,
  call,
  safe,
  time,
  key,
  date,
  number,
  kinds,
  mixArt,
  pc,
  Icon,
  Art,
  Bars,
  Like,
  More,
  Empty,
  Loading,
  Section,
  Rows,
  Tiles,
  Pager,
} from './shared'

import { connectFolders, desktop, native, networkPath } from './desktop'

const mapSource = (a = [], source) => a.map((i) => ({ ...i, source }))
const sonosItems = (a = []) => a.map((i) => ({ ...i, sonos: true }))
const unique = (items) => [...new Map(items.map((i) => [key(i), i])).values()]
const listMeta = (l) => ({
  id: l.id,
  list: true,
  container: true,
  kind: 'playlist',
  title: l.title,
  track: l.items.length,
  art: l.items[0]?.art,
  artIndex: l.items[0]?.artIndex,
})
function Tabs({ tabs, value, onChange }) {
  return (
    <div className="tabs">
      {Object.entries(tabs).map(([k, t]) => (
        <button className={value === k ? 'chosen' : ''} key={k} onClick={() => onChange(k)}>
          {t}
        </button>
      ))}
    </div>
  )
}
function DirectorySearch({ q, onChange, label, submit }) {
  return (
    <form
      className="directory line"
      onSubmit={(e) => {
        e.preventDefault()
        submit?.()
      }}
    >
      <Search />
      <input
        aria-label={label}
        value={q}
        placeholder={label}
        onChange={(e) => onChange(e.target.value)}
      />
      {q && (
        <Icon title="Clear" onClick={() => onChange('')}>
          <X />
        </Icon>
      )}
      {submit && <button className="btn primary">Search</button>}
    </form>
  )
}
function Hero() {
  const { now, output, group, room, cmd, go, show, usingPC, catalog, play, prefs } = useApp()
  const item = now.item || {},
    live = now.state === 'PLAYING',
    active = !!item.title
  const label = active
    ? live
      ? 'Now playing'
      : now.state === 'STOPPED'
        ? 'Stopped'
        : 'Paused'
    : catalog.tracks
      ? 'Ready to play'
      : 'Welcome to SoYes'
  return (
    <section className="hero">
      <div className="heroText">
        <div className="eyebrow">
          {live ? <Bars /> : <AudioLines />}
          {label}
        </div>
        <h1 title={item.title}>
          {active ? item.title : catalog.tracks ? 'Pick a soundtrack' : 'Your sound. Your rooms.'}
        </h1>
        <div className="byline">
          {active ? (
            <>
              {item.artist || kinds[item.kind] || 'Sonos'}
              {item.album && item.album !== item.artist && (
                <>
                  <span>•</span>
                  {item.album}
                </>
              )}
            </>
          ) : catalog.tracks ? (
            number(catalog.tracks) + ' tracks in your library'
          ) : (
            'Connect your speakers and add a music folder to start.'
          )}
        </div>
        <div className="heroActions">
          {active ? (
            <>
              <button className="btn primary" onClick={() => cmd(live ? 'pause' : 'play')}>
                {live ? <Pause fill="currentColor" /> : <Play fill="currentColor" />}
                {live ? 'Pause' : 'Play'}
              </button>
              {(item.uri || item.id?.startsWith('local_')) && (
                <>
                  <Like item={item} />
                  <More item={item} />
                </>
              )}
            </>
          ) : (
            <>
              <button className="btn primary" onClick={() => go(catalog.tracks ? 'Music' : 'Settings')}>
                {catalog.tracks ? <Music2 /> : <FolderPlus />}
                {catalog.tracks ? 'Browse music' : 'Add library'}
              </button>
              <button className="btn glass" onClick={() => show({ type: 'group' })}>
                <Speaker /> Speakers
              </button>
            </>
          )}
        </div>
      </div>
      {active && (
        <button className="heroOutput" onClick={() => show({ type: 'group' })}>
          {usingPC ? <Monitor /> : <Speaker />}
          {output}
          <ChevronRight />
        </button>
      )}
    </section>
  )
}
function Mixes({ all = false }) {
  const { catalog, play, go, menu } = useApp()
  const [timed, show] = useState(false)
  const [source, select] = useState('')
  const [minutes, setMinutes] = useState(30)
  const mixes = useQuery('catalog.list', { view: 'mixes' }, catalog.updated + '-' + catalog.tracks)
  const items = mixes.data?.items || []
  const selected =
    items.find((i) => i.id === source) || items.find((i) => i.title === 'All songs') || items[0]
  if (!catalog.tracks) return null
  return (
    <Section
      title="Quick Play"
      icon={Zap}
      extra={
        selected && (
          <button className="see" aria-expanded={timed} onClick={() => show(!timed)}>
            <Timer />
            Fit to time
          </button>
        )
      }
      action={all ? 'Browse genres' : 'All mixes'}
      onClick={() => go('Music', { tab: all ? 'genres' : 'mixes' })}
    >
      {timed && selected && (
        <div className="fitMix">
          <div>
            <b>How long have you got?</b>
            <small>Whole songs, with fewer recent repeats.</small>
          </div>
          <select aria-label="Mix style" value={selected.id} onChange={(e) => select(e.target.value)}>
            {items.map((i) => (
              <option key={i.id} value={i.id}>
                {i.title}
              </option>
            ))}
          </select>
          <Minutes value={minutes} change={setMinutes} />
          <button className="btn primary" onClick={() => go('Collection', { item: selected, minutes })}>
            Preview
          </button>
        </div>
      )}
      <div className="mixes">
        {(all ? items : items.slice(0, 6)).map((i) => (
          <button
            key={i.id}
            className="mix"
            onClick={() => play(i)}
            onContextMenu={(e) =>
              menu(e, i, [['Preview mix', ListMusic, () => go('Collection', { item: i })]])
            }
            title={'Play a shuffled ' + i.title + ' mix · ' + number(i.track) + ' matches'}
          >
            <Art item={{}} index={mixArt[i.title]} />
            <span className="mixName">{i.title}</span>
            <i>
              <Play fill="currentColor" />
            </i>
          </button>
        ))}
      </div>
    </Section>
  )
}
function HomePage() {
  const { go, prefs, catalog, stations, faves, revision, choose, selected, show } = useApp()
  const radio = unique([
    ...prefs.liked.filter((i) => i.kind === 'radio'),
    ...sonosItems([...faves.filter((i) => i.kind === 'radio'), ...stations]),
  ])
  const shows = useQuery('episodes', { limit: 5 }, revision)
  const albums = useQuery(
    'catalog.list',
    { view: 'albums', sort: 'recent', limit: 6 },
    catalog.updated + '-' + catalog.tracks,
  )
  const lists = prefs.lists.map(listMeta)
  const other = [
    ['Music', Music2, 'Index your folders', 'Settings'],
    ['Podcasts', Podcast, 'Find a show or import OPML', 'Podcasts'],
    ['Radio', Radio, 'Pick a favourite station', 'Radio'],
    ['Audiobooks', BookHeadphones, 'Add a book folder', 'Settings'],
  ]
  return (
    <>
      <Hero />
      <Scenes compact />
      <Mixes />
      {prefs.history.length > 0 && (
        <Section
          title="Recently played"
          icon={History}
          action="View all"
          onClick={() => go('Recently played')}
        >
          <Tiles items={prefs.history.slice(0, 6)} />
        </Section>
      )}
      {!catalog.tracks && (
        <Section title="Get started" icon={Layers}>
          <div className="starters">
            {other.map(([name, I, sub, page], n) => (
              <button key={name} onClick={() => go(page)}>
                <Art index={[0, 9, 10, 11][n]} />
                <span className="flexName">
                  <b>{name}</b>
                  <small>{sub}</small>
                </span>
                <ChevronRight />
              </button>
            ))}
          </div>
        </Section>
      )}
      {radio.length > 0 && (
        <Section title="Favourite stations" icon={Radio} action="Radio" onClick={() => go('Radio')}>
          <div className="stations">
            {radio.slice(0, 4).map((i) => (
              <Station key={key(i)} item={i} />
            ))}
          </div>
        </Section>
      )}
      {lists.length > 0 && (
        <Section title="Playlists" icon={ListMusic} action="View all" onClick={() => go('Playlists')}>
          <Tiles items={lists.slice(0, 6)} />
        </Section>
      )}
      {!!shows.data?.items.length && (
        <Section title="Latest episodes" icon={Podcast} action="Podcasts" onClick={() => go('Podcasts')}>
          <Rows items={shows.data.items} compact />
        </Section>
      )}
      {albums.data?.items.length > 0 && (
        <Section title="Recently added" icon={Disc3} action="Albums" onClick={() => go('Music')}>
          <Tiles items={albums.data.items} />
        </Section>
      )}
      {!selected && (
        <button className="btn quickPC" onClick={() => choose(pc)}>
          <Monitor /> Listen on this Mac
        </button>
      )}
    </>
  )
}
function Station({ item: i }) {
  const { play } = useApp()
  return (
    <button className="station line" onClick={() => play(i)}>
      <Art item={i} size={42} />
      <b>{i.title}</b>
      <Play fill="currentColor" />
    </button>
  )
}
export function LibrarySettings() {
  const { catalog, patch, prefs, getCatalog, notify, ask, go } = useApp()
  const [roots, set] = useState(null)
  const [connecting, setConnecting] = useState(false)
  const data = roots || catalog.roots || []
  const locked = catalog.scanning || connecting
  const browse = safe(async (n) => {
    setConnecting(true)
    try {
      const result = await desktop('folder')
      if (!result?.path) return
      const { share } = await call('catalog.suggestShare', result)
      set(data.map((r, j) => (j === n ? { ...r, path: result.path, share } : r)))
    } finally {
      setConnecting(false)
    }
  })
  const change = (n, field, val) => set(data.map((r, j) => (j === n ? { ...r, [field]: val } : r)))
  const add = (kind) => set([...data, { kind, path: '' }])
  const scan = safe(async () => {
    if (data.some((i) => !i.path.trim())) return notify('Enter a folder path or remove the empty row.')
    if (
      (catalog.roots || []).some((x) => !data.find((y) => y.path === x.path && y.kind === x.kind)) &&
      !(await ask(
        'Update indexed folders?',
        'Omitted folders will disappear from SoYes. Files on disk will be left alone.',
      ))
    )
      return
    setConnecting(true)
    try {
      await call('catalog.scan', { roots: await connectFolders(data) })
      set(null)
      await getCatalog()
      notify('Updating library')
    } finally {
      setConnecting(false)
    }
  })
  return (
    <>
      <div className="block setup">
        <div className="line">
          <Database />
          <h2>Library folders</h2>
          <span className="space" />
          <span className="tag">
            {catalog.scanning
              ? 'Scanning ' + number(catalog.progress)
              : number(catalog.tracks) +
                (catalog.tracks === 1 ? ' song · ' : ' songs · ') +
                number(catalog.books) +
                (catalog.books === 1 ? ' chapter' : ' chapters')}
          </span>
        </div>
        <p>
          Choose a folder on your Mac or enter a network share like <code>//NAS/Music</code>. Finder
          handles sign-in. If your server is already connected, pick it under Locations.
        </p>
        {data.map((r, n) => (
          <div key={n} className="rootbox">
            <div className="line rootrow">
              <select
                aria-label="Folder type"
                disabled={locked}
                value={r.kind}
                onChange={(e) => change(n, 'kind', e.target.value)}
              >
                <option value="track">Music</option>
                <option value="book">Audiobooks</option>
              </select>
              <input
                readOnly={locked}
                value={r.path}
                aria-label="Folder path"
                placeholder={r.kind === 'book' ? '//NAS/Audiobooks' : '//NAS/Music'}
                onChange={(e) =>
                  set(data.map((v, j) => (n === j ? { ...v, path: e.target.value, share: '' } : v)))
                }
              />
              {native && (
                <Icon title="Choose a folder" disabled={locked} onClick={() => browse(n)}>
                  <FolderOpen />
                </Icon>
              )}
              <Icon
                disabled={locked}
                title="Remove from index"
                onClick={() => set(data.filter((_, j) => j !== n))}
              >
                <X />
              </Icon>
            </div>
            {r.path.trim().startsWith('/') && !networkPath(r.path.trim()) && (
              <label className="line smbPath">
                Sonos path
                <input
                  aria-label="Sonos share"
                  readOnly={locked}
                  placeholder="Optional · //NAS/Music"
                  value={r.share || ''}
                  onChange={(e) => change(n, 'share', e.target.value)}
                />
              </label>
            )}
          </div>
        ))}
        <div className="tools">
          <button className="btn" disabled={locked} onClick={() => add('track')}>
            <FolderPlus /> Add music
          </button>
          <button className="btn" disabled={locked} onClick={() => add('book')}>
            <BookHeadphones /> Add audiobooks
          </button>
          <span className="space" />
          {catalog.scanning ? (
            <button
              className="btn"
              onClick={safe(async () => {
                await call('catalog.cancel')
                await getCatalog()
              })}
            >
              Stop scan
            </button>
          ) : (
            <button
              className="btn primary"
              disabled={connecting || (!data.length && !catalog.roots?.length)}
              onClick={scan}
            >
              <RefreshCw /> {connecting ? 'Connecting…' : roots ? 'Save & scan' : 'Rescan'}
            </button>
          )}
        </div>
        {catalog.updated && (
          <small>Last index update · {new Date(catalog.updated).toLocaleString('en-GB')}</small>
        )}
        {(catalog.errors || []).map((e, n) => (
          <p key={n} className="error">
            {e}
          </p>
        ))}
      </div>
      <div className="block">
        <h2>Playback & indexing</h2>
        {[
          [
            'autoScan',
            'Rescan when SoYes opens',
            'Reuse unchanged files and retain cached results for offline folders.',
          ],
          [
            'direct',
            'Let Sonos read network shares directly',
            'Use the Sonos path for shares already accessible to your speakers. Turn off to stream through this Mac. Local folders always stream through this Mac.',
          ],
          [
            'relay',
            'Stream podcasts through this Mac',
            'Useful when a speaker can’t open a podcast link directly. Keep the app open while streaming.',
          ],
        ].map(([k, label, text]) => (
          <label className="setting" key={k}>
            <span>
              <b>{label}</b>
              <small>{text}</small>
            </span>
            <input
              type="checkbox"
              checked={!!prefs[k]}
              onChange={(e) => patch({ [k]: e.target.checked })}
            />
          </label>
        ))}
      </div>
      <div className="block">
        <h3>SoYes for Mac · {appVersion} preview</h3>
        <p>
          Speaker controls work on your home network. Allow SoYes on private networks for discovery and
          streaming. Podcast searches use Apple Podcasts UK. Station searches use Radio Browser. External
          artwork loads from its publisher.
        </p>
        <p>
          Use the official Sonos app for initial setup, pairing, Wi-Fi, updates, Trueplay tuning and
          adding or signing into music services.
        </p>
        <div className="line">
          <button className="btn" onClick={() => go('System')}>
            System tools
          </button>
          <button className="btn" onClick={() => go('Speakers')}>
            Speaker discovery
          </button>
        </div>
      </div>
    </>
  )
}
function Library({ books = false }) {
  const { catalog, route, go, prefs, play, center } = useApp()
  const [view, change] = useState(route.tab || 'albums'),
    [offset, set] = useState(route.at || 0)
  useEffect(() => {
    route.at = offset
  }, [offset])
  const [q, search] = useState(route.filter || '')
  let kind = books ? 'book' : 'track',
    limit = 60
  const tabs = books
    ? {
        albums: 'Books',
        artists: 'Authors',
        folders: 'Folders',
        tracks: 'Chapters',
        progress: 'Continue',
      }
    : {
        albums: 'Albums',
        artists: 'Artists',
        tracks: 'Songs',
        mixes: 'Quick Play',
        genres: 'Genres',
        decades: 'Decades',
        folders: 'Folders',
        top: 'Most played',
      }
  const ranked = Object.keys(prefs.counts)
    .sort((a, b) => prefs.counts[b] - prefs.counts[a])
    .slice(0, 100)
  const data = useQuery(
    view === 'top' ? 'catalog.get' : view !== 'progress' ? 'catalog.list' : null,
    view === 'top' ? { ids: ranked } : { kind, view, q, offset, limit },
    catalog.updated + '-' + catalog.tracks + '-' + catalog.books,
    120,
  )
  const list =
    view === 'top'
      ? Array.isArray(data.data)
        ? data.data
        : []
      : view === 'progress'
        ? prefs.history.filter((i) => i.kind === 'book' && prefs.progress[key(i)])
        : mapSource(data.data?.items, kind)
  const total = view === 'top' || view === 'progress' ? list.length : data.data?.total || 0
  if (!catalog[books ? 'books' : 'tracks'])
    return (
      <Empty
        title={
          catalog.scanning ? 'Scanning your folders…' : 'Add your ' + (books ? 'audiobooks' : 'music')
        }
        text={
          catalog.scanning
            ? number(catalog.progress) + ' files checked'
            : 'Connect a network share or a folder on this Mac.'
        }
        action="Library settings"
        onClick={() => go('Settings')}
        icon={books ? BookHeadphones : FolderOpen}
      />
    )
  return (
    <>
      <Tabs
        tabs={tabs}
        value={view}
        onChange={(v) => {
          route.tab = v
          change(v)
          set(0)
          search('')
          route.filter = ''
        }}
      />
      {!['top', 'progress', 'mixes'].includes(view) && (
        <DirectorySearch
          label={'Filter ' + tabs[view].toLowerCase()}
          q={q}
          onChange={(v) => {
            search(v)
            route.filter = v
            set(0)
          }}
        />
      )}
      {view === 'mixes' ? (
        <Mixes all />
      ) : (
        <>
          <div className="tools">
            <span className="muted">{number(total)} results</span>
            <span className="space" />
            {view === 'top' && list.length > 0 && (
              <button className="btn primary" onClick={() => play(list[0], { items: list })}>
                <Play /> Play all
              </button>
            )}
            <Pager
              {...{
                limit,
                total,
                offset,
                set: (v) => {
                  set(v)
                  center.current.scrollTop = 0
                },
              }}
            />
          </div>
          <Loading query={data} />
          {!data.loading &&
            !data.error &&
            (!list.length ? (
              <Empty
                title={
                  view === 'progress'
                    ? 'No books in progress'
                    : view === 'top'
                      ? 'Play a song to start your chart'
                      : 'No matches'
                }
              />
            ) : view === 'albums' ? (
              <Tiles items={list} />
            ) : (
              <Rows items={list} sequence={['tracks', 'top'].includes(view)} />
            ))}
        </>
      )}
    </>
  )
}
function Minutes({ value, change, reset = false }) {
  return (
    <select aria-label="Mix length" value={value} onChange={(e) => change(+e.target.value)}>
      {reset && <option value={0}>24 tracks</option>}
      {[10, 15, 20, 25, 30, 40, 45, 60].map((n) => (
        <option key={n} value={n}>
          {n} minutes
        </option>
      ))}
    </select>
  )
}
function Collection() {
  const { route, prefs, patch, play, ask, go, back, notify, newList } = useApp(),
    i = route.item
  const list = prefs.lists.find((x) => x.id === i.id),
    [offset, set] = useState(0)
  const [minutes, setMinutes] = useState(route.minutes || 0)
  const [seed, refresh] = useState(0)
  const [recent] = useState(
    () =>
      new Set(
        prefs.history
          .filter((t) => t.kind === 'track')
          .slice(0, 50)
          .map((t) => t.id),
      ),
  )
  const data = useQuery(
    !i.list ? 'catalog.list' : null,
    {
      kind: i.source || 'track',
      parent: i.id,
      limit: i.kind === 'mix' ? 100 : 1000,
      offset,
    },
    seed,
  )
  const pool = i.list ? list?.items || [] : data.data?.items || []
  const items = React.useMemo(
    () => (i.kind !== 'mix' ? pool : minutes ? timedMix(pool, minutes * 60, recent) : pool.slice(0, 24)),
    [pool, i.kind, minutes, recent],
  )
  const length = items.reduce((s, t) => s + (t.duration || 0), 0)
  const update = (part) =>
    patch({ lists: prefs.lists.map((l) => (l.id === i.id ? { ...l, ...part } : l)) })
  const reorder = (n, delta) => {
    const copy = items.slice()
    const [t] = copy.splice(n, 1)
    if (delta !== null) copy.splice(n + delta, 0, t)
    update({ items: copy })
  }
  const opts = (x, n) => [
    ...(n ? [['Move up', ArrowUp, () => reorder(n, -1)]] : []),
    ...(n < items.length - 1 ? [['Move down', ArrowDown, () => reorder(n, 1)]] : []),
    ['Remove from playlist', Trash2, () => reorder(n, null)],
  ]
  return (
    <>
      {i.kind === 'mix' && (
        <div className="fitMix">
          <Timer />
          <div>
            <b>
              {minutes ? 'Fit to time' : 'Mix length'}
              {length > 0 ? '  ·  ' + time(length) : ''}
            </b>
            <small>
              {minutes
                ? 'Whole songs by listed length. Playback settings may change the finish time.'
                : 'Choose a duration to fit whole songs.'}
            </small>
          </div>
          <Minutes value={minutes} change={setMinutes} reset />
          <button className="btn" onClick={() => refresh(seed + 1)}>
            <RefreshCw />
            New mix
          </button>
        </div>
      )}
      <div className="tools">
        <button className="btn primary" disabled={!items.length} onClick={() => play(i, { items })}>
          <Play fill="currentColor" /> Play{' '}
          {i.kind !== 'mix' && data.data?.total > 1000 ? 'page' : 'all'}
        </button>
        <button
          className="btn"
          disabled={!items.length}
          onClick={() => play(i, { items, shuffle: true })}
        >
          <Shuffle /> Shuffle
        </button>
        <button
          className="btn"
          disabled={!items.length}
          onClick={() => play(i, { items, append: true })}
        >
          <ListMusic /> Add to queue
        </button>
        {!list && items.length > 0 && (
          <button className="btn" onClick={() => newList(items)}>
            <BookmarkPlus /> Save playlist
          </button>
        )}
        <span className="muted">
          {number(i.kind === 'mix' ? items.length : data.data?.total || items.length)} tracks
        </span>
        <span className="space" />
        {list && (
          <>
            <Icon
              title="Rename"
              onClick={safe(async () => {
                let title = await ask('Rename playlist', '', list.title, 'Save')
                if (title) {
                  i.title = title
                  update({ title })
                }
              })}
            >
              <PenLine />
            </Icon>
            <Icon
              title="Delete"
              onClick={safe(async () => {
                if (await ask('Delete playlist?', list.title)) {
                  patch({
                    lists: prefs.lists.filter((x) => x.id !== list.id),
                    history: prefs.history.filter((x) => x.id !== list.id),
                    liked: prefs.liked.filter((x) => x.id !== list.id),
                  })
                  go('Playlists')
                }
              })}
            >
              <Trash2 />
            </Icon>
          </>
        )}
      </div>
      <Loading query={data} />
      {i.kind !== 'mix' && (
        <Pager limit={1000} offset={offset} total={data.data?.total || 0} set={set} />
      )}
      <Rows items={items} sequence extras={list ? opts : null} />
      {!data.loading && !items.length && i.kind === 'mix' && (
        <Empty
          title="No matching tracks"
          text={
            minutes
              ? 'Try a longer mix or check that your tracks have durations.'
              : 'Try a different mix.'
          }
        />
      )}
      {!data.loading && !items.length && i.kind !== 'mix' && (
        <Empty
          title="Playlist is empty"
          text="Use the menu beside a song to add it to a playlist."
          action="Browse music"
          onClick={() => go('Music')}
        />
      )}
    </>
  )
}
function SonosLibrary({ initial = 'FV:2', only = false }) {
  const { speakerID, go, revision, route, refresh } = useApp()
  const [object, change] = useState(route.item?.id || route.tab || initial),
    [offset, set] = useState(0)
  const data = useQuery(
    speakerID ? 'browse' : null,
    { id: speakerID, object, offset, count: 100 },
    revision,
  )
  const items = sonosItems(data.data?.items)
  if (!speakerID)
    return (
      <Empty
        title="No speakers connected"
        icon={Speaker}
        action="Connect Sonos"
        onClick={() => go('Speakers')}
      />
    )
  return (
    <>
      {!only && (
        <Tabs
          tabs={{
            'FV:2': 'Favourites',
            'R:0/0': 'Stations',
            'R:0/1': 'Radio shows',
            'SQ:': 'Playlists',
            'A:': 'Music index',
          }}
          value={object}
          onChange={(k) => {
            route.tab = k
            change(k)
            set(0)
          }}
        />
      )}
      <div className="tools">
        <span className="muted">From Sonos</span>
        <span className="space" />
        <Pager total={data.data?.total || 0} limit={100} {...{ offset, set }} />
        <Icon title="Refresh" onClick={refresh}>
          <RefreshCw />
        </Icon>
      </div>
      <Loading query={data} />
      {!data.loading &&
        !data.error &&
        (items.length ? (
          <Rows items={items} />
        ) : (
          <Empty
            title="No items returned by Sonos"
            text="Some services only expose their catalogue in the official app."
          />
        ))}
    </>
  )
}
function Playlists() {
  const { prefs, newList, go, catalog } = useApp()
  const shares = useQuery('catalog.list', { view: 'playlists', limit: 1000 }, catalog.updated)
  return (
    <>
      <button
        className="btn primary"
        onClick={safe(async () => {
          let l = await newList()
          if (l) go('Collection', { item: listMeta(l) })
        })}
      >
        <Plus /> New playlist
      </button>
      {!!prefs.lists.length && (
        <Section title="On this Mac">
          <Tiles items={prefs.lists.map(listMeta)} />
        </Section>
      )}
      {!!shares.data?.items.length && (
        <Section title="From your folders">
          <Rows items={shares.data.items} />
        </Section>
      )}
      <Section title="Sonos playlists">
        <SonosLibrary initial="SQ:" only />
      </Section>
    </>
  )
}
function Recent() {
  const { page, prefs, patch, play, ask, faves } = useApp()
  const liked = page === 'Favourites',
    items = liked ? prefs.liked : prefs.history
  return (
    <>
      {!liked && prefs.marks.length > 0 && (
        <Section title="Bookmarks" icon={Bookmark}>
          {prefs.marks.map(({ item, seconds }, n) => (
            <div key={n} className="row">
              <button className="miniTrack" onClick={() => play(item, { seconds })}>
                <Art item={item} size={42} />
                <b>{item.title}</b>
              </button>
              <span className="time">{time(seconds)}</span>
              <Icon
                title="Delete bookmark"
                onClick={() => patch({ marks: prefs.marks.filter((_, j) => n !== j) })}
              >
                <X />
              </Icon>
            </div>
          ))}
        </Section>
      )}
      {!liked && items.length > 0 && (
        <div className="tools">
          <button
            className="btn"
            onClick={safe(async () => {
              if (
                await ask(
                  'Clear listening history?',
                  'This clears recent items and play counts. Bookmarks and listening positions are kept.',
                )
              )
                patch({ history: [], counts: {} })
            })}
          >
            <Trash2 /> Clear history
          </button>
        </div>
      )}
      {items.length ? (
        <Tiles items={items} />
      ) : (
        <Empty
          title={liked ? 'No saved favourites yet' : 'No listening history yet'}
          text={
            liked
              ? 'Use the heart beside a track, episode or station to save it.'
              : 'Start listening to create shortcuts here.'
          }
        />
      )}
      {liked && faves.length > 0 && (
        <Section title="On Sonos">
          <Rows items={sonosItems(faves)} />
        </Section>
      )}
    </>
  )
}
function Podcasts() {
  const { route, revision, refresh, notify, go, faves } = useApp()
  const [term, setTerm] = useState(route.seed || ''),
    [submitted, search] = useState(''),
    [pending, set] = useState(''),
    importer = useRef()
  const shows = useQuery('podcasts', {}, revision),
    results = useQuery(submitted ? 'podSearch' : null, { q: submitted })
  const run = safe(async (label, f) => {
    set(label)
    try {
      await f()
      refresh()
    } finally {
      set('')
    }
  })
  const importFile = (e) => {
    const file = e.target.files[0]
    e.target.value = ''
    if (file)
      run('Importing subscriptions', async () => {
        if (file.size > 4194304) throw Error('Choose an OPML file under 4 MB.')
        let res = await call('importOPML', { xml: await file.text() })
        notify(res.updated + ' feeds imported · ' + (res.failed?.length || 0) + ' failed')
      })
  }
  const save = safe(async () => {
    const { xml } = await call('exportOPML')
    if (native) {
      if (await desktop('opml', { xml })) notify('Subscriptions exported')
      return
    }
    let a = document.createElement('a')
    a.href = URL.createObjectURL(new Blob([xml], { type: 'text/xml' }))
    a.download = 'SoYes-subscriptions.opml'
    a.click()
    setTimeout(() => URL.revokeObjectURL(a.href), 3000)
  })
  const submit = () => {
    if (term.trim()) search(term.trim())
  }
  const hits = results.data || []
  return (
    <>
      <DirectorySearch
        label="Find a show or paste an RSS feed URL"
        q={term}
        onChange={(v) => {
          setTerm(v)
          if (!v) search('')
        }}
        submit={submit}
      />
      <div className="tools">
        <input hidden ref={importer} type="file" accept=".opml,.xml" onChange={importFile} />
        <button className="btn" disabled={!!pending} onClick={() => importer.current.click()}>
          <Upload /> Import OPML
        </button>
        <button className="btn" disabled={!shows.data?.length} onClick={save}>
          <Download /> Export OPML
        </button>
        <button
          className="btn"
          disabled={!!pending}
          onClick={() =>
            run('Refreshing feeds', async () => {
              let r = await call('refreshPods')
              notify(r.updated + ' refreshed · ' + (r.failed?.length || 0) + ' failed')
            })
          }
        >
          <RefreshCw /> Refresh
        </button>
        {pending && <small>{pending}…</small>}
      </div>
      <Loading query={shows} />
      {submitted ? (
        <Section
          title="Search results"
          action="Clear"
          onClick={() => {
            setTerm('')
            search('')
          }}
        >
          <Loading query={results} />
          {!results.loading &&
            !results.error &&
            (hits.length ? (
              <Tiles items={hits} />
            ) : (
              <Empty title="No shows found" text="Try the programme name or its RSS address." />
            ))}
        </Section>
      ) : (
        <>
          {shows.data?.length ? (
            <Section title="Subscriptions" icon={Rss}>
              <Tiles items={shows.data} />
            </Section>
          ) : (
            <Empty
              icon={Podcast}
              title="Add your first podcast"
              text="Search the UK directory, paste a feed address or import your phone’s OPML subscriptions."
            />
          )}
          {!!faves.some((i) => i.podcastHint) && (
            <Section title="Sonos shows">
              <Rows items={sonosItems(faves.filter((i) => i.podcastHint))} />
            </Section>
          )}
          <Episodes />
        </>
      )}
    </>
  )
}
function Episodes({ show }) {
  const { revision, refresh, go, notify, ask } = useApp()
  const [offset, set] = useState(0),
    [q, search] = useState(''),
    [busy, wait] = useState(false)
  const shows = useQuery('podcasts', {}, revision)
  const followed = shows.data?.find((s) => s.id === show?.id || s.uri === show?.uri)
  const data = useQuery(
    'episodes',
    { ...(show ? (followed ? { id: followed.id } : { url: show.uri }) : {}), q, offset, limit: 60 },
    revision,
    180,
  )
  const change = safe(async () => {
    if (followed && !(await ask('Unsubscribe?', show.title))) return
    wait(true)
    try {
      await call(
        followed ? 'unsubscribe' : 'subscribe',
        followed ? { id: followed.id } : { url: show.uri },
      )
      notify(followed ? 'Unsubscribed' : 'Subscribed')
      refresh()
    } finally {
      wait(false)
    }
  })
  return (
    <>
      {show && (
        <div className="line showHead">
          <Art item={show} size={114} />
          <div>
            <p className="muted">{show.artist}</p>
            <button className="btn primary" disabled={busy || shows.loading} onClick={change}>
              {followed ? <Check /> : <Plus />}
              {followed ? 'Subscribed' : 'Subscribe'}
            </button>
          </div>
        </div>
      )}
      {(show || !!shows.data?.length) && (
        <Section title={show ? 'Episodes' : 'Latest episodes'}>
          <DirectorySearch
            label="Search episodes"
            q={q}
            onChange={(v) => {
              search(v)
              set(0)
            }}
          />
          <Pager {...{ offset, set, limit: 60, total: data.data?.total || 0 }} />
          <Loading query={data} />
          {!data.loading &&
            !data.error &&
            (data.data?.items.length ? (
              <Rows items={data.data.items} />
            ) : (
              <Empty title="No episodes found" />
            ))}
        </Section>
      )}
    </>
  )
}
function Episode() {
  const {
    route: { item: i },
    prefs,
    play,
    usingPC,
  } = useApp()
  const info = useQuery('episodeInfo', { id: i.id }),
    pos = prefs.progress[key(i)]
  return (
    <>
      <div className="line showHead">
        <Art item={i} size={142} />
        <div>
          <h3>{i.artist}</h3>
          <p className="muted">
            {date(i.date)} {i.duration ? ' · ' + time(i.duration) : ''}
          </p>
          <div className="tools">
            <button className="btn primary" onClick={() => play(i)}>
              <Play />
              {pos ? 'Resume ' + time(pos) : 'Play'}
            </button>
            {!usingPC && (
              <button className="btn" onClick={() => play(i, { relay: !prefs.relay })}>
                {prefs.relay ? 'Play direct' : 'Play via this Mac'}
              </button>
            )}
            <Like item={i} />
            <More item={i} />
          </div>
        </div>
      </div>
      <Loading query={info} />
      {info.data?.chapters?.map(({ title, start }, n) => (
        <button className="pick" key={n} onClick={() => play(i, { seconds: Math.floor(start) })}>
          <span className="time">{time(start)}</span>
          {title}
        </button>
      ))}
      <p className="notes">{info.data?.description}</p>
    </>
  )
}
function RadioPage() {
  const { stations, faves, prefs, route, ask, toggle, go } = useApp()
  const [q, set] = useState(route.seed || ''),
    [query, run] = useState(null),
    [country, region] = useState('GB')
  const data = useQuery(query ? 'stations' : null, query || {})
  const saved = unique([
    ...prefs.liked.filter((i) => i.kind === 'radio'),
    ...sonosItems([...stations, ...faves.filter((i) => i.kind === 'radio')]),
  ])
  const add = safe(async () => {
    const title = await ask('Station name', 'Give this stream a name.', '', 'Next')
    if (!title) return
    const uri = await ask('Station URL', 'Paste a direct HTTP or HTTPS audio stream.', '', 'Save')
    if (!uri) return
    if (!/^https?:$/.test(new URL(uri).protocol)) throw Error('Enter an HTTP or HTTPS stream.')
    if (saved.some((i) => i.uri === uri)) throw Error('Already saved.')
    toggle({ id: crypto.randomUUID(), title, uri, kind: 'radio', artist: 'Custom station' })
  })
  return (
    <>
      <DirectorySearch
        q={q}
        onChange={set}
        label="Search stations by name"
        submit={() => run({ q, country })}
      />
      <div className="tools">
        <select
          value={country}
          aria-label="Station directory"
          onChange={(e) => {
            region(e.target.value)
            if (query) run({ q, country: e.target.value })
          }}
        >
          <option value="GB">United Kingdom</option>
          <option value="">Worldwide</option>
        </select>
        <button
          className="btn"
          onClick={() => {
            set('')
            run({ country, q: '' })
          }}
        >
          <Globe2 /> Popular stations
        </button>
        <button className="btn" onClick={add}>
          <Plus /> Stream URL
        </button>
      </div>
      {query && (
        <Section title="Radio Browser" action="Close results" onClick={() => run(null)}>
          <Loading query={data} />
          {!data.loading &&
            !data.error &&
            (data.data?.length ? <Rows items={data.data} /> : <Empty title="No matching stations" />)}
        </Section>
      )}
      <Section title="Favourite stations" icon={Heart}>
        {saved.length ? (
          <Rows items={saved} />
        ) : (
          <Empty
            title="Tune in to a station"
            text="Search the directory, save a stream URL or connect Sonos to see its saved stations."
            icon={Radio}
          />
        )}
      </Section>
      <Section
        title="Radio shows"
        icon={RadioTower}
        action="Find a podcast"
        onClick={() => go('Podcasts')}
      >
        <SonosLibrary only initial="R:0/1" />
      </Section>
    </>
  )
}
function SearchResults() {
  const { term: q, prefs, revision, catalog, faves, stations, go } = useApp()
  const active = q.trim() !== ''
  const lib = (kind, view) =>
    useQuery(active ? 'catalog.list' : null, { kind, view, q, limit: 8 }, catalog.updated, 200)
  const music = lib('track', 'tracks'),
    artists = lib('track', 'artists'),
    albums = lib('track', 'albums'),
    books = lib('book', 'tracks')
  const eps = useQuery(active ? 'episodes' : null, { q, limit: 8 }, revision, 220),
    shows = useQuery('podcasts', {}, revision)
  const extra = unique([
    ...prefs.liked,
    ...prefs.lists.map(listMeta),
    ...sonosItems([...faves, ...stations]),
    ...(shows.data || []),
  ]).filter((i) => (i.title + ' ' + i.artist).toLowerCase().includes(q.toLowerCase()))
  return (
    <>
      <h1>Search</h1>
      <div className="tools">
        <button className="btn" onClick={() => go('Podcasts', { seed: q })}>
          <Podcast /> Search podcast directory
        </button>
        <button className="btn" onClick={() => go('Radio', { seed: q })}>
          <Radio /> Find stations
        </button>
      </div>
      {extra.length > 0 && (
        <Section title="Saved items">
          <Rows items={extra} />
        </Section>
      )}
      {[
        [music, 'Songs', 'tracks'],
        [artists, 'Artists', 'artists'],
        [albums, 'Albums', 'albums'],
        [books, 'Audiobooks', 'tracks'],
        [eps, 'Episodes'],
      ].map(([res, title, tab]) => {
        if (!res.data?.items?.length) return null
        return (
          <Section
            key={title}
            title={title}
            action={tab && res.data.total > 8 ? 'View all' : null}
            onClick={() => go(res === books ? 'Audiobooks' : 'Music', { tab, filter: q })}
          >
            <Rows items={res.data.items} />
          </Section>
        )
      })}
      <Loading query={music} />
      {!extra.length &&
        [music, artists, albums, books, eps].every((r) => !r.loading && !r.data?.total) && (
          <Empty
            title="Nothing found in your library"
            text="Try fewer words, or search a directory above."
            icon={Search}
          />
        )}
    </>
  )
}
export function View() {
  const { page, route } = useApp()
  switch (page) {
    case 'Music':
      return <Library />
    case 'Audiobooks':
      return <Library books />
    case 'Collection':
      return <Collection />
    case 'Playlists':
      return <Playlists />
    case 'Sonos':
      return <SonosLibrary only />
    case 'Sonos library':
      return <SonosLibrary />
    case 'Podcasts':
      return <Podcasts />
    case 'Show':
      return <Episodes show={route.item} />
    case 'Episode':
      return <Episode />
    case 'Radio':
      return <RadioPage />
    case 'Search':
      return <SearchResults />
    case 'Recently played':
    case 'Favourites':
      return <Recent />
    default:
      return <HomePage />
  }
}
