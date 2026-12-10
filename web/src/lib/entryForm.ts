// The state of the quick-entry panel and the edit dialog, and the request
// bodies made from it.
import type { Project, Route } from '@/lib/catalog'
import { kilometersText, parseKilometers } from '@/lib/distance'
import { formatDuration, parseDuration } from '@/lib/duration'
import { isEntryDate, type Entry, type EntryKind } from '@/lib/entries'

export type EntryMode = EntryKind | 'both'
export type Choice = '' | 'true' | 'false'

export interface EntryForm {
  date: string
  userId: string
  projectId: string
  workTypeId: string
  timing: 'duration' | 'startEnd'
  duration: string
  start: string
  end: string
  nextDay: boolean
  /** The person set "Ends the next day" themselves. */
  nextDayTouched: boolean
  description: string
  timeBillable: Choice
  routeId: string
  /** The distance a chosen route filled in, in meters. */
  routeMeters: number | null
  returnTrip: boolean
  origin: string
  destination: string
  distance: string
  purpose: string
  /** Purpose no longer follows Description. */
  purposeTouched: boolean
  mileageBillable: Choice
}

export function emptyForm(values: Partial<EntryForm> = {}): EntryForm {
  return {
    date: '',
    userId: '',
    projectId: '',
    workTypeId: '',
    timing: 'duration',
    duration: '',
    start: '',
    end: '',
    nextDay: false,
    nextDayTouched: false,
    description: '',
    timeBillable: '',
    routeId: '',
    routeMeters: null,
    returnTrip: false,
    origin: '',
    destination: '',
    distance: '',
    purpose: '',
    purposeTouched: false,
    mileageBillable: '',
    ...values,
  }
}

