import React, { useEffect, useRef, useState } from 'react'
import {
  Moon,
  Sun,
  Sparkles,
  Plus,
  Check,
  Trash2,
  Pencil,
  Users,
  Volume1,
  RotateCcw,
  Play,
  Pause,
  Speaker,
  X,
  Headphones,
} from 'lucide-react'
import { useApp, useQuery, safe, call, Icon, Art } from './shared'
import { recall, hushPlan } from './listening.mjs'
import Together from './Together'
import { GroupDialog } from './rooms'
import './Listening.css'

export function useListening({ prefs, ask, notify, choose, reload, poll, group, room, pending }) {
  const [working, work] = useState(false),
    busy = useRef(false)
  const [quiet, save] = useState({})
  const [sharing, setSharing] = useState(0)
  useEffect(() => {
    // The listener lives in the controller and may survive a web view reload.
    let alive = true
    call('party.status')
      .then((s) => {
        if (alive && s?.expires) setSharing(s.expires)
      })
      .catch(() => {})
    return () => {
      alive = false
    }
  }, [])
  useEffect(() => {
    if (!sharing) return
    const timer = setTimeout(() => setSharing(0), Math.max(0, sharing - Date.now()))
    return () => clearTimeout(timer)
  }, [sharing])
  const leader = room?.coordinator
  const previous = quiet[leader]
  async function perform(action) {
    if (busy.current || pending) return notify('Finish the current change first.')
    busy.current = true
    work(true)
    try {
      await action()
    } catch (e) {
      notify(e.message + ' Check your rooms before retrying.')
    } finally {
      await reload()
      poll(true)
      busy.current = false
      work(false)
    }
  }
  const hush = () =>
    perform(async () => {
      const rooms = (await call('rooms')).filter((r) => r.coordinator === leader)
      if (!rooms.length || !rooms.some((r) => r.id === room.id)) throw Error('Your group has changed.')
      let moves = hushPlan(rooms, previous)
      const saved = []
      if (previous && moves.some((m) => m.from > 40)) {
        if (
          !(await ask(
            'Restore louder rooms?',
            moves.map((m) => rooms.find((r) => r.id === m.id).name + ' ' + m.from + '%').join(' · '),
          ))
        )
          return
        // Someone may have touched a speaker while confirmation was open.
        moves = hushPlan(await call('rooms'), moves)
      }
      try {
        for (const m of moves) {
          await call('volume', { id: m.id, value: previous ? m.from : m.to })
          saved.push(m)
        }
      } finally {
        const remaining = previous
          ? previous.filter((m) => moves.includes(m) && !saved.includes(m))
          : saved
        save((last) => ({ ...last, [leader]: remaining.length ? remaining : null }))
      }
      notify(
        previous
          ? moves.length < previous.length
            ? 'Restored unchanged rooms only.'
            : 'Original volumes restored.'
          : moves.length
            ? 'Turned down for conversation. Press V to restore.'
            : 'No audible rooms to turn down.',
      )
    })
  const run = (scene) =>
    perform(async () => {
      let items
      const src = scene.source
      if (src) {
        if (src.type === 'mix')
          items = (await call('catalog.list', { kind: 'track', parent: src.id, limit: 24 })).items
        else if (src.type === 'playlist') items = prefs.lists.find((l) => l.id === src.id)?.items
        else if (src.type === 'radio')
          items = prefs.liked.filter((i) => i.kind === 'radio' && i.uri === src.id).slice(0, 1)
        if (!items?.length || items.length > 1000)
          throw Error('Choose an available source with 1–1,000 items.')
        const ids = items.filter((i) => i.id?.startsWith('local_')).map((i) => i.id)
        if (ids.length && (await call('catalog.get', { ids })).length !== ids.length)
          throw Error('Music has left the index.')
      }
      if (await recall(scene, call, ask, items, prefs.direct, choose)) notify(scene.title + ' applied.')
    })
  return { working, hush, previous, run, sharing, setSharing }
}

