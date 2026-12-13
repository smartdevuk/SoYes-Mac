import Video from './Video'
import { QuietButton } from './Listening'
import { upcoming } from './listening.mjs'
import React, { useEffect, useState } from 'react'
import {
  Play,
  Pause,
  SkipBack,
  SkipForward,
  Repeat,
  Repeat1,
  Shuffle,
  ChevronRight,
  ArrowDown,
  ArrowUp,
  GripVertical,
  Check,
  Plus,
  Volume2,
  VolumeX,
  Volume1,
  Monitor,
  Speaker,
  SlidersHorizontal,
  RefreshCw,
  Bookmark,
  Trash2,
  MoveRight,
  Link2,
  Home,
  ChefHat,
  Sofa,
  Laptop,
  BedDouble,
  Trees,
  ListMusic,
  X,
  Rewind,
  FastForward,
  Square,
  Cast,
  Group,
  CopyPlus,
} from 'lucide-react'
import {
  useApp,
  useQuery,
  time,
  key,
  number,
  pc,
  Icon,
  Art,
  More,
  Like,
  Range,
  Bars,
  Pager,
  Empty,
  Loading,
  call,
  safe,
  textFor,
  isSpoken,
} from './shared'
function RoomIcon({ room }) {
  const n = room?.name || ''
  const I = /kitchen|dining/i.test(n)
    ? ChefHat
    : /lounge|living|sitting|front/i.test(n)
      ? Sofa
      : /office|study|desk/i.test(n)
        ? Laptop
        : /bed/i.test(n)
          ? BedDouble
          : /patio|garden|terrace/i.test(n)
            ? Trees
            : Speaker
  return <I />
}
function Level({ r, master = false }) {
  const { cmd, group, output } = useApp(),
    name = master ? output : r.name,
    params = master ? { group: group.length > 1 } : { id: r.id }
  return (
    <div className="line level">
      <Icon
        title={(r.mute ? 'Unmute ' : 'Mute ') + name}
        onClick={() => cmd('mute', { ...params, value: !r.mute })}
      >
        {r.mute ? <VolumeX /> : r.volume > 50 ? <Volume2 /> : <Volume1 />}
      </Icon>
      <Range
        key={name}
        label={name + ' volume'}
        disabled={r.volume < 0}
        value={r.volume}
        onChange={(value) => cmd('volume', { ...params, value })}
      />
      <small>{r.volume < 0 ? '–' : r.volume}</small>
    </div>
  )
}
function RoomRow({ r, expanded = false, done = () => {} }) {
  const { now, group, room, rooms, choose, cmd, send, show, notify, reload } = useApp()
  const same = group.some((x) => x.id === r.id),
    selected = r.id === room?.id
  const grouped = rooms.filter((x) => x.coordinator === r.coordinator).length > 1
  const [busy, set] = useState(false)
  const change = safe(async (action) => {
    set(true)
    try {
      if (action === 'move') {
        await send(action, { target: r.id })
        done()
        notify('Moved from ' + room.name + ' to ' + r.name)
      } else {
        await send(action, { id: r.id, target: room?.id })
        notify(r.name + (action === 'leave' ? ' left the group' : ' joined the group'))
      }
    } finally {
      set(false)
      reload()
    }
  })
  return (
    <div className={'room ' + (same ? 'linked ' : '') + (selected ? 'current' : '')}>
      <div className="line">
        <button
          className="roomLabel"
          title={'Control ' + r.name}
          onClick={() => {
            choose(r.id)
            done()
          }}
        >
          <RoomIcon room={r} />
          <b>{r.name}</b>
          {same && now.state === 'PLAYING' && <Bars />}
        </button>
        {grouped && !same && <Link2 className="muted" />}
        {expanded && room && !selected && (
          <button
            className="see"
            disabled={busy}
            title={'Hand off from ' + room.name + ' to ' + r.name}
            onClick={() => change('move')}
          >
            Move here
            <MoveRight />
          </button>
        )}
        {(!selected || group.length > 1) && room ? (
          <Icon
            className={'linkbtn ' + (same ? 'lit' : '')}
            disabled={busy}
            title={same ? 'Ungroup ' + r.name : 'Group ' + r.name + ' with ' + room.name}
            onClick={() => change(same ? 'leave' : 'join')}
          >
            {same ? <Check /> : <Plus />}
          </Icon>
        ) : selected ? (
          <span className="tag">Active</span>
        ) : null}
      </div>
      <Level r={r} />
    </div>
  )
}
export function RoomRail() {
  const { rooms, room, group, show, go, err, now, q, cmd, output, usingPC, finding, choose } = useApp()
  const start = Math.max(0, now.index - q.offset)
  return (
    <aside className="rail">
      <div className="mixHead line">
        <h2>Rooms</h2>
        <span className="count">{rooms.length}</span>
        <span className="space" />
        <button className="see" onClick={() => show({ type: 'group' })}>
          <Link2 /> Group & move
        </button>
      </div>
      <div className="railrooms">
        {rooms.length ? (
          rooms.map((r) => <RoomRow key={r.id} r={r} />)
        ) : (
          <div className="miniEmpty">
            <Speaker />
            {finding ? 'Finding speakers…' : 'No speakers connected'}
            <button className="btn" onClick={() => go('Speakers')}>
              Connect Sonos
            </button>
          </div>
        )}
      </div>
      <div className="line queueHeading">
        <h2>Up next</h2>
        <span className="space" />
        <button className="see" onClick={() => go('Queue')}>
          Full queue
          <ChevronRight />
        </button>
      </div>
      <div className="miniqueue">
        {q.items.slice(start, start + 12).map((i, n) => (
          <div className="line minirow" key={n}>
            <button
              className="miniTrack"
              title={'Play ' + i.title}
              onClick={() => cmd('queueJump', { index: q.offset + start + n + 1, update: q.update })}
            >
              <Art item={i} size={42} />
              <span className="flexName">
                <b>{i.title}</b>
                <small>{textFor(i)}</small>
              </span>
            </button>
            <span className="time">{i.duration ? time(i.duration) : ''}</span>
            <More
              item={i}
              extra={[
                [
                  'Remove from queue',
                  Trash2,
                  () => cmd('queueRemove', { index: q.offset + start + n + 1, update: q.update }),
                ],
              ]}
            />
          </div>
        ))}
        {start >= q.items.length && (
          <div className="miniEmpty">
            <ListMusic />
            {q.error || 'Queue is empty'}
            <button className="see" onClick={() => go('Music')}>
              Browse music <ChevronRight />
            </button>
          </div>
        )}
      </div>
    </aside>
  )
}
export function GroupDialog({ full = false }) {
  const {
    rooms,
    room,
    output,
    group,
    choose,
    usingPC,
    go,
    close,
    discover,
    finding,
    prefs,
    patch,
    ask,
    send,
    reload,
    notify,
    err,
  } = useApp()
  const [ip, setIP] = useState(prefs.ip),
    [working, set] = useState(false)
  const done = () => !full && close()
  const match = safe(async (p) => {
    if (!p.members.every((id) => rooms.some((r) => r.id === id)))
      return notify('A saved room is unavailable.')
    if (
      !(await ask(
        'Recall ' + p.title + '?',
        'This changes grouping immediately. Other rooms in the destination group will be separated.',
      ))
    )
      return
    set(true)
    try {
      let rs = rooms,
        host = rs.find((r) => r.id === p.leader)
      if (host.coordinator !== p.leader) rs = await send('leave', { id: p.leader })
      for (const r of rs.filter((x) => x.coordinator === p.leader && !p.members.includes(x.id)))
        await send('leave', { id: r.id })
      for (const id of p.members) if (id !== p.leader) await send('join', { id, target: p.leader })
      choose(p.leader)
      notify('Recalled ' + p.title)
    } finally {
      set(false)
      reload()
    }
  })
  return (
    <div className="roomControls">
      <div className="line">
        <span className="eyebrow">Controlling</span>
        <b>{output}</b>
        <span className="space" />
        <Icon title="Find speakers" disabled={finding} onClick={() => discover()}>
          <RefreshCw className={finding ? 'spin' : ''} />
        </Icon>
      </div>
      <p className="muted">
        Pick a room to control it. Use + to group it, or Move here to transfer playback from the selected
        room.
      </p>
      <div className="roomQuick">
        <QuietButton />
        {full && room && <Video />}
        {!full && room && (
          <>
            <button className="see" onClick={() => go('Speakers', { section: 'Scenes' })}>
              <Bookmark />
              Scenes
            </button>
            <button className="see" onClick={() => go('Speakers', { section: 'Listen together' })}>
              <Group />
              Listen together
            </button>
          </>
        )}
      </div>
      {rooms.map((r) => (
        <RoomRow key={r.id} r={r} expanded done={done} />
      ))}
      <button
        className={'pick pc ' + (usingPC ? 'lit' : '')}
        onClick={() => {
          choose(pc)
          done()
        }}
      >
        <Monitor />
        This Mac
        <span className="space" />
        {usingPC ? <Check /> : <ChevronRight />}
      </button>
      {rooms.length > 0 && (
        <>
          <div className="line presetHead">
            <h3>Saved groups</h3>
            <span className="space" />
            {room && (
              <button
                className="see"
                onClick={safe(async () => {
                  let name = await ask('Save group', group.map((r) => r.name).join(' + '), '', 'Save')
                  if (name)
                    patch({
                      presets: [
                        ...prefs.presets,
                        { title: name, leader: room.coordinator, members: group.map((r) => r.id) },
                      ],
                    })
                })}
              >
                <Bookmark /> Save current
              </button>
            )}
          </div>
          {prefs.presets.map((p, j) => (
            <div className="line" key={j}>
              <button className="pick" disabled={working} onClick={() => match(p)}>
                <Speaker />
                {p.title}
                <small>{p.members.length} rooms</small>
              </button>
              <Icon
                title="Delete preset"
                onClick={() => patch({ presets: prefs.presets.filter((_, n) => j !== n) })}
              >
                <Trash2 />
              </Icon>
            </div>
          ))}
        </>
      )}
      {(!rooms.length || full || err) && (
        <form
          onSubmit={(e) => {
            e.preventDefault()
            discover(ip.trim())
          }}
          className="block"
        >
          <h3>Connect to an existing system</h3>
          <p className="muted">
            {err ||
              'Use Wi-Fi or Ethernet on the same network. Enter the address of one speaker if discovery fails.'}
          </p>
          {!rooms.length && (
            <p>
              Allow Local Network access for SoYes in System Settings. If discovery still misses your
              system, enter one speaker’s IP and SoYes will remember the address.
            </p>
          )}
          <div className="line">
            <input
              placeholder="Speaker IPv4 address (optional)"
              aria-label="Speaker IP"
              value={ip}
              onChange={(e) => setIP(e.target.value)}
            />
            <button className="btn primary" disabled={finding}>
              {finding ? 'Searching…' : 'Discover'}
            </button>
          </div>
        </form>
      )}
    </div>
  )
}
export function QueuePage() {
  const { q, now, cmd, send, ask, notify, usingPC, selected, output, newList } = useApp()
  const [offset, set] = useState(Math.max(0, Math.floor((now.index - 1) / 80) * 80)),
    [rev, tick] = useState(0)
  const data = useQuery(
    !usingPC && selected ? 'queue' : null,
    { id: selected, offset, count: 80 },
    q.update + '-' + rev,
  )
  const page = usingPC
    ? { ...q, items: q.items.slice(offset, offset + 80) }
    : data.data || { items: [], total: 0 }
  useEffect(() => {
    if (page.total && offset >= page.total) set(Math.floor((page.total - 1) / 80) * 80)
  }, [page.total, offset])
  async function act(action, o = {}) {
    try {
      await send(action, { update: page.update, ...o })
    } finally {
      tick((n) => n + 1)
    }
  }
  const save = safe(async () => {
    let list = usingPC ? q.items.slice() : [],
      version = page.update
    if (!usingPC)
      while (list.length < page.total) {
        let part = await call('queue', { id: selected, offset: list.length, count: 250 })
        if (part.update !== version || !part.items?.length) throw Error('Queue changed. Try again.')
        list.push(...part.items)
      }
    await newList(list)
  })
  const [drag, setDrag] = useState(null)
  const starts = upcoming(now, page, offset)
  return (
    <>
      <div className="tools">
        <strong>{output}</strong>
        <span className="muted">{number(page.total)} items</span>
        <span className="space" />
        <button className="btn" disabled={!page.total} onClick={save}>
          <CopyPlus /> Save playlist
        </button>
        {!usingPC && (
          <button
            className="btn"
            disabled={!page.total}
            onClick={safe(async () => {
              const title = await ask(
                'Save on Sonos',
                'Tracks streamed through this Mac use temporary links. Use Save playlist to keep those tracks locally.',
                '',
                'Save',
              )
              if (title) {
                await act('queueSave', { title })
                notify('Saved on Sonos')
              }
            })}
          >
            Save on Sonos
          </button>
        )}
        <button
          className="btn"
          disabled={!page.total}
          onClick={safe(async () => {
            if (await ask('Clear queue?', output + ' will stop playing the queue.')) {
              await act('queueClear')
              set(0)
            }
          })}
        >
          <Trash2 /> Clear
        </button>
      </div>
      <Loading query={data} />
      <Pager {...{ offset, set, limit: 80, total: page.total }} />
      {page.items.map((i, n) => {
        const index = offset + n + 1
        const move = (to) => act('queueMove', { index, to })
        return (
          <div
            key={n}
            draggable
            onDragStart={() => setDrag(index)}
            onDragOver={(e) => e.preventDefault()}
            onDragEnd={() => setDrag(null)}
            onDrop={safe((e) => {
              e.preventDefault()
              if (drag && drag !== index) return act('queueMove', { index: drag, to: index })
            })}
            className={'row ' + (now.index === index ? 'active' : '')}
          >
            <GripVertical className="muted" />
            <small>{index}</small>
            <button className="miniTrack" onClick={safe(() => act('queueJump', { index }))}>
              <Art item={i} size={42} />
              <span className="flexName">
                <b>{i.title}</b>
                <small>{textFor(i)}</small>
              </span>
            </button>
            {starts[n] && (
              <span className="eta" title="Estimated start, assuming uninterrupted playback">
                ~{starts[n].toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}
              </span>
            )}
            <span className="time">{i.duration ? time(i.duration) : ''}</span>
            <Icon title="Move up" disabled={index === 1} onClick={safe(() => move(index - 1))}>
              <ArrowUp />
            </Icon>
            <Icon
              title="Move down"
              disabled={index === page.total}
              onClick={safe(() => move(index + 1))}
            >
              <ArrowDown />
            </Icon>
            <Icon title="Remove track" onClick={safe(() => act('queueRemove', { index }))}>
              <X />
            </Icon>
            <More item={i} />
          </div>
        )
      })}
      {!data.loading && !data.error && !page.total && (
        <Empty
          title="Nothing queued"
          text="Use a track’s options to play it next or add it to the queue."
          icon={ListMusic}
        />
      )}
    </>
  )
}
export function Waveform() {
  const { now, cmd } = useApp(),
    { duration: d, position: p, item } = now
  const wave = useQuery(item.id?.startsWith('local_') && d ? 'waveform' : null, { id: item.id })
  const [seek, set] = useState(null)
  const pos = seek ?? p,
    x = d ? Math.max(0, Math.min(100, (pos / d) * 100)) : 0
  const values = wave.loading || wave.data?.length !== 300 ? null : wave.data
  return (
    <div className="wave" title={d ? (values ? 'Audio waveform' : 'Playback position') : 'Live source'}>
      <svg viewBox="0 0 900 80" preserveAspectRatio="none" aria-hidden="true">
        {Array.from({ length: 225 }, (_, j) => {
          const amp = values
            ? values[Math.floor((j * 300) / 225)] * 0.74
            : 9 +
              Math.abs(Math.sin(j * 0.38) * 12 + Math.cos(j * 0.071) * 22 + Math.sin(j * 0.129) * 12) *
                (1.05 + 0.68 * Math.sin(223 * j))
          return (
            <rect
              key={j}
              x={j * 4}
              y={40 - amp / 2}
              height={Math.max(3, amp)}
              width="2.3"
              rx="1"
              fill={j / 2.25 < x ? '#46f6d1' : '#495161'}
            />
          )
        })}
      </svg>
      {!!d && (
        <>
          <i style={{ left: x + '%' }} />
          <input
            aria-label="Seek playback"
            title={time(pos)}
            type="range"
            value={pos}
            max={d || 1}
            min={0}
            onInput={(e) => set(+e.target.value)}
            onChange={() => {}}
            onPointerCancel={() => set(null)}
            onPointerUp={(e) => {
              cmd('seek', { seconds: +e.target.value })
              set(null)
            }}
            onKeyUp={(e) => {
              cmd('seek', { seconds: +e.target.value })
              set(null)
            }}
          />
        </>
      )}
    </div>
  )
}
export function Player() {
  const { now, cmd, output, show, go, usingPC, prefs, patch, notify } = useApp(),
    i = now.item,
    playing = now.state === 'PLAYING',
    spoken = isSpoken(i)
  const shuffle = now.mode.includes('SHUFFLE'),
    repeat = now.mode.endsWith('ONE') ? 2 : ['REPEAT_ALL', 'SHUFFLE'].includes(now.mode) ? 1 : 0
  const mode = (s, r) =>
    cmd('mode', {
      mode: (s
        ? ['SHUFFLE_NOREPEAT', 'SHUFFLE', 'SHUFFLE_REPEAT_ONE']
        : ['NORMAL', 'REPEAT_ALL', 'REPEAT_ONE'])[r],
    })
  const [rate, setRate] = useState(1)
  return (
    <footer>
      <div className="line trackInfo">
        <button onClick={() => go('Home')} title="Now playing">
          <Art item={i} size={58} />
        </button>
        <div className="flexName">
          <b>{i.title || 'Nothing playing'}</b>
          <small>{textFor(i) || output}</small>
        </div>
        {i.title && (i.uri || i.id?.startsWith('local_')) && (
          <>
            <Like item={i} />
            <More item={i} />
          </>
        )}
      </div>
      <div className="transport">
        <div className="line transportBtns">
          <Icon title="Shuffle" className={shuffle ? 'lit' : ''} onClick={() => mode(!shuffle, repeat)}>
            <Shuffle />
          </Icon>
          <Icon title="Previous track" onClick={() => cmd('previous')}>
            <SkipBack fill="currentColor" />
          </Icon>
          {spoken && (
            <Icon
              title="Rewind 15 seconds"
              onClick={() => cmd('seek', { seconds: Math.max(0, now.position - 15) })}
            >
              <Rewind />
            </Icon>
          )}
          <Icon
            title={playing ? 'Pause' : 'Play'}
            className="roundPlay"
            onClick={() => cmd(playing ? 'pause' : 'play')}
          >
            {playing ? <Pause fill="currentColor" /> : <Play fill="currentColor" />}
          </Icon>
          {spoken && (
            <Icon
              title="Forward 30 seconds"
              onClick={() =>
                cmd('seek', { seconds: Math.min(now.duration || 999999, now.position + 30) })
              }
            >
              <FastForward />
            </Icon>
          )}
          <Icon title="Next track" onClick={() => cmd('next')}>
            <SkipForward fill="currentColor" />
          </Icon>
          <Icon
            title={['Repeat off', 'Repeat all', 'Repeat one'][repeat]}
            className={repeat ? 'lit' : ''}
            onClick={() => mode(shuffle, (repeat + 1) % 3)}
          >
            {repeat === 2 ? <Repeat1 /> : <Repeat />}
          </Icon>
        </div>
        <div className="line timeline">
          <span className="time">{time(now.position)}</span>
          <Waveform />
          <span className="time">{now.duration ? time(now.duration) : i.title ? 'LIVE' : '0:00'}</span>
        </div>
      </div>
      <div className="levels">
        <div className="line">
          <button className="see" onClick={() => show({ type: 'group' })}>
            {usingPC ? <Monitor /> : <Cast />}
            {output}
          </button>
          <span className="space" />
          {spoken && usingPC && (
            <button
              className="see"
              title="Playback speed"
              onClick={() => {
                const value = rate >= 2 ? 0.75 : rate + 0.25
                cmd('speed', { value })
                setRate(value)
              }}
            >
              {rate}×
            </button>
          )}
          {spoken && (
            <Icon
              title="Bookmark position"
              onClick={() => {
                patch({ marks: [{ item: i, seconds: now.position }, ...prefs.marks] })
                notify('Saved in Recently played')
              }}
            >
              <Bookmark />
            </Icon>
          )}
          <Icon title="Stop" onClick={() => cmd('stop')}>
            <Square />
          </Icon>
          <Icon title="Open queue" onClick={() => go('Queue')}>
            <ListMusic />
          </Icon>
          <Icon title="Sound settings" onClick={() => go('System')}>
            <SlidersHorizontal />
          </Icon>
        </div>
        <Level r={now} master />
      </div>
    </footer>
  )
}
