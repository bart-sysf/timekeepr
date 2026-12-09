export const LAST_ORG_KEY = 'timekeepr.lastOrganization'

export function readLastOrg(): string | null {
  try {
    return window.localStorage.getItem(LAST_ORG_KEY)
  } catch {
    return null
  }
}

export function writeLastOrg(slug: string): void {
  try {
    window.localStorage.setItem(LAST_ORG_KEY, slug)
  } catch {
    // Storage can be blocked; the landing organization then falls back to the first one.
  }
}
