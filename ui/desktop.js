import { call } from './shared'

const bridge = window.webkit?.messageHandlers?.soyes
export const native = Boolean(bridge)
let next = 1
const pending = new Map()
window.addEventListener('soyes-result', ({ detail: { id, data, error } }) => {
  const promise = pending.get(id)
  if (!promise) return
  pending.delete(id)
  if (error) promise.reject(Error(error))
  else promise.resolve(data)
})

export function desktop(op, args = {}) {
  if (!native) throw Error('Choose a mounted Mac folder, or launch the desktop app to connect to SMB.')
  return new Promise((resolve, reject) => {
    const id = next++
    pending.set(id, { resolve, reject })
    bridge.postMessage({ op, id, ...args })
  })
}

export const networkPath = (value) => /^(?:smb:)?\/\//i.test(value) || value.startsWith('\\\\')

async function connectShare(share) {
  const resolve = async () => (await call('catalog.resolveShare', { path: share })).path
  const path = await resolve()
  if (path) return path
  // Finder owns the authentication prompt. Never pass credentials to the controller.
  const [server, name] = share.slice(2).split('/')
  await desktop('mount', { url: 'smb://' + server + '/' + encodeURIComponent(name) })
  for (let attempt = 0; attempt < 75; ++attempt) {
    await new Promise((resolve) => setTimeout(resolve, 800))
    const path = await resolve()
    if (path) return path
  }
  throw Error(
    'The share did not appear in Finder. Connect it with ⌘ K in Finder, then choose the mounted folder under Locations.',
  )
}

export async function connectFolders(roots, auto = false) {
  const resolved = []
  for (const r of roots) {
    let path = r.path.trim()
    let share = r.share?.trim() || ''
    if (networkPath(path)) {
      share = (await call('catalog.parseShare', { path })).share
      path = await connectShare(share)
    } else if (!auto && native && share && path.startsWith('/Volumes/')) {
      // Do not prompt or remap a sleeping network volume during a background scan.
      const current = await call('catalog.mountStatus', { path })
      if (!current.mounted) path = await connectShare(share)
    }
    resolved.push({ kind: r.kind, path, share })
  }
  return resolved
}
