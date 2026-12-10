import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createAppI18n } from '@/i18n'
import type { Entry } from '@/lib/entries'
import type { EntryOptions } from '@/lib/entryOptions'
import { example, get, ok } from '@/test/api-mock'
import EntryHistoryDialog from './EntryHistoryDialog.vue'

vi.mock('@/lib/api/client', async () => (await import('@/test/api-mock')).clientModule)

const item = (action: string, changes: Record<string, unknown>) => ({
  occurred_at: '2026-12-10T09:00:00.000Z',
  action,
  actor: { kind: 'user', id: 'u1', display_name: 'Alice Example' },
  source: 'ui',
  changes,
})

describe('EntryHistoryDialog', () => {
  afterEach(() => get.mockReset())

  it('labels processed and reopened history items', async () => {
    get.mockResolvedValue(
      ok({
        items: [
          item('processed', { processed_at: '2026-12-10T09:00:00.000Z' }),
          item('reopened', { processed_at: '2026-12-10T09:00:00.000Z', processed_by: 'u1' }),
        ],
      }),
    )
    for (const [locale, labels] of [
      ['en', ['Processed', 'Reopened']],
      ['nl', ['Verwerkt', 'Heropend']],
    ] as const) {
      const options: EntryOptions = { members: [], customers: [], projects: [], workTypes: [], routes: [] }
      const wrapper = mount(EntryHistoryDialog, {
        props: { entry: { kind: 'time', id: 't1' } as Entry, org: example, options },
        global: { plugins: [createAppI18n(locale)] },
      })
      await flushPromises()
      const items = wrapper.findAll('[data-testid="history-item"]')
      expect(items.map((i) => i.find('strong').text())).toEqual(labels)
      expect(wrapper.find('[data-testid="history-line"]').exists()).toBe(false)
      wrapper.unmount()
    }
  })
})
