import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, type Router } from 'vue-router'
import App from '@/App.vue'
import { i18n, setLocale } from '@/i18n'
import type { Project, Route, WorkType } from '@/lib/catalog'
import type { MileageEntry, TimeEntry } from '@/lib/entries'
import { login, logout, resetSession } from '@/lib/session'
import { dismissToast } from '@/lib/toast'
import { addDays, mileageKey, timeKey, type Week } from '@/lib/week'
import { createAppRouter } from '@/router'
import { alice, backend, del, example, fail, get, ok, patch, post } from '@/test/api-mock'

vi.mock('@/lib/api/client', async () => (await import('@/test/api-mock')).clientModule)

const mounted: VueWrapper[] = []
afterEach(() => {
  while (mounted.length) mounted.pop()?.unmount()
  dismissToast()
  vi.unstubAllGlobals()
})
beforeEach(() => {
  localStorage.clear()
  setLocale('en')
  resetSession()
  document.body.innerHTML = ''
})

const uuid = (n: number) => `0193b6a2-0000-7000-8000-${String(n).padStart(12, '0')}`
const orgBase = `/organizations/${example.id}`
const stamp = '2026-12-01T09:00:00.000Z'
const START = '2026-12-07'
const WEEK = `/o/example/week?start=${START}`
const CUSTOMER = uuid(100)
const SHOP = uuid(200)
const PORTAL = uuid(201)
const OLD = uuid(202)
const DEV = uuid(300)
const MEET = uuid(301)
const BOB = uuid(400)

const acme = { id: CUSTOMER, name: 'Acme Bakery', archived: false }
const shop = { id: SHOP, name: 'Webshop rebuild', archived: false }
const project = (id: string, name: string, over: Partial<Project> = {}): Project => ({
  id,
  name,
  notes: '',
  customer: acme,
  time_billable_default: true,
  mileage_billable_default: true,
  archived: false,
  version: 1,
  created_at: stamp,
  updated_at: stamp,
  ...over,
})
const projects = [project(SHOP, 'Webshop rebuild'), project(PORTAL, 'Intake portal', { customer: null }), project(OLD, 'Old work', { archived: true })]
const workType = (id: string, name: string) => ({ id, name, description: '', archived: false, version: 1, created_at: stamp, updated_at: stamp }) as WorkType
const workTypes = [workType(DEV, 'Development'), workType(MEET, 'Meetings')]
const officeRoute: Route = {
  id: uuid(500),
  name: 'Office – Harbor Clinic',
  origin: 'Office',
  destination: 'Harbor Clinic',
  distance_meters: 18_500,
  default_project: { id: PORTAL, name: 'Intake portal', archived: false },
  archived: false,
  version: 1,
  created_at: stamp,
  updated_at: stamp,
}
const people = [
  { id: alice.id, username: 'alice', display_name: 'Alice Example', disabled: false, removed: false },
  { id: BOB, username: 'bob', display_name: 'Bob Example', disabled: false, removed: false },
]

let nextId = 600
const base = (day: number) => ({
  id: uuid(nextId++),
  user: { id: alice.id, display_name: 'Alice Example' },
  project: shop,
  customer: acme,
  work_date: addDays(START, day),
  billable_override: null,
  is_billable: true,
  state: 'unprocessed' as const,
  processed_at: null,
  deleted: false,
  source: 'ui' as const,
  version: 3,
  created_at: stamp,
  updated_at: stamp,
})
const time = (day: number, minutes: number, over: Partial<TimeEntry> = {}): TimeEntry => ({
  ...base(day),
  kind: 'time',
  work_type: { id: DEV, name: 'Development', archived: false },
  duration_minutes: minutes,
  timing: null,
  description: 'Checkout flow',
  ...over,
})
const trip = (day: number, meters: number, over: Partial<MileageEntry> = {}): MileageEntry => ({
  ...base(day),
  kind: 'mileage',
  distance_meters: meters,
  origin: 'Office',
  destination: 'Acme Bakery',
  return_trip: true,
  purpose: 'Planning meeting',
  ...over,
})

const DEV_ROW = timeKey(SHOP, DEV)
const TRIP_ROW = mileageKey(SHOP, 'Office', 'Acme Bakery', true)

interface World {
  time: TimeEntry[]
  mileage: MileageEntry[]
  previous: Week['previous_rows']
  user: Week['user']
  today: string
}
const world = (over: Partial<World> = {}): World => ({
  time: [time(0, 360), time(1, 450)],
  mileage: [trip(0, 64_000)],
  previous: { time: [], mileage: [] },
  user: { id: alice.id, display_name: 'Alice Example', disabled: false },
  today: '2026-12-10',
  ...over,
})

function weekOf(state: World, start: string): Week {
  const days = Array.from({ length: 7 }, (_, i) => addDays(start, i))
  const inWeek = <T extends { work_date: string }>(list: T[]) => list.filter((e) => days.includes(e.work_date))
  const timeEntries = inWeek(state.time)
  const trips = inWeek(state.mileage)
  const cells = <T extends { work_date: string }>(list: T[]) => days.map((day) => list.filter((e) => e.work_date === day))
  const group = <T,>(list: T[], key: (item: T) => string) => [...new Set(list.map(key))].map((k) => list.filter((item) => key(item) === k))
  const total = (list: TimeEntry[]) => list.reduce((n, e) => n + e.duration_minutes, 0)
  const meters = (list: MileageEntry[]) => list.reduce((n, e) => n + e.distance_meters, 0)
  return {
    start,
    end: days[6] as string,
    today: state.today,
    days,
    user: state.user,
    time_rows: group(timeEntries, (e) => timeKey(e.project.id, e.work_type.id)).map((list) => ({
      project: list[0]!.project,
      customer: list[0]!.customer,
      work_type: list[0]!.work_type,
      cells: cells(list),
      total_minutes: total(list),
      descriptions: ['Checkout flow'],
    })),
    mileage_rows: group(trips, (e) => mileageKey(e.project.id, e.origin, e.destination, e.return_trip)).map((list) => ({
      project: list[0]!.project,
      customer: list[0]!.customer,
      origin: list[0]!.origin,
      destination: list[0]!.destination,
      return_trip: list[0]!.return_trip,
      cells: cells(list),
      total_meters: meters(list),
      descriptions: ['Planning meeting'],
    })),
    totals: {
      time_minutes: total(timeEntries),
      mileage_meters: meters(trips),
      days: days.map((date) => ({
        date,
        time_minutes: total(timeEntries.filter((e) => e.work_date === date)),
        mileage_meters: meters(trips.filter((e) => e.work_date === date)),
      })),
    },
    previous_rows: state.previous,
  }
}

