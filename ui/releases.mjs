const release = /^(0|[1-9]\d{0,5})(\.(0|[1-9]\d{0,5})){2}$/
export const validVersion = (s) => typeof s === 'string' && release.test(s)
export function newer(candidate, current) {
  if (!validVersion(candidate) || !validVersion(current)) return false
  const a = candidate.split('.').map(Number)
  const b = current.split('.').map(Number)
  for (let i = 0; i < 3; i++) if (a[i] !== b[i]) return a[i] > b[i]
  return false
}
export const day = 86400000
export function remaining(now, last) {
  if (!Number.isSafeInteger(last) || last < 1 || last > now) return 0
  return Math.max(0, day - (now - last))
}
