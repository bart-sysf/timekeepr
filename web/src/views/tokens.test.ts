import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import App from '@/App.vue'
import { i18n, setLocale } from '@/i18n'
import { formatTimestamp } from '@/lib/formatDate'
import { resetSession } from '@/lib/session'
import { dismissToast, toast } from '@/lib/toast'
import type { ApiToken } from '@/lib/tokens'
import { createAppRouter } from '@/router'
import { alice, backend, example, fail, get, ok, post } from '@/test/api-mock'

vi.mock('@/lib/api/client', async () => (await import('@/test/api-mock')).clientModule)

const mounted: { unmount: () => void }[] = []
afterEach(() => {
  while (mounted.length) mounted.pop()?.unmount()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  dismissToast()
})
beforeEach(() => {
  localStorage.clear()
  setLocale('en')
  resetSession()
  document.body.innerHTML = ''
})

const tokensPath = `/organizations/${example.id}/api-tokens`
const secret = `tkr_${'<example>'.padEnd(43, 'x')}`

function token(over: Partial<ApiToken> = {}): ApiToken {
  return {
    id: 't1',
    label: 'Billing agent',
    preset: 'agent',
    hint: 'tkr_a1B2',
    created_at: '2027-01-04T09:00:00.000Z',
    expires_at: '2027-04-04T09:00:00.000Z',
    last_used_at: null,
    expired: false,
    ...over,
  }
}