/** Today's date as the organization's clock shows it. */
export function todayIn(timeZone: string, now = new Date()): string {
  return new Intl.DateTimeFormat('en-CA', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' }).format(now)
}

const choice = (override: boolean | null): Choice => (override === null ? '' : override ? 'true' : 'false')

export function formFromEntry(entry: Entry, locale: string): EntryForm {
  const form = emptyForm({ date: entry.work_date, userId: entry.user.id, projectId: entry.project.id })
  if (entry.kind === 'time') {
    form.workTypeId = entry.work_type.id
    form.description = entry.description
    form.timeBillable = choice(entry.billable_override)
    if (entry.timing) {
      form.timing = 'startEnd'
      form.start = entry.timing.start_time
      form.end = entry.timing.end_time
      form.nextDay = entry.timing.end_next_day
    }
    // Filled for start/end entries too, so switching to Duration starts from the stored value.
    form.duration = formatDuration(entry.duration_minutes)
  } else {
    form.origin = entry.origin
    form.destination = entry.destination
    form.returnTrip = entry.return_trip
    form.distance = kilometersText(entry.distance_meters, locale)
    form.purpose = entry.purpose
    form.purposeTouched = true
    form.mileageBillable = choice(entry.billable_override)
  }
  return form
}

/** Ticks "Ends the next day" when the end is not after the start. */
export function syncNextDay(form: EntryForm): void {
  if (!form.nextDayTouched) form.nextDay = form.start !== '' && form.end !== '' && form.end <= form.start
}

/** Fills the journey (and an active default project) from a route. */
export function applyRoute(form: EntryForm, route: Route | undefined, projects: Project[], locale: string): void {
  form.routeId = route?.id ?? ''
  form.routeMeters = null
  if (!route) return
  const meters = route.distance_meters * (form.returnTrip ? 2 : 1)
  form.origin = route.origin
  form.destination = route.destination
  form.distance = kilometersText(meters, locale)
  form.routeMeters = meters
  const project = projects.find((p) => p.id === route.default_project?.id)
  if (project && !project.archived) form.projectId = project.id
}

/** Call after `returnTrip` changed: the distance follows when that is unambiguous. */
export function applyReturnTrip(form: EntryForm, routes: Route[], locale: string): void {
  const typed = parseKilometers(form.distance)
  const current = typed.ok ? typed.meters : null
  const route = routes.find((r) => r.id === form.routeId)
  if (route && form.routeMeters !== null && current === form.routeMeters) {
    form.routeMeters = route.distance_meters * (form.returnTrip ? 2 : 1)
    form.distance = kilometersText(form.routeMeters, locale)
    return
  }
  if (current === null) return
  if (form.returnTrip) form.distance = kilometersText(current * 2, locale)
  else if (current % 2 === 0) form.distance = kilometersText(current / 2, locale)
}

function timingFields(form: EntryForm): Record<string, unknown> {
  if (form.timing === 'startEnd') return { start_time: form.start, end_time: form.end, end_next_day: form.nextDay }
  const parsed = parseDuration(form.duration)
  return { duration_minutes: parsed.ok ? parsed.minutes : undefined }
}

const override = (value: Choice) => (value === '' ? {} : { billable_override: value === 'true' })

const shared = (form: EntryForm) => ({ user_id: form.userId, project_id: form.projectId, work_date: form.date })

export function timeBody(form: EntryForm): Record<string, unknown> {
  return { ...shared(form), work_type_id: form.workTypeId, ...timingFields(form), description: form.description, ...override(form.timeBillable) }
}

const meters = (text: string): number | undefined => {
  const parsed = parseKilometers(text)
  return parsed.ok ? parsed.meters : undefined
}

/** The route is never sent: the person sees, and saves, the filled values. */
export function mileageBody(form: EntryForm): Record<string, unknown> {
  return {
    ...shared(form),
    distance_meters: meters(form.distance),
    origin: form.origin,
    destination: form.destination,
    return_trip: form.returnTrip,
    purpose: form.purpose,
    ...override(form.mileageBillable),
  }
}

/** Only what differs from the form the dialog opened with. */
export function patchBody(kind: EntryKind, before: EntryForm, after: EntryForm): Record<string, unknown> {
  const patch: Record<string, unknown> = {}
  const set = (field: string, changed: boolean, value: unknown) => {
    if (changed) patch[field] = value
  }
  set('user_id', after.userId !== before.userId, after.userId)
  set('project_id', after.projectId !== before.projectId, after.projectId)
  set('work_date', after.date !== before.date, after.date)
  if (kind === 'time') {
    set('work_type_id', after.workTypeId !== before.workTypeId, after.workTypeId)
    if (after.timing === 'startEnd') {
      const changed = before.timing !== 'startEnd' || after.start !== before.start || after.end !== before.end || after.nextDay !== before.nextDay
      if (changed) Object.assign(patch, timingFields(after))
    } else {
      const old = before.timing === 'duration' ? parseDuration(before.duration) : null
      const next = parseDuration(after.duration)
      if (next.ok && !(old?.ok && old.minutes === next.minutes)) patch.duration_minutes = next.minutes
    }
    set('description', after.description !== before.description, after.description)
    set('billable_override', after.timeBillable !== before.timeBillable, after.timeBillable === '' ? null : after.timeBillable === 'true')
  } else {
    set('distance_meters', meters(after.distance) !== meters(before.distance), meters(after.distance))
    set('origin', after.origin !== before.origin, after.origin)
    set('destination', after.destination !== before.destination, after.destination)
    set('return_trip', after.returnTrip !== before.returnTrip, after.returnTrip)
    set('purpose', after.purpose !== before.purpose, after.purpose)
    set('billable_override', after.mileageBillable !== before.mileageBillable, after.mileageBillable === '' ? null : after.mileageBillable === 'true')
  }
  return patch
}

/** A control of the form that can carry an error message. */
export type Slot =
  | 'date'
  | 'user'
  | 'project'
  | 'workType'
  | 'duration'
  | 'start'
  | 'end'
  | 'nextDay'
  | 'description'
  | 'timeBillable'
  | 'distance'
  | 'origin'
  | 'destination'
  | 'returnTrip'
  | 'purpose'
  | 'mileageBillable'

export type SlotErrors = Partial<Record<Slot, string>>

const DISTANCE_KEYS = { invalid: 'errors.distanceInvalid', precision: 'errors.distancePrecision', range: 'errors.distanceRange' } as const

const CLOCK = /^([01]\d|2[0-3]):[0-5]\d$/
const CONTROL = /\p{Cc}/u
/** Go's strings.TrimSpace, which is not quite String.trim. */
const OUTER_SPACE = /^\p{White_Space}+|\p{White_Space}+$/gu

/** The server's text rule: trimmed, 1..max code points, no control characters. */
function textError(value: string, max: number, multiline: boolean): string | undefined {
  const text = value.replace(OUTER_SPACE, '')
  if (!text) return 'errors.required'
  if ([...text].length > max || CONTROL.test(multiline ? text.replaceAll('\n', '') : text)) return 'errors.invalid'
  return undefined
}

/** What the browser can refuse before asking the server: dictionary keys per control. */
export function localErrors(mode: EntryMode, form: EntryForm, { showPerson }: { showPerson: boolean }): SlotErrors {
  const errors: SlotErrors = {}
  const check = (slot: Slot, key: string | undefined) => {
    if (key) errors[slot] = key
  }
  const required = (value: string) => (value ? undefined : 'errors.required')
  const clock = (value: string) => required(value) ?? (CLOCK.test(value) ? undefined : 'errors.invalid')

  check('date', required(form.date) ?? (isEntryDate(form.date) ? undefined : 'errors.invalid'))
  if (showPerson) check('user', required(form.userId))
  check('project', required(form.projectId))
  if (mode !== 'mileage') {
    check('workType', required(form.workTypeId))
    if (form.timing === 'startEnd') {
      check('start', clock(form.start))
      check('end', clock(form.end))
    } else {
      const parsed = parseDuration(form.duration)
      if (!parsed.ok) errors.duration = form.duration.trim() === '' ? 'errors.required' : `duration.${parsed.reason}`
    }
    check('description', textError(form.description, 2000, true))
  }
  if (mode !== 'time') {
    const parsed = parseKilometers(form.distance)
    if (!parsed.ok) errors.distance = form.distance.trim() === '' ? 'errors.required' : DISTANCE_KEYS[parsed.reason]
    check('origin', textError(form.origin, 200, false))
    check('destination', textError(form.destination, 200, false))
    check('purpose', textError(form.purpose, 500, true))
  }
  return errors
}

const SLOTS: Record<string, Slot> = {
  work_date: 'date',
  user_id: 'user',
  project_id: 'project',
  work_type_id: 'workType',
  start_time: 'start',
  timezone: 'start',
  end_time: 'end',
  end_next_day: 'nextDay',
  description: 'description',
  distance_meters: 'distance',
  origin: 'origin',
  destination: 'destination',
  return_trip: 'returnTrip',
  purpose: 'purpose',
}

/** The control a server field error belongs under, or null when it has none. */
export function slotFor(field: string, code: string, kind: EntryMode, timing: EntryForm['timing']): Slot | null {
  const dot = field.indexOf('.')
  const part = dot < 0 ? kind : field.slice(0, dot)
  const name = field.slice(dot + 1)
  if (name === 'billable_override') return part === 'mileage' ? 'mileageBillable' : 'timeBillable'
  if (name === 'duration_minutes' || name === 'end_next_day') {
    if (timing === 'duration') return 'duration'
    return code === 'exclusive' || name === 'end_next_day' ? 'nextDay' : 'end'
  }
  if (code === 'exclusive') return timing === 'duration' ? 'duration' : 'nextDay'
  return SLOTS[name] ?? null
}
