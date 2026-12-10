import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Project, WorkType } from '@/lib/catalog'
import type { MileageEntry, TimeEntry } from '@/lib/entries'
import {
  addDays,
  canGoBack,
  canGoForward,
  carryable,
  cellAction,
  creatable,
  dayHeader,
  dayLong,
  dayShort,
  isoWeek,
  isWeekStart,
  localRows,
  mergeOrder,
  mileageKey,
  orderOf,
  parseQuantity,
  pruneLocalRows,
  quantityLabel,
  quantityText,
  readLocalRows,
  serverRows,
  timeKey,
  weekRangeLabel,
  writeLocalRows,
  type LocalRows,
  type Row,
  type Week,
} from './week'

const plain = (text: string) => text.replace(/\s/g, ' ')
const ref = (id: string, name: string, archived = false) => ({ id, name, archived })
const time = (over: Partial<TimeEntry> = {}) => ({ kind: 'time', duration_minutes: 60, timing: null, processed_at: null, ...over }) as TimeEntry
const mile = (over: Partial<MileageEntry> = {}) => ({ kind: 'mileage', distance_meters: 1000, processed_at: null, ...over }) as MileageEntry
const empty = <T>(): T[][] => Array.from({ length: 7 }, () => [])

const week = (over: Partial<Week> = {}): Week =>
  ({
    start: '2026-12-07',
    time_rows: [{ project: ref('p1', 'Webshop'), customer: ref('c1', 'Acme'), work_type: ref('w1', 'Development'), cells: empty(), total_minutes: 0, descriptions: ['A'] }],
    mileage_rows: [],
    previous_rows: {
      time: [{ project: ref('p2', 'Portal'), customer: null, work_type: ref('w1', 'Development'), descriptions: ['Intake'] }],
      mileage: [{ project: ref('p1', 'Webshop'), customer: ref('c1', 'Acme'), origin: 'Office', destination: 'Bakery', return_trip: true, descriptions: ['Visit'] }],
    },
    ...over,
  }) as Week

const options = {
  members: [],
  customers: [],
  routes: [],
  projects: [
    { id: 'p1', name: 'Webshop', archived: false, customer: ref('c1', 'Acme') },
    { id: 'p2', name: 'Portal', archived: false, customer: null },
    { id: 'p3', name: 'Old', archived: true, customer: null },
  ] as Project[],
  workTypes: [
    { id: 'w1', name: 'Development', archived: false },
    { id: 'w2', name: 'Meetings', archived: false },
  ] as WorkType[],
}
const stored = (over: Partial<LocalRows> = {}): LocalRows => ({ time: [], mileage: [], ...over })
const localTime = (project_id: string, work_type_id: string, carried = false) => ({ project_id, work_type_id, carried })

beforeEach(() => localStorage.clear())

describe('dates', () => {
  it.each([
    ['2026-12-07', 50],
    ['2026-12-28', 53],
    ['2027-01-04', 1],
    ['2021-01-04', 1],
    ['2020-12-28', 53],
  ])('numbers the ISO week of %s', (date, number) => expect(isoWeek(date)).toBe(number))

  it('adds days across months and years', () => {
    expect(addDays('2026-12-28', 7)).toBe('2027-01-04')
    expect(addDays('2026-03-02', -7)).toBe('2026-02-23')
  })

  it('accepts only Mondays inside the range', () => {
    expect(isWeekStart('2000-01-03')).toBe(true)
    expect(isWeekStart('2099-12-21')).toBe(true)
    for (const bad of ['1999-12-27', '2099-12-28', '2026-12-08', '2026-12-7', 'soon', '', '2026-02-30']) expect(isWeekStart(bad)).toBe(false)
    expect([canGoBack('2000-01-03'), canGoBack('2000-01-10'), canGoForward('2099-12-21'), canGoForward('2099-12-14')]).toEqual([false, true, false, true])
  })

  it('writes the range and days per locale', () => {
    expect(plain(weekRangeLabel('2026-12-07', 'en'))).toBe('Dec 7 – 13, 2026')
    expect(plain(weekRangeLabel('2026-12-28', 'en'))).toBe('Dec 28, 2026 – Jan 3, 2027')
    expect(plain(weekRangeLabel('2026-12-07', 'nl'))).toBe('7–13 dec 2026')
    expect(plain(weekRangeLabel('2026-12-28', 'nl'))).toBe('28 dec 2026 – 3 jan 2027')
    expect([dayHeader('2026-12-07', 'en'), dayHeader('2026-12-07', 'nl')]).toEqual(['Mon 7', 'ma 7'])
    expect([plain(dayShort('2026-12-10', 'en')), plain(dayShort('2026-12-10', 'nl'))]).toEqual(['Thu, Dec 10', 'do 10 dec'])
    expect([plain(dayLong('2026-12-09', 'en')), plain(dayLong('2026-12-09', 'nl'))]).toEqual(['Wednesday, December 9', 'woensdag 9 december'])
  })
})

