import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import App from '@/App.vue'
import { i18n, setLocale } from '@/i18n'
import type { Billing, BillingSelection } from '@/lib/billing'
import type { Entry } from '@/lib/entries'
import { resetSession } from '@/lib/session'
import { dismissToast } from '@/lib/toast'
import { createAppRouter } from '@/router'
import { alice, backend, example, get, ok, post } from '@/test/api-mock'

vi.mock('@/lib/api/client', async () => (await import('@/test/api-mock')).clientModule)

const mounted: VueWrapper[] = []
afterEach(() => {
  while (mounted.length) mounted.pop()?.unmount()
  dismissToast()
})
beforeEach(() => {
  localStorage.clear()
  setLocale('en')
  resetSession()
  document.body.innerHTML = ''
})

const uuid = (n: number) => `0193b6a2-0000-7000-8000-${String(n).padStart(12, '0')}`
const orgBase = `/organizations/${example.id}`
const stamp = '2026-12-10T09:00:00.000Z'

const ref = (id: number, name: string) => ({ id: uuid(id), name, archived: false })
const acme = ref(100, 'Acme Bakery')
const harbor = ref(101, 'Harbor Clinic')
const webshop = ref(200, 'Webshop rebuild')
const support = ref(201, 'Support contract')
const intake = ref(202, 'Intake portal')
const training = ref(203, 'Training')
const development = ref(300, 'Development')

function entry(n: number, date: number, project: typeof webshop, customer: typeof acme | null, quantity: { minutes?: number; meters?: number }): Entry {
  const common = {
    id: uuid(600 + n),
    user: { id: alice.id, display_name: 'Alice Example' },
    project,
    customer,
    work_date: `2026-12-${String(date).padStart(2, '0')}`,
    billable_override: null,
    is_billable: true,
    state: 'unprocessed' as const,
    processed_at: null,
    deleted: false,
    source: 'ui' as const,
    version: 1,
    created_at: stamp,
    updated_at: stamp,
  }
  return quantity.minutes
    ? { ...common, kind: 'time', work_type: development, duration_minutes: quantity.minutes, timing: null, description: `Work ${n}` }
    : { ...common, kind: 'mileage', distance_meters: quantity.meters ?? 0, origin: 'Office', destination: 'Site', return_trip: false, purpose: `Trip ${n}` }
}

const rows: Entry[] = [
  entry(1, 2, webshop, acme, { minutes: 240 }),
  entry(2, 2, webshop, acme, { meters: 64_000 }),
  entry(3, 3, webshop, acme, { minutes: 90 }),
  entry(4, 4, webshop, acme, { minutes: 210 }),
  entry(5, 7, support, harbor, { minutes: 45 }),
  entry(6, 8, support, harbor, { meters: 18_500 }),
  entry(7, 9, intake, harbor, { minutes: 360 }),
  entry(8, 10, training, null, { minutes: 120 }),
]

const group = (customer: typeof acme | null, project: typeof webshop, minutes: number, meters: number, time: number, mileage: number) => ({
  customer,
  project,
  time_count: time,
  time_minutes: minutes,
  mileage_count: mileage,
  mileage_meters: meters,
})
const billing: Billing = {
  state: 'unprocessed',
  mileage_excluded: false,
  totals: { count: 8, time_count: 6, time_minutes: 1065, mileage_count: 2, mileage_meters: 82_500 },
  groups: [group(acme, webshop, 540, 64_000, 3, 1), group(harbor, intake, 360, 0, 1, 0), group(harbor, support, 45, 18_500, 1, 1), group(null, training, 120, 0, 1, 0)],
}
const nothing: Billing = { state: 'unprocessed', mileage_excluded: false, totals: { count: 0, time_count: 0, time_minutes: 0, mileage_count: 0, mileage_meters: 0 }, groups: [] }

const item = (row: Entry) => ({ kind: row.kind, id: row.id, version: row.version })
const selectionOf = (list: Entry[] = rows): BillingSelection => ({ count: list.length, limit: 1000, too_large: false, items: list.map(item) })

