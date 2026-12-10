import { describe, expect, it } from 'vitest'
import {
  billingApiQuery,
  billingExportUrl,
  billingFiltersFromQuery,
  billingFiltersToQuery,
  emptyBillingFilters,
  emptySelection,
  isSelected,
  MAX_SELECTION,
  pageState,
  selectAll,
  selectedItems,
  selectedTotals,
  staleCounts,
  togglePage,
  toggleRow,
  type Selection,
} from './billing'
import type { Entry } from './entries'

const id = (n: number) => `0193b6a2-0000-7000-8000-${String(n).padStart(12, '0')}`
const time = (n: number, minutes = 60, version = 1) => ({ kind: 'time', id: id(n), version, duration_minutes: minutes }) as Entry
const trip = (n: number, meters = 1000, version = 1) => ({ kind: 'mileage', id: id(n), version, distance_meters: meters }) as Entry

const check = (sel: Selection, ...entries: Entry[]) => entries.reduce((next, entry) => toggleRow(next, entry).sel, sel)
const totals = { count: 3, time_count: 2, time_minutes: 150, mileage_count: 1, mileage_meters: 5000 }
const all = () =>
  selectAll(
    emptySelection(),
    { count: 3, limit: 1000, too_large: false, items: [{ kind: 'time', id: id(1), version: 1 }, { kind: 'time', id: id(2), version: 1 }, { kind: 'mileage', id: id(3), version: 1 }] },
    totals,
  )

describe('filters', () => {
  const query = { date_from: '2026-12-01', date_to: '2026-12-31', customer_id: id(1), project_id: id(2), user_id: id(3), work_type_id: id(4), kind: 'time', state: 'processed', offset: '50' }

  it('round-trips the URL query', () => {
    expect(billingFiltersToQuery(billingFiltersFromQuery(query))).toEqual(query)
  })
  it('defaults to unprocessed, which the URL leaves out', () => {
    expect(billingFiltersFromQuery({})).toEqual(emptyBillingFilters())
    expect(emptyBillingFilters().state).toBe('unprocessed')
    expect(billingFiltersToQuery(emptyBillingFilters())).toEqual({})
    expect(billingFiltersFromQuery({ state: 'billable' }).state).toBe('billable')
  })
  it('drops values the API would refuse, and the list-only filters', () => {
    const filters = billingFiltersFromQuery({ state: 'non_billable', customer_id: 'x', date_from: '2026-02-30', offset: '-1', q: 'text', sort: 'date_asc' })
    expect(billingFiltersToQuery(filters)).toEqual({})
  })
  it('always sends the state to the API, without the page', () => {
    expect(billingApiQuery(emptyBillingFilters())).toEqual({ state: 'unprocessed' })
    expect(billingApiQuery(billingFiltersFromQuery(query))).toEqual({
      date_from: '2026-12-01',
      date_to: '2026-12-31',
      customer_id: id(1),
      project_id: id(2),
      user_id: id(3),
      work_type_id: id(4),
      kind: 'time',
      state: 'processed',
    })
  })
  it('builds an export URL that always names the state', () => {
    expect(billingExportUrl('org', emptyBillingFilters())).toBe('/api/v1/organizations/org/exports/entries.csv?state=unprocessed')
    expect(billingExportUrl('org', { ...emptyBillingFilters(), kind: 'mileage', state: 'billable', offset: 100 })).toBe(
      '/api/v1/organizations/org/exports/entries.csv?kind=mileage&state=billable',
    )
  })
})

