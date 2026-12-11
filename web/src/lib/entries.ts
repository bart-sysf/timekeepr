import { call, type Outcome, type Project, type Query, type WorkTypeRules } from '@/lib/catalog'
import type { components } from '@/lib/api/schema'

type Schemas = components['schemas']
export type TimeEntry = Schemas['TimeEntry']
export type MileageEntry = Schemas['MileageEntry']
export type Entry = TimeEntry | MileageEntry
export type EntryKind = Entry['kind']
export type EntryList = Schemas['EntryList']
export type HistoryItem = Schemas['HistoryItem']
export type Member = Schemas['Member']

export const PAGE_SIZE = 50
export const MAX_EXPORT_ROWS = 50_000
export const MAX_SEARCH_RUNES = 100

/** The list's filters, named like the API parameters; '' means no filter. */
export interface EntryFilters {
  q: string
  kind: '' | EntryKind
  date_from: string
  date_to: string
  user_id: string
  customer_id: string
  project_id: string
  work_type_id: string
  state: '' | 'non_billable' | 'unprocessed' | 'processed'
  sort: 'date_desc' | 'date_asc'
  offset: number
}

export function emptyFilters(): EntryFilters {
  return { q: '', kind: '', date_from: '', date_to: '', user_id: '', customer_id: '', project_id: '', work_type_id: '', state: '', sort: 'date_desc', offset: 0 }
}

const FILTER_KEYS = ['q', 'kind', 'date_from', 'date_to', 'user_id', 'customer_id', 'project_id', 'work_type_id', 'state'] as const

/** A lowercase canonical UUID, as the API writes IDs. */
export const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/

/** A calendar date the API accepts: real, from 2000-01-01 to 2099-12-31. */
export function isEntryDate(value: string): boolean {
  if (!/^20\d\d-\d\d-\d\d$/.test(value)) return false
  const date = new Date(`${value}T00:00:00Z`)
  return !Number.isNaN(date.getTime()) && date.toISOString().startsWith(value)
}

const VALID: Record<(typeof FILTER_KEYS)[number], (value: string) => boolean> = {
  q: (v) => [...v.trim()].length <= MAX_SEARCH_RUNES,
  kind: (v) => v === 'time' || v === 'mileage',
  date_from: isEntryDate,
  date_to: isEntryDate,
  user_id: (v) => UUID.test(v),
  customer_id: (v) => v === 'none' || UUID.test(v),
  project_id: (v) => UUID.test(v),
  work_type_id: (v) => UUID.test(v),
  state: (v) => v === 'non_billable' || v === 'unprocessed' || v === 'processed',
}

/** The filters named by a URL query; values the API would refuse are dropped. */
export function filtersFromQuery(query: Record<string, unknown>): EntryFilters {
  const text = (key: string): string => {
    const value = query[key]
    const first: unknown = Array.isArray(value) ? value[0] : value
    return typeof first === 'string' ? first : ''
  }
  const filters = emptyFilters()
  const values = filters as unknown as Record<string, string>
  for (const key of FILTER_KEYS) {
    const value = text(key)
    if (value !== '' && VALID[key](value)) values[key] = value
  }
  if (text('sort') === 'date_asc') filters.sort = 'date_asc'
  const offset = text('offset')
  if (/^\d{1,9}$/.test(offset)) filters.offset = Number(offset)
  return filters
}

/** The URL (and list API) query of a set of filters, without defaults. */
export function filtersToQuery(filters: EntryFilters): Record<string, string> {
  const query: Record<string, string> = {}
  for (const key of FILTER_KEYS) if (filters[key] !== '') query[key] = filters[key]
  if (filters.sort !== 'date_desc') query.sort = filters.sort
  if (filters.offset > 0) query.offset = String(filters.offset)
  return query
}

/** How many filters narrow the list; sort and page don't count. */
export function activeFilters(filters: EntryFilters): number {
  return FILTER_KEYS.filter((key) => filters[key] !== '').length
}

