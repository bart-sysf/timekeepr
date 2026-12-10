import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import App from '@/App.vue'
import { i18n, setLocale } from '@/i18n'
import type { Entry } from '@/lib/entries'
import { resetSession } from '@/lib/session'
import { createAppRouter } from '@/router'
import { alice, backend, example, get, ok } from '@/test/api-mock'

vi.mock('@/lib/api/client', async () => (await import('@/test/api-mock')).clientModule)

const mounted: VueWrapper[] = []
afterEach(() => {
  while (mounted.length) mounted.pop()?.unmount()
  vi.useRealTimers()
})
beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] })
  vi.setSystemTime(new Date('2026-12-10T09:00:00Z'))
  localStorage.clear()
  setLocale('en')
  resetSession()
  document.body.innerHTML = ''
})

const uuid = (n: number) => `0193b6a2-0000-7000-8000-${String(n).padStart(12, '0')}`
const orgBase = `/organizations/${example.id}`
const ref = (id: number, name: string) => ({ id: uuid(id), name, archived: false })

const summary = (total: number, billable: number, meters: number) => ({
  time: { total_minutes: total, billable_minutes: billable, non_billable_minutes: total - billable, processed_minutes: 0, unprocessed_minutes: billable },
  mileage: { total_meters: meters, billable_meters: meters, non_billable_meters: 0, processed_meters: 0, unprocessed_meters: meters },
  by_project: [],
})
const outstanding = { time_minutes: 210, mileage_meters: 30_250, oldest_work_date: '2026-02-03', by_project: [] }
const target = {
  user: { id: alice.id, display_name: 'Alice Example' },
  former_member: false,
  year: 2026,
  target_minutes: 72_000,
  actual_minutes: 390,
  remaining_minutes: 71_610,
  progress_bp: 54,
}

const common = {
  user: { id: alice.id, display_name: 'Alice Example' },
  billable_override: null,
  is_billable: true,
  state: 'unprocessed' as const,
  processed_at: null,
  deleted: false,
  source: 'ui' as const,
  version: 1,
  created_at: '2026-12-09T09:00:00.000Z',
  updated_at: '2026-12-09T09:00:00.000Z',
}
const entries: Entry[] = [
  {
    ...common,
    id: uuid(601),
    kind: 'time',
    work_date: '2026-12-09',
    project: ref(200, 'Webshop rebuild'),
    customer: ref(100, 'Acme Bakery'),
    work_type: ref(300, 'Development'),
    duration_minutes: 180,
    timing: null,
    description: 'Checkout flow',
  },
  {
    ...common,
    id: uuid(602),
    kind: 'mileage',
    work_date: '2026-12-08',
    project: ref(201, 'Fleet portal'),
    customer: ref(101, 'Harbor Logistics'),
    distance_meters: 88_400,
    origin: 'Office',
    destination: 'Harbor Logistics',
    return_trip: true,
    purpose: 'Go-live',
  },
]
const page = (items: Entry[]) => ({ items, next_offset: null, totals: { count: items.length, time_minutes: 0, mileage_meters: 0 } })

type Query = Record<string, unknown>

interface Server {
  summary: (query: Query) => unknown
  outstanding: () => unknown
  targets: () => unknown
  entries: () => unknown
}

