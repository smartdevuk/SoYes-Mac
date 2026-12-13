import { useUpdates } from './Updates'
import { VideoHub, openVideo } from './Video'
import VideoPage from './VideoPage'
import { Speakers, useListening, ListeningStatus } from './Listening'
import React, { useState, useEffect, useRef, useCallback } from 'react'
import { createRoot } from 'react-dom/client'
import {
  Home,
  Film,
  Heart,
  ListMusic,
  Radio,
  Music2,
  BookHeadphones,
  Podcast,
  History,
  Layers,
  SlidersHorizontal,
  Settings2,
  Search,
  ChevronLeft,
  ChevronRight,
  X,
  Plus,
  AudioLines,
  Play,
  Speaker,
  Monitor,
  Activity,
  LoaderCircle,
  Keyboard,
  ListPlus,
  Trash2,
  Folder,
  Star,
  RotateCcw,
} from 'lucide-react'
import {
  ctx,
  useApp,
  call,
  key,
  empty,
  blank,
  pc,
  isSpoken,
  safe,
  number,
  useQuery,
  Icon,
} from './shared'
import { local, monitor } from './local'
import { RoomRail, Player, GroupDialog, QueuePage } from './rooms'
import { View, LibrarySettings } from './views'
import Admin from './Admin'
import './theme.css'
import { connectFolders } from './desktop'

