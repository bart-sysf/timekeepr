import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { readLastOrg } from '@/lib/lastOrganization'
import { resetSession, session } from '@/lib/session'
import { alice, backend, example, get, sample } from '@/test/api-mock'
import { useCurrentOrg } from './useCurrentOrg'

vi.mock('@/lib/api/client', async () => (await import('@/test/api-mock')).clientModule)

async function mountAt(path: string) {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/o/:orgSlug', component: { template: '<div />' } }] })
  void router.push(path)
  await router.isReady()
  const probe = defineComponent({
    setup() {
      const { org, checking } = useCurrentOrg()
      return () => h('p', `${org.value?.slug ?? 'none'} ${checking.value ? 'checking' : 'done'}`)
    },
  })
  const wrapper = mount(probe, { global: { plugins: [router] } })
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  localStorage.clear()
  resetSession()
})

describe('useCurrentOrg', () => {
  it('finds the organization by slug and remembers it', async () => {
    backend({ me: alice, orgs: [example, sample] })
    session.organizations = [example, sample]
    const wrapper = await mountAt('/o/sample')
    expect(wrapper.text()).toBe('sample done')
    expect(readLastOrg()).toBe('sample')
    expect(get).not.toHaveBeenCalledWith('/organizations')
  })

  it('refreshes the list once for an unknown slug before giving up', async () => {
    backend({ me: alice, orgs: [example, sample] })
    session.organizations = [example]
    const wrapper = await mountAt('/o/sample')
    expect(get.mock.calls.filter(([path]) => path === '/organizations')).toHaveLength(1)
    expect(wrapper.text()).toBe('sample done')
  })

  it('reports no organization when the slug stays unknown', async () => {
    backend({ me: alice, orgs: [example] })
    session.organizations = [example]
    const wrapper = await mountAt('/o/unknown')
    expect(wrapper.text()).toBe('none done')
    expect(get.mock.calls.filter(([path]) => path === '/organizations')).toHaveLength(1)
  })
})
