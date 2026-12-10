import { flushPromises, mount, type DOMWrapper, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import App from '@/App.vue'
import { i18n, setLocale } from '@/i18n'
import type { Project, Route, WorkType } from '@/lib/catalog'
import type { Entry, MileageEntry, TimeEntry } from '@/lib/entries'
import { todayIn } from '@/lib/entryForm'
import { resetSession } from '@/lib/session'
import { dismissToast } from '@/lib/toast'
import { createAppRouter } from '@/router'
import { alice, backend, del, example, get, ok, patch, post } from '@/test/api-mock'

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
const stamp = '2027-01-04T09:00:00.000Z'
const CUSTOMER = uuid(100)
const WEBSITE = uuid(200)
const INTERNAL = uuid(201)
const OLD = uuid(202)
const DEVELOPMENT = uuid(300)
const MEETINGS = uuid(301)
const BOB = uuid(400)

const customers = [{ id: CUSTOMER, name: 'Example Customer', notes: '', archived: false, active_project_count: 1, version: 1, created_at: stamp, updated_at: stamp }]
function project(id: string, name: string, over: Partial<Project> = {}): Project {
  return {
    id,
    name,
    notes: '',
    customer: { id: CUSTOMER, name: 'Example Customer', archived: false },
    time_billable_default: true,
    mileage_billable_default: true,
    archived: false,
    version: 1,
    created_at: stamp,
    updated_at: stamp,
    ...over,
  }
}
const projects = [
  project(WEBSITE, 'Website maintenance'),
  project(INTERNAL, 'Internal administration', { customer: null, time_billable_default: false, mileage_billable_default: false }),
  project(OLD, 'Old work', { archived: true }),
]
const workType = (id: string, name: string): WorkType => ({ id, name, description: '', archived: false, version: 1, created_at: stamp, updated_at: stamp }) as WorkType
const workTypes = [workType(DEVELOPMENT, 'Development'), workType(MEETINGS, 'Meetings')]
const route: Route = {
  id: uuid(500),
  name: 'Office – Example Customer',
  origin: 'Office',
  destination: 'Example Customer site',
  distance_meters: 32_500,
  default_project: { id: WEBSITE, name: 'Website maintenance', archived: false },
  archived: false,
  version: 1,
  created_at: stamp,
  updated_at: stamp,
}
const members = [
  { id: alice.id, username: 'alice', display_name: 'Alice Example', disabled: false, removed: false },
  { id: BOB, username: 'bob', display_name: 'Bob Example', disabled: true, removed: false },
]

const entryBase = {
  user: { id: alice.id, display_name: 'Alice Example' },
  project: { id: WEBSITE, name: 'Website maintenance', archived: false },
  customer: { id: CUSTOMER, name: 'Example Customer', archived: false },
  work_date: '2027-01-15',
  billable_override: null,
  is_billable: true,
  state: 'unprocessed' as const,
  processed_at: null,
  deleted: false,
  source: 'ui' as const,
  version: 3,
  created_at: stamp,
  updated_at: stamp,
}
const timeEntry = (over: Partial<TimeEntry> = {}): TimeEntry => ({
  ...entryBase,
  kind: 'time',
  id: uuid(600),
  work_type: { id: DEVELOPMENT, name: 'Development', archived: false },
  duration_minutes: 150,
  timing: null,
  description: 'Pipeline work',
  ...over,
})
const mileageEntry = (over: Partial<MileageEntry> = {}): MileageEntry => ({
  ...entryBase,
  kind: 'mileage',
  id: uuid(700),
  distance_meters: 65_000,
  origin: 'Office',
  destination: 'Example Customer site',
  return_trip: true,
  purpose: 'Site visit',
  ...over,
})

const page = (items: Entry[], count = items.length, next: number | null = null) => ({
  items,
  next_offset: next,
  totals: { count, time_minutes: 12_630, mileage_meters: 1_234_500 },
})

type Init = { params?: { query?: Record<string, unknown> } }

interface Setup {
  path?: string
  entries?: (query: Record<string, unknown>) => unknown
  orgs?: (typeof example)[]
  people?: typeof members
  extra?: Record<string, unknown>
}

async function open({ path = '/o/example/entries', entries = () => page([]), orgs = [example], people = members, extra = {} }: Setup = {}) {
  backend({ me: alice, orgs })
  const list = <T,>(items: T[]) => ({ items, next_offset: null })
  const routes: Record<string, unknown> = {
    [`${orgBase}/members`]: { items: people },
    [`${orgBase}/customers`]: list(customers),
    [`${orgBase}/projects`]: list(projects),
    [`${orgBase}/work-types`]: list(workTypes),
    [`${orgBase}/routes`]: list([{ ...route }]),
    [`${orgBase}/projects/${WEBSITE}/work-type-rules`]: {
      project_version: 1,
      items: [{ work_type: { id: MEETINGS, name: 'Meetings', archived: false }, override: false, effective_billable: false }],
    },
    [`${orgBase}/projects/${INTERNAL}/work-type-rules`]: { project_version: 1, items: [] },
    ...extra,
  }
  const base = get.getMockImplementation() as (p: string, i?: unknown) => Promise<unknown>
  get.mockImplementation(async (p: string, init?: Init) => {
    if (p === `${orgBase}/entries`) return ok(entries(init?.params?.query ?? {}))
    if (p in routes) return ok(routes[p])
    return base(p, init)
  })
  const router = createAppRouter(createMemoryHistory())
  void router.push(path)
  await router.isReady()
  const wrapper = mount(App, { global: { plugins: [router, i18n] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}

const panel = (wrapper: VueWrapper) => wrapper.get('[data-testid="quick-entry"]')
const field = <T extends Element = HTMLInputElement>(scope: Omit<DOMWrapper<Element>, 'exists'>, name: string) => scope.get<T>(`[data-testid="${name}"]`)
const submit = async (scope: Omit<DOMWrapper<Element>, 'exists'>) => {
  await scope.get('form').trigger('submit')
  await flushPromises()
}
const editDialog = (wrapper: VueWrapper) => {
  const found = wrapper.findAll('dialog').find((d) => d.find('[data-testid="entry-date"]').exists())
  if (!found) throw new Error('no edit dialog')
  return found
}
const act = async (wrapper: VueWrapper, action: string) => {
  await wrapper.get(`[data-testid="action-${action}"]`).trigger('click')
  await flushPromises()
}
const created = () => ok({}, 201)
async function fillTime(scope: Omit<DOMWrapper<Element>, 'exists'>, duration = '1') {
  await field(scope, 'entry-project').setValue(WEBSITE)
  await field(scope, 'entry-work-type').setValue(DEVELOPMENT)
  await field(scope, 'entry-duration').setValue(duration)
  await field(scope, 'entry-description').setValue('Work')
}

describe('quick entry', () => {
  it('creates time from decimal hours with exactly the expected body and an idempotency key', async () => {
    const { wrapper } = await open()
    const form = panel(wrapper)
    await field(form, 'entry-project').setValue(WEBSITE)
    await field(form, 'entry-work-type').setValue(DEVELOPMENT)
    await field(form, 'entry-duration').setValue('2,5')
    expect(form.text()).toContain('= 2:30')
    await field(form, 'entry-duration').trigger('blur')
    expect(field(form, 'entry-duration').element.value).toBe('2:30')
    await field(form, 'entry-description').setValue('Pipeline work')
    post.mockResolvedValue(created())
    await submit(form)

    expect(post).toHaveBeenCalledWith(`${orgBase}/time-entries`, {
      body: { user_id: alice.id, project_id: WEBSITE, work_type_id: DEVELOPMENT, work_date: todayIn('Europe/Amsterdam'), duration_minutes: 150, description: 'Pipeline work' },
      headers: { 'Idempotency-Key': expect.any(String) },
    })
    expect(wrapper.get('[data-testid="toast"]').text()).toBe('Entry saved')
    expect(field(form, 'entry-duration').element.value).toBe('')
    expect(field(form, 'entry-description').element.value).toBe('')
    expect(field<HTMLSelectElement>(form, 'entry-project').element.value).toBe(WEBSITE)
    expect(document.activeElement).toBe(field(form, 'entry-duration').element)
    expect(JSON.parse(localStorage.getItem(`timekeepr.lastEntry.${alice.id}.${example.id}`) ?? '')).toEqual({ project_id: WEBSITE, work_type_id: DEVELOPMENT })
  })

  it('keeps the key for an unchanged retry and renews it after a change', async () => {
    const { wrapper } = await open()
    const form = panel(wrapper)
    await fillTime(form)
    post.mockResolvedValue({ error: {}, response: { status: 500 } })
    await submit(form)
    await submit(form)
    await field(form, 'entry-description').setValue('changed')
    await submit(form)
    const keys = post.mock.calls.filter(([path]) => path === `${orgBase}/time-entries`).map(([, init]) => (init as { headers: Record<string, string> }).headers['Idempotency-Key'])
    expect(keys[0]).toBe(keys[1])
    expect(keys[2]).not.toBe(keys[1])
    expect(form.get('[data-testid="form-alert"]').text()).toContain('Something went wrong')
  })

  it('asks for a duration before calling the server', async () => {
    const { wrapper } = await open()
    await submit(panel(wrapper))
    expect(post).not.toHaveBeenCalled()
    expect(panel(wrapper).text()).toContain('This field is required.')
  })

  it('previews the start/end duration and the clock change, and never sends a timezone', async () => {
    const { wrapper } = await open()
    const form = panel(wrapper)
    await field(form, 'timing-start-end').setValue()
    await field(form, 'entry-date').setValue('2027-03-28')
    await field(form, 'entry-start').setValue('02:30')
    await field(form, 'entry-end').setValue('04:00')
    expect(form.text()).toContain("This time doesn't exist on this date because of the clock change.")
    await field(form, 'entry-start').setValue('01:30')
    await field(form, 'entry-end').setValue('03:30')
    expect(form.text()).toContain('= 1:00')
    await field(form, 'entry-project').setValue(WEBSITE)
    await field(form, 'entry-work-type').setValue(DEVELOPMENT)
    await field(form, 'entry-description').setValue('Work')
    post.mockResolvedValue(created())
    await submit(form)
    const body = (post.mock.calls.at(-1)?.[1] as { body: Record<string, unknown> }).body
    expect(body).toMatchObject({ start_time: '01:30', end_time: '03:30', end_next_day: false })
    expect(Object.keys(body)).not.toContain('duration_minutes')
    expect(Object.keys(body)).not.toContain('timezone')
  })

  it('ticks "Ends the next day" when the end is not after the start', async () => {
    const { wrapper } = await open()
    const form = panel(wrapper)
    await field(form, 'timing-start-end').setValue()
    await field(form, 'entry-start').setValue('22:00')
    await field(form, 'entry-end').setValue('06:00')
    expect(field(form, 'entry-next-day').element.checked).toBe(true)
  })

  it('shows what the default billability resolves to', async () => {
    const { wrapper } = await open()
    const form = panel(wrapper)
    const label = () => field(form, 'entry-time-billable').get('option').text()
    expect(label()).toBe('Default')
    await field(form, 'entry-project').setValue(WEBSITE)
    await flushPromises()
    expect(label()).toBe('Default (Billable)')
    await field(form, 'entry-work-type').setValue(MEETINGS)
    expect(label()).toBe('Default (Not billable)')
  })

  it('groups active projects by customer with internal ones last, and hides a single person', async () => {
    const { wrapper } = await open()
    const form = panel(wrapper)
    expect(field(form, 'entry-project').findAll('optgroup').map((g) => g.attributes('label'))).toEqual(['Example Customer', 'Internal'])
    expect(field(form, 'entry-project').text()).not.toContain('Old work')
    expect(form.find('[data-testid="entry-person"]').exists()).toBe(false)
  })

  it('fills a route, follows the return trip and never sends the route', async () => {
    const { wrapper } = await open()
    const form = panel(wrapper)
    await field(form, 'mode-mileage').setValue()
    await field(form, 'entry-route').setValue(route.id)
    expect(field(form, 'entry-distance').element.value).toBe('32.5')
    expect(field<HTMLSelectElement>(form, 'entry-project').element.value).toBe(WEBSITE)
    await field(form, 'entry-return-trip').setValue(true)
    expect(field(form, 'entry-distance').element.value).toBe('65')
    await field(form, 'entry-distance').setValue('70.001')
    await field(form, 'entry-return-trip').setValue(false)
    expect(field(form, 'entry-distance').element.value).toBe('70.001')
    await field(form, 'entry-return-trip').setValue(true)
    expect(field(form, 'entry-distance').element.value).toBe('140.002')
    await field(form, 'entry-purpose').setValue('Site visit')
    await field(form, 'entry-mileage-billable').setValue('false')
    post.mockResolvedValue(created())
    await submit(form)
    expect((post.mock.calls.at(-1)?.[1] as { body: unknown }).body).toEqual({
      user_id: alice.id,
      project_id: WEBSITE,
      work_date: todayIn('Europe/Amsterdam'),
      distance_meters: 140_002,
      origin: 'Office',
      destination: 'Example Customer site',
      return_trip: true,
      purpose: 'Site visit',
      billable_override: false,
    })
    expect(document.activeElement).toBe(field(form, 'entry-route').element)
  })

  it('registers both with the description as purpose and shows prefixed field errors', async () => {
    const { wrapper } = await open()
    const form = panel(wrapper)
    await field(form, 'mode-both').setValue()
    await field(form, 'entry-project').setValue(WEBSITE)
    await field(form, 'entry-work-type').setValue(DEVELOPMENT)
    await field(form, 'entry-description').setValue('Workshop')
    expect(field(form, 'entry-purpose').element.value).toBe('Workshop')
    await field(form, 'entry-purpose').setValue('Drive to workshop')
    await field(form, 'entry-description').setValue('Workshop day')
    expect(field(form, 'entry-purpose').element.value).toBe('Drive to workshop')
    await field(form, 'entry-duration').setValue('8')
    await field(form, 'entry-distance').setValue('12')
    await field(form, 'entry-origin').setValue('Office')
    await field(form, 'entry-destination').setValue('Workshop hall')
    expect(form.text()).toContain('Billable (time)')
    expect(form.text()).toContain('Billable (mileage)')
    post.mockResolvedValue({ error: { error: { code: 'validation_failed', fields: [{ field: 'mileage.origin', code: 'unavailable' }] } }, response: { status: 422 } })
    await submit(form)
    expect(post).toHaveBeenCalledWith(`${orgBase}/registrations`, expect.objectContaining({ body: expect.objectContaining({ time: expect.any(Object), mileage: expect.any(Object) }) }))
    const origin = field(form, 'entry-origin')
    expect(origin.attributes('aria-invalid')).toBe('true')
    expect(form.get(`#${origin.attributes('aria-describedby')}`).text()).toBe("This choice isn't available.")
  })

  it('preselects the last project and work type only while they are active', async () => {
    localStorage.setItem(`timekeepr.lastEntry.${alice.id}.${example.id}`, JSON.stringify({ project_id: OLD, work_type_id: MEETINGS }))
    const { wrapper } = await open()
    expect(field<HTMLSelectElement>(panel(wrapper), 'entry-project').element.value).toBe('')
    expect(field<HTMLSelectElement>(panel(wrapper), 'entry-work-type').element.value).toBe(MEETINGS)
  })

  it('is hidden in an archived organization, which keeps only History on a row', async () => {
    const { wrapper } = await open({ orgs: [{ ...example, archived: true }], entries: () => page([mileageEntry()]) })
    expect(wrapper.find('[data-testid="quick-entry"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('This organization is archived.')
    expect(wrapper.findAll('[data-testid="entry-actions"] button').map((b) => b.text())).toEqual(['History'])
  })
})

describe('entry list', () => {
  it('shows rows, totals, the journey and no Person column for one member', async () => {
    const { wrapper } = await open({ entries: () => page([timeEntry(), mileageEntry()], 312, 50) })
    const rows = wrapper.findAll('[data-testid="entries-table"] tbody tr')
    expect(rows[0]?.text()).toContain('2:30')
    expect(rows[0]?.text()).toContain('Development')
    expect(rows[1]?.text()).toContain('Office – Example Customer site – Office')
    expect(rows[1]?.text()).toContain('65 km')
    expect(wrapper.find('th[aria-sort="descending"]').exists()).toBe(true)
    expect(wrapper.text()).not.toContain('Person')
    expect(wrapper.get('[data-testid="totals"]').text()).toBe('312 entries · 210:30 hours · 1,234.5 km')
    expect(wrapper.get('[data-testid="range"]').text()).toBe('1–2 of 312')
    expect(wrapper.get('[data-testid="previous"]').attributes('disabled')).toBeDefined()
  })

  it('keeps filters, sort and page in the URL and sends them to the API', async () => {
    const { wrapper, router } = await open({ path: '/o/example/entries?kind=time&offset=50', entries: () => page([timeEntry()], 120, 100) })
    expect(get).toHaveBeenCalledWith(`${orgBase}/entries`, { params: { query: { kind: 'time', offset: '50', limit: 50 } } })
    await wrapper.get('[data-testid="next"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ kind: 'time', offset: '100' })
    await wrapper.get('[data-testid="filter-work-type"]').setValue(DEVELOPMENT)
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ kind: 'time', work_type_id: DEVELOPMENT })
    expect(wrapper.get('[data-testid="work-type-note"]').text()).toBe('Work type filters apply to time only; mileage is hidden.')
    await wrapper.get('[data-testid="sort-date"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.sort).toBe('date_asc')
    await wrapper.get('[data-testid="clear-filters"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ sort: 'date_asc' })
  })

  it('searches after a short pause by replacing the URL', async () => {
    const { wrapper, router } = await open()
    const replace = vi.spyOn(router, 'replace')
    vi.useFakeTimers()
    await wrapper.get('[data-testid="filter-q"]').setValue('pipeline')
    vi.advanceTimersByTime(299)
    expect(replace).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    vi.useRealTimers()
    await flushPromises()
    expect(replace).toHaveBeenCalledWith({ query: { q: 'pipeline' } })
    expect(wrapper.get('[data-testid="entries-empty"]').text()).toBe('No entries match these filters.')
  })

  it('does not ask for a range that ends before it starts', async () => {
    const { wrapper } = await open({ path: '/o/example/entries?date_from=2027-02-01&date_to=2027-01-01' })
    expect(get).not.toHaveBeenCalledWith(`${orgBase}/entries`, expect.anything())
    expect(wrapper.text()).toContain('The end date must be on or after the start date.')
  })

  it('offers Retry when the list fails', async () => {
    const { wrapper } = await open()
    const base = get.getMockImplementation() as (p: string, i?: unknown) => Promise<unknown>
    get.mockImplementation(async (p: string, i?: unknown) => (p === `${orgBase}/entries` ? { error: {}, response: { status: 500 } } : base(p, i)))
    await wrapper.get('[data-testid="filter-kind"]').setValue('time')
    await flushPromises()
    expect(wrapper.get('[data-testid="list-error"]').text()).toContain("This couldn't be loaded.")
    get.mockImplementation(base)
    await wrapper.get('[data-testid="retry-list"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="list-error"]').exists()).toBe(false)
  })

  it('links the export with the filters, and refuses one that is too large', async () => {
    const { wrapper } = await open({
      path: '/o/example/entries?q=pipe&sort=date_asc',
      entries: (query) => page([timeEntry()], query.kind ? 50_001 : 1),
    })
    expect(wrapper.get('[data-testid="export"]').attributes('href')).toBe(`/api/v1/organizations/${example.id}/exports/entries.csv?q=pipe`)
    expect(wrapper.get('[data-testid="export"]').attributes('download')).toBeDefined()
    await wrapper.get('[data-testid="filter-kind"]').setValue('time')
    await flushPromises()
    expect(wrapper.find('[data-testid="export"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="export-too-large"]').text()).toBe('Too many entries to export. Narrow the filters.')
  })

  it('offers no Edit or Delete on a processed entry', async () => {
    const { wrapper } = await open({ entries: () => page([timeEntry({ state: 'processed', processed_at: stamp })]) })
    expect(wrapper.findAll('[data-testid="entry-actions"] button').map((b) => b.text())).toEqual(['Duplicate', 'History'])
    expect(wrapper.get('[data-testid="processed-note"]').text()).toBe("Processed entries can't be changed.")
  })
})

describe('editing', () => {
  it('sends only what changed, with the version', async () => {
    const { wrapper } = await open({ entries: () => page([timeEntry()]) })
    await act(wrapper, 'edit')
    const dialog = editDialog(wrapper)
    await field(dialog, 'entry-description').setValue('New text')
    patch.mockResolvedValue(ok(timeEntry()))
    await submit(dialog)
    expect(patch).toHaveBeenCalledWith(`${orgBase}/time-entries/${uuid(600)}`, { body: { version: 3, description: 'New text' } })
  })

  it('sends both times and the next-day flag when only the end changes, without a timezone', async () => {
    const entry = timeEntry({ duration_minutes: 480, timing: { start_time: '22:00', end_time: '06:00', end_next_day: true, timezone: 'Europe/London' } })
    const { wrapper } = await open({ entries: () => page([entry]) })
    await act(wrapper, 'edit')
    const dialog = editDialog(wrapper)
    expect(dialog.text()).toContain('Times are in Europe/London.')
    await field(dialog, 'entry-end').setValue('07:00')
    patch.mockResolvedValue(ok(entry))
    await submit(dialog)
    expect(patch).toHaveBeenCalledWith(`${orgBase}/time-entries/${uuid(600)}`, { body: { version: 3, start_time: '22:00', end_time: '07:00', end_next_day: true } })
  })

  it('resets an override with null and keeps an archived project selectable', async () => {
    const entry = timeEntry({ billable_override: false, project: { id: OLD, name: 'Old work', archived: true } })
    const { wrapper } = await open({ entries: () => page([entry]), extra: { [`${orgBase}/projects/${OLD}/work-type-rules`]: { project_version: 1, items: [] } } })
    await act(wrapper, 'edit')
    const dialog = editDialog(wrapper)
    expect(field(dialog, 'entry-project').text()).toContain('Old work (archived)')
    await field(dialog, 'entry-time-billable').setValue('')
    patch.mockResolvedValue(ok(entry))
    await submit(dialog)
    expect(patch).toHaveBeenCalledWith(`${orgBase}/time-entries/${uuid(600)}`, { body: { version: 3, billable_override: null } })
  })

  it('shows the conflict alert and reloads the entry on request', async () => {
    const { wrapper } = await open({
      entries: () => page([timeEntry()]),
      extra: { [`${orgBase}/time-entries/${uuid(600)}`]: timeEntry({ version: 4, description: 'Theirs' }) },
    })
    await act(wrapper, 'edit')
    const dialog = editDialog(wrapper)
    await field(dialog, 'entry-description').setValue('Mine')
    patch.mockResolvedValue({ error: { error: { code: 'version_conflict' } }, response: { status: 409 } })
    await submit(dialog)
    expect(dialog.get('[data-testid="form-alert"]').text()).toContain('This item was changed elsewhere.')
    await dialog.get('[data-testid="reload"]').trigger('click')
    await flushPromises()
    expect(field(dialog, 'entry-description').element.value).toBe('Theirs')
    expect(dialog.find('[data-testid="form-alert"]').exists()).toBe(false)
  })
})

describe('delete', () => {
  it('confirms, deletes with the version and restores with the returned one on Undo', async () => {
    const { wrapper } = await open({ entries: () => page([timeEntry()]) })
    del.mockResolvedValue(ok(timeEntry({ deleted: true, version: 4 })))
    await act(wrapper, 'remove')
    expect(del).not.toHaveBeenCalled()
    const dialog = wrapper.findAll('dialog').find((d) => d.find('[data-testid="delete-facts"]').exists())
    expect(dialog?.text()).toContain('Delete this entry?')
    expect(dialog?.text()).toContain('Pipeline work')
    await dialog?.get('form').trigger('submit')
    await flushPromises()
    expect(del).toHaveBeenCalledWith(`${orgBase}/time-entries/${uuid(600)}`, { params: { query: { version: 3 } } })
    expect(wrapper.get('[data-testid="toast"]').text()).toContain('Entry deleted')
    post.mockResolvedValue(ok(timeEntry({ version: 5 })))
    await wrapper.get('[data-testid="toast-action"]').trigger('click')
    await flushPromises()
    expect(post).toHaveBeenCalledWith(`${orgBase}/time-entries/${uuid(600)}/restore`, { body: { version: 4 } })
    expect(wrapper.get('[data-testid="toast"]').text()).toBe('Entry restored')
  })

  it('closes with a message on a conflict and explains a processed entry', async () => {
    const { wrapper } = await open({ entries: () => page([timeEntry()]) })
    const confirm = async () => {
      await act(wrapper, 'remove')
      await wrapper.findAll('dialog').find((d) => d.find('[data-testid="delete-facts"]').exists())?.get('form').trigger('submit')
      await flushPromises()
    }
    del.mockResolvedValue({ error: { error: { code: 'entry_processed' } }, response: { status: 409 } })
    await confirm()
    expect(wrapper.text()).toContain('This entry is processed. Reopen it first.')
    del.mockResolvedValue({ error: { error: { code: 'version_conflict' } }, response: { status: 409 } })
    await confirm()
    expect(wrapper.get('[data-testid="toast"]').text()).toContain('This item was changed elsewhere.')
    expect(wrapper.find('[data-testid="delete-facts"]').exists()).toBe(false)
  })
})

describe('duplicate', () => {
  it('fills the panel for today without saving', async () => {
    const { wrapper } = await open({ entries: () => page([timeEntry({ billable_override: false })]) })
    await act(wrapper, 'duplicate')
    const form = panel(wrapper)
    expect(field(form, 'entry-date').element.value).toBe(todayIn('Europe/Amsterdam'))
    expect(field<HTMLSelectElement>(form, 'entry-project').element.value).toBe(WEBSITE)
    expect(field(form, 'entry-duration').element.value).toBe('2:30')
    expect(field(form, 'entry-description').element.value).toBe('Pipeline work')
    expect(field<HTMLSelectElement>(form, 'entry-time-billable').element.value).toBe('false')
    expect(post).not.toHaveBeenCalled()
  })

  it('copies neither an archived project nor the override that depended on it', async () => {
    const entry = mileageEntry({ billable_override: false, project: { id: OLD, name: 'Old work', archived: true } })
    const { wrapper } = await open({ entries: () => page([entry]) })
    await act(wrapper, 'duplicate')
    const form = panel(wrapper)
    expect(field<HTMLInputElement>(form, 'mode-mileage').element.checked).toBe(true)
    expect(field<HTMLSelectElement>(form, 'entry-project').element.value).toBe('')
    expect(field<HTMLSelectElement>(form, 'entry-mileage-billable').element.value).toBe('')
    expect(field(form, 'entry-distance').element.value).toBe('65')
    expect(field(form, 'entry-return-trip').element.checked).toBe(true)
  })
})

describe('save as route', () => {
  it('prefills the one-way distance and says when it is saved', async () => {
    const { wrapper } = await open({ entries: () => page([mileageEntry()]) })
    await act(wrapper, 'route')
    expect(wrapper.get<HTMLInputElement>('[data-testid="route-name"]').element.value).toBe('Office – Example Customer site')
    expect(wrapper.get<HTMLInputElement>('[data-testid="route-distance"]').element.value).toBe('32.5')
    expect(wrapper.get<HTMLSelectElement>('[data-testid="route-project"]').element.value).toBe(WEBSITE)
    post.mockResolvedValue(ok(route, 201))
    await wrapper.findAll('dialog').find((d) => d.find('[data-testid="route-name"]').exists())?.get('form').trigger('submit')
    await flushPromises()
    expect(post).toHaveBeenCalledWith(`${orgBase}/routes`, {
      body: { name: 'Office – Example Customer site', origin: 'Office', destination: 'Example Customer site', distance_meters: 32_500, default_project_id: WEBSITE },
    })
    expect(wrapper.get('[data-testid="toast"]').text()).toBe('Route saved')
  })
})

describe('history', () => {
  it('lists changes with readable values', async () => {
    const item = (action: string, changes: unknown, actor: unknown = { kind: 'user', id: alice.id, display_name: 'Alice Example' }) => ({
      occurred_at: stamp,
      action,
      actor,
      source: 'ui',
      changes,
    })
    const { wrapper } = await open({
      entries: () => page([timeEntry()]),
      extra: {
        [`${orgBase}/entries/time/${uuid(600)}/history`]: {
          items: [
            item('created', { before: {}, after: { description: 'Old' } }),
            item('updated', {
              before: { description: 'Old', duration_minutes: 60, project_id: OLD, work_type_id: uuid(999), billable_override: null, is_billable: true, end_next_day: null, user_id: BOB },
              after: { description: 'New', duration_minutes: 150, project_id: WEBSITE, work_type_id: DEVELOPMENT, billable_override: false, is_billable: false, end_next_day: false, user_id: alice.id },
            }),
            item('deleted', null, { kind: 'operator' }),
          ],
        },
      },
    })
    await act(wrapper, 'history')
    const items = wrapper.findAll('[data-testid="history-item"]')
    expect(items.map((i) => i.get('strong').text())).toEqual(['Created', 'Changed', 'Deleted'])
    expect(items[0]?.find('[data-testid="history-line"]').exists()).toBe(false)
    expect(items[2]?.text()).toContain('Operator')
    expect(items[1]?.findAll('[data-testid="history-line"]').map((l) => l.text())).toEqual([
      'Person: Bob Example (disabled) → Alice Example',
      'Project: Old work (archived) → Website maintenance',
      'Work type: (unavailable) → Development',
      'Duration: 1:00 → 2:30',
      'Ends the next day: – → No',
      'Description: Old → New',
      'Billable choice: Default → Not billable',
      'Billable: Billable → Not billable',
    ])
  })
})

describe('errors and states', () => {
  const rejected = (field: string, code: string) => ({ error: { error: { code: 'validation_failed', fields: [{ field, code }] } }, response: { status: 422 } })

  it('raises an alert for a field the form does not show', async () => {
    const { wrapper } = await open()
    await fillTime(panel(wrapper))
    post.mockResolvedValue(rejected('user_id', 'unavailable'))
    await submit(panel(wrapper))
    expect(panel(wrapper).get('[data-testid="form-alert"]').text()).toContain("This value isn't valid.")
  })

  const invalid = (scope: Omit<DOMWrapper<Element>, 'exists'>) => scope.findAll('[aria-invalid="true"]').map((c) => c.attributes('data-testid'))

  it('reports every missing field at once', async () => {
    const { wrapper } = await open()
    const form = panel(wrapper)
    await field(form, 'mode-both').setValue()
    await field(form, 'entry-project').setValue(WEBSITE)
    await field(form, 'entry-work-type').setValue('')
    await submit(form)
    expect(post).not.toHaveBeenCalled()
    expect(invalid(form)).toEqual(['entry-work-type', 'entry-duration', 'entry-description', 'entry-origin', 'entry-destination', 'entry-distance', 'entry-purpose'])
    expect(form.get('[data-testid="form-alert"]').text()).toBe('7 fields need attention.')
    expect(document.activeElement).toBe(field(form, 'entry-work-type').element)
  })

  it('focuses the first invalid field after a server error', async () => {
    const { wrapper } = await open()
    const form = panel(wrapper)
    await fillTime(form)
    post.mockResolvedValue(rejected('description', 'unavailable'))
    await submit(form)
    expect(document.activeElement).toBe(field(form, 'entry-description').element)
    expect(form.find('[data-testid="form-alert"]').exists()).toBe(false)
    post.mockResolvedValue(rejected('billable_override', 'unavailable'))
    await submit(form)
    expect(document.activeElement).toBe(field(form, 'entry-time-billable').element)
  })

  it('focuses the alert for an error without a field', async () => {
    const { wrapper } = await open()
    const form = panel(wrapper)
    await fillTime(form)
    post.mockResolvedValue(rejected('user_id', 'unavailable'))
    await submit(form)
    expect(document.activeElement).toBe(form.get('[data-testid="form-alert"]').element)
  })

  it('marks optional fields', async () => {
    const { wrapper } = await open()
    const form = panel(wrapper)
    await field(form, 'mode-both').setValue()
    await field(form, 'timing-start-end').setValue()
    expect(form.get('[data-testid="required-note"]').text()).toBe('All fields are required unless marked optional.')
    expect(form.findAll('label').filter((l) => l.find('.optional').exists()).map((l) => l.text().replace(/\s+/g, ' '))).toEqual([
      'Ends the next day (optional)',
      'Billable (time) (optional)',
      'Route (optional)',
      'Return trip (optional)',
      'Billable (mileage) (optional)',
    ])
    expect(form.findAll('[aria-required="true"]').map((c) => c.attributes('data-testid'))).toEqual([
      'entry-date',
      'entry-project',
      'entry-work-type',
      'entry-start',
      'entry-end',
      'entry-description',
      'entry-origin',
      'entry-destination',
      'entry-distance',
      'entry-purpose',
    ])
    await field(form, 'timing-duration').setValue()
    expect(field(form, 'entry-duration').attributes('aria-required')).toBe('true')
  })

  it('validates the edit dialog in one pass', async () => {
    const { wrapper } = await open({ entries: () => page([timeEntry()]) })
    await act(wrapper, 'edit')
    const dialog = editDialog(wrapper)
    expect(dialog.find('[data-testid="required-note"]').exists()).toBe(true)
    await field(dialog, 'entry-duration').setValue('')
    await field(dialog, 'entry-description').setValue(' ')
    await submit(dialog)
    expect(patch).not.toHaveBeenCalled()
    expect(invalid(dialog)).toEqual(['entry-duration', 'entry-description'])
    expect(dialog.get('[data-testid="form-alert"]').text()).toBe('2 fields need attention.')
    expect(document.activeElement).toBe(field(dialog, 'entry-duration').element)
    await field(dialog, 'entry-duration').setValue('1')
    await field(dialog, 'entry-description').setValue('New text')
    patch.mockResolvedValue(rejected('description', 'unavailable'))
    await submit(dialog)
    expect(document.activeElement).toBe(field(dialog, 'entry-description').element)
  })

  it('shows Person in the form, the table and the filters with two active members', async () => {
    const carol = { id: uuid(401), username: 'carol', display_name: 'Carol Example', disabled: false, removed: false }
    const { wrapper } = await open({ people: [...members, carol], entries: () => page([timeEntry()]) })
    const select = field<HTMLSelectElement>(panel(wrapper), 'entry-person')
    expect(select.element.value).toBe(alice.id)
    expect(select.findAll('option').map((o) => o.text())).toEqual(['Alice Example', 'Carol Example'])
    expect(wrapper.get('[data-testid="entries-table"] thead').text()).toContain('Person')
    expect(wrapper.get('[data-testid="filter-person"]').text()).toContain('Bob Example (disabled)')
    await fillTime(panel(wrapper))
    post.mockResolvedValue(rejected('user_id', 'unavailable'))
    await submit(panel(wrapper))
    expect(panel(wrapper).text()).toContain("This choice isn't available.")
    expect(panel(wrapper).find('[data-testid="form-alert"]').exists()).toBe(false)
  })

  it('drops an old load error when the date range becomes impossible', async () => {
    const { wrapper, router } = await open()
    const base = get.getMockImplementation() as (p: string, i?: unknown) => Promise<unknown>
    get.mockImplementation(async (p: string, i?: unknown) => (p === `${orgBase}/entries` ? { error: {}, response: { status: 500 } } : base(p, i)))
    await router.push('/o/example/entries?kind=time')
    await flushPromises()
    expect(wrapper.find('[data-testid="list-error"]').exists()).toBe(true)
    await router.push('/o/example/entries?date_from=2027-02-01&date_to=2027-01-01')
    await flushPromises()
    expect(wrapper.find('[data-testid="list-error"]').exists()).toBe(false)
  })

  it('says so when Undo fails', async () => {
    const { wrapper } = await open({ entries: () => page([timeEntry()]) })
    del.mockResolvedValue(ok(timeEntry({ deleted: true, version: 4 })))
    await act(wrapper, 'remove')
    await wrapper.findAll('dialog').find((d) => d.find('[data-testid="delete-facts"]').exists())?.get('form').trigger('submit')
    await flushPromises()
    post.mockResolvedValue({ error: {}, response: { status: 500 } })
    await wrapper.get('[data-testid="toast-action"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="toast"]').text()).toBe('Something went wrong. Try again.')
  })
})

describe('on a phone', () => {
  afterEach(() => vi.unstubAllGlobals())
  const narrow = () => vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener: () => {}, removeEventListener: () => {} }))

  it('keeps the panel behind "New entry" until asked, and Duplicate opens it', async () => {
    narrow()
    const { wrapper } = await open({ entries: () => page([timeEntry()]) })
    expect(wrapper.find('[data-testid="entry-project"]').exists()).toBe(false)
    await act(wrapper, 'duplicate')
    expect(field(panel(wrapper), 'entry-description').element.value).toBe('Pipeline work')
  })

  it('opens on "New entry" and stays open after a save', async () => {
    narrow()
    const { wrapper } = await open()
    await wrapper.get('[data-testid="new-entry"]').trigger('click')
    await field(panel(wrapper), 'entry-duration').setValue('1')
    post.mockResolvedValue(created())
    await submit(panel(wrapper))
    expect(wrapper.find('[data-testid="new-entry"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="entry-duration"]').exists()).toBe(true)
  })
})