const base = (orgId: string) => `/organizations/${orgId}`
const collection = (orgId: string, kind: EntryKind) => `${base(orgId)}/${kind === 'time' ? 'time-entries' : 'mileage-entries'}`

export function exportUrl(orgId: string, filters: EntryFilters): string {
  const query = filtersToQuery({ ...filters, sort: 'date_desc', offset: 0 })
  const search = new URLSearchParams(query).toString()
  return `/api/v1${base(orgId)}/exports/entries.csv${search ? `?${search}` : ''}`
}

export const listEntries = (orgId: string, query: Query): Promise<Outcome<EntryList>> => call<EntryList>('GET', `${base(orgId)}/entries`, { query })

export const getEntry = (orgId: string, kind: EntryKind, id: string): Promise<Outcome<Entry>> => call<Entry>('GET', `${collection(orgId, kind)}/${id}`)

const create = <T>(path: string, body: object, key: string) => call<T>('POST', path, { body, headers: { 'Idempotency-Key': key } })

export const createTime = (orgId: string, body: object, key: string) => create<TimeEntry>(collection(orgId, 'time'), body, key)
export const createMileage = (orgId: string, body: object, key: string) => create<MileageEntry>(collection(orgId, 'mileage'), body, key)
export const register = (orgId: string, body: { time: object; mileage: object }, key: string) =>
  create<Schemas['Registration']>(`${base(orgId)}/registrations`, body, key)

export const updateEntry = (orgId: string, kind: EntryKind, id: string, version: number, patch: object) =>
  call<Entry>('PATCH', `${collection(orgId, kind)}/${id}`, { body: { version, ...patch } })

export const deleteEntry = (orgId: string, kind: EntryKind, id: string, version: number) =>
  call<Entry>('DELETE', `${collection(orgId, kind)}/${id}`, { query: { version } })

export const restoreEntry = (orgId: string, kind: EntryKind, id: string, version: number) =>
  call<Entry>('POST', `${collection(orgId, kind)}/${id}/restore`, { body: { version } })

export const history = (orgId: string, kind: EntryKind, id: string) =>
  call<Schemas['EntryHistory']>('GET', `${base(orgId)}/entries/${kind}/${id}/history`)

export const listMembers = (orgId: string, includeRemoved = false) =>
  call<Schemas['MemberList']>('GET', `${base(orgId)}/members`, includeRemoved ? { query: { include_removed: 'true' } } : {})

export const newIdempotencyKey = (): string => crypto.randomUUID()

/** One key per distinct request, so that retrying an unchanged form can't create twice. */
export function idempotencyKeys() {
  let signature = ''
  let key = ''
  return {
    keyFor(request: unknown): string {
      const next = JSON.stringify(request)
      if (next !== signature) {
        signature = next
        key = newIdempotencyKey()
      }
      return key
    },
    /** After a success the same values are a new entry. */
    reset(): void {
      signature = ''
      key = ''
    },
  }
}

export function stateLabel(entry: Pick<Entry, 'processed_at' | 'is_billable'>, t: (key: string) => string): string {
  if (entry.processed_at !== null) return t('entries.processed')
  return entry.is_billable ? t('catalog.billable') : t('catalog.notBillable')
}

export function journeyText(entry: Pick<MileageEntry, 'origin' | 'destination' | 'return_trip'>): string {
  const way = `${entry.origin} – ${entry.destination}`
  return entry.return_trip ? `${way} – ${entry.origin}` : way
}

/** What the server would decide without an override; null while no project is chosen. */
export function resolvePreview(kind: EntryKind, project: Project | undefined, rules: WorkTypeRules | undefined, workTypeId: string): boolean | null {
  if (!project) return null
  if (kind === 'mileage') return project.mileage_billable_default
  return rules?.items.find((rule) => rule.work_type.id === workTypeId)?.override ?? project.time_billable_default
}
