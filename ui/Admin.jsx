import React, { useEffect, useRef, useState } from 'react'
import {
  AlarmClock,
  AudioLines,
  Cable,
  Check,
  ChevronDown,
  CircleAlert,
  Clock3,
  Database,
  Gauge,
  Info,
  Pencil,
  Plus,
  RefreshCw,
  Settings2,
  SlidersHorizontal,
  Speaker,
  Trash2,
  Tv,
  Volume2,
  X,
} from 'lucide-react'
import './Admin.css'

const BUZZER = 'x-rincon-buzzer:0'
const days = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']
const repeats = { ONCE: 'Once', DAILY: 'Every day', WEEKDAYS: 'Weekdays', WEEKENDS: 'Weekends' }
const pad = (n) => String(n).padStart(2, '0')
const clock = (sec) => [Math.floor(sec / 3600), Math.floor(sec / 60) % 60, sec % 60].map(pad).join(':')
const labelFor = (a) => repeats[a.repeat] || days.filter((d, i) => a.repeat.includes(i)).join(' · ')
const describe = (err) => err?.message || String(err)
const settingInfo = {
  bass: ['Bass', 10],
  treble: ['Treble', 10],
  balance: ['Balance', 100],
  loudness: ['Loudness', 'Boost bass and treble at low volume'],
  trueplay: ['Trueplay', 'Apply the saved room tuning'],
  night: ['Night sound', 'Soften loud effects while watching TV'],
  speech: ['Speech enhancement', 'Bring dialogue forward'],
  delay: ['TV dialogue sync', 5, 0],
  sub: ['Subwoofer'],
  subGain: ['Sub level', 15],
  surround: ['Surround speakers'],
  tvLevel: ['TV surrounds', 15],
  musicLevel: ['Music surrounds', 15],
  musicFull: ['Full music playback', 'Play music at full level on surrounds'],
  led: ['Status light'],
  buttons: ['Speaker controls', 'Allow physical buttons and touch controls'],
  crossfade: ['Crossfade', 'Blend the end of one song into the next'],
}

function Switch({ checked, onChange, label, disabled }) {
  return (
    <button
      className="ad-switch"
      type="button"
      role="switch"
      aria-label={label}
      aria-checked={checked}
      disabled={disabled}
      onClick={() => onChange(!checked)}
    >
      <span />
    </button>
  )
}

function Card({ title, icon: Icon, action, children, className = '' }) {
  return (
    <section className={'ad-card ' + className}>
      <header>
        <Icon size={18} />
        <h3>{title}</h3>
        {action}
      </header>
      {children}
    </section>
  )
}

// Sliders preview locally. A completed drag or keyboard adjustment makes just one request.
function Dial({ label, value, min, max, change, disabled, balance }) {
  const [draft, setDraft] = useState(null)
  const pending = useRef(null)
  const current = draft ?? value
  const start = min < 0 ? 50 : 0
  const point = ((current - min) * 100) / (max - min)
  const commit = () => {
    const n = pending.current
    pending.current = null
    setDraft(null)
    if (n !== null && n !== value && !disabled) change(n)
  }
  const readout = balance
    ? current === 0
      ? 'Centre'
      : (current < 0 ? 'L ' : 'R ') + Math.abs(current)
    : (min < 0 && current > 0 ? '+' : '') + current
  return (
    <label className="ad-slider">
      <span>{label}</span>
      <input
        type="range"
        aria-label={label}
        aria-valuetext={String(readout)}
        min={min}
        max={max}
        value={current}
        disabled={disabled}
        style={{ '--ad-from': Math.min(start, point) + '%', '--ad-to': Math.max(start, point) + '%' }}
        onChange={(e) => {
          pending.current = Number(e.target.value)
          setDraft(pending.current)
        }}
        onPointerDown={(e) => e.currentTarget.setPointerCapture(e.pointerId)}
        onPointerUp={commit}
        onKeyUp={commit}
        onBlur={commit}
        onPointerCancel={() => {
          pending.current = null
          setDraft(null)
        }}
      />
      <output>{readout}</output>
    </label>
  )
}

function TimeLeft({ deadline }) {
  const [now, setNow] = useState(Date.now)
  useEffect(() => {
    if (!deadline) return
    const t = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(t)
  }, [deadline])
  const seconds = Math.max(0, Math.ceil((deadline - now) / 1000))
  return <output className="ad-remaining">{seconds ? clock(seconds) : 'Off'}</output>
}