type Init = { params?: { query?: Record<string, string> } }

interface Setup {
  path?: string
  state?: World
  orgs?: (typeof example)[]
  weekStatus?: () => number
}

async function open({ path = WEEK, state = world(), orgs = [example], weekStatus = () => 200 }: Setup = {}) {
  backend({ me: alice, orgs })
  const list = <T,>(items: T[]) => ({ items, next_offset: null })
  const routes: Record<string, unknown> = {
    [`${orgBase}/members`]: { items: people },
    [`${orgBase}/customers`]: list([{ ...acme, notes: '', active_project_count: 1, version: 1, created_at: stamp, updated_at: stamp }]),
    [`${orgBase}/projects`]: list(projects),
    [`${orgBase}/work-types`]: list(workTypes),
    [`${orgBase}/routes`]: list([officeRoute]),
    [`${orgBase}/projects/${SHOP}/work-type-rules`]: { project_version: 1, items: [] },
  }
  const fallback = get.getMockImplementation() as (p: string, i?: unknown) => Promise<unknown>
  get.mockImplementation(async (p: string, init?: Init) => {
    if (p === `${orgBase}/week`) {
      const query = init?.params?.query ?? {}
      if (query.user_id && ![alice.id, BOB].includes(query.user_id)) return fail(404)
      const status = weekStatus()
      return status === 200 ? ok(weekOf(state, query.start ?? START)) : fail(status)
    }
    if (p in routes) return ok(routes[p])
    return fallback(p, init)
  })
  const router = createAppRouter(createMemoryHistory())
  void router.push(path)
  await router.isReady()
  const wrapper = mount(App, { global: { plugins: [router, i18n] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, router, state }
}

const byId = <T extends HTMLElement = HTMLElement>(id: string) => document.querySelector<T>(`[data-testid="${id}"]`)
const need = <T extends HTMLElement = HTMLElement>(id: string) => {
  const found = byId<T>(id)
  if (!found) throw new Error(`no ${id}`)
  return found
}
const all = (id: string) => [...document.querySelectorAll<HTMLElement>(`[data-testid="${id}"]`)]
const cell = (row: string, day: number) => {
  const found = all('week-cell').find((c) => c.dataset.row === row && c.dataset.day === String(day))
  if (!found) throw new Error(`no cell ${row} ${day}`)
  return found
}
const focused = () => {
  const el = document.activeElement as HTMLElement
  return [el.dataset.row, Number(el.dataset.day)]
}
async function key(target: Element, name: string, init: KeyboardEventInit = {}) {
  target.dispatchEvent(new KeyboardEvent('keydown', { key: name, bubbles: true, cancelable: true, ...init }))
  await flushPromises()
}
async function click(target: HTMLElement) {
  target.click()
  await flushPromises()
}
async function fill(target: HTMLElement, value: string) {
  const input = target as HTMLInputElement
  input.value = value
  input.dispatchEvent(new Event(input.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true }))
  await flushPromises()
}
async function submit(inside: HTMLElement) {
  const form = inside.closest('form') ?? inside.querySelector('form')
  form?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await flushPromises()
}
async function focus(target: HTMLElement) {
  target.focus()
  await flushPromises()
}
const editor = () => need<HTMLInputElement>('week-editor')
const toast = () => byId('toast')?.textContent ?? ''
const openDialogs = () => [...document.querySelectorAll('dialog[open]')]

/** Typing into an empty cell and committing it. */
async function type(row: string, day: number, text: string, commit = 'Enter') {
  await focus(cell(row, day))
  await key(cell(row, day), text[0] as string)
  await fill(editor(), text)
  await key(editor(), commit)
}

describe('header and navigation', () => {
  it('has eight links in both languages', async () => {
    const { wrapper } = await open()
    const links = () => wrapper.findAll('.primary-nav > a').map((a) => a.text())
    expect(links()).toEqual(['Overview', 'Week', 'Entries', 'Billing', 'Reports', 'Customers', 'Projects', 'Settings'])
    setLocale('nl')
    await flushPromises()
    expect(links()).toEqual(['Overzicht', 'Week', 'Registraties', 'Facturatie', 'Rapportages', 'Klanten', 'Projecten', 'Instellingen'])
    expect(document.title).toBe('Week · TimeKeepr')
  })

  it('shows the week number, the range and the totals', async () => {
    await open()
    expect(document.querySelector('.week-label')?.textContent?.replace(/\s+/g, ' ')).toContain('Week 50')
    expect(document.querySelector('.week-label')?.textContent?.replace(/\s/g, ' ')).toContain('Dec 7 – 13, 2026')
    expect(need('week-total-time').textContent?.trim()).toBe('13:30')
    expect(need('week-total-km').textContent?.trim()).toBe('64')
    expect(need('week-prev').getAttribute('aria-label')).toBe('Previous week')
  })

  it('pushes the week and the person into the URL', async () => {
    const { router } = await open({ path: '/o/example/week' })
    expect(router.currentRoute.value.query).toEqual({})
    await click(need('week-next'))
    expect(router.currentRoute.value.query).toEqual({ start: '2026-12-14' })
    await click(need('week-prev'))
    await click(need('week-prev'))
    expect(router.currentRoute.value.query).toEqual({ start: '2026-11-30' })
    await fill(need('week-person'), BOB)
    expect(router.currentRoute.value.query).toEqual({ start: '2026-11-30', user: BOB })
    await click(need('week-this'))
    expect(router.currentRoute.value.query).toEqual({ user: BOB })
    await fill(need('week-person'), alice.id)
    expect(router.currentRoute.value.query).toEqual({})
  })

  it('disables the buttons at the bounds', async () => {
    const { router } = await open({ path: '/o/example/week?start=2000-01-03' })
    expect(need<HTMLButtonElement>('week-prev').disabled).toBe(true)
    expect(need<HTMLButtonElement>('week-next').disabled).toBe(false)
    await router.push('/o/example/week?start=2099-12-21')
    await flushPromises()
    expect(need<HTMLButtonElement>('week-next').disabled).toBe(true)
  })

  it('drops invalid values and an unknown person from the URL', async () => {
    const { router } = await open({ path: '/o/example/week?start=2026-12-08&user=nope' })
    expect(router.currentRoute.value.fullPath).toBe('/o/example/week')
    await router.push(`/o/example/week?start=${START}&user=${uuid(999)}`)
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ start: START })
    expect(byId('week-grid')).not.toBeNull()
  })

  it('shows loading, then the error, and retries', async () => {
    let status = 500
    await open({ weekStatus: () => status })
    expect(document.querySelector('main')?.textContent).toContain("This couldn't be loaded. Try again.")
    expect(byId('week-grid')).toBeNull()
    status = 200
    await click(need('week-retry'))
    expect(byId('week-grid')).not.toBeNull()
  })

  it('says it is loading', async () => {
    await open()
    get.mockImplementation(() => new Promise(() => {}))
    need('week-next').click()
    await flushPromises()
    expect(document.querySelector('main')?.textContent).toContain('Loading…')
  })
})

