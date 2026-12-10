// One line per changed field of an entry's history.
import { formatKilometers } from '@/lib/distance'
import { formatDuration } from '@/lib/duration'
import { memberLabel, refLabel, type EntryOptions } from '@/lib/entryOptions'
import { formatDate } from '@/lib/formatDate'

type Translate = (key: string, values?: Record<string, unknown>) => string

const FIELDS = [
  'user_id',
  'project_id',
  'work_type_id',
  'work_date',
  'duration_minutes',
  'start_time',
  'end_time',
  'end_next_day',
  'timezone',
  'distance_meters',
  'origin',
  'destination',
  'return_trip',
  'description',
  'purpose',
  'billable_override',
  'is_billable',
]

function valueText(field: string, value: unknown, options: EntryOptions, t: Translate, locale: string): string {
  if (field === 'billable_override' && value === null) return t('history.default')
  if (value === null || value === undefined || value === '') return '–'
  if (field === 'billable_override' || field === 'is_billable') return value ? t('catalog.billable') : t('catalog.notBillable')
  if (typeof value === 'boolean') return value ? t('history.yes') : t('history.no')
  const unknown = t('entries.unavailableRef')
  if (field === 'user_id') {
    const member = options.members.find((m) => m.id === value)
    return member ? memberLabel(member, t) : unknown
  }
  if (field === 'project_id' || field === 'work_type_id') {
    const list: { id: string; name: string; archived: boolean }[] = field === 'project_id' ? options.projects : options.workTypes
    const ref = list.find((item) => item.id === value)
    return ref ? refLabel(ref, t) : unknown
  }
  if (field === 'work_date') return formatDate(String(value), locale)
  if (field === 'duration_minutes') return formatDuration(Number(value))
  if (field === 'distance_meters') return t('routes.km', { value: formatKilometers(Number(value), locale) })
  return String(value)
}

export function changeLines(changes: Record<string, unknown> | null, options: EntryOptions, t: Translate, locale: string): string[] {
  const before = (changes?.before ?? {}) as Record<string, unknown>
  const after = (changes?.after ?? {}) as Record<string, unknown>
  const order = (field: string) => (FIELDS.indexOf(field) + FIELDS.length) % FIELDS.length
  return Object.keys(after)
    .sort((a, b) => order(a) - order(b))
    .map((field) => {
      const label = FIELDS.includes(field) ? t(`history.field.${field}`) : field
      return `${label}: ${valueText(field, before[field], options, t, locale)} → ${valueText(field, after[field], options, t, locale)}`
    })
}