export function ListeningStatus() {
  const { listening, go, page } = useApp()
  return (
    <div className="line listeningStatus">
      {listening.sharing > 0 && (
        <button
          className="see"
          title="Manage sharing"
          onClick={() => go('Speakers', { section: 'Listen together' })}
        >
          <Users />
          Sharing
        </button>
      )}
      {listening.previous && page !== 'Speakers' && (
        <button
          className="see"
          title="Restore unchanged volumes (V)"
          onClick={listening.hush}
          disabled={listening.working}
        >
          <RotateCcw />
          Restore
        </button>
      )}
    </div>
  )
}

export function QuietButton() {
  const {
    room,
    listening: { working, hush, previous },
  } = useApp()
  if (!room) return null
  return (
    <button
      disabled={working}
      className="see"
      title={
        previous
          ? 'Restore unchanged volumes (V)'
          : 'Lower this group to one third for a conversation (V)'
      }
      onClick={hush}
    >
      {previous ? (
        <>
          <RotateCcw />
          Restore volume
        </>
      ) : (
        <>
          <Volume1 />
          Quiet for a moment
        </>
      )}
    </button>
  )
}

function Household() {
  const { rooms, now, room, choose, ask, notify, reload, poll } = useApp()
  const leads = rooms.filter((r) => r.coordinator === r.id)
  const key = leads.map((r) => r.id).join('|')
  const [status, set] = useState({})
  useEffect(() => {
    let alive = true
    let t
    async function refresh() {
      const result = {}
      const ids = leads.map((l) => l.id).filter((id) => id !== room?.coordinator)
      for (let i = 0; i < ids.length && alive; i += 3)
        await Promise.all(
          ids.slice(i, i + 3).map(async (id) => {
            try {
              result[id] = await call('status', { id })
            } catch {
              result[id] = null
            }
          }),
        )
      if (alive) {
        set(result)
        t = setTimeout(refresh, 7000)
      }
    }
    refresh()
    return () => {
      alive = false
      clearTimeout(t)
    }
  }, [key, room?.coordinator])
  const states = { ...status, ...(room ? { [room.coordinator]: now } : {}) }
  const on = leads.filter((r) => states[r.id]?.state === 'PLAYING')
  const pause = safe(async () => {
    if (
      !(await ask(
        'Pause all playing groups?',
        on.map((r) => r.name).join(' · ') + '. Live streams may stop.',
      ))
    )
      return
    const current = await call('rooms')
    const signature = (rs, id) =>
      rs
        .filter((r) => r.coordinator === id)
        .map((r) => r.id)
        .sort()
        .join('|')
    const result = await Promise.allSettled(
      on.map(async (r) => {
        if (signature(rooms, r.id) !== signature(current, r.id)) throw Error('Group changed')
        const actual = await call('status', { id: r.id })
        if (actual.uri !== states[r.id].uri || actual.state !== 'PLAYING') throw Error('Source changed')
        await call('pause', { id: r.id })
        const next = await call('status', { id: r.id })
        set((prev) => ({ ...prev, [r.id]: next }))
      }),
    )
    notify(
      result.some((r) => r.status === 'rejected')
        ? 'Some groups did not pause.'
        : 'Paused the playing groups.',
    )
    reload()
    poll(true)
  })
  if (leads.length < 2) return null
  return (
    <div className="household">
      <div className="line">
        <h2>Around the house</h2>
        <span className="space" />
        <button className="see" disabled={!on.length} onClick={pause}>
          <Pause />
          Pause all
        </button>
      </div>
      <div className="groupCards">
        {leads.map((r) => {
          const s = states[r.id],
            name = rooms
              .filter((x) => x.coordinator === r.id)
              .map((x) => x.name)
              .join(' + ')
          const playing = s?.state === 'PLAYING'
          return (
            <div key={r.id} className={'line groupCard ' + (room?.coordinator === r.id ? 'chosen' : '')}>
              <button className="miniTrack" onClick={() => choose(r.id)} title={'Control ' + name}>
                <Art item={s?.item || {}} size={42} />
                <span className="flexName">
                  <b>{name}</b>
                  <small>
                    {s === null ? 'Unavailable' : !s ? 'Checking…' : s.item?.title || 'Nothing playing'}
                  </small>
                </span>
              </button>
              <Icon
                disabled={!s}
                title={(playing ? 'Pause ' : 'Play ') + name}
                onClick={safe(async () => {
                  const op = playing ? 'pause' : 'play'
                  await call(op, { id: r.id })
                  const next = await call('status', { id: r.id })
                  set((prev) => ({ ...prev, [r.id]: next }))
                  if (room?.coordinator === r.id) poll(true)
                })}
              >
                {playing ? <Pause /> : <Play />}
              </Icon>
            </div>
          )
        })}
      </div>
    </div>
  )
}

