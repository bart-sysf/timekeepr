import { describe, expect, it, vi } from 'vitest'
import { post } from '@/test/api-mock'
import { call } from './catalog'

vi.mock('@/lib/api/client', async () => (await import('@/test/api-mock')).clientModule)

const refuse = (code: string, items?: unknown) => ({ error: { error: { code, message: 'x', items } }, response: { status: 409 } })

describe('call', () => {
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