describe('grid', () => {
  it('labels the grid and marks today', async () => {
    await open()
    const grid = need('week-grid')
    expect(grid.getAttribute('role')).toBe('grid')
    expect(grid.getAttribute('aria-label')).toBe('Week 50, Alice Example')
    expect(document.getElementById(grid.getAttribute('aria-describedby') ?? '')?.textContent).toContain('enter a value')
    const today = document.querySelector('th[aria-current="date"]')
    expect(today?.textContent).toContain('Thu 10')
    expect(today?.textContent).toContain('Today')
  })

  it('shows empty sections and no zero totals', async () => {
    await open({ state: world({ time: [], mileage: [] }) })
    expect(need('week-empty-time').textContent?.trim()).toBe('No time rows yet')
    expect(need('week-empty-mileage').textContent?.trim()).toBe('No mileage rows yet')
    expect([...document.querySelectorAll('tfoot td')].map((td) => td.textContent?.trim()).join('')).toBe('')
  })

  it('names cells and marks several, timed and processed entries', async () => {
    const timing = { start_time: '13:00', end_time: '14:30', end_next_day: false, timezone: 'Europe/Amsterdam' }
    await open({ state: world({ time: [time(0, 360), time(2, 180), time(2, 120), time(3, 90, { timing }), time(4, 45, { processed_at: stamp })] }) })
    expect(cell(DEV_ROW, 0).getAttribute('aria-label')?.replace(/\s/g, ' ')).toBe('6:00 hours, Monday, December 7, Webshop rebuild · Development')
    expect(cell(DEV_ROW, 1).getAttribute('aria-label')).toContain('empty, Tuesday')
    expect(cell(DEV_ROW, 2).querySelector('[aria-label="2 entries"]')?.textContent?.trim()).toBe('2')
    expect(cell(DEV_ROW, 2).textContent).toContain('5:00')
    expect(cell(DEV_ROW, 3).querySelector('[role="img"][aria-label="Start and end time"]')).not.toBeNull()
    expect(cell(DEV_ROW, 3).getAttribute('title')).toBe('13:00–14:30')
    expect(cell(DEV_ROW, 4).querySelector('[aria-label="Processed"]')).not.toBeNull()
    expect(cell(TRIP_ROW, 0).getAttribute('aria-label')).toContain('64 km')
  })

  it('moves with the keyboard from one tab stop', async () => {
    await open()
    expect(all('week-cell').filter((c) => c.tabIndex === 0)).toEqual([cell(DEV_ROW, 3)])
    await focus(cell(DEV_ROW, 3))
    for (const [name, row, day] of [
      ['ArrowRight', DEV_ROW, 4],
      ['ArrowDown', TRIP_ROW, 4],
      ['ArrowDown', TRIP_ROW, 4],
      ['ArrowLeft', TRIP_ROW, 3],
      ['ArrowUp', DEV_ROW, 3],
      ['Home', DEV_ROW, 0],
      ['ArrowLeft', DEV_ROW, 0],
      ['End', DEV_ROW, 6],
      ['ArrowRight', DEV_ROW, 6],
    ] as const) {
      await key(document.activeElement as Element, name)
      expect(focused(), name).toEqual([row, day])
    }
    await key(document.activeElement as Element, 'End', { ctrlKey: true })
    expect(focused()).toEqual([TRIP_ROW, 6])
    await key(document.activeElement as Element, 'Home', { ctrlKey: true })
    expect(focused()).toEqual([DEV_ROW, 0])
    expect(all('week-cell').filter((c) => c.tabIndex === 0)).toEqual([cell(DEV_ROW, 0)])
  })

  it('starts on Monday when today is elsewhere', async () => {
    await open({ state: world({ today: '2027-03-01' }) })
    expect(all('week-cell').filter((c) => c.tabIndex === 0)).toEqual([cell(DEV_ROW, 0)])
  })
})