function SceneForm({ existing, done }) {
  const { group, room, prefs, catalog, patch, notify } = useApp()
  const [name, title] = useState(existing?.title || ''),
    [levels, adjust] = useState(
      existing?.rooms || group.map(({ name, id, volume }) => ({ id, name, volume })),
    )
  const [minutes, time] = useState(existing?.minutes || 0),
    [tone, eq] = useState(existing?.tone || null),
    [src, source] = useState(existing?.source || null)
  const mixes = useQuery('catalog.list', { view: 'mixes' }, catalog.updated)
  const choices = [
    ...(mixes.data?.items || []).map((i) => ({ type: 'mix', id: i.id, title: i.title })),
    ...prefs.lists
      .filter((i) => i.items?.length && i.items.length <= 1000)
      .map((i) => ({ type: 'playlist', id: i.id, title: i.title })),
    ...prefs.liked
      .filter((i) => i.kind === 'radio' && i.uri)
      .map((i) => ({ type: 'radio', id: i.uri, title: i.title })),
  ]
  function save(e) {
    e.preventDefault()
    const scene = {
      title: name.trim(),
      leader: existing?.leader || room.coordinator,
      rooms: levels,
      minutes,
      tone,
      source: src,
    }
    if (
      !scene.title ||
      prefs.scenes.some((s) => s !== existing && s.title.toLowerCase() === scene.title.toLowerCase())
    )
      return notify('Give this scene a unique name.')
    const scenes = existing
      ? prefs.scenes.map((s) => (s === existing ? scene : s))
      : [...prefs.scenes, scene]
    patch({ scenes })
    done()
    notify('Saved to this computer.')
  }
  const chosen = src ? choices.findIndex((s) => s.id === src.id && s.type === src.type) : -1
  return (
    <form className="sceneForm" onSubmit={save}>
      <div className="line">
        <h2>{existing ? 'Edit scene' : 'New scene'}</h2>
        <span className="space" />
        <Icon title="Cancel scene" type="button" onClick={done}>
          <X />
        </Icon>
      </div>
      <label className="roomSetting">
        <span>Scene name</span>
        <input
          autoFocus
          required
          maxLength={38}
          placeholder="Sunday breakfast"
          value={name}
          onChange={(e) => title(e.target.value)}
        />
      </label>
      <p className="localNote">
        Start with your current group. Set a level for each room. Muted speakers stay muted.
      </p>
      {levels.map((r, i) => (
        <div className="line sceneLevel" key={r.id}>
          <Speaker />
          <b>{r.name}</b>
          <input
            aria-label={r.name + ' scene volume'}
            type="range"
            min="0"
            max="100"
            value={r.volume}
            onChange={(e) =>
              adjust(levels.map((l, n) => (i === n ? { ...l, volume: +e.target.value } : l)))
            }
          />
          <span>{r.volume}%</span>
        </div>
      ))}
      <label className="roomSetting">
        <span>Music</span>
        <select value={chosen} onChange={(e) => source(choices[+e.target.value] || null)}>
          <option value={-1}>Keep current source</option>
          {choices.map((s, i) => (
            <option key={i} value={i}>
              {s.title} · {s.type}
            </option>
          ))}
        </select>
      </label>
      {src && chosen === -1 && (
        <p role="alert">
          Choose an available source.{' '}
          <button className="see" type="button" onClick={() => source(null)}>
            Clear source
          </button>
        </p>
      )}
      <label className="roomSetting">
        <span>Sleep timer</span>
        <select value={minutes} onChange={(e) => time(+e.target.value)}>
          {[0, 10, 15, 20, 30, 45, 60, 90, 120].map((n) => (
            <option key={n} value={n}>
              {n ? n + ' minutes' : 'Leave unchanged'}
            </option>
          ))}
        </select>
      </label>
      <label className="roomSetting">
        <span>Bass and treble for these rooms</span>
        <input
          type="checkbox"
          checked={!!tone}
          onChange={(e) => eq(e.target.checked ? { bass: 0, treble: 0 } : null)}
        />
      </label>
      {tone &&
        ['bass', 'treble'].map((k) => (
          <label className="line sceneLevel" key={k}>
            <b>{k}</b>
            <input
              type="range"
              min="-10"
              max="10"
              value={tone[k]}
              onChange={(e) => eq({ ...tone, [k]: +e.target.value })}
            />
            <span>{tone[k]}</span>
          </label>
        ))}
      <div className="actions line">
        <button className="btn" type="button" onClick={done}>
          Cancel
        </button>
        <button className="btn primary" type="submit" disabled={!name.trim() || (!!src && chosen < 0)}>
          <Check />
          Save scene
        </button>
      </div>
    </form>
  )
}