describe('row keys', () => {
  it('keeps journeys with commas and quotes apart', () => {
    expect(timeKey('p', 'w')).toBe('t:p:w')
    expect(mileageKey('p', 'a","b', 'c', false)).not.toBe(mileageKey('p', 'a', 'b","c', false))
    expect(mileageKey('p', 'a', 'b', true)).not.toBe(mileageKey('p', 'a', 'b', false))
    expect(mileageKey('p', 'a', 'b', true)).toBe('m:["p","a","b",true]')
  })
})

describe('cell actions', () => {
  const row = serverRows(week()).time[0] as Row
  const open = { orgArchived: false, userDisabled: false }
  const archivedProject = { ...row, project: ref('p1', 'Webshop', true) }
  const archivedType = { ...row, workType: ref('w1', 'Development', true) } as Row
  const timing = { start_time: '09:00', end_time: '10:00', end_next_day: false, timezone: 'Europe/Amsterdam' }

  it('says when a row accepts new entries', () => {
    expect(creatable(row, open)).toBe(true)
    expect(creatable(row, { ...open, orgArchived: true })).toBe(false)
    expect(creatable(row, { ...open, userDisabled: true })).toBe(false)
    expect(creatable(archivedProject, open)).toBe(false)
    expect(creatable(archivedType, open)).toBe(false)
  })

  it.each([
    ['empty and creatable', [], row, open, 'create'],
    ['empty and archived', [], archivedProject, open, 'closed'],
    ['one in an archived organization', [time()], row, { ...open, orgArchived: true }, 'list'],
    ['one of a disabled user', [time()], row, { ...open, userDisabled: true }, 'list'],
    ['one processed', [time({ processed_at: 'x' })], row, open, 'list'],
    ['one timed', [time({ timing })], row, open, 'dialog'],
    ['one plain', [time()], row, open, 'inline'],
    ['one in an archived project', [time()], archivedProject, open, 'inline'],
    ['one mileage', [mile()], row, open, 'inline'],
    ['two', [time(), time()], row, open, 'list'],
  ] as const)('%s', (_name, entries, target, ctx, action) => {
    expect(cellAction([...entries], target, ctx)).toBe(action)
  })
})

