import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import App from '@/App.vue'
import { i18n, setLocale } from '@/i18n'
import { resetSession } from '@/lib/session'
import { createAppRouter } from '@/router'
import { alice, backend, example, post, type Backend } from '@/test/api-mock'

const mounted: { unmount: () => void }[] = []
function track<T extends { unmount: () => void }>(wrapper: T): T {
  mounted.push(wrapper)
  return wrapper
}
afterEach(() => {
  while (mounted.length) mounted.pop()?.unmount()
})

vi.mock('@/lib/api/client', async () => (await import('@/test/api-mock')).clientModule)

async function mountLogin(path = '/login', state: Partial<Backend> = {}) {
  backend({ me: null, orgs: [example], ...state })
  const router = createAppRouter(createMemoryHistory())
  void router.push(path)
  await router.isReady()
  const wrapper = track(mount(App, { global: { plugins: [router, i18n] }, attachTo: document.body }))
  await flushPromises()
  return { wrapper, router }
}

async function submit(wrapper: Awaited<ReturnType<typeof mountLogin>>['wrapper'], user = 'alice', password = 'correct-horse-example-1') {
  await wrapper.find('#login-username').setValue(user)
  await wrapper.find('#login-password').setValue(password)
  await wrapper.find('form').trigger('submit')
  await flushPromises()
}

beforeEach(() => {
  localStorage.clear()
  setLocale('en')
  resetSession()
  document.body.innerHTML = ''
})

describe('LoginView', () => {
  it('shows the brand, labelled fields with autocomplete hints, a submit button and the settings menu', async () => {
    const { wrapper } = await mountLogin()
    expect(wrapper.find('h1').text()).toBe('Log in')
    expect(wrapper.find('.brand').text()).toBe('TimeKeepr')
    expect(wrapper.find('label[for="login-username"]').text()).toBe('Username')
    expect(wrapper.find('label[for="login-password"]').text()).toBe('Password')
    expect(wrapper.find('#login-username').attributes('autocomplete')).toBe('username')
    expect(wrapper.find('#login-password').attributes('autocomplete')).toBe('current-password')
    expect(wrapper.find('#login-password').attributes('type')).toBe('password')
    expect(wrapper.find('button[type="submit"]').text()).toBe('Log in')
    expect(wrapper.find('[data-testid="settings-menu"] summary').text()).toBe('Settings')
    expect(wrapper.findAll('[data-testid="settings-menu"] summary circle')).toHaveLength(3)
    expect(wrapper.find('[data-testid="account"]').exists()).toBe(false)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(document.activeElement?.id).toBe('login-username')
    expect(document.title).toBe('Log in · TimeKeepr')
  })

  it('logs in and goes to the redirect target', async () => {
    const { wrapper, router } = await mountLogin('/login?redirect=%2Fo%2Fexample')
    await submit(wrapper)
    expect(post).toHaveBeenCalledWith('/auth/login', { body: { username: 'alice', password: 'correct-horse-example-1' } })
    expect(router.currentRoute.value.path).toBe('/o/example')
  })

  it('goes to / for an unsafe redirect, and then to the organization', async () => {
    const { wrapper, router } = await mountLogin('/login?redirect=https%3A%2F%2Fevil.example.com')
    await submit(wrapper)
    expect(router.currentRoute.value.path).toBe('/o/example')
  })

  it.each([
    [401, 'The username or password is incorrect.', 'De gebruikersnaam of het wachtwoord klopt niet.'],
    [429, 'Too many attempts. Try again in a few minutes.', 'Te veel pogingen. Probeer het over een paar minuten opnieuw.'],
    [500, 'Something went wrong. Try again.', 'Er ging iets mis. Probeer het opnieuw.'],
  ])('shows the message for a %i in both languages', async (status, en, nl) => {
    const { wrapper, router } = await mountLogin('/login', { loginStatus: status })
    await submit(wrapper)
    const alert = wrapper.find('[role="alert"]')
    expect(alert.text()).toBe(en)
    expect(router.currentRoute.value.path).toBe('/login')
    expect(document.activeElement).toBe(alert.element)
    expect((wrapper.find('#login-password').element as HTMLInputElement).value).toBe('')
    expect((wrapper.find('#login-username').element as HTMLInputElement).value).toBe('alice')
    setLocale('nl')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').text()).toBe(nl)
  })

  it('shows the generic message for a network failure', async () => {
    const { wrapper } = await mountLogin('/login', { loginThrows: true })
    await submit(wrapper)
    expect(wrapper.find('[role="alert"]').text()).toBe('Something went wrong. Try again.')
  })

  it('disables the button while the request runs', async () => {
    const { wrapper } = await mountLogin()
    let release: (value: unknown) => void = () => undefined
    post.mockImplementationOnce(() => new Promise((resolve) => (release = resolve)))
    await wrapper.find('#login-username').setValue('alice')
    await wrapper.find('#login-password').setValue('x')
    await wrapper.find('form').trigger('submit')
    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeDefined()
    await wrapper.find('form').trigger('submit')
    expect(post).toHaveBeenCalledTimes(1)
    release({ response: { status: 401 }, error: {} })
    await flushPromises()
    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeUndefined()
  })

  it('is shown in Dutch', async () => {
    setLocale('nl')
    const { wrapper } = await mountLogin()
    expect(wrapper.find('h1').text()).toBe('Inloggen')
    expect(wrapper.find('label[for="login-username"]').text()).toBe('Gebruikersnaam')
    expect(wrapper.find('label[for="login-password"]').text()).toBe('Wachtwoord')
  })

  it('redirects a signed-in user away from the login', async () => {
    const { router } = await mountLogin('/login', { me: alice })
    expect(router.currentRoute.value.path).toBe('/o/example')
  })
})
