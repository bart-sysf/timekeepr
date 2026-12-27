import { reactive } from 'vue'
import { setLocale } from '@/i18n'
import { setTheme } from '@/composables/useTheme'
import { api } from '@/lib/api/client'
import type { components } from '@/lib/api/schema'
import { forgetWeekRows } from '@/lib/weekRowsStorage'

export type Me = components['schemas']['Me']
export type Organization = components['schemas']['Organization']
export type PreferencesPatch = components['schemas']['PreferencesPatch']
export type LoginResult = 'ok' | 'invalid' | 'rate_limited' | 'error'

interface SessionState {
  status: 'unknown' | 'anonymous' | 'authenticated' | 'error'
  me: Me | null
  organizations: Organization[]
}

export const session = reactive<SessionState>({ status: 'unknown', me: null, organizations: [] })

let loaded: Promise<void> | null = null

/** Sets the user's saved language and theme locally, without saving them back. */
export function applyServerPreferences(me: Me): void {
  if (me.preferences.language) setLocale(me.preferences.language)
  if (me.preferences.theme) setTheme(me.preferences.theme)
}

/** Forgets the signed-in user. */
export function clear(): void {
  session.status = 'anonymous'
  session.me = null
  session.organizations = []
  loaded = Promise.resolve()
}

/** Back to the state of a fresh page load; for tests. */
export function resetSession(): void {
  session.status = 'unknown'
  session.me = null
  session.organizations = []
  loaded = null
}

async function fetchOrganizations(): Promise<Organization[] | null> {
  const { data } = await api.GET('/organizations')
  return data?.items ?? null
}

async function enter(me: Me): Promise<boolean> {
  const organizations = await fetchOrganizations()
  if (!organizations) return false
  session.me = me
  session.organizations = organizations
  session.status = 'authenticated'
  applyServerPreferences(me)
  return true
}

// A 401 in the middle of loading has already ended the session; that is not "unavailable".
function markError(): void {
  if (session.status !== 'anonymous') session.status = 'error'
}

async function load(): Promise<void> {
  try {
    const { data, response } = await api.GET('/me')
    if (response.status === 401) return clear()
    if (!data || !(await enter(data))) markError()
  } catch {
    markError()
  }
}

/** Loads the session once per page load. */
export function ensureLoaded(): Promise<void> {
  loaded ??= load()
  return loaded
}

/** Loads the session again, for the retry button. */
export function reload(): Promise<void> {
  loaded = load()
  return loaded
}

/** Fetches the organization list again, for a slug that is not in it. */
export async function refreshOrganizations(): Promise<void> {
  try {
    const organizations = await fetchOrganizations()
    if (organizations) session.organizations = organizations
  } catch {
    // The old list stays; the caller shows not found.
  }
}

export async function login(username: string, password: string): Promise<LoginResult> {
  try {
    const { data, response } = await api.POST('/auth/login', { body: { username, password } })
    if (response.status === 401) return 'invalid'
    if (response.status === 429) return 'rate_limited'
    if (!data || !(await enter(data))) return 'error'
    loaded = Promise.resolve()
    return 'ok'
  } catch {
    return 'error'
  }
}

export async function logout(): Promise<void> {
  try {
    await api.POST('/auth/logout')
  } catch {
    // The cookie may stay, but this visit is over either way.
  }
  clear()
  // Not in clear(): an expired session keeps the rows.
  forgetWeekRows()
}

/** Saves a changed theme or language for the signed-in user. A failure keeps the local choice. */
export async function savePreferences(patch: PreferencesPatch): Promise<void> {
  if (session.status !== 'authenticated') return
  try {
    await api.PATCH('/me/preferences', { body: patch })
  } catch {
    // The choice stays on this device.
  }
}