describe('local rows', () => {
  it('reads what it wrote and removes an empty key', () => {
    const rows = stored({ time: [localTime('p1', 'w2', true)], mileage: [{ project_id: 'p1', origin: 'A, "B"', destination: 'C', return_trip: false, carried: false }] })
    writeLocalRows('u', 'o', '2026-12-07', rows)
    expect(localStorage.getItem('timekeepr.weekRows.u.o.2026-12-07')).not.toBeNull()
    expect(readLocalRows('u', 'o', '2026-12-07')).toEqual(rows)
    writeLocalRows('u', 'o', '2026-12-07', stored())
    expect(localStorage.getItem('timekeepr.weekRows.u.o.2026-12-07')).toBeNull()
  })

  it('treats unreadable and invalid storage as empty, and ignores a blocked write', () => {
    for (const raw of ['{', 'null', '7', '{"time":1}', '{"time":[{"project_id":1}],"mileage":[null]}']) {
      localStorage.setItem('timekeepr.weekRows.u.o.2026-12-07', raw)
      expect(readLocalRows('u', 'o', '2026-12-07')).toEqual(stored())
    }
    const blocked = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked')
    })
    expect(() => writeLocalRows('u', 'o', '2026-12-07', stored({ time: [localTime('p1', 'w2')] }))).not.toThrow()
    blocked.mockRestore()
  })

  it('prunes rows the server has and rows the catalog lacks', () => {
    const rows = stored({ time: [localTime('p1', 'w1'), localTime('p1', 'w2'), localTime('gone', 'w1'), localTime('p1', 'gone'), localTime('p3', 'w1')] })
    expect(pruneLocalRows(rows, week(), options).time).toEqual([localTime('p1', 'w2'), localTime('p3', 'w1')])
  })

  it('takes names from the catalog and suggestions from last week', () => {
    const rows = localRows(stored({ time: [localTime('p2', 'w1', true), localTime('p3', 'w2')] }), options, week())
    expect(rows.time.map((r) => [r.project.name, r.project.archived, r.local, r.carried, r.descriptions])).toEqual([
      ['Portal', false, true, true, ['Intake']],
      ['Old', true, true, false, []],
    ])
  })

  it('offers last week rows that are not visible', () => {
    const w = week()
    expect(carryable(w, serverRows(w))).toEqual(
      stored({ time: [localTime('p2', 'w1', true)], mileage: [{ project_id: 'p1', origin: 'Office', destination: 'Bakery', return_trip: true, carried: true }] }),
    )
    const shown = mergeOrder(null, serverRows(w), localRows(carryable(w, serverRows(w)), options, w))
    expect(carryable(w, shown)).toEqual(stored())
  })
})

describe('row order', () => {
  const rows = (...keys: string[]) => ({ time: keys.map((key) => ({ key }) as Row), mileage: [] })
  const keys = (sections: { time: Row[] }) => sections.time.map((r) => r.key)

  it('lists server rows and then local rows on the first load', () => {
    expect(keys(mergeOrder(null, rows('a', 'b'), rows('c')))).toEqual(['a', 'b', 'c'])
  })

  it('keeps positions on a refetch and appends new rows', () => {
    const first = mergeOrder(null, rows('b'), rows('c'))
    expect(keys(mergeOrder(orderOf(first), rows('a', 'b', 'c'), rows()))).toEqual(['b', 'c', 'a'])
    expect(keys(mergeOrder(orderOf(first), rows(), rows('c', 'd')))).toEqual(['c', 'd'])
  })
})

describe('quantities', () => {
  it('parses with the existing messages', () => {
    expect(parseQuantity('time', '7,5')).toEqual({ ok: true, value: 450 })
    expect(parseQuantity('time', 'x')).toEqual({ ok: false, messageKey: 'duration.invalid' })
    expect(parseQuantity('time', '25')).toEqual({ ok: false, messageKey: 'duration.range' })
    expect(parseQuantity('mileage', '18,5')).toEqual({ ok: true, value: 18_500 })
    expect(parseQuantity('mileage', 'x')).toEqual({ ok: false, messageKey: 'errors.distanceInvalid' })
    expect(parseQuantity('mileage', '1,2345')).toEqual({ ok: false, messageKey: 'errors.distancePrecision' })
    expect(parseQuantity('mileage', '3000')).toEqual({ ok: false, messageKey: 'errors.distanceRange' })
  })

  it('shows durations as h:mm and kilometers with the locale decimal mark', () => {
    expect([quantityText('time', 450, 'nl'), quantityLabel('time', 450, 'en')]).toEqual(['7:30', '7:30'])
    expect([quantityText('mileage', 1_234_500, 'nl'), quantityLabel('mileage', 1_234_500, 'en')]).toEqual(['1234,5', '1,234.5'])
  })
})
