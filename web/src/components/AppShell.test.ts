import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import App from '@/App.vue'
import { i18n, setLocale } from '@/i18n'
import { resetSession } from '@/lib/session'
import { createAppRouter } from '@/router'
import { alice, backend, example, get, patch, post, sample, type Backend } from '@/test/api-mock'

const mounted: { unmount: () => void }[] = []
function track<T extends { unmount: () => void }>(wrapper: T): T {
  mounted.push(wrapper)
  return wrapper
}
afterEach(() => {
  while (mounted.length) mounted.pop()?.unmount()
})

vi.mock('@/lib/api/client', async () => (await import('@/test/api-mock')).clientModule)

async function mountApp(path = '/', state: Partial<Backend> = {}) {
  const server = backend({ me: alice, orgs: [example], ...state })
  const router = createAppRouter(createMemoryHistory())
  void router.push(path)
  await router.isReady()
  const wrapper = track(mount(App, { global: { plugins: [router, i18n] }, attachTo: document.body }))
  await flushPromises()
  return { wrapper, router, server }
}

beforeEach(() => {
  localStorage.clear()
  setLocale('en')
  resetSession()
  document.body.innerHTML = ''
  delete document.documentElement.dataset.theme
})

describe('AppShell', () => {
  it('renders the skip link first, then landmarks', async () => {
    const { wrapper } = await mountApp('/o/example')
    const focusable = (wrapper.element as HTMLElement).querySelectorAll<HTMLElement>('a[href], summary, input, button')
    expect(focusable[0]?.getAttribute('data-testid')).toBe('skip-link')
    expect(focusable[0]?.getAttribute('href')).toBe('#main')
    expect(wrapper.find('header').exists()).toBe(true)
    expect(wrapper.find('nav[aria-label="Main"]').exists()).toBe(true)
    const links = wrapper.findAll('.primary-nav > a')
    expect(links.map((a) => [a.text(), a.attributes('href')])).toEqual([
      ['Overview', '/o/example'],
      ['Week', '/o/example/week'],
      ['Entries', '/o/example/entries'],
      ['Billing', '/o/example/billing'],
      ['Reports', '/o/example/reports'],
      ['Customers', '/o/example/customers'],
      ['Projects', '/o/example/projects'],
      ['Settings', '/o/example/settings'],
    ])
    expect(links.filter((a) => a.classes('nav-catalog')).map((a) => a.text())).toEqual(['Reports', 'Customers', 'Projects', 'Settings'])
    const more = wrapper.find('details[data-testid="nav-more"]')
    expect(more.find('summary').text()).toBe('More')
    expect(more.findAll('a').map((a) => [a.text(), a.attributes('href')])).toEqual([
      ['Reports', '/o/example/reports'],
      ['Customers', '/o/example/customers'],
      ['Projects', '/o/example/projects'],
      ['Settings', '/o/example/settings'],
    ])
    expect(wrapper.find('main#main').exists()).toBe(true)
    expect(wrapper.find('footer').exists()).toBe(true)
  })

  it('has no navigation without an organization', async () => {
    const { wrapper } = await mountApp('/', { orgs: [] })
    expect(wrapper.find('nav').exists()).toBe(false)
    expect(wrapper.find('[data-testid="org-switcher"]').exists()).toBe(false)
  })

  it('keeps theme and language in a settings menu that closes on Escape', async () => {
    const { wrapper } = await mountApp('/o/example')
    const menu = wrapper.find('details[data-testid="settings-menu"]')
    expect(menu.find('summary').text()).toBe('Account')
    expect(menu.findAll('summary circle')).toHaveLength(1)
    expect((menu.element as HTMLDetailsElement).open).toBe(false)
    ;(menu.element as HTMLDetailsElement).open = true
    await menu.trigger('keydown', { key: 'Escape' })
    expect((menu.element as HTMLDetailsElement).open).toBe(false)
  })

  it('links to organization settings from the nav', async () => {
    const { wrapper } = await mountApp('/o/example')
    expect(wrapper.find('[data-testid="org-settings-link"]').exists()).toBe(false)
    const named = wrapper.findAll('.primary-nav > a, header summary').filter((el) => el.text() === 'Settings')
    expect(named).toHaveLength(1)
    expect(named[0]?.attributes('href')).toBe('/o/example/settings')
  })

  it('keeps Customers active on a customer page', async () => {
    const { wrapper } = await mountApp('/o/example/customers/c1')
    const current = wrapper.findAll('.primary-nav > a.is-section')
    expect(current.map((a) => a.text())).toEqual(['Customers'])
    expect(current[0]?.attributes('aria-current')).toBeUndefined()
    expect(wrapper.findAll('[data-testid="nav-more"] a.is-section').map((a) => a.text())).toEqual(['Customers'])
  })

  it('groups theme and language radios in labelled fieldsets', async () => {
    const { wrapper } = await mountApp('/o/example')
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
    const { wrapper } = await mountApp('/o/example')
    await wrapper.find('[data-testid="theme-dark"]').setValue(true)
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(localStorage.getItem('timekeepr.theme')).toBe('dark')
    await wrapper.find('[data-testid="theme-light"]').setValue(true)
    expect(document.documentElement.dataset.theme).toBe('light')
  })

  it('switches language without a reload and updates html lang', async () => {
    const { wrapper } = await mountApp('/o/example')
    await wrapper.find('[data-testid="locale-nl"]').setValue(true)
    expect(document.documentElement.lang).toBe('nl')
    expect(wrapper.find('nav a').text()).toBe('Overzicht')
    expect(wrapper.find('[data-testid="skip-link"]').text()).toBe('Ga naar de inhoud')
    expect(localStorage.getItem('timekeepr.locale')).toBe('nl')
    expect(document.title).toBe('Overzicht · TimeKeepr')
  })

  it('shows the version from /api/v1/meta in the footer', async () => {
    const { wrapper } = await mountApp('/o/example')
    expect(get).toHaveBeenCalledWith('/meta')
    expect(wrapper.find('[data-testid="app-version"]').text()).toBe('TimeKeepr 1.2.3')
  })

  it('shows nothing in the footer when the request fails', async () => {
    const { wrapper, server } = await mountApp('/o/example')
    get.mockImplementation(async (path: string) => {
      if (path === '/meta') throw new Error('offline')
      return { data: { items: server.orgs }, response: { status: 200 } }
    })
    const second = track(mount(App, { global: { plugins: [wrapper.vm.$router, i18n] }, attachTo: document.body }))
    await flushPromises()
    expect(second.find('[data-testid="app-version"]').exists()).toBe(false)
  })
})

