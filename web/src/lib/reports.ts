// The reports and overview screens' pure logic and API calls.
import type { components } from '@/lib/api/schema'
import { call } from '@/lib/catalog'
import { filtersFromQuery, type EntryKind } from '@/lib/entries'

type Schemas = components['schemas']
export type Breakdown = Schemas['Breakdown']
export type BreakdownGroup = Schemas['BreakdownGroup']
export type TripLog = Schemas['TripLog']
export type Trip = Schemas['Trip']
export type Target = Schemas['AnnualHoursTarget']
export type Targets = Schemas['AnnualHoursTargets']
export type Summary = Schemas['Summary']
export type Outstanding = Schemas['Outstanding']

export type ReportView = 'totals' | 'trips' | 'targets'
export type Period = 'this_month' | 'last_month' | 'this_year' | 'last_year' | 'custom'
export type GroupBy = 'month' | 'customer' | 'project' | 'work_type' | 'user'

export const VIEWS: ReportView[] = ['totals', 'trips', 'targets']
export const PERIODS: Period[] = ['this_month', 'last_month', 'this_year', 'last_year', 'custom']
export const GROUPS: GroupBy[] = ['month', 'customer', 'project', 'work_type', 'user']
export const FIRST_YEAR = 2000
export const LAST_YEAR = 2099
/** The longest period the report routes accept, both ends included. */
const MAX_DAYS = 366

export interface ReportState {
  view: ReportView
  period: Period
  date_from: string
  date_to: string
  group: GroupBy
  customer_id: string
  project_id: string
  work_type_id: string
  kind: '' | EntryKind
  state: '' | 'non_billable' | 'unprocessed' | 'processed'
  user_id: string
  year: number
}

/** The filters of the Totals tab, in the order the URL and the API list them. */
const TOTALS_FILTERS = ['customer_id', 'project_id', 'work_type_id', 'kind', 'state'] as const

const oneOf = <T extends string>(list: T[], value: unknown, fallback: T): T => {
  const first: unknown = Array.isArray(value) ? value[0] : value
  return list.find((item) => item === first) ?? fallback
}

/** The API refuses mileage together with anything about work types. */
const kindFor = (s: Pick<ReportState, 'kind' | 'group' | 'work_type_id'>): ReportState['kind'] =>
  s.kind === 'mileage' && (s.group === 'work_type' || s.work_type_id !== '') ? '' : s.kind

export function reportStateFromQuery(query: Record<string, unknown>, today: string): ReportState {
  const { date_from, date_to, customer_id, project_id, work_type_id, kind, state, user_id } = filtersFromQuery(query)
  const group = oneOf(GROUPS, query.group, 'month')
  const year = Array.isArray(query.year) ? query.year[0] : query.year
  return {
    view: oneOf(VIEWS, query.view, 'totals'),
    period: oneOf(PERIODS, query.period, 'this_year'),
    date_from,
    date_to,
    group,
    customer_id,
    project_id,
    work_type_id,
    kind: kindFor({ kind, group, work_type_id }),
    state,
    user_id,
    year: typeof year === 'string' && /^20\d\d$/.test(year) ? Number(year) : Number(today.slice(0, 4)),
  }
}

/** The page's URL query, without defaults and without what the tab doesn't use. */
export function reportStateToQuery(s: ReportState, today: string): Record<string, string> {
  const query: Record<string, string> = {}
  if (s.view !== 'totals') query.view = s.view
  if (s.period !== 'this_year') query.period = s.period
  if (s.period === 'custom') {
    if (s.date_from) query.date_from = s.date_from
    if (s.date_to) query.date_to = s.date_to
  }
  if (s.view === 'totals') {
    if (s.group !== 'month') query.group = s.group
    const filters = { ...s, kind: kindFor(s) }
    for (const key of TOTALS_FILTERS) if (filters[key] !== '') query[key] = filters[key]
  }
  if (s.user_id) query.user_id = s.user_id
  if (s.view === 'targets' && s.year !== Number(today.slice(0, 4))) query.year = String(s.year)
  return query
}

/** Switching tabs keeps the period and person; group, filters and year start over. */
export function tabQuery(s: ReportState, view: ReportView, today: string): Record<string, string> {
  const fresh = reportStateFromQuery({}, today)
  const { period, date_from, date_to, user_id } = s
  return reportStateToQuery({ ...fresh, view, period, date_from, date_to, user_id }, today)
}

