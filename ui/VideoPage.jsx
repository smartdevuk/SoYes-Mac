import React, { useEffect, useState } from 'react'
import {
  ChevronRight,
  Clapperboard,
  FolderOpen,
  Speaker,
  MonitorPlay,
  Radio,
  ArrowUpRight,
  ChevronDown,
  Search,
  Copy,
  X,
  Play,
} from 'lucide-react'
import { call, useApp } from './shared'
import { openVideo } from './Video'
import { clampDelay } from './picture.mjs'
import './VideoPage.css'

function ScreenArt() {
  return (
    <svg className="screenArt" aria-hidden="true" viewBox="0 0 340 246">
      <defs>
        <linearGradient id="cinema-sky" x2="0%" y2="100%">
          <stop stopColor="#162838" />
          <stop offset=".6" stopColor="#287d89" />
          <stop offset="1" stopColor="#98ffda" />
        </linearGradient>
        <linearGradient id="cinema-scene" x2="0%" y2="100%">
          <stop stopColor="#183e51" />
          <stop offset="1" stopColor="#0b1926" />
        </linearGradient>
        <clipPath id="cinema-frame">
          <rect x="17" y="18" width="306" height="174" rx="15" />
        </clipPath>
      </defs>
      <g clipPath="url(#cinema-frame)">
        <rect x="12" y="14" width="318" height="184" fill="url(#cinema-sky)" />
        <circle cx="235" cy="85" r="29" fill="#b5ffe5" />
        <path fill="#6ecfca88" d="M18 128 74 89 122 118 199 66 260 107 315 72 325 77V180H18Z" />
        <path fill="#287486" d="M15 109 92 61 191 142 258 98 330 149V199H14Z" />
        <path fill="#1d5167" d="M12 142 72 92 167 149 248 93 274 108 323 83 342 96V201H15Z" />
        <path fill="url(#cinema-scene)" d="M5 90 102 142 139 136 188 155 263 123 330 141 339 201H5Z" />
        <path fill="#081722" d="M6 152 55 145 155 170 217 152 288 158 332 128V210H6Z" />
        {[42, 68, 118, 166, 207, 266, 290].map((x, i) => (
          <circle key={x} cx={x} cy={30 + ((i * i) % 25)} r="1.1" fill="#b8ffef" />
        ))}
        <circle cx="170" cy="105" r="29" fill="#08141c99" stroke="#ffffff99" strokeWidth="1.3" />
        <path d="M164 94 181 105 164 116Z" fill="#fff" />
      </g>
      <rect x="17" y="18" width="306" height="174" rx="15" fill="none" stroke="#abfbee4a" />
      {Array.from({ length: 62 }, (_, i) => {
        const h = 3 + Math.abs(Math.sin(i * i * 0.4) * Math.cos(i / 8)) * 24
        return (
          <rect
            key={i}
            x={16 + i * 5}
            y={217 - h / 2}
            width="2.3"
            height={h}
            rx="1.15"
            fill={i <= 30 ? '#46edcc' : '#345268'}
          />
        )
      })}
      <path d="M170 197v40" stroke="#adffed" strokeWidth="2" />
    </svg>
  )
}
export default function VideoPage() {
  const { output, room, group, show, prefs, notify } = useApp()
  const [drag, drop] = useState(false),
    [busy, work] = useState(''),
    [query, edit] = useState(''),
    [invite, setInvite] = useState(null)
  const [tab, state] = useState(null)
  useEffect(() => {
    if (busy) return
    let alive = true,
      timer
    async function check() {
      try {
        const status = await call('film.tabStatus')
        if (!alive) return
        state(status?.room ? status : null)
        if (!status?.room || status.claimed) setInvite(null)
        if (!status?.room) return
      } catch {
        if (!alive) return
      }
      timer = setTimeout(check, 1800)
    }
    check()
    return () => {
      alive = false
      clearTimeout(timer)
    }
  }, [busy])
  const pick = () => show({ type: 'group' })
  const delay = room ? clampDelay(prefs.pictureDelay?.[room.coordinator]) : 0
  const link = /^(https?:\/\/|www\.|youtu\.be\/|youtube\.com\/)/i.test(query.trim())
  async function act(key) {
    if (busy) return
    if ((key === 'clip' || key === 'tab') && !room) return pick()
    work(key)
    try {
      if (key === 'clip') {
        const r = await fetch('/timing.mp4')
        if (!r.ok) throw Error('Cannot open the timing check.')
        openVideo(new File([await r.blob()], 'SoYes Sync Check.mp4', { type: 'video/mp4' }))
      } else if (key === 'youtube') {
        await call('film.youtube', { query: query.trim() })
      } else if (key === 'stop') {
        await call('film.tabStop')
        setInvite(null)
        state(null)
      } else {
        const r = await call('film.tab', { id: room.id, members: group.map((r) => r.id), delay })
        state(null)
        setInvite(r)
      }
    } catch (e) {
      notify(e.message)
    } finally {
      work('')
    }
  }
  return (
    <div className="filmPage">
      <div className="filmHeading">
        <h1>Video</h1>
        <button className="movieOutput" onClick={pick}>
          <Speaker />
          <span>
            {room ? 'Sound on ' : 'Choose a Sonos room'}
            {room && <b>{output}</b>}
          </span>
          {room && <small>Picture +{delay} ms</small>}
          <ChevronRight />
        </button>
      </div>
      <section
        className={'cinemaDrop' + (drag ? ' isOver' : '')}
        onDragOver={(e) => {
          e.preventDefault()
          drop(true)
        }}
        onDragLeave={(e) => {
          if (!e.currentTarget.contains(e.relatedTarget)) drop(false)
        }}
        onDrop={(e) => {
          e.preventDefault()
          drop(false)
          const f = e.dataTransfer.files[0]
          if (f) openVideo(f)
        }}
      >
        <div>
          <div className="filmKicker">
            <Clapperboard />
            Local video
          </div>
          <h2>Watch with Sonos</h2>
          <p>Drop a video here or choose a file. Watch on this screen with the sound in your rooms.</p>
          <div className="filmActions">
            <button className="btn primary" onClick={() => openVideo()}>
              <FolderOpen />
              {room ? 'Open video' : 'Choose room'}
            </button>
            {room && (
              <button className="see" disabled={!!busy} onClick={() => act('clip')}>
                <Play />
                Try the 20s clip
              </button>
            )}
          </div>
        </div>
        <button
          className="screenLaunch"
          aria-label={room ? 'Choose a video file' : 'Select rooms for video'}
          onClick={() => openVideo()}
        >
          <ScreenArt />
        </button>
      </section>
      <section className="tabSource">
        <div className="tabIntro">
          <div>
            <h2>
              <MonitorPlay />
              Browser tab <small>Beta</small>
            </h2>
            <p>
              Open the player in Chrome or Edge. Share a video tab with audio and adjust the picture by
              up to three seconds.
            </p>
          </div>
          {!tab?.live && (
            <button className="btn" disabled={!!busy} onClick={() => act('tab')}>
              {tab ? 'Open new player' : 'Open tab player'} <ArrowUpRight />
            </button>
          )}
        </div>
        {(tab || invite) && (
          <div className="tabInvite" role="status">
            <Radio />
            <span>
              {tab?.live
                ? 'Sharing with ' + tab.room
                : tab?.claimed
                  ? 'Player open for ' + tab.room + '. Choose a tab in your browser.'
                  : invite
                    ? (invite.opened ? 'Player requested. ' : '') +
                      'The link works once on this computer for 5 minutes.'
                    : 'Waiting for the browser to connect.'}
            </span>
            {invite && !tab?.claimed && (
              <button
                className="see"
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText(invite.url)
                    notify('Private player link copied')
                  } catch {
                    notify('Check clipboard access.')
                  }
                }}
              >
                <Copy />
                Copy link
              </button>
            )}
            <button className="btn" disabled={!!busy} onClick={() => act('stop')}>
              <X />
              {tab?.live ? 'Stop sharing' : tab?.claimed ? 'Disconnect' : 'Cancel link'}
            </button>
          </div>
        )}
        <form
          className="videoSearch"
          onSubmit={(e) => {
            e.preventDefault()
            act('youtube')
          }}
        >
          <Search />
          <input
            type="search"
            aria-label="Search YouTube or paste a video link"
            placeholder="Search YouTube or paste a video link"
            maxLength={300}
            value={query}
            onChange={(e) => edit(e.target.value)}
          />
          <button className="btn" disabled={!!busy}>
            {link || !query.trim() ? 'Open YouTube' : 'Search YouTube'}
            <ArrowUpRight />
          </button>
        </form>
        <p className="videoFine">
          YouTube opens in your browser. Only share tabs you have permission to use. Protected media may
          be unavailable.
        </p>
      </section>
      <details className="videoTips">
        <summary>
          Controls and supported files <ChevronDown />
        </summary>
        <p>
          For local files, try H.264 MP4 with stereo AAC. Open a .srt or .vtt file with the captions
          button. Measure speaker delay before playback if speech looks out of time.
        </p>
        <p>
          <kbd>F</kbd> or double-click for full screen. <kbd>Esc</kbd> to return. <kbd>J</kbd> /{' '}
          <kbd>L</kbd> skip 10 seconds. <kbd>K</kbd> pauses. <kbd>M</kbd> mutes the selected rooms.{' '}
          <kbd>C</kbd> toggles subtitles. Press a number to jump to that tenth of the film.
        </p>
      </details>
    </div>
  )
}
