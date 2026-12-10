import { describe, expect, it } from 'vitest'
import {
  breakdownExportUrl,
  breakdownQuery,
  formatPercent,
  monthLabel,
  periodRange,
  reportStateFromQuery,
  reportStateToQuery,
  tabQuery,
  tripLogExportUrl,
  tripLogQuery,
  utilizationBp,
  type Period,
  type ReportState,
} from './reports'

const today = '2026-12-10'
const alice = '0193b6a2-7c1e-7d3a-9f00-2b6d8e4a1c55'
const state = (patch: Partial<ReportState> = {}): ReportState => ({ ...reportStateFromQuery({}, today), ...patch })

describe('periodRange (R3, R4)', () => {
  it.each<[Period, string, string, string]>([
    ['this_month', '2026-12-10', '2026-12-01', '2026-12-31'],
    ['last_month', '2026-12-10', '2026-11-01', '2026-11-30'],
    ['last_month', '2026-01-15', '2025-12-01', '2025-12-31'],
    ['last_month', '2028-03-05', '2028-02-01', '2028-02-29'],
    ['this_year', '2026-12-10', '2026-01-01', '2026-12-31'],
    ['last_year', '2026-12-10', '2025-01-01', '2025-12-31'],
  ])('%s on %s', (period, day, from, to) => {
    expect(periodRange({ period, date_from: '', date_to: '' }, day)).toEqual({ ok: true, from, to })
  })

  it.each([
    ['2026-01-01', '2026-12-31'],
    ['2028-01-01', '2028-12-31'],
    ['2026-01-01', '2027-01-01'],
  ])('accepts custom %s – %s', (date_from, date_to) => {
    expect(periodRange({ period: 'custom', date_from, date_to }, today)).toEqual({ ok: true, from: date_from, to: date_to })
  })

  it.each([
    ['2026-01-01', '2027-01-02', 'too_long'],
    ['2026-03-01', '2026-02-01', 'order'],
    ['2026-03-01', '', 'incomplete'],
    ['', '2026-03-01', 'incomplete'],
  ])('refuses custom %s – %s as %s', (date_from, date_to, reason) => {
    expect(periodRange({ period: 'custom', date_from, date_to }, today)).toEqual({ ok: false, reason })
  })
})

describe('the URL (R2)', () => {
  it.each<[Partial<ReportState>, Record<string, string>]>([
    [{}, {}],
    [{ view: 'trips', user_id: alice }, { view: 'trips', user_id: alice }],
    [{ period: 'custom', date_from: '2026-02-01', date_to: '2026-02-28' }, { period: 'custom', date_from: '2026-02-01', date_to: '2026-02-28' }],
    [{ period: 'this_year', date_from: '2026-02-01' }, {}],
    [{ group: 'work_type', kind: 'mileage' }, { group: 'work_type' }],
    [{ view: 'targets', year: 2026 }, { view: 'targets' }],
    [{ view: 'targets', year: 2025 }, { view: 'targets', year: '2025' }],
  ])('writes %j', (patch, query) => {
    expect(reportStateToQuery(state(patch), today)).toEqual(query)
  })

  it('drops what the page would refuse', () => {
    const read = reportStateFromQuery(
      { view: 'charts', period: 'week', group: 'colour', year: '1999', user_id: 'me', customer_id: 'x', kind: 'both', state: 'billable', date_from: 'soon' },
      today,
    )
    expect(reportStateToQuery(read, today)).toEqual({})
    expect(read.year).toBe(2026)
  })

  it('drops kind=mileage with a work type filter', () => {
    const read = reportStateFromQuery({ kind: 'mileage', work_type_id: alice }, today)
    expect(reportStateToQuery(read, today)).toEqual({ work_type_id: alice })
  })

  it('keeps only the period and person on a tab link', () => {
    const from = state({ period: 'last_year', group: 'customer', customer_id: 'none', user_id: alice, year: 2024 })
    expect(tabQuery(from, 'trips', today)).toEqual({ view: 'trips', period: 'last_year', user_id: alice })
    expect(tabQuery(from, 'totals', today)).toEqual({ period: 'last_year', user_id: alice })
  })
})

describe('API queries', () => {
  const range = { from: '2026-01-01', to: '2026-03-31' }

  it('names the group, period and filters for the breakdown', () => {
    expect(breakdownQuery(state({ group: 'customer', state: 'unprocessed', customer_id: 'none' }), range)).toEqual({
      group_by: 'customer',
      date_from: '2026-01-01',
      date_to: '2026-03-31',
      customer_id: 'none',
      state: 'unprocessed',
    })
  })

  it('names the period and person for the trip log', () => {
    expect(tripLogQuery(state({ customer_id: 'none' }), range)).toEqual({ date_from: '2026-01-01', date_to: '2026-03-31' })
    expect(tripLogQuery(state({ user_id: alice }), range)).toEqual({ date_from: '2026-01-01', date_to: '2026-03-31', user_id: alice })
  })

  it('builds the export links', () => {
    expect(breakdownExportUrl('o1', { group_by: 'month' })).toBe('/api/v1/organizations/o1/exports/breakdown.csv?group_by=month')
    expect(tripLogExportUrl('o1', { date_from: '2026-01-01' })).toBe('/api/v1/organizations/o1/exports/trip-log.csv?date_from=2026-01-01')
  })
})

describe('numbers and names', () => {
  it.each<[number, number, number | null]>([
    [450, 510, 8824],
    [240, 300, 8000],
    [90, 150, 6000],
    [0, 60, 0],
    [0, 0, null],
  ])('utilization %i of %i is %s', (billable, total, bp) => {
    expect(utilizationBp(billable, total)).toBe(bp)
  })

  it.each<[number, string, string]>([
    [8824, 'en', '88.2%'],
    [8824, 'nl', '88,2%'],
    [10000, 'en', '100.0%'],
    [0, 'en', '0.0%'],
    [54, 'en', '0.5%'],
    [13000, 'en', '130.0%'],
    [13000, 'nl', '130,0%'],
  ])('formats %i basis points in %s (R8)', (bp, locale, text) => {
    expect(formatPercent(bp, locale)).toBe(text)
  })

  it('names months with a capital', () => {
    expect(monthLabel('2026-01', 'en')).toBe('January 2026')
    expect(monthLabel('2026-01', 'nl')).toBe('Januari 2026')
    expect(monthLabel('2026-12', 'en', false)).toBe('December')
    expect(monthLabel('2026-03', 'nl', false)).toBe('Maart')
  })
})
