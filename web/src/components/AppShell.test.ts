import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import App from '@/App.vue'
import { i18n, setLocale } from '@/i18n'
import { createAppRouter } from '@/router'

const get = vi.fn()
vi.mock('@/lib/api/client', () => ({ api: { GET: (...args: unknown[]) => get(...args) } }))

async function mountApp(path = '/') {
  const router = createAppRouter(createMemoryHistory())
  router.push(path)
  await router.isReady()
  const wrapper = mount(App, { global: { plugins: [router, i18n] }, attachTo: document.body })
  await flushPromises()
  return { wrapper, router }
}

beforeEach(() => {
  localStorage.clear()
  setLocale('en')
  get.mockReset()
  get.mockResolvedValue({ data: { api_version: 'v1', version: '1.2.3' } })
  document.body.innerHTML = ''
})

describe('AppShell', () => {
  it('renders the skip link first, then landmarks', async () => {
    const { wrapper } = await mountApp()
    const focusable = (wrapper.element as HTMLElement).querySelectorAll<HTMLElement>('a[href], summary, input, button')
    expect(focusable[0]?.getAttribute('data-testid')).toBe('skip-link')
    expect(focusable[0]?.getAttribute('href')).toBe('#main')
    expect(wrapper.find('header').exists()).toBe(true)
    expect(wrapper.find('nav[aria-label="Main"]').exists()).toBe(true)
    expect(wrapper.findAll('nav a')).toHaveLength(1)
    expect(wrapper.find('nav a').text()).toBe('Overview')
    expect(wrapper.find('main#main').exists()).toBe(true)
    expect(wrapper.find('footer').exists()).toBe(true)
  })

  it('keeps theme and language in a settings menu that closes on Escape', async () => {
    const { wrapper } = await mountApp()
    const menu = wrapper.find('details[data-testid="settings-menu"]')
    expect(menu.find('summary').text()).toBe('Settings')
    expect((menu.element as HTMLDetailsElement).open).toBe(false)
    ;(menu.element as HTMLDetailsElement).open = true
    await menu.trigger('keydown', { key: 'Escape' })
    expect((menu.element as HTMLDetailsElement).open).toBe(false)
  })

  it('groups theme and language radios in labelled fieldsets', async () => {
    const { wrapper } = await mountApp()
    const sets = wrapper.findAll('fieldset')
    expect(sets).toHaveLength(2)
    expect(sets.map((s) => s.find('legend').text())).toEqual(['Theme', 'Language'])
    for (const id of ['theme-system', 'theme-light', 'theme-dark', 'locale-en', 'locale-nl']) {
      const input = wrapper.find(`[data-testid="${id}"]`)
      expect(input.attributes('type')).toBe('radio')
      expect(wrapper.find(`label[for="${input.attributes('id')}"]`).exists()).toBe(true)
    }
  })

  it('switches theme and remembers it', async () => {
    const { wrapper } = await mountApp()
    await wrapper.find('[data-testid="theme-dark"]').setValue(true)
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(localStorage.getItem('timekeepr.theme')).toBe('dark')
    await wrapper.find('[data-testid="theme-light"]').setValue(true)
    expect(document.documentElement.dataset.theme).toBe('light')
  })

  it('switches language without a reload and updates html lang', async () => {
    const { wrapper } = await mountApp()
    await wrapper.find('[data-testid="locale-nl"]').setValue(true)
    expect(document.documentElement.lang).toBe('nl')
    expect(wrapper.find('nav a').text()).toBe('Overzicht')
    expect(wrapper.find('[data-testid="skip-link"]').text()).toBe('Ga naar de inhoud')
    expect(localStorage.getItem('timekeepr.locale')).toBe('nl')
    expect(document.title).toBe('Overzicht · TimeKeepr')
  })

  it('shows the version from /api/v1/meta in the footer', async () => {
    const { wrapper } = await mountApp()
    expect(get).toHaveBeenCalledWith('/meta')
    expect(wrapper.find('[data-testid="app-version"]').text()).toBe('TimeKeepr 1.2.3')
  })

  it('shows nothing in the footer when the request fails', async () => {
    get.mockRejectedValue(new Error('offline'))
    const { wrapper } = await mountApp()
    expect(wrapper.find('[data-testid="app-version"]').exists()).toBe(false)
    get.mockResolvedValue({ error: { error: { code: 'internal', message: 'x' } } })
    const second = await mountApp()
    expect(second.wrapper.find('[data-testid="app-version"]').exists()).toBe(false)
  })
})

describe('routes', () => {
  it('shows the overview placeholder at / and sets the title', async () => {
    const { wrapper } = await mountApp('/')
    expect(wrapper.find('main').text()).toContain('Time and mileage registration comes in a later release.')
    expect(document.title).toBe('Overview · TimeKeepr')
  })

  it('shows the not-found view with a link back', async () => {
    const { wrapper } = await mountApp('/does/not/exist')
    const main = wrapper.find('main')
    expect(main.text()).toContain('Page not found')
    expect(main.find('a').attributes('href')).toBe('/')
    expect(document.title).toBe('Page not found · TimeKeepr')
  })
})
