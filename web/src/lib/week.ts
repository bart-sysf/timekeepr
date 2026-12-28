// The week screen's pure logic: dates, rows, cell actions and the rows without entries.
import type { components } from '@/lib/api/schema'
import { call, type Outcome } from '@/lib/catalog'
import { formatKilometers, kilometersText, parseKilometers } from '@/lib/distance'
import { formatDuration, parseDuration } from '@/lib/duration'
import { journeyText, type EntryKind, type MileageEntry, type TimeEntry } from '@/lib/entries'
import type { EntryOptions } from '@/lib/entryOptions'
import { WEEK_ROWS_PREFIX } from '@/lib/weekRowsStorage'

type Schemas = components['schemas']
export type Week = Schemas['Week']
type Ref = { id: string; name: string; archived: boolean }

export const getWeek = (orgId: string, query: { start?: string; user_id?: string }): Promise<Outcome<Week>> =>
  call<Week>('GET', `/organizations/${orgId}/week`, { query })

// Dates are calendar dates, computed in UTC.

const utc = (date: string) => new Date(`${date}T00:00:00Z`)

export function addDays(date: string, days: number): string {
  const next = utc(date)
  next.setUTCDate(next.getUTCDate() + days)
  return next.toISOString().slice(0, 10)
}

export function isoWeek(date: string): number {
  const thursday = utc(date)
  thursday.setUTCDate(thursday.getUTCDate() + 3 - ((thursday.getUTCDay() + 6) % 7))
  const first = Date.UTC(thursday.getUTCFullYear(), 0, 1)
  return Math.floor((thursday.getTime() - first) / 604_800_000) + 1
}

const FIRST_WEEK = '2000-01-03'
const LAST_WEEK = '2099-12-21'

export function isWeekStart(date: string): boolean {
  if (!/^\d{4}-\d\d-\d\d$/.test(date) || date < FIRST_WEEK || date > LAST_WEEK) return false
  const day = utc(date)
  return !Number.isNaN(day.getTime()) && day.toISOString().startsWith(date) && day.getUTCDay() === 1
}

export const canGoBack = (start: string) => start > FIRST_WEEK
export const canGoForward = (start: string) => start < LAST_WEEK