export type Range = { ok: true; from: string; to: string } | { ok: false; reason: 'incomplete' | 'order' | 'too_long' }

const day = (year: number, month: number, date: number) => new Date(Date.UTC(year, month, date)).toISOString().slice(0, 10)

export function periodRange(s: Pick<ReportState, 'period' | 'date_from' | 'date_to'>, today: string): Range {
  const year = Number(today.slice(0, 4))
  const month = Number(today.slice(5, 7)) - 1
  const ok = (from: string, to: string): Range => ({ ok: true, from, to })
  switch (s.period) {
    case 'this_month':
      return ok(day(year, month, 1), day(year, month + 1, 0))
    case 'last_month':
      return ok(day(year, month - 1, 1), day(year, month, 0))
    case 'this_year':
      return ok(day(year, 0, 1), day(year, 11, 31))
    case 'last_year':
      return ok(day(year - 1, 0, 1), day(year - 1, 11, 31))
  }
  const { date_from: from, date_to: to } = s
  if (!from || !to) return { ok: false, reason: 'incomplete' }
  if (from > to) return { ok: false, reason: 'order' }
  const days = (Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / 86_400_000 + 1
  return days > MAX_DAYS ? { ok: false, reason: 'too_long' } : ok(from, to)
}

export function breakdownQuery(s: ReportState, range: { from: string; to: string }): Record<string, string> {
  const query: Record<string, string> = { group_by: s.group, date_from: range.from, date_to: range.to }
  const filters = { ...s, kind: kindFor(s) }
  for (const key of [...TOTALS_FILTERS, 'user_id'] as const) if (filters[key] !== '') query[key] = filters[key]
  return query
}

export function tripLogQuery(s: ReportState, range: { from: string; to: string }): Record<string, string> {
  const query: Record<string, string> = { date_from: range.from, date_to: range.to }
  if (s.user_id) query.user_id = s.user_id
  return query
}

const base = (orgId: string) => `/organizations/${orgId}`
const exportUrl = (orgId: string, name: string, query: Record<string, string>) => `/api/v1${base(orgId)}/exports/${name}.csv?${new URLSearchParams(query).toString()}`
export const breakdownExportUrl = (orgId: string, query: Record<string, string>) => exportUrl(orgId, 'breakdown', query)
export const tripLogExportUrl = (orgId: string, query: Record<string, string>) => exportUrl(orgId, 'trip-log', query)

/** Billable minutes as a share of all minutes in basis points, rounded half up, as the API computes it. */
export function utilizationBp(billable: number, total: number): number | null {
  return total === 0 ? null : Math.floor((billable * 10_000 + Math.floor(total / 2)) / total)
}

export function formatPercent(bp: number, locale: string): string {
  return new Intl.NumberFormat(locale, { style: 'percent', minimumFractionDigits: 1, maximumFractionDigits: 1 }).format(bp / 10_000)
}

/** A `YYYY-MM` month as its name, capitalized in every locale. */
export function monthLabel(key: string, locale: string, withYear = true): string {
  const options: Intl.DateTimeFormatOptions = { month: 'long', timeZone: 'UTC' }
  if (withYear) options.year = 'numeric'
  const text = new Intl.DateTimeFormat(locale, options).format(new Date(`${key}-01T00:00:00Z`))
  return text.charAt(0).toLocaleUpperCase(locale) + text.slice(1)
}

export const getBreakdown = (orgId: string, query: Record<string, string>) => call<Breakdown>('GET', `${base(orgId)}/reports/breakdown`, { query })
export const getTripLog = (orgId: string, query: Record<string, string>) => call<TripLog>('GET', `${base(orgId)}/reports/trip-log`, { query })
export const getSummary = (orgId: string, query: Record<string, string>) => call<Summary>('GET', `${base(orgId)}/reports/summary`, { query })
export const getOutstanding = (orgId: string) => call<Outstanding>('GET', `${base(orgId)}/reports/outstanding`)
export const listTargets = (orgId: string, query: { year: number; user_id?: string }) => call<Targets>('GET', `${base(orgId)}/annual-hours-targets`, { query })

const target = (orgId: string, userId: string, year: number) => `${base(orgId)}/annual-hours-targets/${userId}/${year}`
export const setTarget = (orgId: string, userId: string, year: number, minutes: number) =>
  call<Target>('PUT', target(orgId, userId, year), { body: { target_minutes: minutes } })
export const removeTarget = (orgId: string, userId: string, year: number) => call<undefined>('DELETE', target(orgId, userId, year))
