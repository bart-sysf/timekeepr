import createClient from 'openapi-fetch'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { paths } from './schema'
import { setUnauthorizedHandler, unauthorizedMiddleware } from './client'

afterEach(() => setUnauthorizedHandler(undefined))

// The same middleware as the app's client, on a client with an absolute URL and a stubbed fetch.
let status = 200
const api = createClient<paths>({
  baseUrl: 'http://localhost/api/v1',
  fetch: async () => new Response('{}', { status, headers: { 'content-type': 'application/json' } }),
})
api.use(unauthorizedMiddleware)

function stubStatus(next: number) {
  status = next
}

describe('unauthorized middleware', () => {
  it('reports a 401 from an ordinary request', async () => {
    const handler = vi.fn()
    setUnauthorizedHandler(handler)
    stubStatus(401)
    await api.GET('/organizations')
    expect(handler).toHaveBeenCalledTimes(1)
  })

  it('leaves the 401s of /me and login to their callers', async () => {
    const handler = vi.fn()
    setUnauthorizedHandler(handler)
    stubStatus(401)
    await api.GET('/me')
    await api.POST('/auth/login', { body: { username: 'a', password: 'b' } })
    expect(handler).not.toHaveBeenCalled()
  })

  it('ignores other statuses', async () => {
    const handler = vi.fn()
    setUnauthorizedHandler(handler)
    stubStatus(500)
    await api.GET('/organizations')
    stubStatus(404)
    await api.GET('/organizations')
    expect(handler).not.toHaveBeenCalled()
  })
})