describe('selection', () => {
  it('starts empty', () => {
    expect(emptySelection()).toEqual({ mode: 'rows', rows: new Map() })
    expect(selectedItems(emptySelection())).toEqual([])
    expect(selectedTotals(emptySelection())).toEqual({ count: 0, minutes: 0, meters: 0 })
  })

  it('adds and removes rows with their version and quantity, without changing the old value', () => {
    const before = emptySelection()
    const sel = check(before, time(1, 240, 3), trip(2, 64_000, 4))
    expect(selectedItems(before)).toEqual([])
    expect(isSelected(sel, time(1))).toBe(true)
    expect(isSelected(sel, trip(1))).toBe(false)
    expect(selectedItems(sel)).toEqual([{ kind: 'time', id: id(1), version: 3 }, { kind: 'mileage', id: id(2), version: 4 }])
    expect(selectedTotals(sel)).toEqual({ count: 2, minutes: 240, meters: 64_000 })
    expect(selectedItems(check(sel, time(1, 240, 3)))).toEqual([{ kind: 'mileage', id: id(2), version: 4 }])
  })

  it('never refreshes a version from a reloaded row', () => {
    const sel = check(emptySelection(), time(1, 60, 1))
    expect(isSelected(sel, time(1, 90, 2))).toBe(true)
    expect(selectedItems(sel)[0]?.version).toBe(1)
    expect(selectedTotals(sel).minutes).toBe(60)
  })

  it('refuses the 1001st item and leaves the selection as it was', () => {
    const full = check(emptySelection(), ...Array.from({ length: MAX_SELECTION }, (_, n) => time(n + 1)))
    const result = toggleRow(full, time(MAX_SELECTION + 1))
    expect(result.refused).toBe(true)
    expect(result.sel).toBe(full)
    expect(selectedTotals(full).count).toBe(1000)
    expect(toggleRow(full, time(1)).refused).toBe(false)
  })

  it('selects everything matching', () => {
    const sel = all()
    expect(sel.mode).toBe('all')
    expect(isSelected(sel, time(2))).toBe(true)
    expect(isSelected(sel, time(9))).toBe(false)
    expect(selectedTotals(sel)).toEqual({ count: 3, minutes: 150, meters: 5000 })
    expect(selectedItems(sel)).toHaveLength(3)
  })

  it('excludes and re-checks a row of an all selection, keeping its version', () => {
    const without = check(all(), trip(3, 5000, 7))
    expect(isSelected(without, trip(3))).toBe(false)
    expect(selectedTotals(without)).toEqual({ count: 2, minutes: 150, meters: 0 })
    expect(selectedItems(without).map((item) => item.id)).toEqual([id(1), id(2)])
    const again = check(without, trip(3, 5000, 7))
    expect(selectedTotals(again)).toEqual({ count: 3, minutes: 150, meters: 5000 })
    expect(selectedItems(again)[2]).toEqual({ kind: 'mileage', id: id(3), version: 1 })
  })

  it('adds a row that appeared after select all, after the matched items', () => {
    const sel = check(all(), time(9, 30, 5))
    expect(isSelected(sel, time(9))).toBe(true)
    expect(selectedTotals(sel)).toEqual({ count: 4, minutes: 180, meters: 5000 })
    expect(selectedItems(sel)[3]).toEqual({ kind: 'time', id: id(9), version: 5 })
    expect(selectedTotals(check(sel, time(9, 30, 5)))).toEqual({ count: 3, minutes: 150, meters: 5000 })
  })

  it('keeps the cap for rows added to an all selection', () => {
    const items = Array.from({ length: MAX_SELECTION }, (_, n) => ({ kind: 'time' as const, id: id(n + 1), version: 1 }))
    const sel = selectAll(emptySelection(), { count: 1000, limit: 1000, too_large: false, items }, totals)
    expect(toggleRow(sel, time(5000)).refused).toBe(true)
  })

  it('reports the page state and toggles the page', () => {
    const page = [time(1), time(2), trip(3)]
    expect(pageState(emptySelection(), page)).toBe('none')
    const some = check(emptySelection(), time(2))
    expect(pageState(some, page)).toBe('some')
    const full = togglePage(some, page).sel
    expect(pageState(full, page)).toBe('all')
    expect(selectedTotals(full).count).toBe(3)
    expect(selectedTotals(togglePage(full, page).sel).count).toBe(0)
    expect(selectedTotals(togglePage(emptySelection(), page).sel).count).toBe(3)
    expect(pageState(emptySelection(), [])).toBe('none')
  })

  it('stops a page selection at the cap', () => {
    const almost = check(emptySelection(), ...Array.from({ length: MAX_SELECTION - 1 }, (_, n) => time(n + 1)))
    const result = togglePage(almost, [time(5000), time(5001)])
    expect(result.refused).toBe(true)
    expect(selectedTotals(result.sel).count).toBe(1000)
  })
})

describe('staleCounts', () => {
  it('counts each reason in a fixed order and leaves out zeros', () => {
    const reasons = ['not_found', 'deleted', 'version_conflict', 'already_processed', 'version_conflict', 'not_billable', 'not_processed']
    expect(staleCounts(reasons.map((reason, n) => ({ kind: 'time', id: id(n), reason })))).toEqual([
      ['version_conflict', 2],
      ['already_processed', 1],
      ['not_processed', 1],
      ['not_billable', 1],
      ['deleted', 1],
      ['not_found', 1],
    ])
    expect(staleCounts([{ kind: 'time', id: id(1), reason: 'deleted' }])).toEqual([['deleted', 1]])
  })
})