describe('creating', () => {
  const posted = () => post.mock.calls.filter(([path]) => String(path).startsWith(orgBase))

  it('asks only for the description and moves to the next day', async () => {
    const { state } = await open()
    await focus(cell(DEV_ROW, 2))
    await key(cell(DEV_ROW, 2), '4')
    expect(editor().value).toBe('4')
    expect(editor().getAttribute('inputmode')).toBe('decimal')
    expect(editor().getAttribute('aria-label')).toContain('empty, Wednesday')
    await key(editor(), 'Enter')
    expect(need('week-prompt').getAttribute('aria-label')).toBe('Description')
    expect(need('week-prompt').textContent?.replace(/\s/g, ' ')).toContain('4:00 on Wed, Dec 9 · Webshop rebuild · Development')
    expect(document.activeElement).toBe(need('week-prompt-input'))
    expect(editor().readOnly).toBe(true)
    const list = need('week-prompt-input').getAttribute('list') ?? ''
    expect([...(document.getElementById(list)?.querySelectorAll('option') ?? [])].map((o) => o.value)).toEqual(['Checkout flow'])

    await submit(need('week-prompt'))
    expect(need('week-prompt').textContent).toContain('This field is required.')
    expect(posted()).toHaveLength(0)

    post.mockImplementation(async () => {
      state.time.push(time(2, 240, { description: 'Review' }))
      return ok({}, 201)
    })
    await fill(need('week-prompt-input'), '  Review ')
    await submit(need('week-prompt'))
    expect(post).toHaveBeenCalledWith(`${orgBase}/time-entries`, {
      body: { user_id: alice.id, project_id: SHOP, work_type_id: DEV, work_date: '2026-12-09', duration_minutes: 240, description: 'Review' },
      headers: { 'Idempotency-Key': expect.any(String) },
    })
    expect(byId('week-prompt')).toBeNull()
    expect(cell(DEV_ROW, 2).textContent).toContain('4:00')
    expect(focused()).toEqual([DEV_ROW, 3])
    expect(JSON.parse(localStorage.getItem(`timekeepr.lastEntry.${alice.id}.${example.id}`) ?? '')).toEqual({ project_id: SHOP, work_type_id: DEV })
  })

  it('posts a trip of the row', async () => {
    await open()
    post.mockResolvedValue(ok({}, 201))
    await type(TRIP_ROW, 2, '18,5')
    expect(need('week-prompt').getAttribute('aria-label')).toBe('Purpose')
    await fill(need('week-prompt-input'), 'Delivery')
    await submit(need('week-prompt'))
    expect(post).toHaveBeenCalledWith(`${orgBase}/mileage-entries`, {
      body: { user_id: alice.id, project_id: SHOP, work_date: '2026-12-09', distance_meters: 18_500, origin: 'Office', destination: 'Acme Bakery', return_trip: true, purpose: 'Delivery' },
      headers: { 'Idempotency-Key': expect.any(String) },
    })
  })

  it('creates nothing on Escape or Cancel and on an empty value', async () => {
    await open()
    await type(DEV_ROW, 2, '4')
    await key(need('week-prompt-input'), 'Escape')
    expect(byId('week-prompt')).toBeNull()
    expect(byId('week-editor')).toBeNull()
    expect(focused()).toEqual([DEV_ROW, 2])
    await key(cell(DEV_ROW, 2), 'Enter')
    await key(editor(), 'Enter')
    expect(byId('week-prompt')).toBeNull()
    await key(cell(DEV_ROW, 2), 'F2')
    await key(editor(), 'Escape')
    expect(byId('week-editor')).toBeNull()
    expect(posted()).toHaveLength(0)
  })

  it('cancels the editor on blur', async () => {
    await open()
    await focus(cell(DEV_ROW, 2))
    await key(cell(DEV_ROW, 2), '4')
    await focus(need('week-next'))
    expect(byId('week-editor')).toBeNull()
  })

  it('keeps an unreadable value with its message', async () => {
    await open()
    await type(DEV_ROW, 2, '4x')
    expect(editor().getAttribute('aria-invalid')).toBe('true')
    expect(document.querySelector('[role="alert"]')?.textContent?.trim()).toBe('Enter hours such as 2,5 or 2:30.')
    await type(TRIP_ROW, 2, '1,2345')
    expect(document.querySelector('[role="alert"]')?.textContent?.trim()).toBe('Use at most 3 decimals.')
    expect(posted()).toHaveLength(0)
  })

  it('shows server field errors in the prompt', async () => {
    await open()
    post.mockResolvedValue({ error: { error: { code: 'validation_failed', fields: [{ field: 'project_id', code: 'unavailable' }] } }, response: { status: 422 } })
    await type(DEV_ROW, 2, '4')
    await fill(need('week-prompt-input'), 'Review')
    await submit(need('week-prompt'))
    expect(need('week-prompt').textContent).toContain("This choice isn't available.")
  })
})

describe('editing and clearing', () => {
  it('patches only the quantity and moves right', async () => {
    const { state } = await open()
    const monday = state.time[0] as TimeEntry
    patch.mockImplementation(async () => {
      monday.duration_minutes = 480
      return ok(monday)
    })
    await focus(cell(DEV_ROW, 0))
    await key(cell(DEV_ROW, 0), 'Enter')
    expect(editor().value).toBe('6:00')
    expect([editor().selectionStart, editor().selectionEnd]).toEqual([0, 4])
    await fill(editor(), '8')
    await key(editor(), 'Enter')
    expect(patch).toHaveBeenCalledWith(`${orgBase}/time-entries/${monday.id}`, { body: { version: 3, duration_minutes: 480 } })
    expect(cell(DEV_ROW, 0).textContent).toContain('8:00')
    expect(focused()).toEqual([DEV_ROW, 1])
  })

  it('moves left with Shift+Tab and sends nothing for the same value', async () => {
    await open()
    await focus(cell(DEV_ROW, 1))
    await key(cell(DEV_ROW, 1), 'Enter')
    await fill(editor(), '7,5')
    await key(editor(), 'Tab', { shiftKey: true })
    expect(patch).not.toHaveBeenCalled()
    expect(byId('week-editor')).toBeNull()
    expect(focused()).toEqual([DEV_ROW, 0])
  })

  it('shows a conflict or a processed entry as a toast, and a field error in place', async () => {
    await open()
    const attempt = async (response: unknown) => {
      patch.mockResolvedValue(response)
      await focus(cell(DEV_ROW, 0))
      await key(cell(DEV_ROW, 0), 'Enter')
      await fill(editor(), '8')
      await key(editor(), 'Enter')
    }
    await attempt({ error: { error: { code: 'version_conflict' } }, response: { status: 409 } })
    expect(toast()).toContain('This item was changed elsewhere.')
    expect(byId('week-editor')).toBeNull()
    await attempt({ error: { error: { code: 'entry_processed' } }, response: { status: 409 } })
    expect(toast()).toContain('This entry is processed. Reopen it first.')
    await attempt({ error: { error: { code: 'validation_failed', fields: [{ field: 'duration_minutes', code: 'range' }] } }, response: { status: 422 } })
    expect(document.querySelector('[role="alert"]')?.textContent?.trim()).toBe('This value is out of range.')
    expect(editor().value).toBe('8')
  })

  it('deletes with Delete, keeps the row and restores with Undo', async () => {
    const { state } = await open({ state: world({ time: [time(0, 360)] }) })
    const entry = state.time[0] as TimeEntry
    del.mockImplementation(async () => {
      state.time = []
      return ok({ ...entry, version: 4 })
    })
    post.mockImplementation(async () => {
      state.time = [{ ...entry, version: 5 }]
      return ok(entry)
    })
    await focus(cell(DEV_ROW, 0))
    await key(cell(DEV_ROW, 0), 'Delete')
    expect(del).toHaveBeenCalledWith(`${orgBase}/time-entries/${entry.id}`, { params: { query: { version: 3 } } })
    expect(toast()).toContain('Entry deleted')
    expect(cell(DEV_ROW, 0).textContent?.trim()).toBe('')
    expect(localStorage.getItem(`timekeepr.weekRows.${alice.id}.${example.id}.${START}`)).toContain(DEV)
    await click(need('toast-action'))
    expect(post).toHaveBeenCalledWith(`${orgBase}/time-entries/${entry.id}/restore`, { body: { version: 4 } })
    expect(cell(DEV_ROW, 0).textContent).toContain('6:00')
    expect(localStorage.getItem(`timekeepr.weekRows.${alice.id}.${example.id}.${START}`)).toBeNull()
  })

  it('clears with an empty value', async () => {
    await open()
    del.mockResolvedValue(ok({ version: 4 }))
    await focus(cell(DEV_ROW, 0))
    await key(cell(DEV_ROW, 0), 'Enter')
    await fill(editor(), '')
    await key(editor(), 'Enter')
    expect(del).toHaveBeenCalledTimes(1)
  })
})

