import type { components } from '@/lib/api/schema'
import { call, type Query } from '@/lib/catalog'
import { filtersFromQuery, type Entry, type EntryKind } from '@/lib/entries'

type Schemas = components['schemas']
export type Billing = Schemas['Billing']
export type BillingTotals = Schemas['BillingTotals']
export type BillingGroup = Schemas['BillingGroup']
export type BillingSelection = Schemas['BillingSelection']
export type BillingResult = Schemas['BillingResult']
export type Item = Schemas['BillingItem']
export type StaleReason = Schemas['SelectionStaleError']['error']['items'][number]['reason']
export type BillingState = Billing['state']

/** The API refuses a bigger process or reopen request. */
export const MAX_SELECTION = 1000

const base = (orgId: string) => `/organizations/${orgId}`

export const getBilling = (orgId: string, query: Query) => call<Billing>('GET', `${base(orgId)}/billing`, { query })
export const getSelection = (orgId: string, query: Query) => call<BillingSelection>('GET', `${base(orgId)}/billing/selection`, { query })

const change = (orgId: string, action: 'process' | 'reopen', items: Item[], key: string) =>
  call<BillingResult>('POST', `${base(orgId)}/billing/${action}`, { body: { items }, headers: { 'Idempotency-Key': key } })
export const processItems = (orgId: string, items: Item[], key: string) => change(orgId, 'process', items, key)
export const reopenItems = (orgId: string, items: Item[], key: string) => change(orgId, 'reopen', items, key)

/** The page's filters, named like the API parameters; '' means no filter. */
export interface BillingFilters {
  date_from: string
  date_to: string
  customer_id: string
  project_id: string
  user_id: string
  work_type_id: string
  kind: '' | EntryKind
  state: BillingState
  offset: number
}

const FILTER_KEYS = ['date_from', 'date_to', 'customer_id', 'project_id', 'user_id', 'work_type_id', 'kind'] as const

export function emptyBillingFilters(state: BillingState = 'unprocessed'): BillingFilters {
  return { date_from: '', date_to: '', customer_id: '', project_id: '', user_id: '', work_type_id: '', kind: '', state, offset: 0 }
}

/** The filters named by a URL query; values the API would refuse are dropped. */
export function billingFiltersFromQuery(query: Record<string, unknown>): BillingFilters {
  const { date_from, date_to, customer_id, project_id, user_id, work_type_id, kind, offset } = filtersFromQuery(query)
  const state = Array.isArray(query.state) ? query.state[0] : query.state
  return {
    date_from,
    date_to,
    customer_id,
    project_id,
    user_id,
    work_type_id,
    kind,
    state: state === 'processed' || state === 'billable' ? state : 'unprocessed',
    offset,
  }
}

function narrowing(filters: BillingFilters): Record<string, string> {
  const query: Record<string, string> = {}
  for (const key of FILTER_KEYS) if (filters[key] !== '') query[key] = filters[key]
  return query
}

/** The page's URL query, without defaults. */
export function billingFiltersToQuery(filters: BillingFilters): Record<string, string> {
  const query = narrowing(filters)
  if (filters.state !== 'unprocessed') query.state = filters.state
  if (filters.offset > 0) query.offset = String(filters.offset)
  return query
}

/** The query of the billing, selection and entry routes. The state is always named: without one, entries are not narrowed. */
export function billingApiQuery(filters: BillingFilters): Record<string, string> {
  return { ...narrowing(filters), state: filters.state }
}

export function billingExportUrl(orgId: string, filters: BillingFilters): string {
  return `/api/v1${base(orgId)}/exports/entries.csv?${new URLSearchParams(billingApiQuery(filters)).toString()}`
}

// The selection. Every function returns a new value, and an item keeps the
// version it had when it was selected, so a later change shows as stale.

export type Key = `${EntryKind}:${string}`
export interface Qty {
  minutes: number
  meters: number
}
export type Selection =
  | { mode: 'rows'; rows: Map<Key, Item & Qty> }
  | { mode: 'all'; items: Map<Key, Item>; base: Qty & { count: number }; excluded: Map<Key, Item & Qty>; added: Map<Key, Item & Qty> }

export interface Toggled {
  sel: Selection
  /** True when the item limit kept something from being selected. */
  refused: boolean
}