describe('organization header', () => {
  it('shows a single organization as text', async () => {
    const { wrapper } = await mountApp('/o/example')
    expect(wrapper.find('select').exists()).toBe(false)
    expect(wrapper.find('[data-testid="org-name"]').text()).toContain('Example Company')
    expect(wrapper.find('[data-testid="org-name"]').attributes('title')).toBe('Example Company')
  })

  it('marks an archived organization with text', async () => {
    const { wrapper } = await mountApp('/o/example', { orgs: [{ ...example, archived: true }] })
    expect(wrapper.find('[data-testid="org-name"]').text()).toContain('Archived')
  })

  it('offers a labelled select for several organizations and navigates on change', async () => {
    const { wrapper, router } = await mountApp('/o/example', { orgs: [example, { ...sample, archived: true }] })
    const select = wrapper.find<HTMLSelectElement>('select[data-testid="org-switcher"]')
    expect(wrapper.find(`label[for="${select.attributes('id')}"]`).text()).toBe('Organization')
    expect(select.findAll('option').map((o) => o.text())).toEqual(['Example Company', 'Sample Studio (Archived)'])
    expect(select.element.value).toBe('example')
    await select.setValue('sample')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/o/sample')
    expect(localStorage.getItem('timekeepr.lastOrganization')).toBe('sample')
    expect(wrapper.find('nav a').attributes('href')).toBe('/o/sample')
    expect(wrapper.find<HTMLSelectElement>('select').element.value).toBe('sample')
  })

  it('uses Dutch labels', async () => {
    setLocale('nl')
    const { wrapper } = await mountApp('/o/example', { orgs: [example, { ...sample, archived: true }] })
    const select = wrapper.find('select')
    expect(wrapper.find(`label[for="${select.attributes('id')}"]`).text()).toBe('Organisatie')
    expect(select.findAll('option')[1]?.text()).toBe('Sample Studio (Gearchiveerd)')
  })
})