const base = {
  liked: [],
  lists: [],
  history: [],
  progress: {},
  counts: {},
  pins: [],
  presets: [],
  scenes: [],
  marks: [],
  direct: true,
  relay: false,
  ip: '',
  last: '',
  autoScan: true,
}
const pages = [
  ['Home', Home],
  ['Recently played', History],
  ['Favourites', Heart],
  ['Music', Music2],
  ['Video', Film],
  ['Podcasts', Podcast],
  ['Audiobooks', BookHeadphones],
  ['Radio', Radio],
  ['Playlists', ListMusic],
]
let writes = Promise.resolve()
function App({ loaded }) {
  const [prefs, setPref] = useState({ ...base, ...loaded }),
    live = useRef(prefs)
  const patch = useCallback((part) => {
    let v = { ...live.current, ...(typeof part === 'function' ? part(live.current) : part) }
    live.current = v
    setPref(v)
    writes = writes
      .then(() => call('save', v))
      .catch((e) => notify('Changes could not be saved. ' + e.message))
  }, [])
  const [toast, say] = useState(''),
    toastTimer = useRef()
  const notify = useCallback((msg) => {
    say(msg)
    clearTimeout(toastTimer.current)
    toastTimer.current = setTimeout(() => say(''), 5000)
  }, [])
  const [nav, setNav] = useState({ trail: [{ page: 'Home' }], n: 0 })
  const route = nav.trail[nav.n],
    { page } = route,
    center = useRef(),
    search = useRef()
  const [term, setTerm] = useState(''),
    [modal, show] = useState(null),
    [pop, popup] = useState(null)
  const [rooms, setRooms] = useState([]),
    [selected, select] = useState(''),
    [err, setErr] = useState(''),
    [finding, find] = useState(false)
  const [status, statusSet] = useState(empty),
    [queue, setQueue] = useState(blank),
    [localNow, pcSet] = useState(empty),
    [localQ, pcQ] = useState(blank)
  const [catalog, setCatalog] = useState({ roots: [] }),
    [revision, bump] = useState(0),
    [pending, busy] = useState('')
  const refresh = () => bump((n) => n + 1)
  const room = rooms.find((r) => r.id === selected)
  const sysRoom = room || rooms[0],
    group = rooms.filter((r) => r.coordinator === room?.coordinator)
  const speakerID = sysRoom?.id
  const usingPC = selected === pc
  const output = usingPC
    ? 'This Mac'
    : room
      ? room.name + (group.length > 1 ? ' + ' + (group.length - 1) : '')
      : 'Choose output'
  const now = usingPC ? localNow : status
  const currentQ = usingPC ? localQ : queue
  const faves = useQuery(
    speakerID ? 'browse' : null,
    { id: speakerID, object: 'FV:2', count: 500 },
    revision,
  )
  const favList = faves.data?.items || []
  const stations = useQuery(
    speakerID ? 'browse' : null,
    { id: speakerID, object: 'R:0/0', count: 500 },
    revision,
  )
  const screen = useRef()
  screen.current = { selected, room, rooms, nav, now, modal, pop }
  function go(page, options = {}) {
    popup(null)
    show(null)
    if (page !== 'Search') setTerm('')
    setNav((x) => {
      const trail = x.trail.slice(0, x.n + 1)
      trail[x.n].scroll = center.current?.scrollTop || 0
      trail.push({ page, ...options })
      return { trail: trail.slice(-50), n: Math.min(49, trail.length - 1) }
    })
  }
  function back(by = -1) {
    setNav((x) => {
      const n = x.n + by
      if (n < 0 || n >= x.trail.length) return x
      x.trail[x.n].scroll = center.current?.scrollTop || 0
      return { ...x, n }
    })
  }
  useEffect(() => {
    const t = setTimeout(() => {
      if (center.current) center.current.scrollTop = route.scroll || 0
    }, 70)
    setTerm(route.q || '')
    return () => clearTimeout(t)
  }, [route.page, nav.n])
  const ask = (title, detail = '', input = null, button = 'Continue') =>
    new Promise((resolve) => show({ type: 'ask', title, detail, input, button, resolve }))
  const confirmAction = (title, detail) => ask(title, detail)
  function close() {
    modal?.resolve?.(false)
    show(null)
    popup(null)
  }
  function choose(id) {
    if (screen.current.selected === id) return
    select(id)
    screen.current.selected = id
    patch({ last: id })
    statusSet(empty)
    setQueue(blank)
  }
  const syncRooms = (rs, preferred) => {
    setRooms(rs)
    setErr('')
    const id = preferred || screen.current.selected || live.current.last
    const next = id === pc || rs.some((r) => r.id === id) ? id : rs[0]?.id || pc
    if (next !== screen.current.selected) {
      select(next)
      screen.current.selected = next
      statusSet(empty)
      setQueue(blank)
    }
  }
  const discovering = useRef(false)
  async function discover(ip = live.current.ip, manual = true) {
    if (discovering.current) return
    discovering.current = true
    find(true)
    try {
      let rs
      try {
        rs = await call('discover', { ip })
      } catch (e) {
        if (!ip || manual) throw e
        rs = await call('discover')
      }
      syncRooms(rs)
      if (manual) {
        patch({ ip })
        notify('Found ' + rs.length + ' rooms')
      }
    } catch (e) {
      setErr(e.message)
      if (manual) notify(e.message)
      if (!screen.current.selected && live.current.last === pc) select(pc)
    } finally {
      discovering.current = false
      find(false)
    }
  }
  const lastSeen = useRef(''),
    playerSeq = useRef(0),
    polls = useRef(false)
  async function poll(force = false) {
    const id = screen.current.selected
    if (!id || id === pc || (!force && polls.current)) return
    const seq = ++playerSeq.current
    polls.current = true
    try {
      const n = await call('status', { id })
      if (screen.current.selected !== id || playerSeq.current !== seq) return
      statusSet({ ...empty, ...n, item: n.item || {} })
      setErr('')
      const sig = id + ' ' + n.index + ' ' + n.total + ' ' + n.uri
      if (force || lastSeen.current !== sig || Date.now() - lastQueue.current > 10000) {
        lastQueue.current = Date.now()
        const offset = Math.max(0, (n.index || 1) - 1)
        try {
          let q = await call('queue', { id, offset, count: 14 })
          if (screen.current.selected === id && seq === playerSeq.current) {
            setQueue({ ...q, items: q.items || [], offset })
            lastSeen.current = sig
          }
        } catch (e) {
          if (screen.current.selected === id) setQueue({ ...blank, error: e.message })
        }
      }
    } catch (e) {
      if (screen.current.selected === id) setErr(e.message)
    } finally {
      if (seq === playerSeq.current) polls.current = false
    }
  }
  const lastQueue = useRef(0)
  const updating = useRef(false)
  async function reload() {
    if (updating.current || discovering.current || !screen.current.rooms.length) return
    updating.current = true
    try {
      syncRooms(await call('rooms'))
    } catch (e) {
      setErr(e.message)
    } finally {
      updating.current = false
    }
  }
  async function getCatalog() {
    const value = await call('catalog.status')
    setCatalog(value)
    return value
  }
  function remember(i, count = true) {
    if (!i?.title) return
    patch((p) => {
      const counts = { ...p.counts }
      if (count && i.id?.startsWith('local_') && i.kind === 'track')
        counts[i.id] = (counts[i.id] || 0) + 1
      return { history: [i, ...p.history.filter((x) => key(x) !== key(i))].slice(0, 150), counts }
    })
  }
  useEffect(() => {
    const onErr = (e) => notify(e.detail)
    window.addEventListener('notice', onErr)
    const un = monitor(
      (s, q) => {
        pcSet(s)
        pcQ(q)
      },
      (i) => remember(i),
    )
    discover(live.current.ip, false)
    safe(async () => {
      const c = await getCatalog()
      if (c.roots?.length && live.current.autoScan && !c.scanning) {
        await call('catalog.scan', { roots: await connectFolders(c.roots, true) })
        await getCatalog()
      }
    })()
    const r = setInterval(reload, 8000),
      retry = setInterval(() => {
        if (!screen.current.rooms.length) discover(live.current.ip, false)
      }, 45000)
    const a = setInterval(() => poll(), 2200)
    return () => {
      clearInterval(a)
      clearInterval(r)
      clearInterval(retry)
      un()
      window.removeEventListener('notice', onErr)
    }
  }, [])
  useEffect(() => {
    if (!catalog.scanning) return
    const t = setInterval(safe(getCatalog), 1600)
    return () => clearInterval(t)
  }, [catalog.scanning])
  useEffect(() => {
    poll(true)
  }, [selected, room?.coordinator])
  const tracked = useRef('')
  useEffect(() => {
    const i = now.item,
      k = key(i)
    if (!k || now.state !== 'PLAYING' || usingPC || !i.title || (!i.uri && !i.id?.startsWith('local_')))
      return
    if (i.uri?.includes('/soyes-sync/')) return
    if (tracked.current !== k) {
      tracked.current = k
      remember(i)
    }
  }, [key(now.item), now.state, usingPC])
  useEffect(() => {
    const i = now.item,
      k = key(i),
      s = now.position
    if (!k || !isSpoken(i) || s < 2) return
    const val = now.duration && now.duration - s < 8 ? 0 : Math.floor(s)
    if (live.current.progress[k] === val) return
    patch((p) => ({ progress: { ...p.progress, [k]: val } }))
  }, [Math.floor(now.position / 5), now.state, key(now.item)])
  const send = async (action, body = {}) => {
    let id = body.id || selected
    if (id === pc) return local(action, body)
    if (!id) {
      show({ type: 'group' })
      throw Error('Select a room or this Mac first.')
    }
    const data = await call(action, { id, ...body })
    if (['join', 'leave', 'move'].includes(action)) {
      syncRooms(data, action === 'move' ? body.target : undefined)
      if (action === 'move') patch({ last: body.target })
    }
    if (['volume', 'mute'].includes(action)) await reload()
    poll(true)
    return data
  }
  const cmd = safe(send)
  useEffect(() => {
    function control({ detail: action }) {
      if (modal || pop) return
      if (action === 'settings') return go('Settings')
      if (action === 'rooms') return show({ type: 'group' })
      if (action === 'queue') return go('Queue')
      if (action === 'help') return show({ type: 'help' })
      if (action === 'toggle') return cmd(now.state === 'PLAYING' ? 'pause' : 'play')
      if (['next', 'previous', 'stop'].includes(action)) cmd(action)
    }
    window.addEventListener('soyes-control', control)
    return () => window.removeEventListener('soyes-control', control)
  })
  function open(i) {
    if (i.podcastHint && !i.uri) {
      go('Podcasts', { seed: i.feedUrl || i.title })
      return
    }
    if (i.kind === 'episode') go('Episode', { item: i })
    else if (i.kind === 'podcast') go('Show', { item: i })
    else if (i.container && i.kind !== 'mix') go(i.sonos ? 'Sonos' : 'Collection', { item: i })
    else play(i)
  }
  function isLiked(i) {
    return prefs.liked.some((x) => key(x) === key(i))
  }
  function toggle(i) {
    const was = isLiked(i)
    patch({ liked: was ? prefs.liked.filter((x) => key(x) !== key(i)) : [i, ...prefs.liked] })
    notify(was ? 'Removed from favourites' : 'Saved to favourites')
  }
  const play = safe(async (i, options = {}) => {
    if (i.podcastHint && !i.uri) {
      go('Podcasts', { seed: i.feedUrl || i.title })
      return
    }
    if (!selected) {
      show({ type: 'group' })
      return
    }
    if (pending) {
      notify('Wait for the current queue change to finish.')
      return
    }
    busy('Preparing ' + i.title)
    try {
      let items = options.items || [i]
      if (!options.items && i.container) {
        if (i.list) items = prefs.lists.find((l) => l.id === i.id)?.items || []
        else if (i.sonos && (!i.uri || options.shuffle))
          items = (await call('browse', { id: speakerID, object: i.id, count: 500 })).items
        else if (i.kind === 'podcast') {
          open(i)
          return
        } else if (!i.sonos) {
          const result = await call('catalog.list', {
            kind: i.source || 'track',
            parent: i.id,
            limit: i.kind === 'mix' ? 24 : 1000,
            shuffle: !!options.shuffle,
          })
          items = result.items
          if (i.kind !== 'mix' && result.total > items.length)
            notify('Starting the first 1,000 tracks. Open the collection to select a different page.')
        }
      }
      if (!items?.length) {
        notify('No playable tracks found.')
        return
      }
      if (options.shuffle && (i.list || options.items || i.sonos)) items = shuffled(items)
      if (items.length > 1000) {
        items = items.slice(0, 1000)
        notify('Starting the first 1,000 tracks.')
      }
      const first = items[0]
      const seconds = options.seconds ?? (isSpoken(first) ? prefs.progress[key(first)] || 0 : 0)
      await send(options.append ? 'append' : 'start', {
        items,
        seconds,
        next: options.next,
        direct: prefs.direct,
        relay: options.relay ?? prefs.relay,
      })
      if (options.append) notify('Added to ' + output)
      else {
        if (!usingPC) {
          if (tracked.current !== key(first)) remember(first)
          tracked.current = key(first)
        }
        if (i.container) remember(i, false)
      }
      refresh()
    } finally {
      busy('')
    }
  })
  function shuffled(input) {
    let a = [...input]
    for (let j = a.length - 1; j > 0; j--) {
      let k = Math.floor(Math.random() * (j + 1))
      ;[a[j], a[k]] = [a[k], a[j]]
    }
    return a
  }
  async function newList(items = []) {
    const name = await ask('New playlist', 'Stored on this computer.', '', 'Create')
    if (!name) return
    const l = {
      id: crypto.randomUUID(),
      title: name,
      kind: 'playlist',
      list: true,
      container: true,
      items,
    }
    patch((p) => ({ lists: [l, ...p.lists] }))
    notify('Created ' + name)
    return l
  }
  function menu(e, i, extra = []) {
    e?.preventDefault()
    const opts = [],
      add = (label, I, fn) => opts.push([label, I, fn])
    if (i.podcastHint || (i.sonos && !i.uri))
      add('Find episodes', Podcast, () => go('Podcasts', { seed: i.feedUrl || i.title }))
    if (i.kind !== 'mix' && (i.container || i.kind === 'episode'))
      add(i.kind === 'episode' ? 'Episode details' : 'Open', Folder, () => open(i))
    if (i.kind !== 'podcast' && (!i.sonos || i.uri || i.container)) {
      add('Play now', Play, () => play(i))
      if (i.container && i.kind !== 'mix')
        add('Shuffle play', AudioLines, () => play(i, { shuffle: true }))
      if (!['episode', 'radio', 'favorite'].includes(i.kind) || usingPC) {
        add('Play next', ListPlus, () => play(i, { append: true, next: true }))
        add('Add to queue', ListMusic, () => play(i, { append: true }))
      }
      if (isSpoken(i)) add('Play from start', RotateCcw, () => play(i, { seconds: 0 }))
      if (i.kind === 'episode' && !usingPC)
        add(prefs.relay ? 'Play direct' : 'Play via this Mac', Monitor, () =>
          play(i, { relay: !prefs.relay }),
        )
    }
    if (!i.container) add('Add to playlist', Plus, () => show({ type: 'add', item: i }))
    add(isLiked(i) ? 'Remove from favourites' : 'Save to favourites', Heart, () => toggle(i))
    if (
      !i.container &&
      i.uri &&
      speakerID &&
      !i.id?.startsWith('FV:') &&
      !i.id?.startsWith('local_') &&
      i.kind !== 'episode'
    ) {
      add('Add to Sonos favourites', Star, async () => {
        await call('favoriteAdd', { id: speakerID, item: i })
        refresh()
        notify('Saved on Sonos')
      })
    }
    if (i.id?.startsWith('FV:') && speakerID)
      add('Remove from Sonos', Trash2, async () => {
        if (await ask('Remove from Sonos?', i.title)) {
          await call('favoriteRemove', { id: speakerID, object: i.id })
          refresh()
        }
      })
    popup({
      x: e?.clientX || innerWidth / 2,
      y: e?.clientY || innerHeight / 2,
      opts: [...opts, ...extra],
    })
  }
  function hotkeys(e) {
    if (document.querySelector('dialog.videoSync[open]')) return
    const input = ['INPUT', 'TEXTAREA', 'SELECT'].includes(e.target.tagName)
    if (e.key === 'Escape') {
      if (pop) popup(null)
      else if (modal) close()
      else if (page === 'Search') {
        back()
        search.current.blur()
      } else if (input) e.target.blur()
      return
    }
    if (modal || pop) return
    if (((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') || (!input && e.key === '/')) {
      e.preventDefault()
      search.current.focus()
      search.current.select()
      return
    }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'o') {
      e.preventDefault()
      if (!e.repeat) openVideo()
      return
    }
    if (input || e.ctrlKey || e.metaKey) return
    const k = e.key.toLowerCase()
    if (e.altKey && k === 'arrowleft') {
      e.preventDefault()
      back()
      return
    }
    if ((k === ' ' && e.target.tagName !== 'BUTTON') || e.code === 'MediaPlayPause') {
      e.preventDefault()
      cmd(now.state === 'PLAYING' ? 'pause' : 'play')
    }
    if (e.code === 'MediaTrackNext') cmd('next')
    if (e.code === 'MediaTrackPrevious') cmd('previous')
    if (e.code === 'MediaStop') cmd('stop')
    if (k === 'v' && !e.repeat && !e.altKey && room && !usingPC) listening.hush()
    if (k === 'g') show({ type: 'group' })
    if (k === 'q') go('Queue')
    if (k === 'm') cmd('mute', { group: group.length > 1, value: !now.mute })
    if (k === '?' || k === 'h') show({ type: 'help' })
    if (k === 'arrowright' || k === 'arrowleft') {
      e.preventDefault()
      const f = k === 'arrowright'
      if (e.shiftKey) cmd(f ? 'next' : 'previous')
      else if (now.duration)
        cmd('seek', { seconds: Math.max(0, Math.min(now.duration - 1, now.position + (f ? 15 : -15))) })
    }
  }
  useEffect(() => {
    window.addEventListener('keydown', hotkeys)
    return () => window.removeEventListener('keydown', hotkeys)
  })
  const listening = useListening({ prefs, ask, notify, choose, reload, poll, group, room, pending })
  const updates = useUpdates(prefs, patch)
  const data = {
    updates,
    listening,
    go,
    back,
    route,
    page,
    prefs,
    patch,
    notify,
    confirmAction,
    ask,
    show,
    close,
    popup,
    play,
    menu,
    open,
    toggle,
    isLiked,
    rooms,
    room,
    group,
    selected,
    choose,
    speakerID,
    sysRoom,
    output,
    now,
    q: currentQ,
    usingPC,
    err,
    finding,
    discover,
    cmd,
    send,
    poll,
    reload,
    refresh,
    revision,
    catalog,
    getCatalog,
    stations: stations.data?.items || [],
    faves: favList,
    newList,
    term,
    search,
    center,
    pending,
  }
  const navItem = ([name, I]) => (
    <button key={name} className={page === name ? 'selected' : ''} onClick={() => go(name)} title={name}>
      <I />
      <span>{name}</span>
      {name === 'Settings' && updates.available && (
        <i className="updateMarker" role="img" aria-label="Update available" title="Update available" />
      )}
    </button>
  )
  const collectionName = route.item?.title
  return (
    <ctx.Provider value={data}>
      <div className="app">
        <aside className="nav">
          <div className="logo">
            <img src="/logo.svg" alt="" />
            <strong>
              So<span>Yes</span>
            </strong>
          </div>
          <nav>
            {pages.slice(0, 3).map(navItem)}
            <div className="eyebrow">Library</div>
            {pages.slice(3).map(navItem)}
            <div className="eyebrow">Sonos</div>
            {[
              ['Speakers', Speaker],
              ['Sonos library', Layers],
              ['System', SlidersHorizontal],
            ].map(navItem)}
          </nav>
          <div className="space" />
          <div className="bottomNav">
            <button className="stats" onClick={() => go('Settings')} title="Library settings">
              <Activity />
              <span>
                <b>{catalog.scanning ? 'Indexing…' : number(catalog.tracks) + ' tracks'}</b>
                <small>
                  {catalog.scanning
                    ? number(catalog.progress) + ' found'
                    : catalog.roots?.length
                      ? 'Local index'
                      : 'Connect library'}
                </small>
              </span>
            </button>
            {navItem(['Settings', Settings2])}
          </div>
        </aside>
        <header>
          <div className="line arrows">
            <Icon title="Back" disabled={!nav.n} onClick={() => back()}>
              <ChevronLeft />
            </Icon>
            <Icon title="Forward" disabled={nav.n === nav.trail.length - 1} onClick={() => back(1)}>
              <ChevronRight />
            </Icon>
          </div>
          <label className="finder">
            <Search />
            <input
              aria-label="Search everything"
              ref={search}
              value={term}
              placeholder="Search music, podcasts, books and radio"
              onChange={(e) => {
                const v = e.target.value
                setTerm(v)
                if (page !== 'Search' && v) go('Search', { q: v })
                else if (page === 'Search') {
                  route.q = v
                  if (!v) back()
                }
              }}
            />
            {term ? (
              <Icon
                title="Clear search"
                onClick={() => {
                  setTerm('')
                  if (page === 'Search') back()
                }}
              >
                <X />
              </Icon>
            ) : (
              <kbd>⌘ K</kbd>
            )}
          </label>
          <span className="space" />
          {listening.sharing > 0 || (listening.previous && page !== 'Speakers') ? (
            <ListeningStatus />
          ) : (
            <button className="net" onClick={() => go('Speakers')} title={err || 'Speaker connection'}>
              <i className={rooms.length && !err ? 'online' : ''} />
              {err ? 'Offline' : rooms.length ? 'Sonos connected' : finding ? 'Searching…' : 'No rooms'}
            </button>
          )}
          <Icon title="Keyboard shortcuts" onClick={() => show({ type: 'help' })}>
            <Keyboard />
          </Icon>
          <button className="output" onClick={() => show({ type: 'group' })}>
            {usingPC ? <Monitor /> : <Speaker />}
            <b>{output}</b>
            <ChevronRight />
          </button>
        </header>
        <main ref={center}>
          <div className="pageBody" key={nav.n + '_' + page + (page === 'Queue' ? selected : '')}>
            {!['Home', 'Search', 'Video'].includes(page) && (
              <div className="line pagetitle">
                {route.item && (
                  <Icon title="Go back" onClick={() => back()}>
                    <ChevronLeft />
                  </Icon>
                )}
                <h1>{collectionName || page}</h1>
              </div>
            )}
            {page === 'System' ? (
              <Admin
                rooms={rooms}
                room={room || null}
                call={call}
                reload={reload}
                notify={notify}
                confirmAction={confirmAction}
                faves={favList}
              />
            ) : page === 'Queue' ? (
              <QueuePage />
            ) : page === 'Settings' ? (
              <LibrarySettings />
            ) : page === 'Video' ? (
              <VideoPage />
            ) : page === 'Speakers' ? (
              <Speakers />
            ) : (
              <View />
            )}
          </div>
        </main>
        <VideoHub />
        <RoomRail />
        <Player />
        {modal && <Modal key={modal.type + ':' + modal.title} m={modal} />}
        {pop && (
          <div className="shade menuShade" onPointerDown={() => popup(null)}>
            <div
              className="popover"
              onPointerDown={(e) => e.stopPropagation()}
              style={{
                left: Math.max(10, Math.min(innerWidth - 260, pop.x)),
                top: Math.max(10, Math.min(innerHeight - 52 - pop.opts.length * 39, pop.y)),
              }}
            >
              {pop.opts.map(([label, I, f], i) => (
                <button
                  key={i}
                  onClick={safe(() => {
                    popup(null)
                    return f()
                  })}
                >
                  <I />
                  {label}
                </button>
              ))}
            </div>
          </div>
        )}
        {(toast || pending) && (
          <button className="toast" role="status" onClick={() => say('')}>
            {toast || (
              <>
                <LoaderCircle className="spin" />
                {pending}
              </>
            )}
          </button>
        )}
      </div>
    </ctx.Provider>
  )
}
function Modal({ m }) {
  const { close, prefs, patch, notify, newList } = useApp()
  const [v, set] = useState(m.input || '')
  const title =
    m.title || { group: 'Listening rooms', add: 'Add to playlist', help: 'Keyboard shortcuts' }[m.type]
  return (
    <div
      className="shade"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) close()
      }}
    >
      <div className={'dialog ' + m.type} role="dialog" aria-modal="true" aria-label={title}>
        <div className="line heading">
          <h2>{title}</h2>
          <span className="space" />
          <Icon title="Close" onClick={close}>
            <X />
          </Icon>
        </div>
        {m.type === 'group' ? (
          <GroupDialog />
        ) : m.type === 'ask' ? (
          <form
            onSubmit={(e) => {
              e.preventDefault()
              m.resolve(m.input === null ? true : v.trim())
              close()
            }}
          >
            <p className="muted">{m.detail}</p>
            {m.input !== null && (
              <input
                autoFocus
                aria-label={m.title}
                value={v}
                onChange={(e) => set(e.target.value)}
                maxLength={5000}
              />
            )}
            <div className="actions">
              <button type="button" className="btn" onClick={close}>
                Cancel
              </button>
              <button className="btn primary" disabled={m.input !== null && !v.trim()}>
                {m.button}
              </button>
            </div>
          </form>
        ) : m.type === 'add' ? (
          <>
            <p className="muted">{m.item.title}</p>
            <button className="btn primary" onClick={() => newList([m.item])}>
              <Plus /> New playlist
            </button>
            {prefs.lists.map((l) => (
              <button
                className="pick"
                key={l.id}
                onClick={() => {
                  patch({
                    lists: prefs.lists.map((x) =>
                      x.id === l.id ? { ...x, items: [...x.items, m.item] } : x,
                    ),
                  })
                  close()
                  notify('Added to ' + l.title)
                }}
              >
                <ListMusic />
                {l.title}
              </button>
            ))}
          </>
        ) : (
          [
            ['⌘ K', 'Search everything'],
            ['⌘ O', 'Open a video'],
            ['Space', 'Play or pause'],
            ['← / →', 'Skip 15 seconds'],
            ['Shift ← / →', 'Previous or next track'],
            ['G', 'Group and move'],
            ['V', 'Quiet or restore this group'],
            ['M', 'Mute output'],
            ['Q', 'Open full queue'],
            ['Alt ←', 'Go back'],
            ['Esc', 'Dismiss'],
            ['?', 'Show shortcuts'],
          ].map(([k, t]) => (
            <div className="pick" key={k}>
              {t}
              <span className="space" />
              <kbd>{k}</kbd>
            </div>
          ))
        )}
      </div>
    </div>
  )
}
const root = createRoot(document.getElementById('root'))
call('load')
  .then((p) => root.render(<App loaded={p} />))
  .catch((e) => root.render(<div style={{ padding: 40 }}>{e.message}</div>))