const keyOf = (item: { kind: EntryKind; id: string }): Key => `${item.kind}:${item.id}`

const rowOf = (entry: Entry): Item & Qty => ({
  kind: entry.kind,
  id: entry.id,
  version: entry.version,
  minutes: entry.kind === 'time' ? entry.duration_minutes : 0,
  meters: entry.kind === 'mileage' ? entry.distance_meters : 0,
})

export const emptySelection = (): Selection => ({ mode: 'rows', rows: new Map() })

export function isSelected(sel: Selection, entry: Entry): boolean {
  const key = keyOf(entry)
  if (sel.mode === 'rows') return sel.rows.has(key)
  return (sel.items.has(key) && !sel.excluded.has(key)) || sel.added.has(key)
}

function flip(map: Map<Key, Item & Qty>, entry: Entry): Map<Key, Item & Qty> {
  const next = new Map(map)
  const key = keyOf(entry)
  if (!next.delete(key)) next.set(key, rowOf(entry))
  return next
}

export function toggleRow(sel: Selection, entry: Entry): Toggled {
  if (!isSelected(sel, entry) && selectedTotals(sel).count >= MAX_SELECTION) return { sel, refused: true }
  if (sel.mode === 'rows') return { sel: { mode: 'rows', rows: flip(sel.rows, entry) }, refused: false }
  const next = sel.items.has(keyOf(entry)) ? { ...sel, excluded: flip(sel.excluded, entry) } : { ...sel, added: flip(sel.added, entry) }
  return { sel: next, refused: false }
}

export function pageState(sel: Selection, entries: Entry[]): 'none' | 'some' | 'all' {
  const checked = entries.filter((entry) => isSelected(sel, entry)).length
  if (checked === 0) return 'none'
  return checked === entries.length ? 'all' : 'some'
}

/** Clears a fully selected page, and selects the rest of any other. */
export function togglePage(sel: Selection, entries: Entry[]): Toggled {
  const clear = pageState(sel, entries) === 'all'
  let result: Toggled = { sel, refused: false }
  for (const entry of entries) {
    if (isSelected(result.sel, entry) !== clear) continue
    const next = toggleRow(result.sel, entry)
    result = { sel: next.sel, refused: result.refused || next.refused }
  }
  return result
}

export function selectAll(sel: Selection, selection: BillingSelection, totals: BillingTotals): Selection {
  return {
    mode: 'all',
    items: new Map(selection.items.map((item) => [keyOf(item), item])),
    base: { count: selection.count, minutes: totals.time_minutes, meters: totals.mileage_meters },
    excluded: new Map(),
    added: new Map(),
  }
}

const sum = (rows: Map<Key, Qty>): Qty =>
  [...rows.values()].reduce((total, row) => ({ minutes: total.minutes + row.minutes, meters: total.meters + row.meters }), { minutes: 0, meters: 0 })

export function selectedTotals(sel: Selection): Qty & { count: number } {
  if (sel.mode === 'rows') return { count: sel.rows.size, ...sum(sel.rows) }
  const out = sum(sel.excluded)
  const extra = sum(sel.added)
  return {
    count: sel.base.count - sel.excluded.size + sel.added.size,
    minutes: sel.base.minutes - out.minutes + extra.minutes,
    meters: sel.base.meters - out.meters + extra.meters,
  }
}

const itemOf = ({ kind, id, version }: Item): Item => ({ kind, id, version })

export function selectedItems(sel: Selection): Item[] {
  if (sel.mode === 'rows') return [...sel.rows.values()].map(itemOf)
  const matched = [...sel.items].filter(([key]) => !sel.excluded.has(key)).map(([, item]) => item)
  return [...matched, ...sel.added.values()].map(itemOf)
}

const REASONS: StaleReason[] = ['version_conflict', 'already_processed', 'not_processed', 'not_billable', 'deleted', 'not_found']

/** How many refused items there are per reason, in the order the dialog lists them. */
export function staleCounts(items: { kind?: string; id?: string; reason: string }[]): [StaleReason, number][] {
  return REASONS.map((reason): [StaleReason, number] => [reason, items.filter((item) => item.reason === reason).length]).filter(([, n]) => n > 0)
}
