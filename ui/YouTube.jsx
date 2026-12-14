import React, { useEffect, useRef, useState } from 'react'
import { Clipboard, LoaderCircle, MonitorPlay, Play, Search, X } from 'lucide-react'
import { call, useApp } from './shared'
import { openVideo } from './Video'
import { clampDelay, ONLINE_DELAY_LIMIT } from './picture.mjs'
import './YouTube.css'

const link = /^(?:https?:\/\/|(?:www\.|music\.|m\.)?youtube\.com\/|youtu\.be\/)/i
const videoURL = (id) => 'https://youtu.be/' + id

export default function YouTube({ tabLive }) {
  const { room, group, prefs, show, notify } = useApp()
  const [query, edit] = useState('')
  const [results, list] = useState(null)
  const [pending, setPending] = useState('')
  const [error, fail] = useState(null)
  const input = useRef(null)
  const active = useRef(null)
  const signature = [room?.id, ...group.map((r) => r.id)].join('/')
  const destination = useRef(signature)
  destination.current = signature
  const pasted = link.test(query.trim())
  const delay =
    room &&
    Math.min(
      ONLINE_DELAY_LIMIT,
      clampDelay(
        prefs.webPictureDelay?.[room.coordinator] ?? prefs.pictureDelay?.[room.coordinator],
      ),
    )

  useEffect(() => () => active.current?.abort(), [])
  function cancel() {
    active.current?.abort()
    active.current = null
    setPending('')
    fail(null)
  }
  function update(text) {
    cancel()
    edit(text)
    if (!text.trim()) list(null)
  }
  async function paste() {
    try {
      const s = (await navigator.clipboard.readText()).trim()
      if (!s || s.length > 2048) throw Error()
      update(s)
    } catch {
      notify('Paste a video link into the search field.')
    }
    input.current?.focus()
  }
  async function lookup(text, id = '') {
    cancel()
    const q = text.trim()
    if (!q) {
      input.current?.focus()
      return
    }
    if (id || link.test(q)) {
      if (!room) return show({ type: 'group' })
      if (tabLive) return notify('Stop sharing the current tab first.')
    }
    const task = new AbortController()
    active.current = task
    setPending(id || 'form')
    try {
      const data = await call('film.youtube', { query: q }, task.signal)
      if (task.signal.aborted) return
      if (data?.movie) {
        if (!room || signature !== destination.current) {
          call('film.releaseVideo', { key: data.movie.key }).catch(() => {})
          if (!room) return show({ type: 'group' })
          throw Error('The room changed. Select the video again.')
        }
        openVideo({ ...data.movie, online: true })
      } else {
        list({ q, videos: data?.videos || [] })
      }
    } catch (e) {
      if (!task.signal.aborted)
        fail({
          id,
          retry: e.retry === true,
          message: e.message || 'Couldn’t load this video. Try again.',
        })
    } finally {
      if (active.current === task) {
        active.current = null
        setPending('')
      }
    }
  }

  const feedback = error && (
    <div className="videoError" role="alert">
      {error.message}
      {error.retry && (
        <button
          type="button"
          className="see"
          onClick={() => lookup(error.id ? videoURL(error.id) : query, error.id)}
        >
          Try again
        </button>
      )}
    </div>
  )
  return (
    <section className="tabSource onlineSource" aria-label="YouTube">
      <div className="tabIntro">
        <div>
          <h2>
            <MonitorPlay /> YouTube {room && <small>+{delay} ms</small>}
          </h2>
          <p>
            Search for a video or paste a link. Use Measure in the player to match the picture to
            your room.
          </p>
        </div>
      </div>
      <form
        role="search"
        className="videoSearch"
        onSubmit={(e) => {
          e.preventDefault()
          lookup(query)
        }}
      >
        <Search />
        <input
          ref={input}
          type="search"
          aria-label="Search YouTube or paste a video link"
          placeholder="Search YouTube or paste a video link"
          autoComplete="off"
          spellCheck={false}
          enterKeyHint="search"
          maxLength={2048}
          value={query}
          onChange={(e) => update(e.target.value)}
        />
        <button className="btn pasteVideo" type="button" title="Paste a video link" onClick={paste}>
          <Clipboard /> Paste
        </button>
        {pending === 'form' ? (
          <button type="button" className="btn" onClick={cancel}>
            <LoaderCircle className="videoSpinner" /> Cancel
          </button>
        ) : (
          <button className="btn primary" disabled={!query.trim()}>
            {pasted ? (
              <>
                <Play />
                Open video
              </>
            ) : (
              <>
                <Search />
                Search YouTube
              </>
            )}
          </button>
        )}
      </form>
      <div role="status" className="videoFeedback">
        {!error?.id && feedback}
        {pending === 'form' && <p>{pasted ? 'Opening video…' : 'Searching YouTube…'}</p>}
      </div>
      {results && (
        <div className="ytResults">
          <div className="ytCount">
            <span role="status">
              {results.videos.length ? 'Results for ' : 'No recorded videos found for '}
              <b dir="auto">{results.q}</b>
            </span>
            <button
              className="see"
              onClick={() => {
                update('')
                input.current?.focus()
              }}
            >
              <X /> Clear
            </button>
          </div>
          <div className="ytGrid">
            {results.videos.map(({ id, title, author, duration }) => (
              <div key={id} className="ytResult">
                <button
                  type="button"
                  className="ytChoice"
                  onClick={() => (pending === id ? cancel() : lookup(videoURL(id), id))}
                  aria-label={pending === id ? 'Cancel opening ' + title : 'Watch ' + title}
                >
                  <span className="ytCover">
                    <img
                      loading="lazy"
                      decoding="async"
                      alt=""
                      referrerPolicy="no-referrer"
                      src={'https://i.ytimg.com/vi/' + id + '/mqdefault.jpg'}
                    />
                    <span>{duration}</span>
                    <i className={pending === id ? 'loading' : ''}>
                      {pending === id ? <LoaderCircle className="videoSpinner" /> : <Play />}
                    </i>
                  </span>
                  <strong dir="auto">{title}</strong>
                  <span className="ytAuthor" dir="auto">
                    {pending === id ? 'Opening video…' : author}
                  </span>
                </button>
                {error?.id === id && feedback}
              </div>
            ))}
          </div>
        </div>
      )}
    </section>
  )
}
