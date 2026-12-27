import { beforeEach, describe, expect, it, vi } from 'vitest'
import { setLocale } from '@/i18n'
import { alice, backend, example, get, patch, post, sample } from '@/test/api-mock'
import {
  applyServerPreferences, clear, ensureLoaded, login, logout, refreshOrganizations, reload, resetSession, savePreferences, session,
} from './session'

vi.mock('@/lib/api/client', async () => (await import('@/test/api-mock')).clientModule)

beforeEach(() => {
  localStorage.clear()
  setLocale('en')
  resetSession()
})

describe('ensureLoaded', () => {
  it('is anonymous on a 401 and does not ask for organizations', async () => {
    backend({ me: null, orgs: [] })
    await ensureLoaded()
    expect(session.status).toBe('anonymous')
    expect(get).toHaveBeenCalledTimes(1)
  })

  it('loads the user and organizations once per page load', async () => {
    backend({ me: alice, orgs: [example, sample] })
    await ensureLoaded()
    await ensureLoaded()
    expect(session.status).toBe('authenticated')
    expect(session.me?.username).toBe('alice')
    expect(session.organizations.map((o) => o.slug)).toEqual(['example', 'sample'])
    expect(get.mock.calls.map((c) => c[0])).toEqual(['/me', '/organizations'])
  })

  it.each([500, 503])('is an error on a %i from /me', async (status) => {
    backend({ me: alice, meStatus: status, orgs: [] })
    await ensureLoaded()
    expect(session.status).toBe('error')
  })

  it('is an error when the organizations cannot be loaded', async () => {
    backend({ me: alice, orgs: [], orgsStatus: 500 })
    await ensureLoaded()
    expect(session.status).toBe('error')
  })

  it('stays anonymous when the session ends between /me and /organizations', async () => {
    backend({ me: alice, orgs: [] })
    get.mockImplementation(async (path: string) => {
      if (path === '/me') return { data: alice, response: { status: 200 } }
      clear() // what the unauthorized handler does on the 401
      return { error: {}, response: { status: 401 } }
    })
    await ensureLoaded()
    expect(session.status).toBe('anonymous')
  })

  it('is an error on a network failure, and reload retries', async () => {
    const state = backend({ me: alice, orgs: [example] })
    get.mockRejectedValueOnce(new Error('offline'))
    await ensureLoaded()
    expect(session.status).toBe('error')
    await ensureLoaded()
    expect(session.status).toBe('error')
    await reload()
    expect(session.status).toBe('authenticated')
    expect(state.orgs).toHaveLength(1)
  })

  it("applies the user's saved preferences without saving them back", async () => {
    backend({ me: { ...alice, preferences: { language: 'nl', theme: 'dark' } }, orgs: [] })
    await ensureLoaded()
    expect(document.documentElement.lang).toBe('nl')
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(patch).not.toHaveBeenCalled()
  })
})

describe('applyServerPreferences', () => {
  it('keeps the local choice for null values', () => {
    setLocale('nl')
    applyServerPreferences(alice)
    expect(document.documentElement.lang).toBe('nl')
    applyServerPreferences({ ...alice, preferences: { language: 'en', theme: null } })
    expect(document.documentElement.lang).toBe('en')
  })
})

describe('login', () => {
  it('signs in and loads the organizations', async () => {
    backend({ me: alice, orgs: [example] })
    expect(await login('alice', 'secret-password-1')).toBe('ok')
    expect(post).toHaveBeenCalledWith('/auth/login', { body: { username: 'alice', password: 'secret-password-1' } })
    expect(session.status).toBe('authenticated')
    expect(session.organizations).toHaveLength(1)
    await ensureLoaded()
    expect(get).toHaveBeenCalledTimes(1) // only /organizations from the login
  })

  it.each([
    [401, 'invalid'],
    [429, 'rate_limited'],
    [500, 'error'],
  ])('maps a %i to %s', async (status, result) => {
    backend({ me: alice, orgs: [], loginStatus: status })
    expect(await login('alice', 'x')).toBe(result)
    expect(session.status).not.toBe('authenticated')
  })

  it('maps a network failure to error', async () => {
    backend({ me: alice, orgs: [], loginThrows: true })
    expect(await login('alice', 'x')).toBe('error')
  })
})

describe('logout and clear', () => {
  it('clears the session even when the request fails', async () => {
    backend({ me: alice, orgs: [example] })
    await ensureLoaded()
    post.mockRejectedValueOnce(new Error('offline'))
    await logout()
    expect(post).toHaveBeenCalledWith('/auth/logout')
    expect(session.status).toBe('anonymous')
    expect(session.me).toBeNull()
    expect(session.organizations).toEqual([])
  })

  it('clear does not trigger a new load', async () => {
    backend({ me: alice, orgs: [] })
    clear()
    await ensureLoaded()
    expect(get).not.toHaveBeenCalled()
  })
})

describe('savePreferences', () => {
  it('sends the patch only while signed in', async () => {
    backend({ me: null, orgs: [] })
    await ensureLoaded()
    await savePreferences({ theme: 'dark' })
    expect(patch).not.toHaveBeenCalled()
    backend({ me: alice, orgs: [] })
    await reload()
    await savePreferences({ theme: 'dark' })
    expect(patch).toHaveBeenCalledWith('/me/preferences', { body: { theme: 'dark' } })
  })

  it('swallows a failed save', async () => {
    backend({ me: alice, orgs: [] })
    await reload()
    patch.mockRejectedValueOnce(new Error('offline'))
    await expect(savePreferences({ language: 'nl' })).resolves.toBeUndefined()
  })
})

describe('refreshOrganizations', () => {
  it('replaces the list, and keeps it on a failure', async () => {
    const state = backend({ me: alice, orgs: [example] })
    await ensureLoaded()
    state.orgs = [example, sample]
    await refreshOrganizations()
    expect(session.organizations).toHaveLength(2)
    state.orgsStatus = 500
    await refreshOrganizations()
    expect(session.organizations).toHaveLength(2)
  })
})

describe('logout and remembered week rows', () => {
  const rows = ['alice.org-a.2026-11-30', 'alice.org-a.2026-12-07', 'bob.org-b.2026-12-14'].map((k) => `timekeepr.weekRows.${k}`)
  const kept = ['timekeepr.theme', 'timekeepr.locale', 'timekeepr.lastOrganization', 'timekeepr.lastEntry.alice.org-a']
  const fill = () => [...rows, ...kept].forEach((key) => localStorage.setItem(key, 'x'))
  const keys = () => Object.keys(localStorage).sort()

  it.each([false, true])('removes them all (request fails: %s)', async (fails) => {
    backend({ me: alice, orgs: [] })
    if (fails) post.mockRejectedValue(new Error('offline'))
    fill()
    await logout()
    expect(keys()).toEqual([...kept].sort())
  })

  it('keeps them when a session expires', () => {
    fill()
    clear()
    expect(keys()).toEqual([...rows, ...kept].sort())
  })
})