describe('undoing grid deletions', () => {
  const toasts = () => all('toast').map((t) => t.textContent?.trim())
  const undo = (target: Element, init: KeyboardEventInit = { ctrlKey: true }) => key(target, 'z', init)
  const restored = () => post.mock.calls.map(([path]) => path as string).filter((path) => path.endsWith('/restore'))
  const remove = async (day: number) => {
    await focus(cell(DEV_ROW, day))
    await key(cell(DEV_ROW, day), 'Backspace')
  }
  /** A week whose deletes and restores change what the server returns. */
  async function openWorld(entries = [time(0, 240), time(1, 450)]) {
    const opened = await open({ state: world({ time: entries }) })
    const stored = [...entries]
    del.mockImplementation(async (path: string) => {
      opened.state.time = opened.state.time.filter((e) => !path.endsWith(e.id))
      return ok({ version: 4 })
    })
    post.mockImplementation(async (path: string) => {
      const entry = stored.find((e) => path.includes(e.id)) as TimeEntry
      opened.state.time = [...opened.state.time, { ...entry, version: 5 }]
      return ok(entry)
    })
    return { ...opened, ids: entries.map((e) => `${orgBase}/time-entries/${e.id}/restore`) }
  }

  it('undoes grid deletions in reverse order with Ctrl+Z', async () => {
    const { ids } = await openWorld()
    expect(need('week-grid').parentElement?.textContent?.replace(/\s+/g, ' ')).toContain('Ctrl+Z undo')
    await remove(0)
    await remove(1)
    expect(toasts()).toEqual(['Entry deleted. Press Ctrl+Z to undo. Undo', 'Entry deleted. Press Ctrl+Z to undo. Undo'].map((t) => expect.stringContaining(t.slice(0, -5))))
    await undo(cell(DEV_ROW, 3))
    expect(restored()).toEqual([ids[1]])
    expect(focused()).toEqual([DEV_ROW, 1])
    expect(toasts()).toEqual([expect.stringContaining('Press Ctrl+Z'), 'Entry restored'])
    // Also from the toast itself.
    await undo(need('toast-action'))
    expect(restored()).toEqual([ids[1], ids[0]])
    expect(focused()).toEqual([DEV_ROW, 0])
    expect(toasts()).toEqual(['Entry restored'])
    await undo(cell(DEV_ROW, 0))
    expect(restored()).toHaveLength(2)
  })

  it('ignores Ctrl+Z outside the grid and the toasts', async () => {
    await openWorld()
    await remove(0)
    await undo(need('week-this'))
    await undo(document.body)
    expect(restored()).toEqual([])
  })

  it('clears the undo stack when the week changes', async () => {
    await openWorld()
    await remove(0)
    await click(need('week-next'))
    await click(need('week-prev'))
    await undo(cell(DEV_ROW, 1))
    expect(restored()).toEqual([])
  })

  it('uses Cmd+Z on macOS', async () => {
    const platform = vi.spyOn(navigator, 'platform', 'get').mockReturnValue('MacIntel')
    const { ids } = await openWorld()
    await remove(0)
    expect(toast()).toContain('Press Cmd+Z to undo.')
    expect(need('week-grid').parentElement?.textContent?.replace(/\s+/g, ' ')).toContain('Cmd+Z undo')
    await undo(cell(DEV_ROW, 0), { metaKey: true })
    expect(restored()).toEqual([ids[0]])
    platform.mockRestore()
  })

  it('keeps the item after a failed restore', async () => {
    const { ids } = await openWorld()
    await remove(0)
    post.mockResolvedValueOnce(fail(500))
    await undo(cell(DEV_ROW, 0))
    expect(all('toast').at(-1)?.textContent).toContain('Something went wrong')
    await undo(cell(DEV_ROW, 0))
    expect(restored()).toEqual([ids[0], ids[0]])
    expect(cell(DEV_ROW, 0).textContent).toContain('4:00')
  })

  it('drops the item when its toast Undo is clicked', async () => {
    await openWorld()
    await remove(0)
    await click(need('toast-action'))
    await undo(cell(DEV_ROW, 0))
    expect(restored()).toHaveLength(1)
  })

  it('leaves Ctrl+Z alone in the cell editor', async () => {
    await openWorld()
    await remove(0)
    await focus(cell(DEV_ROW, 1))
    await key(cell(DEV_ROW, 1), 'Enter')
    const event = new KeyboardEvent('keydown', { key: 'z', ctrlKey: true, bubbles: true, cancelable: true })
    editor().dispatchEvent(event)
    await flushPromises()
    expect(event.defaultPrevented).toBe(false)
    expect(restored()).toEqual([])
  })

  it('stacks a cell emptied in its editor', async () => {
    const { ids } = await openWorld()
    await focus(cell(DEV_ROW, 0))
    await key(cell(DEV_ROW, 0), 'Enter')
    await fill(editor(), '')
    await key(editor(), 'Enter')
    await undo(cell(DEV_ROW, 0))
    expect(restored()).toEqual([ids[0]])
  })

  it('does not stack list-dialog deletes', async () => {
    await openWorld([time(2, 180), time(2, 120)])
    await click(cell(DEV_ROW, 2))
    await click(all('week-entry-delete')[0] as HTMLElement)
    expect(toast()).toContain('Entry deleted')
    expect(toast()).not.toContain('Ctrl+Z')
    await click(need('week-list-close'))
    await undo(cell(DEV_ROW, 2))
    expect(restored()).toEqual([])
  })
})