describe('routes', () => {
  it('shows the overview at /o/<slug> and sets the title', async () => {
    const { wrapper } = await mountApp('/o/example')
    expect(wrapper.find('main h1').text()).toBe('Overview')
    expect(document.title).toBe('Overview · TimeKeepr')
    expect(localStorage.getItem('timekeepr.lastOrganization')).toBe('example')
  })

  it('sends / to the last used organization when it is still listed', async () => {
    localStorage.setItem('timekeepr.lastOrganization', 'sample')
    const { router } = await mountApp('/', { orgs: [example, sample] })
    expect(router.currentRoute.value.path).toBe('/o/sample')
  })

  it('sends / to the first organization when the last used one is gone', async () => {
    localStorage.setItem('timekeepr.lastOrganization', 'gone')
    const { router } = await mountApp('/', { orgs: [example, sample] })
    expect(router.currentRoute.value.path).toBe('/o/example')
  })

  it('shows the empty state to a user without memberships', async () => {
    const { wrapper, router } = await mountApp('/', { orgs: [] })
    expect(router.currentRoute.value.path).toBe('/')
    expect(wrapper.find('main').text()).toContain('No organization yet')
    expect(wrapper.find('main').text()).toContain("Your account isn't a member of any organization yet. Ask the person who runs TimeKeepr to add you.")
    expect(document.title).toBe('No organization yet · TimeKeepr')
    setLocale('nl')
    await flushPromises()
    expect(wrapper.find('main').text()).toContain('Nog geen organisatie')
    expect(wrapper.find('main').text()).toContain('Je account is nog geen lid van een organisatie. Vraag degene die TimeKeepr beheert om je toe te voegen.')
  })

  it('refetches the organizations once for an unknown slug, then shows not found', async () => {
    const { wrapper } = await mountApp('/o/other')
    const orgCalls = get.mock.calls.filter((c) => c[0] === '/organizations').length
    expect(orgCalls).toBe(2) // the session load and one refetch
    expect(wrapper.find('main').text()).toContain('Page not found')
  })

  it('finds an organization that appeared after the session loaded', async () => {
    const server = backend({ me: alice, orgs: [example] })
    const router = createAppRouter(createMemoryHistory())
    await router.push('/o/example')
    server.orgs = [example, sample]
    await router.push('/o/sample')
    const wrapper = track(mount(App, { global: { plugins: [router, i18n] }, attachTo: document.body }))
    await flushPromises()
    expect(wrapper.find('main').text()).toContain('Register time and mileage under Entries.')
  })

  it('shows the not-found view for unknown pages with a link back', async () => {
    const { wrapper } = await mountApp('/does/not/exist')
    const main = wrapper.find('main')
    expect(main.text()).toContain('Page not found')
    expect(main.find('a').attributes('href')).toBe('/')
    expect(document.title).toBe('Page not found · TimeKeepr')
  })
})

describe('unavailable state', () => {
  it('replaces the app and retries on request', async () => {
    const { wrapper, router, server } = await mountApp('/o/example', { meStatus: 503 })
    expect(wrapper.find('[data-testid="unavailable"]').text()).toContain("TimeKeepr can't be reached")
    expect(wrapper.find('header').exists()).toBe(false)
    server.meStatus = undefined
    await wrapper.find('[data-testid="unavailable"] button').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="unavailable"]').exists()).toBe(false)
    expect(router.currentRoute.value.path).toBe('/o/example')
    expect(wrapper.find('main').text()).toContain('Register time and mileage under Entries.')
  })

  it('is shown in Dutch', async () => {
    setLocale('nl')
    const { wrapper } = await mountApp('/', { meStatus: 500 })
    expect(wrapper.find('[data-testid="unavailable"]').text()).toContain('TimeKeepr is niet bereikbaar')
    expect(wrapper.find('[data-testid="unavailable"] button').text()).toBe('Opnieuw proberen')
  })
})

describe('account menu and preferences', () => {
  it('shows who is signed in and logs out', async () => {
    const { wrapper, router } = await mountApp('/o/example')
    expect(wrapper.find('[data-testid="account"]').text()).toContain('Signed in as Alice Example')
    await wrapper.find('[data-testid="logout"]').trigger('click')
    await flushPromises()
    expect(post).toHaveBeenCalledWith('/auth/logout')
    expect(router.currentRoute.value.path).toBe('/login')
    expect(wrapper.find('[data-testid="account"]').exists()).toBe(false)
    await router.push('/o/example')
    expect(router.currentRoute.value.path).toBe('/login')
    expect(router.currentRoute.value.query.redirect).toBe('/o/example')
  })

  it('saves a changed theme and language while signed in', async () => {
    const { wrapper } = await mountApp('/o/example')
    await wrapper.find('[data-testid="theme-dark"]').setValue(true)
    expect(patch).toHaveBeenCalledWith('/me/preferences', { body: { theme: 'dark' } })
    await wrapper.find('[data-testid="locale-nl"]').setValue(true)
    expect(patch).toHaveBeenCalledWith('/me/preferences', { body: { language: 'nl' } })
  })

  it('keeps a local choice when the save fails', async () => {
    const { wrapper } = await mountApp('/o/example')
    patch.mockRejectedValue(new Error('offline'))
    await wrapper.find('[data-testid="theme-dark"]').setValue(true)
    await flushPromises()
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it("lets the server's saved preferences win after loading", async () => {
    localStorage.setItem('timekeepr.theme', 'light')
    const { wrapper } = await mountApp('/o/example', { me: { ...alice, preferences: { language: 'nl', theme: 'dark' } } })
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(wrapper.find('nav a').text()).toBe('Overzicht')
  })

  it('keeps the local choice for null server preferences, and does not save while anonymous', async () => {
    setLocale('nl')
    const { wrapper } = await mountApp('/login', { me: null })
    expect(document.documentElement.lang).toBe('nl')
    await wrapper.find('[data-testid="theme-dark"]').setValue(true)
    expect(patch).not.toHaveBeenCalled()
  })
})
