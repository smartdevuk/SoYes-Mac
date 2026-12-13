import { desktop, native } from './desktop'
export const nativeScreen = native
export async function setScreen(mode) {
  const value = await desktop('movieScreen', { mode })
  return value === true || value === 'enter'
}