describe('dialogs', () => {
  const dialog = () => need<HTMLDialogElement>('week-cell-dialog')

  it('opens the edit dialog for a timed entry', async () => {
    const timing = { start_time: '09:00', end_time: '10:00', end_next_day: false, timezone: 'Europe/Amsterdam' }
    await open({ state: world({ time: [time(0, 60, { timing })] }) })
    await focus(cell(DEV_ROW, 0))
    await key(cell(DEV_ROW, 0), 'Enter')
    expect(openDialogs().some((d) => d.querySelector('[data-testid="entry-date"]'))).toBe(true)
    expect(byId('week-editor')).toBeNull()
  })

  it('lists several entries, edits, deletes and adds, and closes when empty', async () => {
    const { state } = await open({ state: world({ time: [time(2, 180), time(2, 120, { description: 'Product import', is_billable: false, state: 'non_billable' })] }) })
    await click(cell(DEV_ROW, 2))
    expect(dialog().open).toBe(true)
    expect(dialog().querySelector('h2')?.textContent?.replace(/\s/g, ' ').trim()).toBe('Wed, Dec 9 · Webshop rebuild · Development')
    expect(all('week-entry').map((li) => li.textContent?.replace(/\s+/g, ' '))).toEqual([
      expect.stringContaining('3:00 Checkout flow Billable'),
      expect.stringContaining('2:00 Product import Not billable'),
    ])

    await click(need('week-add-entry'))
    await fill(need('week-add-quantity'), '1')
    await fill(need('week-add-text'), 'Testing')
    post.mockImplementation(async () => {
      state.time.push(time(2, 60, { description: 'Testing' }))
      return ok({}, 201)
    })
    await submit(need('week-add-text'))
    expect(post).toHaveBeenCalledWith(`${orgBase}/time-entries`, expect.objectContaining({ body: expect.objectContaining({ duration_minutes: 60, description: 'Testing' }) }))
    expect(all('week-entry')).toHaveLength(3)

    del.mockImplementation(async (path: string) => {
      state.time = state.time.filter((e) => !path.endsWith(e.id))
      return ok({ version: 4 })
    })
    for (let left = 3; left > 0; left--) await click(all('week-entry-delete')[0] as HTMLElement)
    expect(dialog().open).toBe(false)
  })

  it('opens the list with Shift+Enter to add a second entry', async () => {
    await open()
    await focus(cell(DEV_ROW, 0))
    await key(cell(DEV_ROW, 0), 'Enter', { shiftKey: true })
    expect(dialog().open).toBe(true)
    expect(byId('week-add-entry')).not.toBeNull()
    await click(need('week-list-close'))
    expect(dialog().open).toBe(false)
    expect(focused()).toEqual([DEV_ROW, 0])
  })

  it('opens the list on a click on a cell with one entry, to change it or add another', async () => {
    await open()
    await click(cell(DEV_ROW, 0))
    expect(byId('week-editor')).toBeNull()
    expect(dialog().open).toBe(true)
    expect(all('week-entry')).toHaveLength(1)
    expect(byId('week-entry-edit')).not.toBeNull()
    expect(byId('week-add-entry')).not.toBeNull()
    await click(need('week-list-close'))
    await click(cell(DEV_ROW, 3))
    expect(dialog().open).toBe(false)
    expect(byId('week-editor')).not.toBeNull()
  })

  it('offers nothing for a processed entry and does nothing on a closed cell', async () => {
    const old = { id: OLD, name: 'Old work', archived: true }
    await open({ state: world({ time: [time(0, 60, { processed_at: stamp }), time(1, 60, { project: old })] }) })
    await click(cell(DEV_ROW, 0))
    expect(byId('week-entry-edit')).toBeNull()
    expect(byId('week-entry-delete')).toBeNull()
    expect(all('week-entry')[0]?.textContent).toContain('Processed')
    await click(need('week-list-close'))
    const closed = cell(timeKey(OLD, DEV), 0)
    expect(closed.getAttribute('aria-disabled')).toBe('true')
    await focus(closed)
    await key(closed, 'Enter')
    await key(closed, '4')
    expect(byId('week-editor')).toBeNull()
    expect(openDialogs()).toHaveLength(0)
  })
})