/** Mounts organization Settings with these tokens; `items` may change later. */
async function settings(items: ApiToken[], org = example) {
  const state = { items }
  backend({ me: alice, orgs: [org] })
  const base = get.getMockImplementation() as (p: string) => Promise<unknown>
  get.mockImplementation(async (path: string) => {
    if (path === tokensPath) return ok({ items: state.items })
    if (/\/(work-types|routes|projects)$/.test(path)) return ok({ items: [], next_offset: null })
    return base(path)
  })
  const router = createAppRouter(createMemoryHistory())
  void router.push('/o/example/settings')
  await router.isReady()
  const wrapper = mount(App, { global: { plugins: [router, i18n] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  const section = () => wrapper.find('[data-testid="api-tokens"]')
  return { wrapper, state, section }
}

type Wrapper = Awaited<ReturnType<typeof settings>>['wrapper']
const find = (wrapper: Wrapper, id: string) => wrapper.find(`[data-testid="${id}"]`)
const secretDialog = (wrapper: Wrapper) => wrapper.find('dialog.token-secret-dialog')

async function createDialog(wrapper: Wrapper) {
  await find(wrapper, 'token-new').trigger('click')
  await flushPromises()
  return wrapper.find('dialog.token-dialog')
}

async function created(wrapper: Wrapper) {
  post.mockImplementation(async () => ok({ token: token(), secret }, 201))
  const dialog = await createDialog(wrapper)
  await find(wrapper, 'token-label').setValue('Billing agent')
  await dialog.find('form').trigger('submit')
  await flushPromises()
}

describe('API tokens section', () => {
  it('follows the routes and explains itself when empty', async () => {
    const { wrapper, section } = await settings([])
    const sections = wrapper.findAll('.settings-sections > section').map((s) => s.attributes('data-testid'))
    expect(sections.at(-1)).toBe('api-tokens')
    expect(section().find('h2').text()).toBe('API tokens')
    expect(section().text()).toContain('Treat a token like a password.')
    expect(find(wrapper, 'token-empty').text()).toBe('No API tokens yet. Create one to let an agent register work for you.')
  })

  it('lists tokens with local timestamps, Never and an Expired tag in text', async () => {
    const { wrapper } = await settings([
      token(),
      token({ id: 't2', label: 'Old agent', preset: 'agent-reports', expired: true, last_used_at: '2027-02-01T15:30:00.000Z' }),
    ])
    const rows = wrapper.findAll('[data-testid="token-row"]')
    expect(rows).toHaveLength(2)
    for (const part of ['Billing agent', 'Own entries', 'tkr_a1B2', 'Never']) expect(rows[0]?.text()).toContain(part)
    expect(rows[0]?.text()).toContain(formatTimestamp('2027-01-04T09:00:00.000Z', 'en'))
    expect(rows[0]?.text()).toContain(formatTimestamp('2027-04-04T09:00:00.000Z', 'en'))
    expect(rows[0]?.text()).not.toContain('Expired')
    expect(rows[1]?.text()).toContain('All entries')
    expect(rows[1]?.text()).toContain('Expired')
    expect(rows[1]?.text()).toContain(formatTimestamp('2027-02-01T15:30:00.000Z', 'en'))
    // Every value cell names itself for the stacked phone layout.
    expect(rows[0]?.findAll('td[data-label]')).toHaveLength(6)
  })

  it('formats a timestamp with date and time', () => {
    const value = formatTimestamp('2027-01-04T09:00:00.000Z', 'en')
    expect(value).toBe(new Intl.DateTimeFormat('en', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date('2027-01-04T09:00:00.000Z')))
    expect(formatTimestamp('nonsense', 'en')).toBe('nonsense')
  })

  it('creates a token with the defaults and shows the secret until Done', async () => {
    const { wrapper, state } = await settings([])
    await created(wrapper)
    expect(post).toHaveBeenCalledWith(tokensPath, { body: { label: 'Billing agent', preset: 'agent', expires_in_days: 90 } })
    expect(wrapper.find('dialog.token-dialog').attributes('open')).toBeUndefined()
    const input = find(wrapper, 'token-secret')
    expect((input.element as HTMLInputElement).value).toBe(secret)
    expect(input.attributes('readonly')).toBeDefined()
    expect(secretDialog(wrapper).find('[role="alert"]').text()).toBe("Copy this token now. You won't be able to see it again.")

    // A backdrop click keeps it open.
    await secretDialog(wrapper).trigger('click')
    expect(secretDialog(wrapper).exists()).toBe(true)

    state.items = [token()]
    await find(wrapper, 'token-done').trigger('click')
    await flushPromises()
    expect(secretDialog(wrapper).exists()).toBe(false)
    expect(document.body.innerHTML).not.toContain(secret.slice(0, 20))
    expect(wrapper.findAll('[data-testid="token-row"]')).toHaveLength(1)
    expect(document.activeElement).toBe(find(wrapper, 'token-new').element)
  })

  it('closes the secret on Escape', async () => {
    const { wrapper } = await settings([])
    await created(wrapper)
    await secretDialog(wrapper).trigger('cancel')
    await flushPromises()
    expect(secretDialog(wrapper).exists()).toBe(false)
  })

  it('sends the chosen access and expiry', async () => {
    const { wrapper } = await settings([])
    post.mockImplementation(async () => ok({ token: token(), secret }, 201))
    const dialog = await createDialog(wrapper)
    expect(dialog.text()).toContain('Read projects and routes; read, register and correct your own entries.')
    expect(dialog.text()).toContain("Also read everyone's entries in this organization.")
    expect(dialog.findAll('option').map((o) => o.text())).toEqual(['30 days', '90 days', '365 days'])
    await find(wrapper, 'token-label').setValue('Reports')
    await find(wrapper, 'token-preset-reports').setValue(true)
    await find(wrapper, 'token-expiry').setValue('365')
    await dialog.find('form').trigger('submit')
    await flushPromises()
    expect(post).toHaveBeenCalledWith(tokensPath, { body: { label: 'Reports', preset: 'agent-reports', expires_in_days: 365 } })
  })

  it('copies the secret and says so for two seconds', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } })
    const { wrapper } = await settings([])
    await created(wrapper)
    vi.useFakeTimers()
    await find(wrapper, 'token-copy').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith(secret)
    expect(find(wrapper, 'token-copy').text()).toBe('Copied')
    await vi.advanceTimersByTimeAsync(2000)
    expect(find(wrapper, 'token-copy').text()).toBe('Copy')
  })

  it.each([
    ['without a clipboard', undefined],
    ['when copying is refused', { writeText: () => Promise.reject(new Error('denied')) }],
  ])('selects the secret %s', async (_name, clipboard) => {
    vi.stubGlobal('navigator', { ...navigator, clipboard })
    const { wrapper } = await settings([])
    await created(wrapper)
    const input = find(wrapper, 'token-secret').element as HTMLInputElement
    input.setSelectionRange(0, 0)
    await find(wrapper, 'token-copy').trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(input)
    expect(input.selectionEnd).toBe(secret.length)
    expect(find(wrapper, 'token-copy').text()).toBe('Copy')
  })

  it.each([
    ['label', 'limit', 'You have 20 active tokens. Revoke one first.'],
    ['label', 'required', 'This field is required.'],
    ['expires_in_days', 'invalid', "This value isn't valid."],
    ['preset', 'invalid', "This value isn't valid."],
  ])('shows the %s error %s in place', async (field, code, message) => {
    const { wrapper } = await settings([])
    post.mockImplementation(async () => ({
      error: { error: { code: 'validation_failed', fields: [{ field, code }] } },
      response: { status: 422 },
    }))
    const dialog = await createDialog(wrapper)
    await dialog.find('form').trigger('submit')
    await flushPromises()
    expect(dialog.find('[data-testid="field-error"]').text()).toBe(message)
    expect(secretDialog(wrapper).exists()).toBe(false)
  })

  it('revokes after a confirmation, with a toast', async () => {
    const { wrapper, state } = await settings([token()])
    post.mockImplementation(async () => ok(token()))
    await find(wrapper, 'token-revoke').trigger('click')
    await flushPromises()
    const dialog = wrapper.find('dialog.revoke-dialog')
    expect(dialog.text()).toContain('Revoke Billing agent? Tools using it stop working immediately.')
    expect(dialog.find('[data-testid="dialog-submit"]').text()).toBe('Revoke')
    expect(post).not.toHaveBeenCalled()
    state.items = []
    await dialog.find('form').trigger('submit')
    await flushPromises()
    expect(post).toHaveBeenCalledWith(`${tokensPath}/t1/revoke`, {})
    expect(toast.value?.message).toBe('Token revoked')
    expect(find(wrapper, 'token-empty').exists()).toBe(true)
  })

  it('reloads silently when the token is already gone', async () => {
    const { wrapper, state } = await settings([token()])
    post.mockImplementation(async () => fail(404))
    await find(wrapper, 'token-revoke').trigger('click')
    state.items = []
    await wrapper.find('dialog.revoke-dialog form').trigger('submit')
    await flushPromises()
    expect(toast.value).toBeNull()
    expect(find(wrapper, 'token-empty').exists()).toBe(true)
    expect(wrapper.find('dialog.revoke-dialog').attributes('open')).toBeUndefined()
  })

  it('offers no new token in an archived organization but still revokes', async () => {
    const { wrapper } = await settings([token()], { ...example, archived: true })
    expect(find(wrapper, 'token-new').exists()).toBe(false)
    expect(find(wrapper, 'token-revoke').attributes('disabled')).toBeUndefined()
  })

  it('speaks Dutch', async () => {
    const { wrapper, section } = await settings([token({ expired: true })])
    setLocale('nl')
    await flushPromises()
    for (const part of ['API-tokens', 'Behandel een token als een wachtwoord.', 'Eigen registraties', 'Verlopen', 'Nooit', 'Intrekken', 'Laatst gebruikt']) {
      expect(section().text()).toContain(part)
    }
    expect(find(wrapper, 'token-new').text()).toBe('Nieuwe token')
    expect(section().text()).toContain(formatTimestamp('2027-01-04T09:00:00.000Z', 'nl'))
  })
})
