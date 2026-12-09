import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { i18n } from '@/i18n'
import { statusFromQuery } from '@/lib/status'
import StatusFilter from './StatusFilter.vue'

async function mountAt(path: string) {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/list', component: { template: '<div />' } }] })
  void router.push(path)
  await router.isReady()
  const wrapper = mount(StatusFilter, { global: { plugins: [router, i18n] } })
  return { wrapper, router }
}

describe('StatusFilter', () => {
  it('is a radio group of Active, Archived and All, with the query as its value', async () => {
    const { wrapper } = await mountAt('/list?status=archived')
    expect(wrapper.find('[role="radiogroup"]').exists()).toBe(true)
    expect(wrapper.findAll('label').map((l) => l.text())).toEqual(['Active', 'Archived', 'All'])
    expect((wrapper.find('[data-testid="status-archived"]').element as HTMLInputElement).checked).toBe(true)
    expect((wrapper.find('[data-testid="status-active"]').element as HTMLInputElement).checked).toBe(false)
  })

  it('defaults to active for a missing or unknown value', async () => {
    expect(statusFromQuery({})).toBe('active')
    expect(statusFromQuery({ status: 'nonsense' })).toBe('active')
    const { wrapper } = await mountAt('/list?status=nonsense')
    expect((wrapper.find('[data-testid="status-active"]').element as HTMLInputElement).checked).toBe(true)
  })

  it('writes the choice to ?status= and drops it for active', async () => {
    const { wrapper, router } = await mountAt('/list?other=1')
    await wrapper.find('[data-testid="status-all"]').setValue(true)
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ other: '1', status: 'all' })
    await wrapper.find('[data-testid="status-active"]').setValue(true)
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ other: '1' })
  })
})