type Query = Record<string, unknown>

interface Server {
  billing: (query: Query) => unknown
  entries: (query: Query) => unknown
  selection: (query: Query) => unknown
  orgs: (typeof example)[]
}

const page = (items: Entry[], count = items.length, next: number | null = null) => ({ items, next_offset: next, totals: { count, time_minutes: 0, mileage_meters: 0 } })

async function open(path = '/o/example/billing', over: Partial<Server> = {}) {
  const server: Server = { billing: () => billing, entries: () => page(rows), selection: () => selectionOf(), orgs: [example], ...over }
  backend({ me: alice, orgs: server.orgs })
  const list = <T,>(items: T[]) => ({ items, next_offset: null })
  const fixed: Record<string, unknown> = {
    [`${orgBase}/members`]: { items: [{ id: alice.id, username: 'alice', display_name: 'Alice Example', disabled: false, removed: false }] },
    [`${orgBase}/customers`]: list([acme, harbor]),
    [`${orgBase}/projects`]: list([webshop, support, intake, training]),
    [`${orgBase}/work-types`]: list([development]),
  }
  const base = get.getMockImplementation() as (p: string, i?: unknown) => Promise<unknown>
  const answer = (value: unknown) => (value instanceof Promise || (value && typeof value === 'object' && 'response' in value) ? value : ok(value))
  get.mockImplementation(async (p: string, init?: { params?: { query?: Query } }) => {
    const query = init?.params?.query ?? {}
    if (p === `${orgBase}/billing`) return answer(server.billing(query))
    if (p === `${orgBase}/billing/selection`) return answer(server.selection(query))
    if (p === `${orgBase}/entries`) return answer(server.entries(query))
    if (p in fixed) return ok(fixed[p])
    if (p === '/organizations') return ok({ items: server.orgs })
    return base(p, init)
  })
  const router = createAppRouter(createMemoryHistory())
  void router.push(path)
  await router.isReady()
  const wrapper = mount(App, { global: { plugins: [router, i18n] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, router, server }
}

const find = (wrapper: VueWrapper, id: string) => wrapper.find(`[data-testid="${id}"]`)
const get$ = <T extends Element = HTMLElement>(wrapper: VueWrapper, id: string) => wrapper.get<T>(`[data-testid="${id}"]`)
const click = async (wrapper: VueWrapper, id: string) => {
  const target = get$(wrapper, id)
  ;(target.element as HTMLElement).focus()
  await target.trigger('click')
  await flushPromises()
}
const checks = (wrapper: VueWrapper) => wrapper.findAll<HTMLInputElement>('[data-testid="billing-row-check"]')
const checkRows = async (wrapper: VueWrapper, ...numbers: number[]) => {
  for (const n of numbers) {
    const box = checks(wrapper)[n - 1]!
    await box.setValue(!box.element.checked)
    await flushPromises()
  }
}
const barText = (wrapper: VueWrapper) => get$(wrapper, 'billing-action-bar').text()
const dialog = (wrapper: VueWrapper) => get$<HTMLDialogElement>(wrapper, 'billing-dialog')
const toast = (wrapper: VueWrapper) => wrapper.get('[data-testid="toast"]').text()
const heading = (wrapper: VueWrapper) => wrapper.get('main h1').element
const calls = (suffix: string) => get.mock.calls.filter(([path]) => path === `${orgBase}${suffix}`).map(([, init]) => (init as { params: { query: Query } }).params.query)
const posts = (action: string) => post.mock.calls.filter(([path]) => path === `${orgBase}/billing/${action}`).map(([, init]) => init as { body: unknown; headers: Record<string, string> })
const result = (count: number) => ok({ count, time_minutes: 0, mileage_meters: 0, items: [] })
const refusal = (status: number, code: string, items?: unknown) => ({ error: { error: { code, message: 'x', items } }, response: { status } })
const stale = (...reasons: string[]) => refusal(409, 'selection_stale', reasons.map((reason, n) => ({ kind: 'time', id: uuid(n), reason })))

describe('billing page', () => {
  it('runs the worked example', async () => {
    const { wrapper } = await open()

    // 1 and 2: the state is always sent, and the totals show.
    expect(get$(wrapper, 'billing-export').attributes('href')).toContain('state=unprocessed')
    expect(calls('/entries')[0]).toEqual({ state: 'unprocessed', sort: 'date_asc', limit: 50, offset: 0 })
    expect(get$(wrapper, 'billing-totals').findAll('dd').map((dd) => dd.text())).toEqual(['17:45', '82.5', '8'])
    const intakeRow = get$(wrapper, 'billing-groups').findAll('tbody tr')[1]!
    expect(intakeRow.text()).toContain('Harbor Clinic › Intake portal')
    expect(intakeRow.findAll('td').map((td) => td.text())).toEqual(['6:00', '–', '1'])
    expect(get$(wrapper, 'billing-groups').get('tfoot').text()).toContain('Total')

    // 3: three rows.
    await checkRows(wrapper, 1, 2, 4)
    expect(barText(wrapper)).toContain('3 selected')
    expect(barText(wrapper)).toContain('7:30 h · 64 km')
    expect(get$<HTMLInputElement>(wrapper, 'billing-page-check').element.indeterminate).toBe(true)
    expect(wrapper.text()).toContain('3 of 8 selected.')

    // 4: confirm.
    await click(wrapper, 'billing-process')
    expect(dialog(wrapper).element.open).toBe(true)
    expect(dialog(wrapper).text()).toContain('Mark 3 entries processed?')
    expect(dialog(wrapper).text()).toContain('7:30 h · 64 km')
    expect(dialog(wrapper).text()).toContain("Processed entries can't be changed until you reopen them.")
    post.mockResolvedValue(result(3))
    await click(wrapper, 'billing-confirm')
    expect(posts('process')).toEqual([
      { body: { items: [item(rows[0]!), item(rows[1]!), item(rows[3]!)] }, headers: { 'Idempotency-Key': expect.any(String) } },
    ])

    // 5: success.
    expect(toast(wrapper)).toBe('3 entries marked processed')
    expect(find(wrapper, 'billing-action-bar').exists()).toBe(false)
    expect(document.activeElement).toBe(heading(wrapper))

    // 6: a stale selection.
    await checkRows(wrapper, 1)
    await click(wrapper, 'billing-process')
    post.mockResolvedValue(stale('version_conflict'))
    await click(wrapper, 'billing-confirm')
    expect(get$(wrapper, 'billing-stale').text()).toContain('1 changed by someone else')
    expect(dialog(wrapper).text()).toContain('Nothing was changed')
    await click(wrapper, 'billing-stale-close')
    expect(dialog(wrapper).element.open).toBe(false)
    expect(barText(wrapper)).toContain('1 selected')

    // 7: everything matching.
    await checkRows(wrapper, 3)
    await click(wrapper, 'billing-select-all')
    expect(barText(wrapper)).toContain('8 selected')
    expect(barText(wrapper)).toContain('17:45 h · 82.5 km')
    expect(wrapper.text()).toContain('All 8 matching entries are selected.')
    expect(find(wrapper, 'billing-select-all').exists()).toBe(false)
    await checkRows(wrapper, 2)
    expect(barText(wrapper)).toContain('7 selected')
    expect(barText(wrapper)).toContain('17:45 h · 18.5 km')

    // 8: too many to select.
    const base = get.getMockImplementation() as (p: string, i?: unknown) => Promise<unknown>
    get.mockImplementation(async (p: string, init?: unknown) =>
      p === `${orgBase}/billing/selection` ? ok({ count: 1234, limit: 1000, too_large: true, items: [] }) : base(p, init),
    )
    await click(wrapper, 'billing-select-all')
    expect(get$(wrapper, 'billing-too-large').attributes('role')).toBe('alert')
    expect(get$(wrapper, 'billing-too-large').text()).toBe('More than 1,000 entries match. Narrow the filters to select them all.')
    expect(barText(wrapper)).toContain('7 selected')
    setLocale('nl')
    await flushPromises()
    expect(get$(wrapper, 'billing-too-large').text()).toContain('1.000')
    expect(get$(wrapper, 'billing-totals').findAll('dd')[1]?.text()).toBe('82,5')

    for (const path of ['/billing', '/billing/selection', '/entries']) {
      expect(calls(path).length).toBeGreaterThan(0)
      for (const query of calls(path)) expect(query.state).toBe('unprocessed')
    }
  })

  it('keeps the status in the URL and hides selection for all billable', async () => {
    const { wrapper, router } = await open('/o/example/billing?state=nonsense&customer_id=x&kind=time')
    expect(router.currentRoute.value.query).toEqual({ kind: 'time' })
    expect(get$(wrapper, 'billing-status').get('legend').text()).toBe('Status')
    expect(get$<HTMLInputElement>(wrapper, 'billing-status-unprocessed').element.checked).toBe(true)
    await checkRows(wrapper, 1)
    await get$(wrapper, 'billing-status-billable').setValue()
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ kind: 'time', state: 'billable' })
    expect(calls('/billing').at(-1)).toEqual({ kind: 'time', state: 'billable' })
    expect(checks(wrapper)).toHaveLength(0)
    for (const id of ['billing-page-check', 'billing-select-page', 'billing-select-all', 'billing-action-bar']) expect(find(wrapper, id).exists()).toBe(false)
    await get$(wrapper, 'billing-status-unprocessed').setValue()
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ kind: 'time' })
    expect(find(wrapper, 'billing-action-bar').exists()).toBe(false)
  })

  it('clears filters but keeps the status', async () => {
    const { wrapper, router } = await open('/o/example/billing?state=processed&kind=time&date_from=2026-12-01&offset=50')
    expect(find(wrapper, 'filter-q').exists()).toBe(false)
    expect(find(wrapper, 'filter-state').exists()).toBe(false)
    expect(get$(wrapper, 'filters-summary').text()).toBe('Filters (2)')
    await click(wrapper, 'clear-filters')
    expect(router.currentRoute.value.query).toEqual({ state: 'processed' })
  })

  it('does not load with dates in the wrong order', async () => {
    const { wrapper } = await open('/o/example/billing?date_from=2026-12-31&date_to=2026-12-01')
    expect(get$(wrapper, 'field-error').text()).toBe('The end date must be on or after the start date.')
    expect(calls('/billing')).toEqual([])
    expect(calls('/entries')).toEqual([])
    expect(find(wrapper, 'billing-totals').exists()).toBe(false)
    expect(wrapper.get('main').text()).not.toContain('Loading')
  })

  it('shows the work-type note from the filters', async () => {
    const { wrapper } = await open(`/o/example/billing?work_type_id=${development.id}`)
    expect(get$(wrapper, 'work-type-note').text()).toBe('Work type filters apply to time only; mileage is hidden.')
  })

  it('labels the stats per status', async () => {
    const { wrapper } = await open()
    const labels = () => get$(wrapper, 'billing-totals').findAll('dt').map((dt) => dt.text())
    expect(labels()).toEqual(['Unprocessed hours', 'Unprocessed km', 'Entries'])
    await get$(wrapper, 'billing-status-processed').setValue()
    await flushPromises()
    expect(labels()).toEqual(['Processed hours', 'Processed km', 'Entries'])
    await get$(wrapper, 'billing-status-billable').setValue()
    await flushPromises()
    expect(labels()).toEqual(['Billable hours', 'Billable km', 'Entries'])
  })

  it('replaces the export link above the row limit', async () => {
    const { wrapper } = await open('/o/example/billing', { billing: () => ({ ...billing, totals: { ...billing.totals, count: 50_001 } }) })
    expect(find(wrapper, 'billing-export').exists()).toBe(false)
    expect(get$(wrapper, 'billing-totals').text()).toContain('Too many entries to export. Narrow the filters.')
  })

  it('sets the project filter from a group', async () => {
    const { wrapper, router } = await open()
    await wrapper.findAll('[data-testid="billing-group-link"]')[2]!.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ project_id: support.id })
    expect(calls('/billing').at(-1)).toEqual({ project_id: support.id, state: 'unprocessed' })
  })

  it('shows the empty state', async () => {
    const { wrapper } = await open('/o/example/billing', { billing: () => nothing, entries: () => page([]) })
    expect(get$(wrapper, 'billing-empty').text()).toBe('No billable work matches these filters.')
    expect(find(wrapper, 'billing-groups').exists()).toBe(false)
    expect(find(wrapper, 'billing-table').exists()).toBe(false)
  })

  it('keeps the selection across pages and clears it on a filter change', async () => {
    const entries = (query: Query) => (query.offset === 50 ? page(rows.slice(4), 54) : page(rows.slice(0, 4), 54, 50))
    const { wrapper, router } = await open('/o/example/billing', { entries })
    await click(wrapper, 'billing-select-page')
    expect(barText(wrapper)).toContain('4 selected')
    await click(wrapper, 'next')
    expect(router.currentRoute.value.query).toEqual({ offset: '50' })
    expect(get$(wrapper, 'range').text()).toBe('51–54 of 54')
    await checkRows(wrapper, 1)
    expect(barText(wrapper)).toContain('5 selected')
    await click(wrapper, 'previous')
    expect(checks(wrapper).every((box) => box.element.checked)).toBe(true)
    expect(get$<HTMLInputElement>(wrapper, 'billing-page-check').element.checked).toBe(true)
    await get$(wrapper, 'filter-kind').setValue('time')
    await flushPromises()
    expect(find(wrapper, 'billing-action-bar').exists()).toBe(false)
    expect(checks(wrapper).some((box) => box.element.checked)).toBe(false)
  })

  it('says that the next page is loading, and keeps the current one', async () => {
    const entries = (query: Query) => (query.offset === 50 ? new Promise(() => {}) : page(rows, 54, 50))
    const { wrapper } = await open('/o/example/billing', { entries: (query) => entries(query) })
    expect(wrapper.get('main').text()).not.toContain('Loading')
    await click(wrapper, 'next')
    expect(wrapper.get('main').text()).toContain('Loading')
    expect(checks(wrapper)).toHaveLength(8)
  })

  it('refuses the 1001st row', async () => {
    const many = Array.from({ length: 1001 }, (_, n) => entry(n + 1, 2, webshop, acme, { minutes: 1 }))
    const { wrapper } = await open('/o/example/billing', { entries: () => page(many) })
    await click(wrapper, 'billing-select-page')
    expect(barText(wrapper)).toContain('1,000 selected')
    const last = checks(wrapper)[1000]!
    expect(last.element.checked).toBe(false)
    await get$(wrapper, 'billing-clear').trigger('click')
    await click(wrapper, 'billing-select-page')
    await last.setValue(true)
    await flushPromises()
    expect(last.element.checked).toBe(false)
    expect(barText(wrapper)).toContain('1,000 selected')
    expect(get$(wrapper, 'billing-too-large').text()).toContain('1,000')
  }, 30_000)

  it('reopens processed entries', async () => {
    const processed = rows.map((row) => ({ ...row, state: 'processed' as const, processed_at: stamp, version: 2 }))
    const { wrapper } = await open('/o/example/billing?state=processed', { entries: () => page(processed) })
    expect(get$(wrapper, 'billing-table').findAll('tbody tr')[0]?.text()).toContain('Processed')
    await checkRows(wrapper, 1)
    await click(wrapper, 'billing-reopen')
    expect(dialog(wrapper).text()).toContain('Reopen 1 entry?')
    expect(dialog(wrapper).text()).toContain('They become editable again and count as unprocessed.')
    let finish!: (value: unknown) => void
    post.mockReturnValue(new Promise((resolve) => (finish = resolve)))
    await click(wrapper, 'billing-confirm')
    expect(dialog(wrapper).findAll('button').every((button) => button.attributes('disabled') !== undefined)).toBe(true)
    await dialog(wrapper).trigger('cancel')
    expect(dialog(wrapper).element.open).toBe(true)
    const loads = calls('/billing').length
    finish(result(1))
    await flushPromises()
    expect(posts('reopen')[0]?.body).toEqual({ items: [item(processed[0]!)] })
    expect(toast(wrapper)).toBe('1 entry reopened')
    expect(calls('/billing').length).toBe(loads + 1)
    expect(dialog(wrapper).element.open).toBe(false)
  })

  it('stays in the confirm state after another failure and reuses the key', async () => {
    const { wrapper } = await open()
    await checkRows(wrapper, 1)
    await click(wrapper, 'billing-process')
    post.mockResolvedValue(refusal(500, 'internal'))
    await click(wrapper, 'billing-confirm')
    expect(toast(wrapper)).toBe('Something went wrong. Try again.')
    expect(dialog(wrapper).element.open).toBe(true)
    // The toast is inert behind a modal dialog, so the dialog says it too.
    expect(dialog(wrapper).get('[role="alert"]').text()).toBe('Something went wrong. Try again.')
    await click(wrapper, 'billing-cancel')
    await click(wrapper, 'billing-process')
    expect(dialog(wrapper).find('[role="alert"]').exists()).toBe(false)
    await click(wrapper, 'billing-confirm')
    const keys = posts('process').map((init) => init.headers['Idempotency-Key'])
    expect(keys[0]).toBe(keys[1])
  })

  it('reloads after a stale selection', async () => {
    const { wrapper } = await open()
    await checkRows(wrapper, 1, 2)
    await click(wrapper, 'billing-process')
    post.mockResolvedValue(stale('deleted', 'version_conflict', 'deleted'))
    await click(wrapper, 'billing-confirm')
    expect(get$(wrapper, 'billing-stale').findAll('li').map((li) => li.text())).toEqual(['1 changed by someone else', '2 deleted'])
    expect(get$(wrapper, 'billing-stale').get('[role="alert"]').text()).toBe("Some entries changed in the meantime or can't be processed.")
    const loads = calls('/entries').length
    await click(wrapper, 'billing-stale-reload')
    expect(calls('/entries').length).toBe(loads + 1)
    expect(find(wrapper, 'billing-action-bar').exists()).toBe(false)
    expect(document.activeElement).toBe(heading(wrapper))
  })

  it('handles an archived organization', async () => {
    const archived = await open('/o/example/billing', { orgs: [{ ...example, archived: true }] })
    expect(archived.wrapper.get('main').text()).toContain('This organization is archived. You can look, but not change anything.')
    expect(checks(archived.wrapper)).toHaveLength(0)
    archived.wrapper.unmount()
    mounted.pop()
    resetSession()

    const { wrapper, server } = await open()
    await checkRows(wrapper, 1)
    await click(wrapper, 'billing-process')
    server.orgs = [{ ...example, archived: true }]
    post.mockResolvedValue(refusal(409, 'organization_archived'))
    await click(wrapper, 'billing-confirm')
    expect(dialog(wrapper).element.open).toBe(false)
    expect(toast(wrapper)).toBe('This organization is archived.')
    expect(wrapper.get('main').text()).toContain('This organization is archived. You can look')
    expect(checks(wrapper)).toHaveLength(0)
    expect(find(wrapper, 'billing-action-bar').exists()).toBe(false)
    expect(document.activeElement).toBe(heading(wrapper))
  })

  it('retries every failed load', async () => {
    let broken = true
    const failing = { error: {}, response: { status: 500 } }
    const { wrapper } = await open('/o/example/billing', { billing: () => (broken ? failing : billing), entries: () => (broken ? failing : page(rows)) })
    expect(wrapper.get('main').text()).toContain("This couldn't be loaded. Try again.")
    expect(wrapper.findAll('[data-testid="billing-retry"]')).toHaveLength(1)
    broken = false
    await click(wrapper, 'billing-retry')
    expect(find(wrapper, 'billing-retry').exists()).toBe(false)
    expect(find(wrapper, 'billing-totals').exists()).toBe(true)
    expect(checks(wrapper)).toHaveLength(8)
  })

  it('returns focus after the dialog', async () => {
    const { wrapper } = await open()
    await checkRows(wrapper, 1)
    await click(wrapper, 'billing-process')
    await click(wrapper, 'billing-cancel')
    expect(document.activeElement).toBe(get$(wrapper, 'billing-process').element)
    await click(wrapper, 'billing-process')
    await dialog(wrapper).trigger('cancel')
    await flushPromises()
    expect(document.activeElement).toBe(get$(wrapper, 'billing-process').element)
    await click(wrapper, 'billing-process')
    post.mockResolvedValue(stale('already_processed'))
    await click(wrapper, 'billing-confirm')
    await click(wrapper, 'billing-stale-close')
    expect(document.activeElement).toBe(get$(wrapper, 'billing-process').element)
  })

  it('renders Dutch texts', async () => {
    setLocale('nl')
    const { wrapper } = await open()
    expect(wrapper.get('main h1').text()).toBe('Facturatie')
    expect(get$(wrapper, 'billing-status').findAll('label').map((label) => label.text())).toEqual(['Niet verwerkt', 'Verwerkt', 'Alle declarabele'])
    expect(get$(wrapper, 'billing-totals').findAll('dt').map((dt) => dt.text())).toEqual(['Niet verwerkte uren', 'Niet verwerkte km', 'Registraties'])
    expect(get$(wrapper, 'billing-export').text()).toBe('CSV exporteren')
    expect(get$(wrapper, 'billing-groups').get('caption').text()).toBe('Per klant en project')
    expect(get$(wrapper, 'billing-groups').findAll('thead th').map((th) => th.text())).toEqual(['Klant › project', 'Uren', 'Km', 'Registraties'])
    expect(get$(wrapper, 'billing-groups').findAll('tbody tr')[3]?.text()).toContain('Intern › Training')
    expect(checks(wrapper)[1]?.attributes('aria-label')).toBe('2 dec 2026, Webshop rebuild, 64 km selecteren')
    await checkRows(wrapper, 1, 2)
    expect(wrapper.text()).toContain('2 van 8 geselecteerd.')
    expect(get$(wrapper, 'billing-select-all').text()).toBe('Alle 8 overeenkomende selecteren')
    expect(get$(wrapper, 'billing-action-bar').attributes('aria-label')).toBe('Selectie')
    expect(barText(wrapper)).toContain('2 geselecteerd')
    expect(barText(wrapper)).toContain('4:00 u · 64 km')
    expect(get$(wrapper, 'billing-process').text()).toBe('Markeren als verwerkt')
    await click(wrapper, 'billing-process')
    expect(dialog(wrapper).text()).toContain('2 registraties als verwerkt markeren?')
    post.mockResolvedValue(stale('not_billable', 'not_found', 'not_processed'))
    await click(wrapper, 'billing-confirm')
    expect(dialog(wrapper).text()).toContain('Er is niets gewijzigd')
    expect(get$(wrapper, 'billing-stale').findAll('li').map((li) => li.text())).toEqual(['1 niet verwerkt', '1 niet declarabel', '1 niet meer beschikbaar'])
    expect(get$(wrapper, 'billing-stale-reload').text()).toBe('Opnieuw laden')
    await click(wrapper, 'billing-stale-close')
    await click(wrapper, 'billing-process')
    post.mockResolvedValue(result(2))
    await click(wrapper, 'billing-confirm')
    expect(toast(wrapper)).toBe('2 registraties als verwerkt gemarkeerd')
  })
})