const format = (locale: string, options: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat(locale, { ...options, timeZone: 'UTC' })

export const weekRangeLabel = (start: string, locale: string): string =>
  format(locale, { day: 'numeric', month: 'short', year: 'numeric' }).formatRange(utc(start), utc(addDays(start, 6)))
export const dayHeader = (date: string, locale: string): string => `${format(locale, { weekday: 'short' }).format(utc(date))} ${utc(date).getUTCDate()}`
export const dayShort = (date: string, locale: string): string => format(locale, { weekday: 'short', day: 'numeric', month: 'short' }).format(utc(date))
export const dayLong = (date: string, locale: string): string => format(locale, { weekday: 'long', day: 'numeric', month: 'long' }).format(utc(date))

// Rows.

interface RowBase {
  key: string
  project: Ref
  customer: Ref | null
  descriptions: string[]
  /** Only remembered in this browser; the server has no entries for it. */
  local: boolean
  carried: boolean
}
export type TimeRow = RowBase & { kind: 'time'; workType: Ref; cells: TimeEntry[][] }
export type MileageRow = RowBase & { kind: 'mileage'; origin: string; destination: string; returnTrip: boolean; cells: MileageEntry[][] }
export type Row = TimeRow | MileageRow
export interface Sections {
  time: Row[]
  mileage: Row[]
}
export type WeekEntry = TimeEntry | MileageEntry

export const timeKey = (projectId: string, workTypeId: string) => `t:${projectId}:${workTypeId}`
export const mileageKey = (projectId: string, origin: string, destination: string, returnTrip: boolean) =>
  `m:${JSON.stringify([projectId, origin, destination, returnTrip])}`

const noCells = <T>(): T[][] => Array.from({ length: 7 }, () => [])

export function serverRows(week: Week): Sections {
  return {
    time: week.time_rows.map((row) => ({
      kind: 'time',
      key: timeKey(row.project.id, row.work_type.id),
      project: row.project,
      customer: row.customer,
      workType: row.work_type,
      cells: row.cells,
      descriptions: row.descriptions,
      local: false,
      carried: false,
    })),
    mileage: week.mileage_rows.map((row) => ({
      kind: 'mileage',
      key: mileageKey(row.project.id, row.origin, row.destination, row.return_trip),
      project: row.project,
      customer: row.customer,
      origin: row.origin,
      destination: row.destination,
      returnTrip: row.return_trip,
      cells: row.cells,
      descriptions: row.descriptions,
      local: false,
      carried: false,
    })),
  }
}

export const rowQuantity = (entry: WeekEntry): number => (entry.kind === 'time' ? entry.duration_minutes : entry.distance_meters)
export const entryText = (entry: WeekEntry): string => (entry.kind === 'time' ? entry.description : entry.purpose)
export const sum = (entries: WeekEntry[]): number => entries.reduce((total, entry) => total + rowQuantity(entry), 0)

export const rowTitle = (row: Row): string =>
  row.kind === 'time'
    ? `${row.project.name} · ${row.workType.name}`
    : journeyText({ origin: row.origin, destination: row.destination, return_trip: row.returnTrip })

export function rowSubtitle(row: Row, internal: string): string {
  if (row.kind === 'time') return row.customer?.name ?? internal
  return row.customer ? `${row.customer.name} · ${row.project.name}` : row.project.name
}

export const rowArchived = (row: Row): boolean => row.project.archived || (row.kind === 'time' && row.workType.archived)

export interface CellContext {
  orgArchived: boolean
  userDisabled: boolean
}
export type CellAction = 'create' | 'closed' | 'list' | 'dialog' | 'inline'

export const creatable = (row: Row, ctx: CellContext): boolean => !ctx.orgArchived && !ctx.userDisabled && !rowArchived(row)

export function cellAction(entries: WeekEntry[], row: Row, ctx: CellContext): CellAction {
  const [entry] = entries
  if (!entry) return creatable(row, ctx) ? 'create' : 'closed'
  if (entries.length > 1 || ctx.orgArchived || ctx.userDisabled || entry.processed_at !== null) return 'list'
  return entry.kind === 'time' && entry.timing ? 'dialog' : 'inline'
}

// Rows without entries, remembered per user, organization and week. Only row keys are stored.

export interface LocalTimeRow {
  project_id: string
  work_type_id: string
  carried: boolean
}
export interface LocalMileageRow {
  project_id: string
  origin: string
  destination: string
  return_trip: boolean
  carried: boolean
}
export interface LocalRows {
  time: LocalTimeRow[]
  mileage: LocalMileageRow[]
}

export const noLocalRows = (): LocalRows => ({ time: [], mileage: [] })
const storageKey = (userId: string, orgId: string, start: string) => `${WEEK_ROWS_PREFIX}${userId}.${orgId}.${start}`
export const localTimeKey = (row: LocalTimeRow) => timeKey(row.project_id, row.work_type_id)
export const localMileageKey = (row: LocalMileageRow) => mileageKey(row.project_id, row.origin, row.destination, row.return_trip)

function items<T>(list: unknown, shape: Record<string, 'string' | 'boolean'>): T[] {
  if (!Array.isArray(list)) return []
  return list.filter(
    (item: unknown): item is T => typeof item === 'object' && item !== null && Object.entries(shape).every(([name, type]) => typeof (item as Record<string, unknown>)[name] === type),
  )
}

export function readLocalRows(userId: string, orgId: string, start: string): LocalRows {
  try {
    const stored = JSON.parse(window.localStorage.getItem(storageKey(userId, orgId, start)) ?? 'null') as Record<string, unknown> | null
    return {
      time: items<LocalTimeRow>(stored?.time, { project_id: 'string', work_type_id: 'string', carried: 'boolean' }),
      mileage: items<LocalMileageRow>(stored?.mileage, { project_id: 'string', origin: 'string', destination: 'string', return_trip: 'boolean', carried: 'boolean' }),
    }
  } catch {
    return noLocalRows()
  }
}

export function writeLocalRows(userId: string, orgId: string, start: string, rows: LocalRows): void {
  try {
    const key = storageKey(userId, orgId, start)
    if (rows.time.length === 0 && rows.mileage.length === 0) window.localStorage.removeItem(key)
    else window.localStorage.setItem(key, JSON.stringify(rows))
  } catch {
    // Storage can be blocked; the rows then last for this visit only.
  }
}

/** Without the rows the server now has, and those whose project or work type is gone. */
export function pruneLocalRows(local: LocalRows, week: Week, options: EntryOptions): LocalRows {
  const server = serverRows(week)
  const known = new Set([...server.time, ...server.mileage].map((row) => row.key))
  const hasProject = (id: string) => options.projects.some((p) => p.id === id)
  return {
    time: local.time.filter((r) => !known.has(localTimeKey(r)) && hasProject(r.project_id) && options.workTypes.some((w) => w.id === r.work_type_id)),
    mileage: local.mileage.filter((r) => !known.has(localMileageKey(r)) && hasProject(r.project_id)),
  }
}

const toRef = (record: { id: string; name: string; archived: boolean }): Ref => ({ id: record.id, name: record.name, archived: record.archived })

/** Remembered rows as shown, with names from the catalog and last week's texts. */
export function localRows(local: LocalRows, options: EntryOptions, week: Week): Sections {
  const out: Sections = { time: [], mileage: [] }
  for (const stored of local.time) {
    const project = options.projects.find((p) => p.id === stored.project_id)
    const workType = options.workTypes.find((w) => w.id === stored.work_type_id)
    if (!project || !workType) continue
    const previous = week.previous_rows.time.find((r) => timeKey(r.project.id, r.work_type.id) === localTimeKey(stored))
    out.time.push({
      kind: 'time',
      key: localTimeKey(stored),
      project: toRef(project),
      customer: project.customer,
      workType: toRef(workType),
      cells: noCells(),
      descriptions: previous?.descriptions ?? [],
      local: true,
      carried: stored.carried,
    })
  }
  for (const stored of local.mileage) {
    const project = options.projects.find((p) => p.id === stored.project_id)
    if (!project) continue
    const previous = week.previous_rows.mileage.find((r) => mileageKey(r.project.id, r.origin, r.destination, r.return_trip) === localMileageKey(stored))
    out.mileage.push({
      kind: 'mileage',
      key: localMileageKey(stored),
      project: toRef(project),
      customer: project.customer,
      origin: stored.origin,
      destination: stored.destination,
      returnTrip: stored.return_trip,
      cells: noCells(),
      descriptions: previous?.descriptions ?? [],
      local: true,
      carried: stored.carried,
    })
  }
  return out
}

/** Last week's rows that are not on screen yet. */
export function carryable(week: Week, shown: Sections): LocalRows {
  const visible = new Set([...shown.time, ...shown.mileage].map((row) => row.key))
  return {
    time: week.previous_rows.time
      .map((r) => ({ project_id: r.project.id, work_type_id: r.work_type.id, carried: true }))
      .filter((r) => !visible.has(localTimeKey(r))),
    mileage: week.previous_rows.mileage
      .map((r) => ({ project_id: r.project.id, origin: r.origin, destination: r.destination, return_trip: r.return_trip, carried: true }))
      .filter((r) => !visible.has(localMileageKey(r))),
  }
}

export interface Order {
  time: string[]
  mileage: string[]
}
export const orderOf = (sections: Sections): Order => ({ time: sections.time.map((r) => r.key), mileage: sections.mileage.map((r) => r.key) })

/** Rows already shown keep their place; new ones go to the end of their section. */
export function mergeOrder(previous: Order | null, server: Sections, local: Sections): Sections {
  const merge = (kind: keyof Order): Row[] => {
    const rows = [...server[kind], ...local[kind].filter((l) => !server[kind].some((s) => s.key === l.key))]
    const position = (row: Row) => {
      const index = previous?.[kind].indexOf(row.key) ?? -1
      return index < 0 ? Number.MAX_SAFE_INTEGER : index
    }
    return rows.sort((a, b) => position(a) - position(b))
  }
  return { time: merge('time'), mileage: merge('mileage') }
}

// Quantities: minutes for time, meters for mileage.

export type Quantity = { ok: true; value: number } | { ok: false; messageKey: string }

const DISTANCE_ERRORS = { invalid: 'errors.distanceInvalid', precision: 'errors.distancePrecision', range: 'errors.distanceRange' } as const

export function parseQuantity(kind: EntryKind, text: string): Quantity {
  if (kind === 'time') {
    const result = parseDuration(text)
    return result.ok ? { ok: true, value: result.minutes } : { ok: false, messageKey: `duration.${result.reason}` }
  }
  const result = parseKilometers(text)
  return result.ok ? { ok: true, value: result.meters } : { ok: false, messageKey: DISTANCE_ERRORS[result.reason] }
}

/** The value as the editor starts with it. */
export const quantityText = (kind: EntryKind, value: number, locale: string): string =>
  kind === 'time' ? formatDuration(value) : kilometersText(value, locale)
/** The value as the screen shows it. */
export const quantityLabel = (kind: EntryKind, value: number, locale: string): string =>
  kind === 'time' ? formatDuration(value) : formatKilometers(value, locale)

// What the two layouts and the view share.

export interface CellRef {
  rowKey: string
  day: number
}

/** The one open cell editor, and the description prompt it may have opened. */
export interface Editing extends CellRef {
  text: string
  /** Select the whole text when the editor opens. */
  select: boolean
  /** Days to move after saving: the next or the previous one. */
  move: number
  error: string
  busy: boolean
  /** Focus moved elsewhere while saving, so a success must not take it back. */
  left: boolean
  prompt: { value: number; error: string } | null
}

/** The undo shortcut as this platform names it. */
export const undoKeys = (): string => (navigator.platform.includes('Mac') ? 'Cmd+Z' : 'Ctrl+Z')

/** Ctrl+Z or Cmd+Z, except where it undoes typing. */
export function isUndoKey({ ctrlKey, metaKey, shiftKey, altKey, key, target }: KeyboardEvent): boolean {
  if (!(ctrlKey || metaKey) || shiftKey || altKey || key.toLowerCase() !== 'z') return false
  return !(target instanceof Element && target.closest('input, textarea, select, [contenteditable]'))
}
