import React, { useCallback, useEffect, useRef, useState } from 'react'
import { ArrowUpCircle, ExternalLink, RefreshCw } from 'lucide-react'
import { version } from '../package.json'
import { call, useApp } from './shared'
import { validVersion, newer, remaining } from './releases.mjs'
import './Updates.css'

// One controller for the whole app. Changing pages never starts a new check.
// Persist the most recent attempt even if the network is down.
export function useUpdates(prefs, patch) {
  const enabled = prefs.checkUpdates === true
  const { latest, checked, attempt } = prefs.updateInfo || {}
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const pending = useRef(false)
  const check = useCallback(async () => {
    if (pending.current) return
    pending.current = true
    setBusy(true)
    setError('')
    const at = Date.now()
    try {
      const next = await call('updates.check')
      if (!validVersion(next)) throw Error('Couldn’t verify the published version.')
      patch({ updateInfo: { latest: next, checked: at, attempt: at } })
    } catch (err) {
      setError(err.message || 'Couldn’t check GitHub. Try again later.')
      patch((p) => ({ updateInfo: { ...p.updateInfo, attempt: at } }))
    } finally {
      pending.current = false
      setBusy(false)
    }
  }, [patch])
  useEffect(() => {
    if (!enabled || busy) return
    let timer
    function schedule() {
      clearTimeout(timer)
      if (document.hidden) return
      const delay = remaining(Date.now(), attempt)
      timer = setTimeout(
        () => {
          if (!document.hidden) check()
        },
        Math.max(delay, 2500),
      )
    }
    schedule()
    document.addEventListener('visibilitychange', schedule)
    return () => {
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', schedule)
    }
  }, [enabled, busy, attempt, check])
  return {
    available: newer(latest, version),
    enabled,
    latest,
    checked,
    attempt,
    busy,
    error,
    check,
  }
}

export function Updates() {
  const { updates, patch, notify } = useApp()
  const { available, enabled, latest, checked, attempt, busy, error, check } = updates
  const failed =
    error || (attempt && attempt !== checked ? 'Last check failed. Try again later.' : '')
  async function view() {
    try {
      await call('updates.view', { version: available ? latest : '' })
    } catch (e) {
      notify(e.message)
    }
  }
  return (
    <div className="block releaseBlock">
      <div className="releaseHead">
        <h2>
          <ArrowUpCircle aria-hidden="true" /> SoYes {version}
        </h2>
        <div className="releaseActions">
          <button className="btn" disabled={busy} onClick={check}>
            <RefreshCw aria-hidden="true" /> {busy ? 'Checking…' : 'Check for updates'}
          </button>
          {(available || failed) && (
            <button className={available ? 'btn primary' : 'btn'} onClick={view}>
              {available ? 'View ' + latest : 'View releases'} <ExternalLink aria-hidden="true" />
            </button>
          )}
        </div>
      </div>
      <div role="status" aria-live="polite">
        {available && <strong>SoYes {latest} is available.</strong>}
        {failed ? (
          <span>{failed}</span>
        ) : checked && validVersion(latest) ? (
          <span>
            {!available &&
              (latest === version ? 'You’re up to date. ' : 'You’re ahead of the latest release. ')}
            Last checked{' '}
            {new Date(checked).toLocaleString(undefined, {
              dateStyle: 'medium',
              timeStyle: 'short',
            })}
            .
          </span>
        ) : null}
      </div>
      <label className="setting">
        <span>
          <b>Check daily while SoYes is open</b>
          <small>Checks GitHub for new versions. You choose when to download and install them.</small>
        </span>
        <input
          type="checkbox"
          aria-label="Check daily while SoYes is open"
          checked={enabled}
          onChange={(e) => patch({ checkUpdates: e.target.checked })}
        />
      </label>
    </div>
  )
}