describe('rows', () => {
  const dialog = () => need<HTMLDialogElement>('week-row-dialog')
  const storageKey = `timekeepr.weekRows.${alice.id}.${example.id}.${START}`

  it('adds a time row once and focuses it', async () => {
    await open()
    await click(need('week-add-time'))
    expect(dialog().open).toBe(true)
    await submit(dialog())
    expect(dialog().textContent).toContain('This field is required.')
    await fill(need('week-row-project'), SHOP)
    await fill(need('week-row-work-type'), DEV)
    await submit(dialog())
    expect(dialog().textContent).toContain('This row is already in the week.')
    await fill(need('week-row-work-type'), MEET)
    await submit(dialog())
    expect(dialog().open).toBe(false)
    expect(focused()).toEqual([timeKey(SHOP, MEET), 3])
    expect(JSON.parse(localStorage.getItem(storageKey) ?? '').time).toEqual([{ project_id: SHOP, work_type_id: MEET, carried: false }])
    expect(document.querySelectorAll('[data-testid="week-remove"]')).toHaveLength(1)
    await click(need('week-remove'))
    expect(localStorage.getItem(storageKey)).toBeNull()
    expect(all('week-cell').some((c) => c.dataset.row === timeKey(SHOP, MEET))).toBe(false)
  })

  it('fills a mileage row from a route and remembers it', async () => {
    await open()
    await click(need('week-add-mileage'))
    await fill(need('week-row-route'), officeRoute.id)
    expect(need<HTMLSelectElement>('week-row-project').value).toBe(PORTAL)
    expect(need<HTMLInputElement>('week-row-origin').value).toBe('Office')
    expect(need<HTMLInputElement>('week-row-destination').value).toBe('Harbor Clinic')
    await submit(dialog())
    const row = mileageKey(PORTAL, 'Office', 'Harbor Clinic', false)
    expect(cell(row, 0)).toBeTruthy()
    mounted.pop()?.unmount()
    resetSession()
    document.body.innerHTML = ''
    await open()
    expect(cell(row, 0)).toBeTruthy()
  })

  it('carries over last week and keeps the row in place after an entry', async () => {
    const previous: Week['previous_rows'] = {
      time: [{ project: { id: PORTAL, name: 'Intake portal', archived: false }, customer: null, work_type: { id: DEV, name: 'Development', archived: false }, descriptions: ['Intake forms'] }],
      mileage: [],
    }
    const { state } = await open({ state: world({ previous }) })
    const row = timeKey(PORTAL, DEV)
    expect(need('week-carry').textContent?.trim()).toBe('Carry over 1 row from last week')
    await click(need('week-carry'))
    expect(byId('week-carry')).toBeNull()
    expect(document.querySelector('main')?.textContent).toContain('From last week')
    await click(need('week-add-time'))
    await fill(need('week-row-project'), SHOP)
    await fill(need('week-row-work-type'), MEET)
    await submit(dialog())
    const order = () => [...new Set(all('week-cell').map((c) => c.dataset.row))]
    expect(order()).toEqual([DEV_ROW, row, timeKey(SHOP, MEET), TRIP_ROW])
    post.mockImplementation(async () => {
      state.time.push(time(0, 60, { project: { id: PORTAL, name: 'Intake portal', archived: false }, customer: null }))
      return ok({}, 201)
    })
    await type(row, 0, '1')
    await fill(need('week-prompt-input'), 'Intake forms')
    await submit(need('week-prompt'))
    expect(order()).toEqual([DEV_ROW, row, timeKey(SHOP, MEET), TRIP_ROW])
    expect(JSON.parse(localStorage.getItem(storageKey) ?? '').time).toEqual([{ project_id: SHOP, work_type_id: MEET, carried: false }])
  })

  it('is read-only in an archived organization', async () => {
    await open({ orgs: [{ ...example, archived: true }] })
    expect(document.querySelector('main')?.textContent).toContain('This organization is archived.')
    expect(byId('week-add-time')).toBeNull()
    expect(cell(DEV_ROW, 3).getAttribute('aria-disabled')).toBe('true')
    await click(cell(DEV_ROW, 0))
    expect(need<HTMLDialogElement>('week-cell-dialog').open).toBe(true)
    expect(byId('week-entry-edit')).toBeNull()
    expect(byId('week-add-entry')).toBeNull()
  })

  it('is read-only for a disabled person', async () => {
    await open({ state: world({ user: { id: BOB, display_name: 'Bob Example', disabled: true } }) })
    expect(document.querySelector('main')?.textContent).toContain('Bob Example is disabled. Their week is read-only.')
    expect(byId('week-add-mileage')).toBeNull()
    expect(cell(DEV_ROW, 3).getAttribute('aria-disabled')).toBe('true')
  })
})

describe('day view', () => {
  const narrow = () =>
    vi.stubGlobal('matchMedia', (query: string) => ({ matches: false, media: query, addEventListener: () => {}, removeEventListener: () => {} }))
  const days = () => all('week-day')
  const value = (row: string) => all('week-value').find((v) => v.dataset.row === row) as HTMLElement
  const pressed = () => days().findIndex((d) => d.getAttribute('aria-pressed') === 'true')

  it('selects today and creates an entry on the chosen day', async () => {
    narrow()
    const { state }: { state: World; router: Router; wrapper: VueWrapper } = await open()
    expect(byId('week-grid')).toBeNull()
    expect(byId('week-day-view')).not.toBeNull()
    expect(pressed()).toBe(3)
    expect(days()[3]?.getAttribute('aria-current')).toBe('date')
    expect(days()[0]?.textContent).toContain('6:00')
    await click(days()[5] as HTMLElement)
    expect(pressed()).toBe(5)
    expect(document.querySelector('main')?.textContent?.replace(/\s/g, ' ')).toContain('Saturday, December 12')
    expect(value(DEV_ROW).textContent?.trim()).toBe('–')
    post.mockImplementation(async () => {
      state.time.push(time(5, 300))
      return ok({}, 201)
    })
    await click(value(DEV_ROW))
    await fill(editor(), '5')
    await key(editor(), 'Enter')
    await fill(need('week-prompt-input'), 'Weekend fix')
    await submit(need('week-prompt'))
    expect(post).toHaveBeenCalledWith(`${orgBase}/time-entries`, expect.objectContaining({ body: expect.objectContaining({ work_date: '2026-12-12', duration_minutes: 300 }) }))
    expect(pressed()).toBe(5)
    expect(days()[5]?.textContent).toContain('5:00')
    expect(document.activeElement).toBe(value(DEV_ROW))
  })

  it('selects Monday in another week', async () => {
    narrow()
    await open({ state: world({ today: '2027-03-01' }) })
    expect(pressed()).toBe(0)
  })
})

