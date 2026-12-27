// The week rows without entries that this browser remembers. This module imports
// nothing, so the session can use it.

export const WEEK_ROWS_PREFIX = 'timekeepr.weekRows.'

/** Removes the remembered rows of every user, organization and week. */
export function forgetWeekRows(): void {
  try {
    for (let i = window.localStorage.length - 1; i >= 0; i--) {
      const key = window.localStorage.key(i)
      if (key?.startsWith(WEEK_ROWS_PREFIX)) window.localStorage.removeItem(key)
    }
  } catch {
    // Storage can be blocked; then nothing was remembered.
  }
}