async function open(over: Partial<Server> = {}) {
  const server: Server = {
    summary: (query) => (query.date_from === '2026-12-01' ? summary(300, 240, 64_000) : summary(390, 330, 76_500)),
    outstanding: () => outstanding,
    targets: () => ({ year: 2026, items: [target] }),
    entries: () => page(entries),
    ...over,
  }
  backend({ me: alice, orgs: [example] })
  const base = get.getMockImplementation() as (p: string, i?: unknown) => Promise<unknown>
  const answer = (value: unknown) => (value && typeof value === 'object' && 'response' in value ? value : ok(value))
  get.mockImplementation(async (p: string, init?: { params?: { query?: Query } }) => {
    const query = init?.params?.query ?? {}
    if (p === `${orgBase}/reports/summary`) return answer(server.summary(query))
    if (p === `${orgBase}/reports/outstanding`) return answer(server.outstanding())
    if (p === `${orgBase}/annual-hours-targets`) return answer(server.targets())
    if (p === `${orgBase}/entries`) return answer(server.entries())
    return base(p, init)
  })
  const router = createAppRouter(createMemoryHistory())
  void router.push('/o/example')
  await router.isReady()
  const wrapper = mount(App, { global: { plugins: [router, i18n] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}

const one = (wrapper: VueWrapper, id: string) => wrapper.get(`[data-testid="${id}"]`)
const text = (el: { element: Element }) => (el.element.textContent ?? '').replace(/\s+/g, ' ').trim()
const requests = () =>
  get.mock.calls
    .filter((c) => String(c[0]).startsWith(`${orgBase}/`))
    .map((c) => [String(c[0]).slice(orgBase.length + 1), (c[1] as { params?: { query?: unknown } }).params?.query])
const failure = { error: {}, response: { status: 500 } }

describe('Overview', () => {
  it('sends the five overview requests (R16)', async () => {
    await open()
    expect(requests()).toEqual([
      ['reports/summary', { date_from: '2026-12-01', date_to: '2026-12-31', user_id: alice.id }],
      ['reports/summary', { date_from: '2026-01-01', date_to: '2026-12-31', user_id: alice.id }],
      ['reports/outstanding', undefined],
      ['annual-hours-targets', { year: 2026, user_id: alice.id }],
      ['entries', { user_id: alice.id, limit: 5 }],
    ])
  })

  it('shows my month and year (R17)', async () => {
    const { wrapper } = await open()
    expect(wrapper.findAll('main section').map((s) => s.attributes('data-testid'))).toEqual(['overview-work', 'overview-target', 'overview-outstanding', 'overview-recent'])
    const work = one(wrapper, 'overview-work')
    const table = work.get('table')
    expect(table.attributes('aria-labelledby')).toBe(work.get('h2').attributes('id'))
    expect(text(work.get('h2'))).toBe('Your work')
    expect(table.findAll('thead th').map(text)).toEqual(['December', '2026'])
    expect(table.findAll('tbody tr').map((r) => r.findAll('th, td').map(text))).toEqual([
      ['Hours', '5:00', '6:30'],
      ['Billable', '4:00', '5:30'],
      ['Utilization', '80.0%', '84.6%'],
      ['Km', '64', '76.5'],
    ])
  })

  it('shows target progress or a link to set one (R17)', async () => {
    const { wrapper } = await open()
    const panel = one(wrapper, 'overview-target')
    expect(text(panel.get('h2'))).toBe('Your target for 2026')
    expect(text(panel)).toContain('0.5%')
    expect(text(panel)).toContain('6:30 of 1200:00 · 1193:30 to go')

    const reached = await open({ targets: () => ({ year: 2026, items: [{ ...target, target_minutes: 300, remaining_minutes: 0, progress_bp: 13000 }] }) })
    expect(text(one(reached.wrapper, 'overview-target'))).toContain('6:30 of 5:00 · Target reached')

    const none = await open({ targets: () => ({ year: 2026, items: [] }) })
    const empty = one(none.wrapper, 'overview-target')
    expect(text(empty)).toContain('No target for 2026.')
    expect(empty.get('a').text()).toBe('Set one in Reports')
    expect(empty.get('a').attributes('href')).toBe('/o/example/reports?view=targets')
  })

  it('shows organization outstanding work (R16, R17)', async () => {
    const { wrapper } = await open()
    const panel = one(wrapper, 'overview-outstanding')
    expect(panel.findAll('dt').map(text)).toEqual(['Hours', 'Km'])
    expect(panel.findAll('dd').map(text)).toEqual(['3:30', '30.25'])
    expect(text(panel)).toContain('Oldest from Feb 3, 2026. Billable, not processed, for the whole organization.')
    expect(panel.get('a').text()).toBe('Open Billing')
    expect(panel.get('a').attributes('href')).toBe('/o/example/billing')
  })

  it('lists my five latest entries (R17)', async () => {
    const { wrapper } = await open()
    const panel = one(wrapper, 'overview-recent')
    expect(panel.findAll('li').map((li) => li.findAll('li > *').map(text))).toEqual([
      ['Dec 9, 2026', 'Checkout flow Acme Bakery › Webshop rebuild', '3:00'],
      ['Dec 8, 2026', 'Go-live · Office – Harbor Logistics – Office Harbor Logistics › Fleet portal', '88.4 km'],
    ])
    expect(panel.get('a').text()).toBe('All entries')
    expect(panel.get('a').attributes('href')).toBe(`/o/example/entries?user_id=${alice.id}`)
  })

  it('shows empty states (R17)', async () => {
    const { wrapper } = await open({
      summary: () => summary(0, 0, 0),
      outstanding: () => ({ ...outstanding, time_minutes: 0, mileage_meters: 0, oldest_work_date: null }),
      entries: () => page([]),
    })
    expect(one(wrapper, 'overview-work').findAll('tbody tr')[2]!.findAll('td').map(text)).toEqual(['–', '–'])
    expect(text(one(wrapper, 'overview-outstanding'))).toContain('Nothing waiting to be billed.')
    expect(text(one(wrapper, 'overview-recent'))).toContain('Nothing registered yet. Add work in the Week or Entries.')
  })

  it('retries after a failure (R16)', async () => {
    let down = true
    const { wrapper } = await open({ outstanding: () => (down ? failure : outstanding) })
    expect(wrapper.get('[role="alert"]').text()).toContain("This couldn't be loaded. Try again.")
    down = false
    get.mockClear()
    await one(wrapper, 'overview-retry').trigger('click')
    await flushPromises()
    expect(requests().map(([path]) => path)).toEqual(['reports/outstanding'])
    expect(wrapper.find('[data-testid="overview-work"]').exists()).toBe(true)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })
})