describe('while a request is pending', () => {
  /** A response that arrives when the test says so. */
  function held() {
    let answer: (value: unknown) => void = () => {}
    return { promise: new Promise((resolve) => (answer = resolve)), answer: async (value: unknown) => { answer(value); await flushPromises() } }
  }
  const refused = (field: string) => ({ error: { error: { code: 'validation_failed', fields: [{ field, code: 'range' }] } }, response: { status: 422 } })

  it('does not pretend to cancel a save that is under way', async () => {
    await open()
    const pending = held()
    post.mockReturnValue(pending.promise)
    await type(DEV_ROW, 2, '4')
    await fill(need('week-prompt-input'), 'Review')
    await submit(need('week-prompt'))
    expect(need<HTMLButtonElement>('week-prompt-cancel').disabled).toBe(true)
    await key(need('week-prompt-input'), 'Escape')
    expect(byId('week-prompt')).not.toBeNull()
    await pending.answer(ok({}, 201))
    expect(byId('week-prompt')).toBeNull()
  })

  it('keeps a refused change visible after focus left the editor', async () => {
    await open()
    const pending = held()
    patch.mockReturnValue(pending.promise)
    await focus(cell(DEV_ROW, 0))
    await key(cell(DEV_ROW, 0), 'Enter')
    await fill(editor(), '8')
    await key(editor(), 'Enter')
    await focus(need('week-next'))
    await pending.answer(refused('duration_minutes'))
    expect(document.querySelector('[role="alert"]')?.textContent?.trim()).toBe('This value is out of range.')
    expect(document.activeElement).toBe(need('week-next'))
  })

  it('does not take focus back when a change succeeds after focus left', async () => {
    await open()
    const pending = held()
    patch.mockReturnValue(pending.promise)
    await focus(cell(DEV_ROW, 0))
    await key(cell(DEV_ROW, 0), 'Enter')
    await fill(editor(), '8')
    await key(editor(), 'Enter')
    await focus(need('week-next'))
    await pending.answer(ok({}))
    expect(byId('week-editor')).toBeNull()
    expect(document.activeElement).toBe(need('week-next'))
  })

  it('says so when the refused editor was replaced meanwhile', async () => {
    await open()
    const pending = held()
    patch.mockReturnValue(pending.promise)
    await focus(cell(DEV_ROW, 0))
    await key(cell(DEV_ROW, 0), 'Enter')
    await fill(editor(), '8')
    await key(editor(), 'Enter')
    await focus(cell(DEV_ROW, 2))
    await key(cell(DEV_ROW, 2), '1')
    await pending.answer(refused('duration_minutes'))
    expect(toast()).toContain('This value is out of range.')
  })
})

describe('staying on what was shown', () => {
  it('refetches the loaded week, also when the URL names none', async () => {
    await open({ path: '/o/example/week' })
    del.mockResolvedValue(ok({ version: 4 }))
    await focus(cell(DEV_ROW, 0))
    await key(cell(DEV_ROW, 0), 'Delete')
    const queries = get.mock.calls.filter(([p]) => p === `${orgBase}/week`).map(([, init]) => (init as Init).params?.query)
    expect(queries).toEqual([{}, { start: START }])
  })

  it('drops the open prompt when the day view changes day', async () => {
    vi.stubGlobal('matchMedia', (query: string) => ({ matches: false, media: query, addEventListener: () => {}, removeEventListener: () => {} }))
    await open()
    const day = (n: number) => all('week-day')[n] as HTMLElement
    await click(all('week-value')[0] as HTMLElement)
    await fill(editor(), '5')
    await key(editor(), 'Enter')
    await click(day(5))
    await click(day(3))
    expect(byId('week-prompt')).toBeNull()
    expect(byId('week-editor')).toBeNull()
  })

  it('does not bring back an old error of the add form', async () => {
    await open()
    post.mockResolvedValue({ error: { error: { code: 'validation_failed', fields: [{ field: 'project_id', code: 'unavailable' }] } }, response: { status: 422 } })
    await focus(cell(DEV_ROW, 0))
    await key(cell(DEV_ROW, 0), 'Enter', { shiftKey: true })
    await click(need('week-add-entry'))
    await fill(need('week-add-quantity'), '1')
    await fill(need('week-add-text'), 'Testing')
    await submit(need('week-add-text'))
    const dialog = need('week-cell-dialog')
    expect(dialog.textContent).toContain("This choice isn't available.")
    await click([...dialog.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Cancel') as HTMLElement)
    await click(need('week-add-entry'))
    expect(dialog.textContent).not.toContain("This choice isn't available.")
  })
})

describe('after a logout', () => {
  const stored = () => Object.keys(localStorage).filter((k) => k.startsWith('timekeepr.weekRows.'))
  const held = () => {
    let answer: (value: unknown) => void = () => {}
    return { promise: new Promise((resolve) => (answer = resolve)), answer: async (value: unknown) => { answer(value); await flushPromises() } }
  }
  /** A week with one entry, whose delete empties its row. */
  async function openOne() {
    const opened = await open({ state: world({ time: [time(0, 360)] }) })
    return { ...opened, entry: opened.state.time[0] as TimeEntry }
  }
  async function press(name: string) {
    await focus(cell(DEV_ROW, 0))
    await key(cell(DEV_ROW, 0), name)
  }
  async function logoutAndIn(router: Router) {
    await logout()
    await router.push('/login')
    await flushPromises()
    expect(await login('alice', 'correct-horse-example-1')).toBe('ok')
    await router.push(WEEK)
    await flushPromises()
  }

  it('stores no row for a delete answered after the user went to another week', async () => {
    const { router, state, entry } = await openOne()
    const pending = held()
    del.mockReturnValue(pending.promise)
    await press('Delete')
    await click(need('week-next'))
    await logoutAndIn(router)
    state.time = []
    await pending.answer(ok({ ...entry, version: 4 }))
    expect(stored()).toEqual([])
  })

  it('stores no row for a delete answered after the user left the week screen', async () => {
    const { router, state, entry } = await openOne()
    const pending = held()
    del.mockReturnValue(pending.promise)
    await press('Delete')
    await router.push('/o/example')
    await flushPromises()
    await logoutAndIn(router)
    state.time = []
    await pending.answer(ok({ ...entry, version: 4 }))
    expect(stored()).toEqual([])
  })

  it('stores no row for a week answered after the new login', async () => {
    const { router, state, entry } = await openOne()
    const pending = held()
    const answers = get.getMockImplementation() as (p: string, i?: unknown) => Promise<unknown>
    del.mockImplementation(async () => {
      state.time = []
      // The reload after the delete stays unanswered until after the new login.
      let holding = true
      get.mockImplementation(async (p: string, i?: unknown) => {
        if (p !== `${orgBase}/week` || !holding) return answers(p, i)
        holding = false
        return pending.promise
      })
      return ok({ ...entry, version: 4 })
    })
    await press('Delete')
    expect(stored()).toHaveLength(1)
    await logoutAndIn(router)
    await pending.answer(ok(weekOf(state, START)))
    expect(stored()).toEqual([])
  })

  it('stores the rows of the new week screen', async () => {
    const { router, state, entry } = await openOne()
    await logoutAndIn(router)
    del.mockImplementation(async () => {
      state.time = []
      return ok({ ...entry, version: 4 })
    })
    await press('Delete')
    expect(stored()).toHaveLength(1)
  })
})
