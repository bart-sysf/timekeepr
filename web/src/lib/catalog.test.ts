import { describe, expect, it, vi } from 'vitest'
import { del, post } from '@/test/api-mock'
import { call, groupByCustomer, matchesSearch, type Project } from './catalog'

vi.mock('@/lib/api/client', async () => (await import('@/test/api-mock')).clientModule)

const refuse = (code: string, items?: unknown) => ({ error: { error: { code, message: 'x', items } }, response: { status: 409 } })

describe('call', () => {
  it('treats 204 without a body as success (R19)', async () => {
    del.mockResolvedValue({ response: { status: 204 } })
    await expect(call('DELETE', '/x')).resolves.toEqual({ ok: true, data: undefined })
  })

  it('still needs a body from other successful statuses', async () => {
    del.mockResolvedValue({ response: { status: 200 } })
    await expect(call('DELETE', '/x')).resolves.toMatchObject({ ok: false, status: 200 })
  })

  it('keeps the refused items of a stale selection', async () => {
    const items = [{ kind: 'time', id: 'e1', reason: 'version_conflict' }]
    post.mockResolvedValue(refuse('selection_stale', items))
    await expect(call('POST', '/x', { body: {} })).resolves.toMatchObject({ ok: false, status: 409, code: 'selection_stale', items })
  })

  it('has no items for other failures', async () => {
    post.mockResolvedValue(refuse('organization_archived', [{}]))
    const result = await call('POST', '/x', { body: {} })
    expect(result).not.toHaveProperty('items')
  })
})

describe('matchesSearch', () => {
  it('matches every word in any text, ignoring case and accents', () => {
    expect(matchesSearch('', 'Anything')).toBe(true)
    expect(matchesSearch('  ', 'Anything')).toBe(true)
    expect(matchesSearch('web', 'Website maintenance', 'Example Corp')).toBe(true)
    expect(matchesSearch('example web', 'Website maintenance', 'Example Corp')).toBe(true)
    expect(matchesSearch('CAFE', 'Café Noord')).toBe(true)
    expect(matchesSearch('café', 'Cafe Noord')).toBe(true)
    expect(matchesSearch('web shop', 'Website maintenance', 'Example Corp')).toBe(false)
  })
})

describe('groupByCustomer', () => {
  const project = (name: string, customer: { id: string; name: string } | null) => ({ id: name, name, customer }) as unknown as Project
  it('groups by customer name with internal projects last, each sorted by name', () => {
    const groups = groupByCustomer([
      project('Zeta', { id: 'c2', name: 'Beta Ltd' }),
      project('Ops', null),
      project('Alpha', { id: 'c2', name: 'Beta Ltd' }),
      project('Site', { id: 'c1', name: 'Acme' }),
    ])
    expect(groups.map((g) => [g.key, g.name, g.projects.map((p) => p.name)])).toEqual([
      ['c1', 'Acme', ['Site']],
      ['c2', 'Beta Ltd', ['Alpha', 'Zeta']],
      ['', null, ['Ops']],
    ])
  })
})
