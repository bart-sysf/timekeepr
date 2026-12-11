import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import App from '@/App.vue'
import { i18n, setLocale } from '@/i18n'
import type { Breakdown, BreakdownGroup, GroupBy, Target, TripLog } from '@/lib/reports'
import { resetSession } from '@/lib/session'
import { dismissToast, toast } from '@/lib/toast'
import { createAppRouter } from '@/router'
import { alice, backend, del, example, get, ok, put, sample } from '@/test/api-mock'

vi.mock('@/lib/api/client', async () => (await import('@/test/api-mock')).clientModule)

const mounted: VueWrapper[] = []
afterEach(() => {
  while (mounted.length) mounted.pop()?.unmount()
  dismissToast()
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

const bob = uuid(11)
const carol = uuid(12)
const member = (id: string, name: string, removed = false) => ({ id, username: name.split(' ')[0]!.toLowerCase(), display_name: name, disabled: false, removed })
const members = [member(alice.id, 'Alice Example'), member(bob, 'Bob Example', true), member(carol, 'Carol Example')]

const ref = (id: number, name: string, archived = false) => ({ id: uuid(id), name, archived })
const acme = ref(100, 'Acme Bakery')
const mill = ref(101, 'Old Mill Foods', true)
const webshop = ref(200, 'Webshop rebuild')
const administration = ref(201, 'Administration')

/** total, billable, non-billable, processed, unprocessed */
type Five = [number, number, number, number, number]
const time = ([total_minutes, billable_minutes, non_billable_minutes, processed_minutes, unprocessed_minutes]: Five) => ({
  total_minutes,
  billable_minutes,
  non_billable_minutes,
  processed_minutes,
  unprocessed_minutes,
})
const mileage = ([total_meters, billable_meters, non_billable_meters, processed_meters, unprocessed_meters]: Five) => ({
  total_meters,
  billable_meters,
  non_billable_meters,
  processed_meters,
  unprocessed_meters,
})
const none: Five = [0, 0, 0, 0, 0]

const group = (key: string, name: string, t: Five, m: Five, bp: number | null, archived = false): BreakdownGroup => ({
  key,
  name,
  archived,
  customer: null,
  time: time(t),
  mileage: mileage(m),
  utilization_bp: bp,
})

const totals = { time: time([510, 450, 60, 240, 210]), mileage: mileage([106_750, 94_250, 12_500, 64_000, 30_250]), utilization_bp: 8824 }
const breakdown = (group_by: GroupBy, groups: BreakdownGroup[], over: Partial<Breakdown> = {}): Breakdown => ({
  date_from: '2026-01-01',
  date_to: '2026-03-31',
  user_id: null,
  group_by,
  mileage_excluded: false,
  totals,
  groups,
  ...over,
})

const byGroup: Record<string, Breakdown> = {
  customer: breakdown('customer', [
    group(acme.id, acme.name, [330, 330, 0, 240, 90], [64_000, 64_000, 0, 64_000, 0], 10000),
    group(mill.id, mill.name, [120, 120, 0, 0, 120], [30_250, 30_250, 0, 0, 30_250], 10000, true),
    group('none', '', [60, 0, 60, 0, 0], [12_500, 0, 12_500, 0, 0], 0),
  ]),
  month: breakdown('month', [
    group('2026-01', '2026-01', [300, 240, 60, 240, 0], [64_000, 64_000, 0, 64_000, 0], 8000),
    group('2026-02', '2026-02', [210, 210, 0, 0, 210], [42_750, 30_250, 12_500, 0, 30_250], 10000),
    group('2026-03', '2026-03', none, none, null),
  ]),
  work_type: breakdown(
    'work_type',
    [group(uuid(300), 'Development', [360, 360, 0, 240, 120], none, 10000), group(uuid(301), 'Meetings', [150, 90, 60, 0, 90], none, 6000)],
    { mileage_excluded: true, totals: { ...totals, mileage: mileage(none) } },
  ),
  project: breakdown('project', [{ ...group(webshop.id, webshop.name, [330, 330, 0, 240, 90], none, 10000), customer: acme }, group(administration.id, administration.name, [60, 0, 60, 0, 0], none, 0)]),
  user: breakdown('user', [group(alice.id, 'Alice Example', [390, 330, 60, 240, 90], none, 8462), group(bob, 'Bob Example', [120, 120, 0, 0, 120], none, 10000, true)]),
}

const trip = (n: number, work_date: string, user: [string, string], destination: string, purpose: string, meters: number, over: Partial<TripLog['trips'][number]> = {}) => ({
  id: uuid(700 + n),
  work_date,
  user: { id: user[0], display_name: user[1] },
  origin: 'Office',
  destination,
  return_trip: false,
  purpose,
  distance_meters: meters,
  project: webshop,
  customer: acme,
  billable: true,
  state: 'unprocessed' as const,
  ...over,
})
const sprint = trip(5, '2026-01-12', [alice.id, 'Alice Example'], 'Acme Bakery', 'Sprint review', 64_000, { return_trip: true, state: 'processed' })
const mail = trip(6, '2026-02-17', [alice.id, 'Alice Example'], 'Post office', 'Mail', 12_500, { project: administration, customer: null, billable: false, state: 'non_billable' })
const migration = trip(7, '2026-02-03', [bob, 'Bob Example'], 'Old Mill', 'Data migration', 30_250)
const tripLog = (trips: TripLog['trips'], months: [string, number, number][]): TripLog => ({
  date_from: '2026-01-01',
  date_to: '2026-03-31',
  user_id: null,
  trip_count: trips.length,
  total_meters: trips.reduce((sum, t) => sum + t.distance_meters, 0),
  months: months.map(([month, trip_count, total_meters]) => ({ month, trip_count, total_meters })),
  trips,
})
const aliceTrips = tripLog(
  [sprint, mail],
  [
    ['2026-01', 1, 64_000],
    ['2026-02', 1, 12_500],
    ['2026-03', 0, 0],
  ],
)
const allTrips = tripLog(
  [sprint, migration, mail],
  [
    ['2026-01', 1, 64_000],
    ['2026-02', 2, 42_750],
    ['2026-03', 0, 0],
  ],
)

const target = (userId: string, name: string, minutes: number, actual: number, bp: number, former = false): Target => ({
  user: { id: userId, display_name: name },
  former_member: former,
  year: 2026,
  target_minutes: minutes,
  actual_minutes: actual,
  remaining_minutes: Math.max(0, minutes - actual),
  progress_bp: bp,
})
const aliceTarget = target(alice.id, 'Alice Example', 72_000, 390, 54)
const bobTarget = target(bob, 'Bob Example', 60_000, 120, 20, true)

type Query = Record<string, string>

interface Server {
  breakdown: (query: Query) => unknown
  trips: (query: Query) => unknown
  targets: (query: Query) => unknown
  members: () => unknown
  orgs: (typeof example)[]
}

async function open(path: string, over: Partial<Server> = {}) {
  const server: Server = {
    breakdown: (query) => byGroup[query.group_by!],
    trips: (query) => (query.user_id ? aliceTrips : allTrips),
    targets: (query) => ({ year: Number(query.year), items: query.year === '2026' ? [aliceTarget, bobTarget] : [] }),
    members: () => ({ items: members }),
    orgs: [example],
    ...over,
  }
  backend({ me: alice, orgs: server.orgs })
  const base = get.getMockImplementation() as (p: string, i?: unknown) => Promise<unknown>
  const answer = (value: unknown) => (value instanceof Promise || (value && typeof value === 'object' && 'response' in value) ? value : ok(value))
  const list = (items: unknown[]) => ok({ items, next_offset: null })
  get.mockImplementation(async (p: string, init?: { params?: { query?: Record<string, unknown> } }) => {
    const query = Object.fromEntries(Object.entries(init?.params?.query ?? {}).map(([k, v]) => [k, String(v)]))
    if (p === `${orgBase}/reports/breakdown`) return answer(server.breakdown(query))
    if (p === `${orgBase}/reports/trip-log`) return answer(server.trips(query))
    if (p === `${orgBase}/annual-hours-targets`) return answer(server.targets(query))
    if (p === `${orgBase}/members`) return answer(server.members())
    if (p === `${orgBase}/customers`) return list([acme, mill])
    if (p === `${orgBase}/projects`) return list([webshop, administration])
    if (p === `${orgBase}/work-types`) return list([ref(300, 'Development'), ref(301, 'Meetings')])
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
const one = <T extends Element = HTMLElement>(wrapper: VueWrapper, id: string) => wrapper.get<T>(`[data-testid="${id}"]`)
const text = (el: { element: Element }) => (el.element.textContent ?? '').replace(/\s+/g, ' ').trim()
/** Every row of a table as the text of its cells. */
const rows = (wrapper: VueWrapper, selector: string) => wrapper.findAll(selector).map((row) => row.findAll('th, td').map(text))
const calls = (suffix: string) => get.mock.calls.filter((c) => c[0] === `${orgBase}/${suffix}`).map((c) => (c[1] as { params?: { query?: unknown } }).params?.query)
const press = async (wrapper: VueWrapper, selector: string) => {
  const el = wrapper.get<HTMLElement>(selector)
  el.element.focus()
  await el.trigger('click')
  await flushPromises()
}

const march = 'period=custom&date_from=2026-01-01&date_to=2026-03-31'

describe('Totals', () => {
  it('shows the totals and the customer groups (R7)', async () => {
    const { wrapper } = await open(`/o/example/reports?${march}&group=customer`)
    expect(calls('reports/breakdown')).toEqual([{ group_by: 'customer', date_from: '2026-01-01', date_to: '2026-03-31' }])
    expect(calls('members')).toEqual([{ include_removed: 'true' }])
    expect(rows(wrapper, '[data-testid="reports-totals"] tbody tr')).toEqual([
      ['Hours', '8:30', '7:30', '1:00', '4:00', '3:30'],
      ['Km', '106.75', '94.25', '12.5', '64', '30.25'],
    ])
    expect(text(one(wrapper, 'reports-totals'))).toContain('Utilization 88.2% · Billable hours as a share of all hours.')
    const groups = one(wrapper, 'reports-groups')
    expect(text(groups.get('caption'))).toBe('By customer')
    expect(groups.findAll('thead th').map(text)).toEqual(['Customer', 'Hours', 'Billable', 'Non-billable', 'Unprocessed', 'Utilization', 'Km', 'Billable km', 'Unprocessed km'])
    expect(rows(wrapper, '[data-testid="reports-groups"] tbody tr, [data-testid="reports-groups"] tfoot tr')).toEqual([
      ['Acme Bakery', '5:30', '5:30', '0:00', '1:30', '100.0%', '64', '64', '0'],
      ['Old Mill Foods Archived', '2:00', '2:00', '0:00', '2:00', '100.0%', '30.25', '30.25', '30.25'],
      ['Internal', '1:00', '0:00', '1:00', '0:00', '0.0%', '12.5', '0', '0'],
      ['Total', '8:30', '7:30', '1:00', '3:30', '88.2%', '106.75', '94.25', '30.25'],
    ])
    expect(one(wrapper, 'reports-export').attributes('href')).toBe(
      `/api/v1/organizations/${example.id}/exports/breakdown.csv?group_by=customer&date_from=2026-01-01&date_to=2026-03-31`,
    )
    expect(one(wrapper, 'reports-export').attributes('download')).toBeDefined()
    expect(find(wrapper, 'reports-time-only').exists()).toBe(false)
  })

  it('formats percent and km in Dutch (R8)', async () => {
    setLocale('nl')
    const { wrapper } = await open(`/o/example/reports?${march}&group=customer`)
    expect(text(one(wrapper, 'reports-totals'))).toContain('106,75')
    expect(text(one(wrapper, 'reports-totals'))).toContain('88,2%')
    expect(rows(wrapper, '[data-testid="reports-groups"] tbody tr').map((r) => r[0])).toEqual(['Acme Bakery', 'Old Mill Foods Gearchiveerd', 'Intern'])
    expect(wrapper.get('main h1').text()).toBe('Rapportages')
  })

  it('names project and person groups (R7)', async () => {
    const { wrapper, router } = await open(`/o/example/reports?${march}&group=project`)
    expect(rows(wrapper, '[data-testid="reports-groups"] tbody tr').map((r) => r[0])).toEqual(['Acme Bakery › Webshop rebuild', 'Internal › Administration'])
    await router.push(`/o/example/reports?${march}&group=user`)
    await flushPromises()
    expect(rows(wrapper, '[data-testid="reports-groups"] tbody tr').map((r) => r[0])).toEqual(['Alice Example', 'Bob Example Former member'])
  })

  it('lists every month with zeros (R7)', async () => {
    const { wrapper } = await open(`/o/example/reports?${march}`)
    const body = rows(wrapper, '[data-testid="reports-groups"] tbody tr')
    expect(body.map((r) => r[0])).toEqual(['January 2026', 'February 2026', 'March 2026'])
    expect(body[2]).toEqual(['March 2026', '0:00', '0:00', '0:00', '0:00', '–', '0', '0', '0'])
    setLocale('nl')
    await flushPromises()
    expect(rows(wrapper, '[data-testid="reports-groups"] tbody tr')[0]![0]).toBe('Januari 2026')
  })

  it('says when there is nothing to group (R7)', async () => {
    const empty = breakdown('customer', [], { totals: { time: time(none), mileage: mileage(none), utilization_bp: null } })
    const { wrapper } = await open('/o/example/reports?group=customer', { breakdown: () => empty })
    expect(text(one(wrapper, 'reports-empty'))).toBe('Nothing registered in this period.')
    expect(one(wrapper, 'reports-groups').find('table').exists()).toBe(false)
    expect(text(one(wrapper, 'reports-totals'))).toContain('Utilization –')
  })

  it('drops km columns for work types (R6, R7)', async () => {
    const { wrapper } = await open(`/o/example/reports?${march}&group=work_type`)
    expect(text(one(wrapper, 'reports-time-only'))).toBe('Work types apply to time only; mileage is left out.')
    expect(one(wrapper, 'reports-groups').findAll('thead th').map(text)).toEqual(['Work type', 'Hours', 'Billable', 'Non-billable', 'Unprocessed', 'Utilization'])
    expect(rows(wrapper, '[data-testid="reports-groups"] tbody tr')[1]).toEqual(['Meetings', '2:30', '1:30', '1:00', '1:30', '60.0%'])
  })

  it('groups and filters through the URL (R6)', async () => {
    const { wrapper, router } = await open(`/o/example/reports?${march}`)
    expect(find(wrapper, 'filter-date-from').exists()).toBe(false)
    expect(find(wrapper, 'filter-q').exists()).toBe(false)
    await wrapper.get('#reports-group-customer').setValue()
    await flushPromises()
    await wrapper.get('[data-testid="filter-state"]').setValue('unprocessed')
    await flushPromises()
    await wrapper.get('[data-testid="filter-person"]').setValue(bob)
    await flushPromises()
    expect(router.currentRoute.value.query).toMatchObject({ group: 'customer', state: 'unprocessed', user_id: bob })
    expect(calls('reports/breakdown').at(-1)).toEqual({ group_by: 'customer', date_from: '2026-01-01', date_to: '2026-03-31', state: 'unprocessed', user_id: bob })
    await press(wrapper, '[data-testid="clear-filters"]')
    expect(router.currentRoute.value.query).toEqual({ period: 'custom', date_from: '2026-01-01', date_to: '2026-03-31', group: 'customer' })
  })
})

describe('the page', () => {
  it('shows the resolved period and switches periods (R3)', async () => {
    const { wrapper, router } = await open('/o/example/reports')
    expect(text(one(wrapper, 'reports-period'))).toContain('Jan 1, 2026 – Dec 31, 2026')
    await one(wrapper, 'reports-period').get('select').setValue('last_month')
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ period: 'last_month' })
    expect(calls('reports/breakdown').at(-1)).toMatchObject({ date_from: '2026-11-01', date_to: '2026-11-30' })
    const tabs = one(wrapper, 'reports-tabs').findAll('a')
    expect(tabs.map((a) => [a.text(), a.attributes('href'), a.attributes('aria-current')])).toEqual([
      ['Totals', '/o/example/reports?period=last_month', 'page'],
      ['Trip log', '/o/example/reports?view=trips&period=last_month', undefined],
      ['Targets', '/o/example/reports?view=targets&period=last_month', undefined],
    ])
  })

  it('refuses a custom period over 366 days without a request (R4)', async () => {
    const { wrapper } = await open('/o/example/reports?period=custom&date_from=2026-01-01&date_to=2027-01-02')
    expect(calls('reports/breakdown')).toEqual([])
    expect(text(one(wrapper, 'reports-period-error'))).toBe('A period can be at most 366 days.')
    expect(one(wrapper, 'reports-to').attributes('aria-invalid')).toBe('true')
    await one(wrapper, 'reports-to').setValue('2025-12-31')
    await flushPromises()
    expect(text(one(wrapper, 'reports-period-error'))).toBe('The end date must be on or after the start date.')
    await one(wrapper, 'reports-to').setValue('')
    await flushPromises()
    expect(text(one(wrapper, 'reports-period-error'))).toBe('Choose both dates.')
    expect(calls('reports/breakdown')).toEqual([])
    expect(find(wrapper, 'reports-export').exists()).toBe(false)
    await one(wrapper, 'reports-to').setValue('2026-12-31')
    await flushPromises()
    expect(find(wrapper, 'reports-period-error').exists()).toBe(false)
    expect(calls('reports/breakdown')).toHaveLength(1)
  })

  it('drops a typed date the report cannot use (R4)', async () => {
    const { wrapper } = await open(`/o/example/reports?${march}`)
    const from = one<HTMLInputElement>(wrapper, 'reports-from')
    await from.setValue('1999-05-01')
    await from.trigger('blur')
    expect(from.element.value).toBe('2026-01-01')
  })

  it('ignores an answer to an earlier query (R5)', async () => {
    let release: (value: unknown) => void = () => {}
    const slow = new Promise((resolve) => (release = resolve))
    const { wrapper, router } = await open(`/o/example/reports?${march}&group=customer`, {
      breakdown: (query) => (query.group_by === 'customer' ? slow : byGroup.month),
    })
    await router.push(`/o/example/reports?${march}`)
    await flushPromises()
    release(ok(byGroup.customer))
    await flushPromises()
    expect(text(one(wrapper, 'reports-groups').get('caption'))).toBe('By month')
  })

  it('reloads everything for another organization (R5)', async () => {
    const { wrapper, router } = await open('/o/example/reports', { orgs: [example, sample] })
    const base = get.getMockImplementation() as (p: string, i?: unknown) => Promise<unknown>
    get.mockImplementation(async (p: string, init?: unknown) => {
      if (p === `/organizations/${sample.id}/reports/breakdown`) return ok(byGroup.customer)
      if (p === `/organizations/${sample.id}/members`) return ok({ items: members })
      if (p.startsWith(`/organizations/${sample.id}/`)) return ok({ items: [], next_offset: null })
      return base(p, init)
    })
    get.mockClear()
    await router.push('/o/sample/reports')
    await flushPromises()
    const asked = get.mock.calls.map((c) => String(c[0]).replace(`/organizations/${sample.id}/`, ''))
    expect(asked.sort()).toEqual(['customers', 'members', 'projects', 'reports/breakdown', 'work-types'])
    expect(text(one(wrapper, 'reports-groups').get('caption'))).toBe('By customer')
  })

  it('keeps the state in the URL and cleans it (R2)', async () => {
    const { router } = await open('/o/example/reports?view=charts&period=this_year&date_from=2026-02-01&group=work_type&kind=mileage&year=2025&user_id=me')
    expect(router.currentRoute.value.query).toEqual({ group: 'work_type' })
    expect(calls('reports/breakdown')).toEqual([{ group_by: 'work_type', date_from: '2026-01-01', date_to: '2026-12-31' }])
  })

  it('retries only failed requests (R5)', async () => {
    let down = true
    const { wrapper } = await open(`/o/example/reports?${march}&group=customer`, {
      breakdown: () => (down ? { error: {}, response: { status: 500 } } : byGroup.customer),
    })
    expect(wrapper.get('[role="alert"]').text()).toContain("This couldn't be loaded. Try again.")
    down = false
    const before = calls('members').length
    await press(wrapper, '[data-testid="reports-retry"]')
    expect(calls('reports/breakdown')).toHaveLength(2)
    expect(calls('members')).toHaveLength(before)
    expect(find(wrapper, 'reports-totals').exists()).toBe(true)
  })
})

describe('Trip log', () => {
  it('renders the trip log by month (R11)', async () => {
    const { wrapper } = await open(`/o/example/reports?view=trips&${march}&user_id=${alice.id}`)
    expect(calls('reports/trip-log')).toEqual([{ date_from: '2026-01-01', date_to: '2026-03-31', user_id: alice.id }])
    const table = one(wrapper, 'reports-trips')
    expect(text(table.get('caption'))).toBe('Trip log · 2 trips · 76.5 km')
    expect(table.findAll('thead th').map(text)).toEqual(['Date', 'Route', 'Purpose', 'Customer › project', 'Km', 'Status'])
    const months = table.findAll('tbody')
    expect(months.map((body) => body.findAll('th[scope="rowgroup"] > span > span').map(text))).toEqual([
      ['January 2026', '1 trip · 64 km'],
      ['February 2026', '1 trip · 12.5 km'],
      ['March 2026', 'No trips'],
    ])
    expect(months[0]!.findAll('tr')[1]!.findAll('td').map(text)).toEqual([
      'Jan 12, 2026',
      'Office – Acme Bakery – Office',
      'Sprint review',
      'Acme Bakery › Webshop rebuild',
      '64',
      'Processed',
    ])
    expect(months[1]!.findAll('tr')[1]!.findAll('td').map(text)).toEqual(['Feb 17, 2026', 'Office – Post office', 'Mail', 'Internal › Administration', '12.5', 'Not billable'])
    expect(table.get('tfoot').findAll('th, td').map(text)).toEqual(['Period total', '76.5', '2 trips'])
    expect(one(wrapper, 'reports-export').attributes('href')).toBe(
      `/api/v1/organizations/${example.id}/exports/trip-log.csv?date_from=2026-01-01&date_to=2026-03-31&user_id=${alice.id}`,
    )
  })

  it('shows the driver only for everyone (R11)', async () => {
    const { wrapper } = await open(`/o/example/reports?view=trips&${march}`)
    const table = one(wrapper, 'reports-trips')
    expect(table.findAll('thead th').map(text)[1]).toBe('Driver')
    const february = table.findAll('tbody')[1]!.findAll('tr')
    expect(text(february[1]!.findAll('td')[1]!)).toBe('Bob Example Former member')
    expect(text(february[1]!.findAll('td')[6]!)).toBe('Billable, not processed')
  })

  it('shows the export limit for a large trip log (R12)', async () => {
    const tooLarge = { error: { error: { code: 'export_too_large', message: 'x' } }, response: { status: 422 } }
    const { wrapper } = await open('/o/example/reports?view=trips', { trips: () => tooLarge })
    expect(wrapper.get('main').text()).toContain('Too many entries to export. Narrow the filters.')
    expect(find(wrapper, 'reports-trips').exists()).toBe(false)
    expect(find(wrapper, 'reports-retry').exists()).toBe(false)
  })

  it('lists former members in the person select (R10)', async () => {
    const { wrapper, router } = await open('/o/example/reports?view=trips')
    const select = one(wrapper, 'reports-person')
    expect(select.findAll('option').map(text)).toEqual(['Everyone', 'Alice Example', 'Bob Example (former member)', 'Carol Example'])
    await select.setValue(bob)
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ view: 'trips', user_id: bob })
  })

  it('has no person select with one member (R10)', async () => {
    const { wrapper } = await open('/o/example/reports?view=trips', { members: () => ({ items: [members[0]] }) })
    expect(find(wrapper, 'reports-person').exists()).toBe(false)
    expect(one(wrapper, 'reports-trips').findAll('thead th').map(text)).not.toContain('Driver')
  })
})

describe('Targets', () => {
  const row = (wrapper: VueWrapper, userId: string) => wrapper.get(`[data-testid="reports-targets"] tr[data-user="${userId}"]`)
  const cells = (wrapper: VueWrapper, userId: string) => row(wrapper, userId).findAll('th, td').slice(0, 5).map(text)
  const inRow = (userId: string, id: string) => `tr[data-user="${userId}"] [data-testid="${id}"]`

  it('lists targets with former members (R14)', async () => {
    const { wrapper } = await open('/o/example/reports?view=targets')
    expect(calls('annual-hours-targets')).toEqual([{ year: 2026 }])
    expect(rows(wrapper, '[data-testid="reports-targets"] tbody tr').map((r) => r.slice(0, 5))).toEqual([
      ['Alice Example', '1200:00', '6:30', '1193:30', '0.5%'],
      ['Bob Example Former member', '1000:00', '2:00', '998:00', '0.2%'],
      ['Carol Example', 'No target', '–', '–', '–'],
    ])
    expect(text(one(wrapper, 'reports-targets').get('caption'))).toBe('Targets 2026')
  })

  it('marks a reached target (R14)', async () => {
    const reached = target(alice.id, 'Alice Example', 300, 390, 13000)
    const { wrapper } = await open('/o/example/reports?view=targets', { targets: () => ({ year: 2026, items: [reached] }) })
    expect(cells(wrapper, alice.id)[4]).toBe('130.0% Reached')
    expect(row(wrapper, alice.id).get('.target-bar > span').attributes('style')).toContain('inline-size: 100%')
    // A former member without a target stays out.
    expect(wrapper.find(`tr[data-user="${bob}"]`).exists()).toBe(false)
  })

  it('sets, validates and removes a target with undo (R15)', async () => {
    const { wrapper } = await open('/o/example/reports?view=targets')
    const set = inRow(carol, 'reports-target-edit')
    expect(wrapper.get(set).attributes('aria-label')).toBe('Set target for Carol Example')
    await press(wrapper, set)
    const input = () => wrapper.get<HTMLInputElement>('[data-testid="reports-target-input"]')
    expect(document.activeElement).toBe(input().element)
    expect(input().attributes('aria-label')).toBe('Target in hours for Carol Example')
    for (const value of ['0', '8785', '12.5', '']) {
      await input().setValue(value)
      await wrapper.get('[data-testid="reports-target-save"]').trigger('click')
      await flushPromises()
      expect(text(one(wrapper, 'reports-target-error'))).toBe('Enter whole hours from 1 to 8,784.')
      expect(input().attributes('aria-invalid')).toBe('true')
    }
    expect(put).not.toHaveBeenCalled()

    await input().trigger('keydown', { key: 'Escape' })
    await flushPromises()
    expect(find(wrapper, 'reports-target-input').exists()).toBe(false)
    expect(document.activeElement).toBe(wrapper.get(set).element)

    await press(wrapper, set)
    put.mockResolvedValue(ok(target(carol, 'Carol Example', 60_000, 0, 0)))
    await input().setValue('1000')
    await wrapper.get('[data-testid="reports-target-save"]').trigger('click')
    await flushPromises()
    expect(put).toHaveBeenCalledWith(`${orgBase}/annual-hours-targets/${carol}/2026`, { body: { target_minutes: 60_000 } })
    expect(cells(wrapper, carol)[1]).toBe('1000:00')
    expect(toast.value?.message).toBe('Target saved')
    expect(document.activeElement).toBe(wrapper.get(set).element)

    del.mockResolvedValue({ response: { status: 204 } })
    const remove = inRow(alice.id, 'reports-target-remove')
    expect(wrapper.get(remove).attributes('aria-label')).toBe('Remove target for Alice Example')
    await press(wrapper, remove)
    expect(del).toHaveBeenCalledWith(`${orgBase}/annual-hours-targets/${alice.id}/2026`, {})
    expect(cells(wrapper, alice.id)[1]).toBe('No target')
    expect(toast.value?.message).toBe('Target removed')
    expect(toast.value?.action?.label).toBe('Undo')
    put.mockResolvedValue(ok(aliceTarget))
    toast.value?.action?.run()
    await flushPromises()
    expect(put).toHaveBeenLastCalledWith(`${orgBase}/annual-hours-targets/${alice.id}/2026`, { body: { target_minutes: 72_000 } })
    expect(cells(wrapper, alice.id)[1]).toBe('1200:00')
  })

  it('edits one row at a time, prefilled with whole hours (R15)', async () => {
    const { wrapper } = await open('/o/example/reports?view=targets')
    await press(wrapper, inRow(alice.id, 'reports-target-edit'))
    expect(wrapper.get<HTMLInputElement>('[data-testid="reports-target-input"]').element.value).toBe('1200')
    await press(wrapper, inRow(carol, 'reports-target-edit'))
    expect(wrapper.findAll('[data-testid="reports-target-input"]')).toHaveLength(1)
    expect(wrapper.get<HTMLInputElement>('[data-testid="reports-target-input"]').element.value).toBe('')
    await press(wrapper, '[data-testid="reports-target-cancel"]')
    expect(document.activeElement).toBe(wrapper.get(inRow(carol, 'reports-target-edit')).element)
  })

  it('handles refused changes (R15)', async () => {
    const { wrapper } = await open('/o/example/reports?view=targets')
    del.mockResolvedValue({ error: {}, response: { status: 500 } })
    await press(wrapper, inRow(alice.id, 'reports-target-remove'))
    expect(toast.value?.message).toBe('Something went wrong. Try again.')
    expect(cells(wrapper, alice.id)[1]).toBe('1200:00')
    del.mockResolvedValue({ error: {}, response: { status: 404 } })
    await press(wrapper, inRow(alice.id, 'reports-target-remove'))
    expect(calls('annual-hours-targets')).toHaveLength(2)
  })

  it("keeps a former member's row while the removal can be undone (R14)", async () => {
    const { wrapper } = await open('/o/example/reports?view=targets')
    del.mockResolvedValue({ response: { status: 204 } })
    await press(wrapper, inRow(bob, 'reports-target-remove'))
    expect(cells(wrapper, bob)[1]).toBe('No target')
    expect(document.activeElement).toBe(wrapper.get(inRow(bob, 'reports-target-edit')).element)
    dismissToast()
    await flushPromises()
    expect(wrapper.find(`tr[data-user="${bob}"]`).exists()).toBe(false)

    await press(wrapper, inRow(alice.id, 'reports-target-remove'))
    dismissToast()
    await flushPromises()
    expect(cells(wrapper, alice.id)[1]).toBe('No target')
  })

  it("restores a former member's target with undo (R15)", async () => {
    const { wrapper } = await open('/o/example/reports?view=targets')
    del.mockResolvedValue({ response: { status: 204 } })
    await press(wrapper, inRow(bob, 'reports-target-remove'))
    put.mockResolvedValue(ok(target(bob, 'Bob Example', 60_000, 120, 20, true)))
    toast.value?.action?.run()
    dismissToast()
    await flushPromises()
    expect(cells(wrapper, bob)[1]).toBe('1000:00')
  })

  it('turns read-only when the organization was archived meanwhile (R15)', async () => {
    const { wrapper, server } = await open('/o/example/reports?view=targets')
    del.mockResolvedValue({ error: { error: { code: 'organization_archived', message: 'x' } }, response: { status: 409 } })
    server.orgs[0] = { ...example, archived: true }
    const base = get.getMockImplementation() as (p: string, i?: unknown) => Promise<unknown>
    get.mockImplementation(async (p: string, init?: unknown) => (p === '/organizations' ? ok({ items: [...server.orgs] }) : base(p, init)))
    await press(wrapper, inRow(alice.id, 'reports-target-remove'))
    expect(toast.value?.message).toBe('This organization is archived.')
    expect(find(wrapper, 'reports-target-edit').exists()).toBe(false)
  })

  it('hides target actions in an archived organization (R15)', async () => {
    const { wrapper } = await open('/o/example/reports?view=targets', { orgs: [{ ...example, archived: true }] })
    expect(find(wrapper, 'reports-targets').exists()).toBe(true)
    expect(find(wrapper, 'reports-target-edit').exists()).toBe(false)
    expect(find(wrapper, 'reports-target-remove').exists()).toBe(false)
    expect(wrapper.get('main').text()).toContain('This organization is archived. You can look, but not change anything.')
  })

  it('switches years within 2000–2099 (R13)', async () => {
    const { wrapper, router } = await open('/o/example/reports?view=targets')
    expect(one(wrapper, 'reports-year').attributes('aria-label')).toBe('Year')
    expect(one(wrapper, 'reports-year-prev').attributes('aria-label')).toBe('Previous year')
    await press(wrapper, '[data-testid="reports-year-prev"]')
    expect(router.currentRoute.value.query).toEqual({ view: 'targets', year: '2025' })
    expect(calls('annual-hours-targets').at(-1)).toEqual({ year: 2025 })
    expect(text(one(wrapper, 'reports-year'))).toBe('2025')
    await press(wrapper, '[data-testid="reports-year-next"]')
    expect(router.currentRoute.value.query).toEqual({ view: 'targets' })
    await router.push('/o/example/reports?view=targets&year=2099')
    await flushPromises()
    expect(one(wrapper, 'reports-year-next').attributes('disabled')).toBeDefined()
    await router.push('/o/example/reports?view=targets&year=2098')
    await flushPromises()
    await press(wrapper, '[data-testid="reports-year-next"]')
    // The pressed button is disabled now.
    expect(document.activeElement).toBe(one(wrapper, 'reports-year-prev').element)
    await router.push('/o/example/reports?view=targets&year=2000')
    await flushPromises()
    expect(one(wrapper, 'reports-year-prev').attributes('disabled')).toBeDefined()
  })
})