function AlarmEditor({ rooms, initial, sources, cancel, submit, busy }) {
  const [alarm, setAlarm] = useState(initial)
  const set = (patch) => setAlarm((prev) => ({ ...prev, ...patch }))
  const custom = alarm.repeat.startsWith('ON_')
  const source =
    sources.find((x) => x.uri === alarm.uri && x.meta === alarm.meta) ||
    sources.find((x) => x.uri === alarm.uri)
  const options = source
    ? sources
    : [{ title: 'Existing alarm sound', uri: alarm.uri, meta: alarm.meta }, ...sources]
  const isNew = alarm.alarmId == null
  const duration = alarm.duration?.split(':').map(Number)
  const minutes = duration ? duration[0] * 60 + duration[1] : 0
  const setDay = (i) => {
    const digits = days.map((_, j) => j).filter((j) => alarm.repeat.includes(j) !== (i === j))
    set({ repeat: 'ON_' + digits.join('') })
  }
  return (
    <form
      className="ad-editor"
      onSubmit={(e) => {
        e.preventDefault()
        submit(alarm)
      }}
    >
      <fieldset disabled={busy}>
        <div className="ad-row">
          <strong>{isNew ? 'New alarm' : 'Edit alarm'}</strong>
          <button type="button" className="ad-icon" aria-label="Close alarm editor" onClick={cancel}>
            <X size={17} />
          </button>
        </div>
        <div className="ad-fields">
          <label>
            Time
            <input
              type="time"
              required
              value={alarm.time.slice(0, 5)}
              onChange={(e) => set({ time: e.target.value })}
            />
          </label>
          <label>
            Room
            <select value={alarm.room} onChange={(e) => set({ room: e.target.value })}>
              {!rooms.some((r) => r.id === alarm.room) && (
                <option value={alarm.room}>Offline room</option>
              )}
              {rooms.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
            </select>
          </label>
          <label>
            Repeat
            <select
              value={custom ? 'custom' : alarm.repeat}
              onChange={(e) =>
                set({ repeat: e.target.value === 'custom' ? 'ON_12345' : e.target.value })
              }
            >
              {Object.entries(repeats).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
              <option value="custom">Choose days</option>
            </select>
          </label>
          <label>
            Duration (min)
            <input
              type="number"
              min={1}
              max={1439}
              placeholder="No limit"
              value={minutes || ''}
              onChange={(e) =>
                set({ duration: e.target.value ? clock(Number(e.target.value) * 60) : '' })
              }
            />
          </label>
        </div>
        {custom && (
          <div className="ad-chips" role="group" aria-label="Alarm days">
            {days.map((d, i) => (
              <button
                type="button"
                key={d}
                aria-pressed={alarm.repeat.includes(i)}
                onClick={() => setDay(i)}
              >
                {d}
              </button>
            ))}
          </div>
        )}
        {alarm.repeat === 'ON_' && <small role="alert">Choose at least one day.</small>}
        <label>
          Alarm sound
          <select
            value={options.indexOf(source || options[0])}
            onChange={(e) => {
              const chosen = options[Number(e.target.value)]
              set({ uri: chosen.uri, meta: chosen.meta || '', mode: 'NORMAL' })
            }}
          >
            {options.map((x, i) => (
              <option value={i} key={i}>
                {x.title}
              </option>
            ))}
          </select>
        </label>
        <Dial
          label="Volume"
          min={1}
          max={100}
          value={alarm.volume}
          change={(volume) => set({ volume })}
        />
        <div className="ad-row">
          Include grouped rooms
          <Switch
            label="Include grouped rooms"
            checked={alarm.grouped}
            onChange={(grouped) => set({ grouped })}
          />
        </div>
        <div className="ad-row">
          Enabled
          <Switch
            label="Enable alarm"
            checked={alarm.enabled}
            onChange={(enabled) => set({ enabled })}
          />
        </div>
        <div className="ad-actions">
          <button type="button" onClick={cancel} className="btn">
            Cancel
          </button>
          <button type="submit" className="btn primary" disabled={alarm.repeat === 'ON_'}>
            <Check size={15} />
            Save alarm
          </button>
        </div>
      </fieldset>
    </form>
  )
}

function Alarms({ request, room, rooms, faves, confirmAction, refresh, notify }) {
  const [alarms, setAlarms] = useState(null)
  const [editing, edit] = useState(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const revision = useRef(0)
  const load = async () => {
    const current = ++revision.current
    setError('')
    try {
      const next = await request('alarms')
      if (current === revision.current) setAlarms(next.alarms || [])
    } catch (err) {
      if (current === revision.current) {
        setError(describe(err))
        setAlarms(null)
      }
    }
  }
  useEffect(() => {
    load()
  }, [refresh])
  const save = async (alarm, remove = false) => {
    if (
      remove &&
      !(await confirmAction(
        'Delete alarm?',
        'The ' + alarm.time.slice(0, 5) + ' alarm will be removed from the Sonos system.',
      ))
    )
      return
    setBusy(true)
    try {
      await (remove ? request('deleteAlarm', { alarmId: alarm.alarmId }) : request('alarm', { alarm }))
      edit(null)
      notify(remove ? 'Alarm deleted' : 'Alarm saved')
      await load()
    } catch (err) {
      setError(describe(err))
    } finally {
      setBusy(false)
    }
  }
  const sources = [
    { title: 'Sonos chime', uri: BUZZER, meta: '' },
    ...(faves || []).filter((x) => x.uri && x.uri !== BUZZER),
  ]
  const newAlarm = () =>
    edit({
      room: room.id,
      time: '07:30',
      duration: '01:00:00',
      repeat: 'WEEKDAYS',
      enabled: true,
      grouped: false,
      volume: 15,
      uri: BUZZER,
      meta: '',
      mode: 'NORMAL',
    })
  return (
    <Card
      title="Alarms"
      icon={AlarmClock}
      action={
        !editing &&
        alarms && (
          <button className="btn" disabled={busy} onClick={newAlarm}>
            <Plus size={15} />
            New alarm
          </button>
        )
      }
    >
      {error && (
        <div className="ad-error" role="alert">
          <CircleAlert size={15} />
          {error}
          <button className="btn" onClick={load}>
            Refresh
          </button>
        </div>
      )}
      {!alarms && !error && <p className="muted">Reading alarms…</p>}
      {editing ? (
        <AlarmEditor
          rooms={rooms}
          initial={editing}
          sources={sources}
          busy={busy}
          cancel={() => {
            edit(null)
            setError('')
          }}
          submit={save}
        />
      ) : alarms?.length === 0 ? (
        <p className="muted">No alarms set for this system.</p>
      ) : (
        alarms
          ?.slice()
          .sort((a, b) => a.time.localeCompare(b.time))
          .map((a) => {
            const time = a.time.slice(0, 5)
            const name = rooms.find((r) => r.id === a.room)?.name || 'Offline room'
            const source = sources.find((s) => s.uri === a.uri)?.title || 'Saved audio'
            return (
              <div className={'ad-alarm' + (a.enabled ? '' : ' ad-inactive')} key={a.alarmId}>
                <button
                  className="ad-edit"
                  aria-label={'Edit ' + time + ' alarm in ' + name}
                  disabled={busy}
                  onClick={() => edit(a)}
                >
                  <strong>{time}</strong>
                  <span>
                    {name} · {labelFor(a)}
                    <small>
                      {source} · {a.volume}%
                    </small>
                  </span>
                </button>
                <Switch
                  label={time + ' alarm in ' + name}
                  checked={a.enabled}
                  disabled={busy}
                  onChange={(enabled) => save({ ...a, enabled })}
                />
                <button
                  className="ad-icon"
                  aria-label={'Delete ' + time + ' alarm in ' + name}
                  disabled={busy}
                  onClick={() => save(a, true)}
                >
                  <Trash2 size={15} />
                </button>
              </div>
            )
          })
      )}
    </Card>
  )
}

function RoomPanel({ rooms, room, call, reload, notify, confirmAction, faves }) {
  const [device, setDevice] = useState({})
  const [settings, setSettings] = useState(null)
  const [settingsError, setSettingsError] = useState('')
  const [deviceError, setDeviceError] = useState('')
  const [busy, setBusy] = useState({})
  const [name, setName] = useState(null)
  const [refresh, update] = useState(0)
  const [until, setUntil] = useState(0)
  const [inputs, setInputs] = useState(null)
  const [source, pickSource] = useState('')
  const [custom, setCustom] = useState('')
  const [schedule, setSchedule] = useState(null)
  const coordinator = rooms.find((r) => r.id === room.coordinator) || room
  const group = rooms.filter((r) => r.coordinator === coordinator.id)
  const request = (op, data = {}) => call('admin.' + op, { id: room.id, ...data })
  const reading = busy.refresh
  const run = async (key, fn) => {
    setBusy((b) => ({ ...b, [key]: true }))
    try {
      await fn()
    } catch (err) {
      notify(describe(err))
    } finally {
      setBusy((b) => ({ ...b, [key]: false }))
    }
  }
  useEffect(() => {
    let active = true
    setDeviceError('')
    setSettingsError('')
    setSchedule(null)
    run('refresh', () =>
      Promise.all([
        request('device')
          .then((d) => {
            if (active) setDevice(d)
          })
          .catch((e) => {
            if (active) setDeviceError(describe(e))
          }),
        request('settings')
          .then((s) => {
            if (active) {
              setSettings(s)
              setUntil(s.sleep ? Date.now() + s.sleep * 1000 : 0)
            }
          })
          .catch((e) => {
            if (active) setSettingsError(describe(e))
          }),
      ]),
    )
    return () => {
      active = false
    }
  }, [refresh])
  useEffect(() => {
    if (!device.indexing) return
    let active = true
    const timer = setInterval(async () => {
      try {
        const d = await request('device')
        if (active) setDevice((current) => ({ ...current, indexing: d.indexing }))
      } catch {
        clearInterval(timer)
      }
    }, 25000)
    return () => {
      active = false
      clearInterval(timer)
    }
  }, [device.indexing, refresh])
  const save = (key, value) =>
    run(key, async () => {
      await request('set', { key, value })
      setSettings((s) => ({ ...s, [key]: value }))
      if (key === 'sleep') {
        setUntil(value ? Date.now() + value * 1000 : 0)
        setCustom('')
        notify(value ? 'Sleep timer set' : 'Sleep timer cancelled')
      }
    })
  const controls = (...keys) =>
    keys
      .filter((key) => settings?.[key] != null)
      .map((key) => {
        const [label, info, min] = settingInfo[key]
        const disabled = busy[key] || reading
        if (typeof info === 'number')
          return (
            <Dial
              key={key}
              value={settings[key]}
              label={label}
              balance={key === 'balance'}
              change={(n) => save(key, n)}
              disabled={disabled}
              min={min ?? -info}
              max={info}
            />
          )
        return (
          <div className="ad-row" key={key}>
            <span>
              {label}
              {info && <small>{info}</small>}
            </span>
            <Switch
              label={label}
              disabled={disabled}
              checked={settings[key]}
              onChange={(v) => save(key, v)}
            />
          </div>
        )
      })
  const eq = controls('bass', 'treble', 'balance', 'loudness', 'trueplay')
  const theatre = controls(
    'speech',
    'night',
    'delay',
    'sub',
    'subGain',
    'surround',
    'tvLevel',
    'musicLevel',
    'musicFull',
  )
  const speaker = controls('led', 'buttons')
  const rename = (e) => {
    e.preventDefault()
    run('rename', async () => {
      await request('rename', { name: name.trim() })
      setName(null)
      notify('Room renamed')
      await reload()
      update((n) => n + 1)
    })
  }
  const switchInput = async (kind, from) => {
    const input = kind === 'tv' ? 'TV' : 'line-in from ' + rooms.find((r) => r.id === from)?.name
    if (
      !(await confirmAction(
        'Switch to ' + input + '?',
        'This replaces playback in ' + (group.map((r) => r.name).join(', ') || room.name) + '.',
      ))
    )
      return
    run('input', async () => {
      await request(kind, { id: coordinator.id, source: from })
      notify('Switched to ' + input)
      await reload()
    })
  }
  const findInputs = () =>
    run('find', async () => {
      const available = await Promise.all(
        rooms
          .filter((r) => r.online !== false)
          .map(async (r) => {
            try {
              const d =
                r.id === room.id && device.lineIn != null
                  ? device
                  : await request('device', { id: r.id })
              return d.lineIn !== false ? r : null
            } catch {
              return null
            }
          }),
      )
      const found = available.filter(Boolean)
      setInputs(found)
      pickSource(found[0]?.id || '')
    })
  const reindex = async () => {
    if (
      !(await confirmAction(
        'Refresh the Sonos index?',
        'Sonos will rescan its configured shares. The music library on this Mac is separate.',
      ))
    )
      return
    run('reindex', async () => {
      await request('reindex')
      if (device.indexing != null) setDevice((d) => ({ ...d, indexing: true }))
      notify('Requested Sonos library update')
    })
  }
  const saveSchedule = async (time) => {
    const detail = time
      ? 'Sonos will scan its own shares every day at ' + time + ' in the system’s local time.'
      : 'Sonos will stop automatically scanning its shares each day.'
    if (
      !(await confirmAction(time ? 'Set daily Sonos update?' : 'Turn off daily Sonos updates?', detail))
    )
      return
    run('schedule', async () => {
      await request('schedule', { time })
      setDevice((d) => ({ ...d, schedule: time }))
      setSchedule(null)
      notify(time ? 'Daily Sonos update scheduled' : 'Daily Sonos update disabled')
    })
  }
  const disabled = Object.values(busy).some(Boolean)
  return (
    <div className="admin">
      <div className="ad-hero">
        <div className="ad-speaker">
          <Speaker size={31} strokeWidth={1.5} />
        </div>
        <div className="ad-name">
          <div className="eyebrow">{device.model || 'Sonos room'}</div>
          {name === null ? (
            <div className="ad-title">
              <h2>{device.name || room.name}</h2>
              <button
                className="ad-icon"
                aria-label="Rename room"
                title="Rename room"
                onClick={() => setName(device.name || room.name)}
              >
                <Pencil size={16} />
              </button>
            </div>
          ) : (
            <form onSubmit={rename} className="ad-title">
              <input
                type="text"
                aria-label="Room name"
                autoFocus
                maxLength={32}
                required
                value={name}
                onChange={(e) => setName(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Escape') setName(null)
                }}
              />
              <button
                className="ad-icon"
                disabled={busy.rename || !name.trim()}
                aria-label="Save room name"
              >
                <Check size={17} />
              </button>
              <button
                type="button"
                className="ad-icon"
                disabled={busy.rename}
                aria-label="Cancel rename"
                onClick={() => setName(null)}
              >
                <X size={17} />
              </button>
            </form>
          )}
        </div>
        <div className="ad-network">
          <span>{device.ip || room.ip}</span>
          <small>{device.software ? 'Version ' + device.software : 'Local network'}</small>
        </div>
        <button
          className="btn"
          onClick={() => {
            update((n) => n + 1)
            setInputs(null)
          }}
          disabled={disabled}
          title="Refresh speaker settings"
          aria-label="Refresh speaker settings"
        >
          <RefreshCw size={16} className={reading ? 'ad-spin' : ''} />
          <span>Refresh</span>
        </button>
      </div>
      {settingsError && (
        <div className="ad-error" role="alert">
          <CircleAlert size={16} />
          {settingsError}
        </div>
      )}
      {!settings && !settingsError && <p className="muted">Reading speaker settings…</p>}
      {settings && !Object.keys(settings).length && (
        <p className="muted">This speaker did not report any adjustable settings.</p>
      )}
      <div className="ad-grid">
        <div className="ad-stack">
          {eq.length > 0 && (
            <Card title="Sound" icon={SlidersHorizontal}>
              {eq}
            </Card>
          )}
          {theatre.length > 0 && (
            <Card title="Home cinema" icon={Tv}>
              {theatre}
            </Card>
          )}
          <Card title="Speaker" icon={Settings2}>
            {speaker}
            {coordinator.id === room.id && device.tv !== false && device.name && (
              <div className="ad-row">
                TV input
                <button className="btn" disabled={busy.input} onClick={() => switchInput('tv')}>
                  <Tv size={15} />
                  Switch to TV
                </button>
              </div>
            )}
            <div className="ad-row">
              <span>
                Line-in
                <small>
                  {inputs?.length === 0
                    ? 'No line-in found on connected rooms.'
                    : 'Use an input from any room'}
                </small>
              </span>
              <button className="btn" onClick={findInputs} disabled={busy.find}>
                <Cable size={15} />
                {busy.find ? 'Scanning…' : 'Find inputs'}
              </button>
            </div>
            {!!inputs?.length && (
              <div className="ad-row">
                <select
                  value={source}
                  aria-label="Line-in source"
                  onChange={(e) => pickSource(e.target.value)}
                >
                  {inputs.map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name}
                    </option>
                  ))}
                </select>
                <button
                  className="btn primary"
                  disabled={busy.input}
                  onClick={() => switchInput('lineIn', source)}
                >
                  Play line-in
                </button>
              </div>
            )}
          </Card>
        </div>
        <div className="ad-stack">
          {(settings?.sleep != null || settings?.crossfade != null) && (
            <Card title="Playback" icon={AudioLines}>
              {group.length > 1 && (
                <div className="ad-target">Applies to {group.map((r) => r.name).join(', ')}</div>
              )}
              {controls('crossfade')}
              {settings.sleep != null && (
                <div className="ad-timer">
                  <div className="ad-row">
                    <span>
                      <Clock3 size={15} />
                      Sleep timer
                    </span>
                    <TimeLeft key={until} deadline={until} />
                  </div>
                  <div className="ad-chips">
                    {[15, 30, 45, 60].map((minutes) => (
                      <button
                        key={minutes}
                        disabled={busy.sleep || reading}
                        onClick={() => save('sleep', minutes * 60)}
                      >
                        {minutes} min
                      </button>
                    ))}
                    <button disabled={busy.sleep || reading || !until} onClick={() => save('sleep', 0)}>
                      Off
                    </button>
                  </div>
                  <form
                    onSubmit={(e) => {
                      e.preventDefault()
                      save('sleep', Number(custom) * 60)
                    }}
                    className="ad-row"
                  >
                    <input
                      type="number"
                      required
                      min={1}
                      max={1439}
                      placeholder="Custom minutes"
                      aria-label="Custom minutes"
                      value={custom}
                      onChange={(e) => setCustom(e.target.value)}
                    />
                    <button className="btn" disabled={!custom || busy.sleep || reading}>
                      Set timer
                    </button>
                  </form>
                </div>
              )}
            </Card>
          )}
          <Alarms {...{ request, room, rooms, faves, confirmAction, refresh, notify }} />
          <Card title="System tools" icon={Gauge}>
            <div className="ad-row">
              <span>
                Sonos music index
                <small>
                  {device.indexing ? 'Scanning Sonos shares…' : 'Rescan shares saved on Sonos'}
                </small>
              </span>
              <button className="btn" disabled={busy.reindex || device.indexing} onClick={reindex}>
                <Database size={15} />
                Update
              </button>
            </div>
            {device.schedule != null && (
              <div className="ad-row">
                <span>
                  Daily Sonos update
                  <small>{device.schedule ? 'Every day at ' + device.schedule : 'Off'}</small>
                </span>
                {schedule === null ? (
                  <button className="btn" onClick={() => setSchedule(device.schedule || '03:00')}>
                    Schedule
                  </button>
                ) : (
                  <button
                    className="ad-icon"
                    aria-label="Cancel schedule edit"
                    onClick={() => setSchedule(null)}
                  >
                    <X size={16} />
                  </button>
                )}
              </div>
            )}
            {schedule !== null && (
              <form
                className="ad-row ad-schedule"
                onSubmit={(e) => {
                  e.preventDefault()
                  saveSchedule(schedule)
                }}
              >
                <input
                  type="time"
                  required
                  value={schedule}
                  aria-label="Daily Sonos update time"
                  onChange={(e) => setSchedule(e.target.value)}
                />
                {device.schedule && (
                  <button
                    className="btn"
                    type="button"
                    disabled={busy.schedule}
                    onClick={() => saveSchedule('')}
                  >
                    Turn off
                  </button>
                )}
                <button
                  className="btn primary"
                  disabled={busy.schedule || !schedule || schedule === device.schedule}
                >
                  Save
                </button>
              </form>
            )}
            <details>
              <summary>
                <Info size={16} />
                Speaker details
                <ChevronDown size={16} />
              </summary>
              {deviceError && <div className="ad-error">{deviceError}</div>}
              <dl>
                {Object.entries({
                  Model: device.model,
                  Address: device.ip || room.ip,
                  Serial: device.serial,
                  Software: device.software,
                  Hardware: device.hardware,
                  'Room ID': device.roomID || room.id,
                  Household: device.household,
                  'Group leader': coordinator.name,
                })
                  .filter(([, v]) => v)
                  .map(([label, value]) => (
                    <div key={label}>
                      <dt>{label}</dt>
                      <dd>{value}</dd>
                    </div>
                  ))}
              </dl>
            </details>
          </Card>
        </div>
      </div>
      <p className="ad-note">
        Use the Sonos mobile app for setup, firmware updates, Trueplay calibration and service accounts.
      </p>
    </div>
  )
}

export default function Admin(props) {
  const { room } = props
  if (!room || room.online === false)
    return (
      <div className="admin">
        <div className="ad-hero">
          <div className="ad-speaker">
            <Volume2 size={26} />
          </div>
          <div>
            <strong>No speaker connected</strong>
            <small>Choose an online Sonos room to adjust sound, inputs and alarms.</small>
          </div>
        </div>
      </div>
    )
  return <RoomPanel key={room.id + '-' + room.coordinator} {...props} />
}
