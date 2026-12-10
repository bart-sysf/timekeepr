import { describe, expect, it, vi } from 'vitest'
import { del, post } from '@/test/api-mock'
import { call } from './catalog'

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
