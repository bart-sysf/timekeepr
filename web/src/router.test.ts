import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import { alice, backend, example, setUnauthorizedHandler } from '@/test/api-mock'
import { clear, resetSession, session } from '@/lib/session'
import { createAppRouter, installUnauthorizedHandler } from './router'

vi.mock('@/lib/api/client', async () => (await import('@/test/api-mock')).clientModule)

beforeEach(() => {
  localStorage.clear()
  resetSession()
  setUnauthorizedHandler.mockReset()
})

async function go(path: string) {
  const router = createAppRouter(createMemoryHistory())
  await router.push(path)
  return router
}

describe('router guard', () => {
  it('sends an anonymous visitor to the login with the full path', async () => {
    backend({ me: null, orgs: [] })
    const router = await go('/o/example?tab=1')
    expect(router.currentRoute.value.path).toBe('/login')
    expect(router.currentRoute.value.query.redirect).toBe('/o/example?tab=1')
  })

  it('also guards unknown pages', async () => {
    backend({ me: null, orgs: [] })
    const router = await go('/nowhere')
    expect(router.currentRoute.value.path).toBe('/login')
    expect(router.currentRoute.value.query.redirect).toBe('/nowhere')
  })

  it('lets an anonymous visitor reach the login', async () => {
    backend({ me: null, orgs: [] })
    const router = await go('/login')
    expect(router.currentRoute.value.path).toBe('/login')
    expect(router.currentRoute.value.query.redirect).toBeUndefined()
  })

  it('sends a signed-in user from the login to /', async () => {
    backend({ me: alice, orgs: [example] })
    const router = await go('/login?redirect=/o/example')
    expect(router.currentRoute.value.path).not.toBe('/login')
  })

  it('does not judge routes while the server is unavailable', async () => {
    backend({ me: alice, meStatus: 503, orgs: [] })
    const router = await go('/o/example')
    expect(session.status).toBe('error')
    expect(router.currentRoute.value.path).toBe('/o/example')
  })

  it('goes to the organization route for a member', async () => {
    backend({ me: alice, orgs: [example] })
    const router = await go('/o/example')
    expect(router.currentRoute.value.path).toBe('/o/example')
  })
})

describe('unauthorized handler', () => {
  it('clears the session and returns to the login with the current page', async () => {
    backend({ me: alice, orgs: [example] })
    const router = await go('/o/example')
    installUnauthorizedHandler(router)
    const handler = setUnauthorizedHandler.mock.calls.at(-1)?.[0] as () => void
    handler()
    expect(session.status).toBe('anonymous')
    await router.isReady()
    await vi.waitFor(() => expect(router.currentRoute.value.path).toBe('/login'))
    expect(router.currentRoute.value.query.redirect).toBe('/o/example')
    // On the login page itself nothing is pushed again.
    clear()
    handler()
    expect(router.currentRoute.value.query.redirect).toBe('/o/example')
  })
})
