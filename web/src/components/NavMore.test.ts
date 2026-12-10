import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import App from '@/App.vue'
import { i18n, setLocale } from '@/i18n'
import { resetSession } from '@/lib/session'
import { createAppRouter } from '@/router'
import { alice, backend, example } from '@/test/api-mock'

vi.mock('@/lib/api/client', async () => (await import('@/test/api-mock')).clientModule)

const mounted: VueWrapper[] = []
afterEach(() => {
  while (mounted.length) mounted.pop()?.unmount()
})
beforeEach(() => {
  localStorage.clear()
  setLocale('en')
  resetSession()
  document.body.innerHTML = ''
})

async function open(path = '/o/example') {
  backend({ me: alice, orgs: [example] })
  const router = createAppRouter(createMemoryHistory())
  void router.push(path)
  await router.isReady()
  const wrapper = mount(App, { global: { plugins: [router, i18n] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  const menu = wrapper.get<HTMLDetailsElement>('[data-testid="nav-more"]')
  return { wrapper, router, menu }
}

async function expand(menu: Awaited<ReturnType<typeof open>>['menu']) {
  menu.element.open = true
  await menu.trigger('toggle')
}

describe('NavMore', () => {
  it('closes on Escape and returns focus to its summary', async () => {
    const { menu } = await open()
    await expand(menu)
    ;(menu.get('a').element as HTMLElement).focus()
    await menu.get('a').trigger('keydown', { key: 'Escape' })
    expect(menu.element.open).toBe(false)
    expect(document.activeElement).toBe(menu.get('summary').element)
  })

  it('closes on a click outside', async () => {
    const { menu } = await open()
    await expand(menu)
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    expect(menu.element.open).toBe(false)
  })

  it('closes when one of its links is followed', async () => {
    const { menu, router } = await open()
    await expand(menu)
    await menu.findAll('a')[0]!.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/o/example/reports')
    expect(menu.element.open).toBe(false)
  })

  it.each(['/o/example/reports', '/o/example/customers', '/o/example/customers/c1', '/o/example/settings'])('is active on %s', async (path) => {
    const { menu } = await open(path)
    expect(menu.classes()).toContain('is-active')
  })

  it('is not active on the daily pages', async () => {
    const { menu } = await open('/o/example/entries')
    expect(menu.classes()).not.toContain('is-active')
  })
})
