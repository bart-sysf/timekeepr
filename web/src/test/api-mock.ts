import { vi } from 'vitest'
import type { Me, Organization } from '@/lib/session'

export const get = vi.fn()
export const post = vi.fn()
export const patch = vi.fn()
export const put = vi.fn()
export const del = vi.fn()
export const setUnauthorizedHandler = vi.fn()

/** The module that replaces '@/lib/api/client' in component tests. */
export const clientModule = {
  api: {
    GET: (...args: unknown[]) => get(...args),
    POST: (...args: unknown[]) => post(...args),
    PATCH: (...args: unknown[]) => patch(...args),
    PUT: (...args: unknown[]) => put(...args),
    DELETE: (...args: unknown[]) => del(...args),
  },
  setUnauthorizedHandler: (...args: unknown[]) => setUnauthorizedHandler(...args),
}

export const ok = (data: unknown, status = 200) => ({ data, response: { status } })
export const fail = (status: number) => ({ error: { error: { code: 'x', message: 'x' } }, response: { status } })

export const alice: Me = {
  id: '0193b6a2-7c1e-7d3a-9f00-2b6d8e4a1c55',
  username: 'alice',
  display_name: 'Alice Example',
  preferences: { language: null, theme: null },
}

export const example: Organization = { id: '0193b6a2-0000-7000-8000-000000000001', name: 'Example Company', slug: 'example', timezone: 'Europe/Amsterdam', archived: false, version: 1 }
export const sample: Organization = { id: '0193b6a2-0000-7000-8000-000000000002', name: 'Sample Studio', slug: 'sample', timezone: 'Europe/Amsterdam', archived: false, version: 1 }

export interface Backend {
  me: Me | null
  meStatus?: number
  orgs: Organization[]
  orgsStatus?: number
  loginStatus?: number
  loginThrows?: boolean
}

const noTime = { total_minutes: 0, billable_minutes: 0, non_billable_minutes: 0, processed_minutes: 0, unprocessed_minutes: 0 }
const noMileage = { total_meters: 0, billable_meters: 0, non_billable_meters: 0, processed_meters: 0, unprocessed_meters: 0 }

/** What the Overview reads, in an organization with nothing registered. */
function overviewRead(path: string): object | undefined {
  const route = /^\/organizations\/[^/]+\/(.+)$/.exec(path)?.[1]
  if (route === 'reports/summary') return { time: noTime, mileage: noMileage, by_project: [] }
  if (route === 'reports/outstanding') return { time_minutes: 0, mileage_meters: 0, oldest_work_date: null, by_project: [] }
  if (route === 'annual-hours-targets') return { year: 2026, items: [] }
  if (route === 'entries') return { items: [], next_offset: null, totals: { count: 0, time_minutes: 0, mileage_meters: 0 } }
  return undefined
}

/** Makes the mocked client answer like the server for the given state. */
export function backend(state: Backend): Backend {
  get.mockReset()
  post.mockReset()
  patch.mockReset()
  put.mockReset()
  del.mockReset()
  get.mockImplementation(async (path: string) => {
    if (path === '/meta') return ok({ api_version: 'v1', version: '1.2.3' })
    if (path === '/me') {
      if (state.meStatus) return fail(state.meStatus)
      // A new object every time, like the real client.
      return state.me ? ok({ ...state.me }) : fail(401)
    }
    if (path === '/organizations') return state.orgsStatus ? fail(state.orgsStatus) : ok({ items: state.orgs })
    const empty = overviewRead(path)
    if (empty) return ok(empty)
    throw new Error(`unexpected GET ${path}`)
  })
  post.mockImplementation(async (path: string) => {
    if (path === '/auth/login') {
      if (state.loginThrows) throw new Error('offline')
      if (state.loginStatus && state.loginStatus !== 200) return fail(state.loginStatus)
      return ok({ ...(state.me ?? alice) })
    }
    if (path === '/auth/logout') return { response: { status: 204 } }
    throw new Error(`unexpected POST ${path}`)
  })
  patch.mockImplementation(async () => ok({}))
  return state
}