export function Scenes({ compact = false }) {
  const {
    prefs,
    patch,
    room,
    group,
    go,
    ask,
    listening: { working, run },
  } = useApp()
  const [editing, edit] = useState(false)
  if (compact && !prefs.scenes.length) return null
  if (editing) return <SceneForm existing={editing === true ? null : editing} done={() => edit(false)} />
  return (
    <div className={'sceneSection ' + (compact ? 'sceneCompact' : '')}>
      <div className="line">
        <h2>Scenes</h2>
        <span className="space" />
        {compact ? (
          <button className="see" onClick={() => go('Speakers', { section: 'Scenes' })}>
            Manage
          </button>
        ) : (
          <button
            className="btn primary"
            disabled={!room || group.some((r) => r.volume < 0 || !r.online)}
            onClick={() => edit(true)}
          >
            <Plus />
            Save this group
          </button>
        )}
      </div>
      {!compact && (
        <p className="localNote">
          {room
            ? 'Save room levels, music, EQ and a sleep timer together. SoYes checks before raising volume or changing groups.'
            : 'Select a connected room first.'}
        </p>
      )}
      <div className="groupCards">
        {prefs.scenes.slice(0, compact ? 4 : undefined).map((s, i) => (
          <div className="line scene" key={s.title}>
            <button
              className="miniTrack"
              onClick={() => run(s)}
              disabled={working}
              title={'Run ' + s.title}
            >
              <span className="sceneIcon">
                {s.minutes ? <Moon /> : s.source ? <Headphones /> : <Sun />}
              </span>
              <span className="flexName">
                <b>{s.title}</b>
                <small>{s.rooms.map((r) => r.name + ' ' + r.volume + '%').join(' · ')}</small>
                {s.source || s.minutes || s.tone ? (
                  <small>
                    {[s.source?.title, s.minutes ? s.minutes + ' min' : '', s.tone ? 'EQ' : '']
                      .filter(Boolean)
                      .join(' · ')}
                  </small>
                ) : null}
              </span>
            </button>
            {!compact && (
              <>
                <Icon title={'Edit ' + s.title} onClick={() => edit(s)}>
                  <Pencil />
                </Icon>
                <Icon
                  title={'Delete ' + s.title}
                  onClick={safe(async () => {
                    if (
                      await ask(
                        'Delete ' + s.title + '?',
                        'Your music and speakers will stay as they are.',
                        null,
                        'Delete',
                      )
                    )
                      patch({ scenes: prefs.scenes.filter((x) => x !== s) })
                  })}
                >
                  <Trash2 />
                </Icon>
              </>
            )}
          </div>
        ))}
      </div>
    </div>
  )
}

export function Speakers() {
  const { route } = useApp()
  const [section, select] = useState(route.section || 'Rooms')
  return (
    <>
      <div className="soTabs speakerTabs">
        {[
          ['Rooms', Speaker],
          ['Scenes', Sparkles],
          ['Listen together', Users],
        ].map(([s, I]) => (
          <button key={s} aria-pressed={section === s} onClick={() => select(s)}>
            <I />
            {s}
          </button>
        ))}
      </div>
      {section === 'Rooms' ? (
        <>
          <Household />
          <GroupDialog full />
        </>
      ) : section === 'Scenes' ? (
        <Scenes />
      ) : (
        <Together />
      )}
    </>
  )
}
